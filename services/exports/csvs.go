// Copyright 2026 The BillCycle Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package exports

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/imports/importfile"
	paysvc "github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/subscriptions"
)

// table is one CSV file of an export: its name in the ZIP, the heads of its
// columns, and its rows, the ith of n written by row.
type table struct {
	name string
	head []string
	n    int
	row  func(i int) []string
}

// heads are the words of the columns under family, by their keys:
// heads("invoices.csv", "number", "title") is ["Invoice", "Title"].
func (w wording) heads(family string, keys ...string) []string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = w.say(family + "." + k)
	}
	return out
}

// create adds a file named name to z, dated now where the business is, for
// what is written to it next.
func (s *Service) create(z *zip.Writer, name string, method uint16) (io.Writer, error) {
	w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: method, Modified: s.now().In(s.zone())})
	if err != nil {
		return nil, fmt.Errorf("add %s to the export: %w", name, err)
	}
	return w, nil
}

// writeTable writes t into z as a CSV file, telling m of each row.
func (s *Service) writeTable(ctx context.Context, z *zip.Writer, t table, m *meter) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	w, err := s.create(z, t.name, zip.Deflate)
	if err != nil {
		return err
	}
	sh := newSheet(w)
	sh.row(t.head...)
	for i := range t.n {
		sh.row(t.row(i)...)
		m.did(1)
	}
	if err := sh.close(); err != nil {
		return fmt.Errorf("write %s: %w", t.name, err)
	}
	return nil
}

// beside are what the list of customers shows beside each customer, by the
// customer's ID: what they owe and their credit, the method their autopay
// charges, and the subscription it shows.
type beside struct {
	balances map[uint64]customers.Balance
	methods  map[uint64]models.PaymentMethod
	shown    map[uint64]subscriptions.Shown
}

// batch is how many customers are asked about at a time, so that a
// question names no more of them than any engine takes at once.
const batch = 500

// besides reads what the list of customers shows beside each of r's
// customers, from the services that work it out for the list, a batch of
// customers at a time, through q: the transaction r was read in, so that
// what each customer owes is what the invoices read beside it come to.
func (s *Service) besides(ctx context.Context, q *gorm.DB, r *records) (*beside, error) {
	b := &beside{
		balances: map[uint64]customers.Balance{}, methods: map[uint64]models.PaymentMethod{},
		shown: map[uint64]subscriptions.Shown{},
	}
	for start := 0; start < len(r.customers); start += batch {
		// A server that is stopping ends the reading here, and says so. A
		// reading that asked the database nothing more would end well, and
		// only its commit would be refused, the transaction rolled back
		// already as the context ended, in words that do not say why.
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		cs := r.customers[start:min(start+batch, len(r.customers))]
		balances, err := s.sources.Customers.BalancesIn(ctx, q, cs)
		if err != nil {
			return nil, err
		}
		methods, err := s.sources.Autopay.AutopayMethodsIn(ctx, q, cs...)
		if err != nil {
			return nil, err
		}
		ids := make([]uint64, len(cs))
		for i, c := range cs {
			ids[i] = c.ID
		}
		shown, err := s.sources.Subscriptions.OfCustomersIn(ctx, q, ids)
		if err != nil {
			return nil, err
		}
		maps.Copy(b.balances, balances)
		maps.Copy(b.methods, methods)
		maps.Copy(b.shown, shown)
	}
	return b, nil
}

// tables are the CSV files of an export of everything, one for each kind
// of record: those a list exports with the list's own columns and words,
// and the others with the columns their lists show, and what a spreadsheet
// needs beside them, such as each amount's currency. Amounts are numbers a
// spreadsheet adds up ("1250.00"), and days are as BillCycle keeps them
// ("2026-12-07").
func (s *Service) tables(r *records, b *beside) []table {
	return []table{
		s.customersTable(r, b), invoicesTable(r), paymentsTable(r, r.payments), refundsTable(r, givenRows(r.refunds, nil)),
		quotesTable(r),
		creditNotesTable("credit-notes.csv", r, r.creditNotes), subscriptionsTable(r), productsTable(r),
		projectsTable(r), timeTable(r),
	}
}

// money is an amount in minor units of currency as a spreadsheet reads it:
// "1250.00", "-40.63".
func money(minor int64, currency string) string {
	return string(importfile.MoneyOf(minor, currency))
}

// customersTable is customers.csv: each customer's main facts, then the
// list's columns in the list's words, as the list of customers exports them.
// What they owe, of it overdue and their credit are in their own currency,
// which their invoices are always sent in, as the list's are.
func (s *Service) customersTable(r *records, b *beside) table {
	return table{
		name: "customers.csv",
		head: r.heads("customers.csv", "name", "contact", "email", "phone", "address1", "address2", "city", "region",
			"postcode", "country", "currency", "terms", "since", "subscription", "autopay", "portal", "balance", "overdue",
			"credit"),
		n: len(r.customers),
		row: func(i int) []string {
			c := &r.customers[i]
			bal := b.balances[c.ID]
			return []string{
				c.Name, c.Contact, c.Email, c.Phone, c.AddressLine1, c.AddressLine2, c.City, c.Region, c.Postcode,
				s.sources.Words.Country(r.locale().Language(), c.Country), c.Currency, strconv.Itoa(c.TermsDays), c.Since,
				r.subscriptionLine(b.shown, c.ID), r.autopayOf(c, b.methods), r.portal(c.ID),
				money(own(bal.Owed, c.Currency), c.Currency), money(own(bal.Overdue, c.Currency), c.Currency),
				money(bal.Credit, c.Currency),
			}
		},
	}
}

// own is what of sums is in currency, 0 when none is.
func own(sums []customers.Owed, currency string) int64 {
	for _, o := range sums {
		if o.Currency == currency {
			return o.Total
		}
	}
	return 0
}

// autopayOf is customer c's autopay as the list says it: the card or bank
// account it charges, Paused while it waits for another, or Off.
func (w wording) autopayOf(c *models.Customer, methods map[uint64]models.PaymentMethod) string {
	if m, ok := methods[c.ID]; ok {
		return w.how(m.Kind, "", m.CardBrand, m.BankName, m.Last4)
	}
	if c.AutopayCharges() {
		return w.say("customers.autopayPaused")
	}
	return w.say("customers.autopayNone")
}

// portal is how far the people of the customer with id have come into the
// portal, by the day, as the list's export says it.
func (r *records) portal(id uint64) string {
	standing, at := models.PortalStanding(r.members[id])
	switch standing {
	case models.PortalVisited:
		return r.say("customers.csv.visited", "day", r.day(at))
	case models.PortalInvited:
		return r.say("customers.csv.invited", "day", r.day(at))
	}
	return r.say("customers.portal.never")
}

// calendarDay is a day as the pages write one in a sentence: "Jan 1", with
// the year when it is not this year's: "Jan 1, 2027".
func (r *records) calendarDay(day string) string {
	if strings.HasPrefix(day, r.today[:4]) {
		return r.locale().MonthDay(day)
	}
	return r.locale().ShortDay(day)
}

// subscriptionLine is the subscription the list shows for the customer
// with id, as its export says it: what each invoice bills, how often, and
// where it stands, with how many more of theirs have not ended; "" for a
// customer with none.
func (r *records) subscriptionLine(shown map[uint64]subscriptions.Shown, id uint64) string {
	sh, ok := shown[id]
	if !ok {
		return ""
	}
	sub := &sh.Subscription
	said := sub.Name
	switch {
	case cancelled(sub):
		said = r.say("customers.subCancelled", "day", r.calendarDay(*sub.CancelEndsOn))
	case sub.Status == models.SubscriptionScheduled:
		said = r.say("customers.subStarts", "day", r.calendarDay(sub.StartsOn))
	case sub.Status == models.SubscriptionPaused && sub.PausedUntil != nil:
		said = r.say("customers.subPausedUntil", "day", r.calendarDay(*sub.PausedUntil))
	case sub.Status == models.SubscriptionPaused:
		said = r.say("customers.subPaused")
	case sub.Status == models.SubscriptionEnded && sh.EndedOn != "":
		said = r.say("customers.subEnded", "day", r.calendarDay(sh.EndedOn))
	case sub.Status == models.SubscriptionEnded:
		said = r.say("customers.subEndedNoDay")
	}
	if sh.More > 0 {
		said = r.say("customers.subMore", "what", said, "n", r.locale().Thousandths(int64(sh.More)*1000))
	}
	return r.say("customers.csv.subscriptionLine", "amount", r.locale().Money(sub.Amount, sub.Currency),
		"per", r.per(sub), "state", said)
}

// cancelled is whether subscription sub was cancelled by the customer and
// runs to the end of its period, as the list badges it Cancelled until it
// ends.
func cancelled(sub *models.Subscription) bool {
	return sub.CancelledAt != nil && sub.CancelEndsOn != nil && sub.Status != models.SubscriptionEnded
}

// per is how often subscription sub bills, as the list says it after the
// amount: "a month", "a quarter", "every 2 weeks".
func (w wording) per(sub *models.Subscription) string {
	if sub.EveryUnit == models.EveryMonths && sub.EveryCount == 3 {
		return w.say("subscriptions.per.quarter")
	}
	return w.choose("subscriptions.per."+sub.EveryUnit, sub.EveryCount)
}

// invoicesTable is invoices.csv, as the list of invoices exports them: each
// one's number, empty for a draft, which has none yet; what it is for; whose
// it is; the days it was dated and is due, a draft's due day left empty as
// the list leaves it a dash; its total and its balance, a draft's whole total,
// which it will owe once sent, and nothing for one voided; and where it
// stands, as its badge says it.
func invoicesTable(r *records) table {
	return table{
		name: "invoices.csv",
		head: r.heads("invoices.csv", "number", "title", "customer", "issued", "due", "currency", "total", "balance",
			"status"),
		n: len(r.invoices),
		row: func(i int) []string {
			inv := &r.invoices[i]
			return []string{
				r.invoiceNumber(&inv.ID), inv.Title, r.customerName(&inv.CustomerID), inv.IssuedOn, dueOf(inv),
				inv.Currency, money(inv.Total, inv.Currency), owed(inv), r.standing(inv),
			}
		},
	}
}

// dueOf is the day invoice inv is due, "" for a draft.
func dueOf(inv *models.Invoice) string {
	if inv.Status == models.InvoiceDraft {
		return ""
	}
	return inv.DueOn
}

// owed is the balance of invoice inv as the list's column has it: what is
// left to pay, all of a draft's total, and nothing for one voided.
func owed(inv *models.Invoice) string {
	switch inv.Status {
	case models.InvoiceVoid:
		return ""
	case models.InvoiceDraft:
		return money(inv.Total, inv.Currency)
	}
	return money(inv.Balance(), inv.Currency)
}

// standing is where invoice inv stands as its badge says it: a draft
// waiting to go at a time chosen as Scheduled, one due that payments have
// paid some of as Part paid, and one late as Overdue however much of it is
// paid.
func (r *records) standing(inv *models.Invoice) string {
	now := inv.Standing(r.today)
	switch {
	case r.scheduled[inv.ID]:
		return r.status("invoices.statuses", "scheduled")
	case now == models.InvoiceDue && inv.Balance() > 0 && inv.Balance() < inv.Total:
		return r.status("invoices.statuses", "partial")
	}
	return r.status("invoices.statuses", now)
}

// paymentsTable is payments.csv of payments, as the list of payments
// exports them: each one's number and, once its money came in, its
// receipt's; whose it is, the day it came in, how it came and by what, what
// it paid towards invoices and the fee on top, and where it stands, with
// the day a bank payment should clear about or why its bank returned it.
// Beside them, which the list leaves to each payment's page, are what the
// payment provider kept of the payment as its processing fee, and what it
// kept for the payment's disputes, each in the currency it kept it in,
// which can be other than the payment's: blank for a payment the provider
// has said no fee of, as one recorded by hand, and for one never disputed
// at a cost.
func paymentsTable(r *records, payments []models.Payment) table {
	return table{
		name: "payments.csv",
		head: append(r.heads("payments.csv", "payment", "receipt", "customer", "date", "came", "method", "currency",
			"amount", "fee", "status", "clears", "failure"), r.heads("exports.csv.payments", "providerFee",
			"providerFeeCurrency", "disputeFee", "disputeFeeCurrency")...),
		n: len(payments),
		row: func(i int) []string {
			p := &payments[i]
			receipt := ""
			if p.Status != models.PaymentPending && p.Status != models.PaymentFailed {
				receipt = p.Receipt()
			}
			kept, keptIn := keptOf(p.ProviderFee, p.ProviderFeeCurrency)
			disputes, in := keptOf(p.DisputeFee, p.DisputeFeeCurrency)
			return []string{
				p.Number, receipt, r.customerName(&p.CustomerID), p.ReceivedOn, r.came(p),
				r.how(p.Method, p.Reference, p.CardBrand, p.BankName, p.Last4), p.Currency, money(p.Amount, p.Currency),
				money(p.Fee, p.Currency), r.status("payments.statuses", p.Status), paysvc.ClearsOn(*p), apierr.Retold(r.locale(), r.failures[p.ID]),
				kept, keptIn, disputes, in,
			}
		},
	}
}

// keptOf is a fee the payment provider kept, in minor units of currency,
// and that currency, as payments.csv writes them: both blank while the
// provider has said none.
func keptOf(fee *int64, currency string) (string, string) {
	if fee == nil {
		return "", ""
	}
	return money(*fee, currency), currency
}

// came is how payment p came in, as the list says it under its number:
// charged by autopay; recorded by whom; charged by whom to the customer's
// saved card or bank account; or paid online.
func (w wording) came(p *models.Payment) string {
	switch {
	case p.Autopay:
		return w.say("payments.byAutopay")
	case p.Provider == "":
		return w.say("payments.recordedBy", "who", p.RecordedBy)
	case p.RecordedBy != "":
		return w.say("payments.chargedBy", "who", p.RecordedBy)
	}
	return w.say("payments.paidOnline")
}

// given is a line of refunds.csv: a refund, on the day it went back, or,
// when back, a lost dispute's money that came back, on the day it did.
type given struct {
	refund *models.Refund
	back   bool
}

// day is the day g happened.
func (g given) day() string {
	if g.back {
		return g.refund.ReversedOn
	}
	return g.refund.RefundedOn
}

// givenRows are the lines of refunds.csv for refunds, those of the days in
// says, all of them for in nil: each refund on the day it went back, in the
// order refunds come in, the latest first, and the money of a lost dispute
// that came back again on the day it came back, among them by that day, so
// that the file, as a statement does, shows the money going and coming back
// each on its own day, and adds up to none of it gone.
func givenRows(refunds []models.Refund, in func(day string) bool) []given {
	var backs []given
	for i := range refunds {
		if g := (given{refund: &refunds[i], back: true}); g.refund.Reversed() && (in == nil || in(g.day())) {
			backs = append(backs, g)
		}
	}
	slices.SortStableFunc(backs, func(a, b given) int { return strings.Compare(b.day(), a.day()) })
	out := make([]given, 0, len(refunds)+len(backs))
	for i := range refunds {
		g := given{refund: &refunds[i]}
		if in != nil && !in(g.day()) {
			continue
		}
		for len(backs) > 0 && backs[0].day() >= g.day() {
			out, backs = append(out, backs[0]), backs[1:]
		}
		out = append(out, g)
	}
	return append(out, backs...)
}

// refundsTable is refunds.csv of refunds, as the Refunds tab exports them:
// the payment each was of, or the credit note whose credit it was, whose it
// was, the day it went back and where to, how much, in the payment's
// currency, why, and who gave it back. A lost dispute's money that came
// back, which the tab lists no more, is in it twice (givenRows): the loss,
// as it went back, and the money coming back, below zero, on the day it
// came back, why saying so.
func refundsTable(r *records, rows []given) table {
	return table{
		name: "refunds.csv",
		head: r.heads("payments.csv", "refundOf", "customer", "date", "to", "currency", "amount", "why", "by"),
		n:    len(rows),
		row: func(i int) []string {
			ref, back := rows[i].refund, rows[i].back
			p, ok := r.payment[ref.PaymentID]
			if !ok {
				p = &models.Payment{}
			}
			of := p.Number
			if ref.CreditNoteID != nil {
				if n, ok := r.creditNote[*ref.CreditNoteID]; ok {
					of = n.Number
				}
			}
			// The list names where a refund of a payment paid online went
			// as the payments list names the way it came, through the
			// provider it came through: its card, its bank account by its
			// bank, or PayPal. One recorded by hand, through none, staff
			// gave back by hand.
			to := r.say("payments.refundList.byHand")
			if p.Provider != "" {
				to = r.how(p.Method, p.Reference, p.CardBrand, p.BankName, p.Last4)
			}
			why := ref.Note
			if why == "" {
				why = r.refundReason(ref.Reason)
			}
			amount := ref.Amount
			if back {
				amount, why = -amount, r.say("exports.csv.refunds.reversed")
			}
			return []string{
				of, r.customerName(&p.CustomerID), rows[i].day(), to, p.Currency, money(amount, p.Currency), why,
				ref.RefundedBy,
			}
		},
	}
}

// refundReason is why a refund was given, in words, when staff wrote
// nothing with it, as the Refunds tab says it: the reason the refund
// window offers, or one it never does, for a refund made in the payment
// provider's own dashboard and for one of a credit note's credit; "" for
// any other.
func (w wording) refundReason(reason string) string {
	words, _ := w.words("payments.refund.reasons." + reason)
	return words
}

// quotesTable is quotes.csv, in the list of quotes' columns: each quote's
// number, what it is for, whose it is, the day it is dated, the day it was
// last sent, "" for a draft, the day it is good until, its one-time total
// and its monthly total, "" for none, in its currency, and where it stands,
// a quote no longer good as Expired.
func quotesTable(r *records) table {
	return table{
		name: "quotes.csv",
		head: []string{
			r.say("quotes.quote"), r.say("exports.csv.title"), r.say("quotes.customer"), r.say("quotes.quoteDate"),
			r.say("quotes.sent"), r.say("quotes.validUntil"), r.say("exports.csv.currency"), r.say("quotes.once"),
			r.say("quotes.monthly"), r.say("quotes.status"),
		},
		n: len(r.quotes),
		row: func(i int) []string {
			q := &r.quotes[i]
			monthly := ""
			if q.MonthlyTotal > 0 {
				monthly = money(q.MonthlyTotal, q.Currency)
			}
			return []string{
				q.Number, q.Title, r.customerName(&q.CustomerID), q.IssuedOn, r.day(q.SentAt), q.ValidUntil, q.Currency,
				money(q.Total, q.Currency), monthly, r.status("quotes.statuses", q.Standing(r.today)),
			}
		},
	}
}

// creditNotesTable is notes as a CSV file named name, in the list of credit
// notes' columns: each one's number, whose it is, the day it was issued and
// the invoice it was written against, "" for none; what it credits before
// tax, the tax and the whole, in its currency, and what of it is not yet
// used; where it stands; and why it was written.
func creditNotesTable(name string, r *records, notes []models.CreditNote) table {
	return table{
		name: name,
		head: []string{
			r.say("creditNotes.number"), r.say("creditNotes.customer"), r.say("creditNotes.issuedOn"),
			r.say("exports.csv.creditNotes.invoice"), r.say("exports.csv.currency"), r.say("exports.csv.creditNotes.subtotal"),
			r.say("exports.csv.creditNotes.tax"), r.say("exports.csv.creditNotes.total"),
			r.say("exports.csv.creditNotes.unused"), r.say("creditNotes.status"), r.say("exports.csv.creditNotes.reason"),
		},
		n: len(notes),
		row: func(i int) []string {
			n := &notes[i]
			return []string{
				n.Number, r.customerName(&n.CustomerID), n.IssuedOn, r.invoiceNumber(n.InvoiceID), n.Currency,
				money(n.Amount, n.Currency), money(n.TaxTotal, n.Currency), money(n.Total, n.Currency),
				money(n.Unused, n.Currency), r.status("creditNotes.statuses", n.Status), n.Reason,
			}
		},
	}
}

// subscriptionsTable is subscriptions.csv, in the list of subscriptions'
// columns: whose each is, what it bills for and how often, what each
// invoice bills before tax, in its currency; the day it starts, its next
// run as the list shows it, a paused one's the run it resumes with and ""
// when none is to come, and the day it ends, "" when it runs until
// stopped; whether autopay charges its invoices or they are emailed to pay;
// and where it stands, one cancelled as Cancelled until it ends.
func subscriptionsTable(r *records) table {
	return table{
		name: "subscriptions.csv",
		head: []string{
			r.say("subscriptions.customer"), r.say("exports.csv.subscriptions.name"),
			r.say("exports.csv.subscriptions.every"), r.say("exports.csv.currency"), r.say("subscriptions.amount"),
			r.say("exports.csv.subscriptions.starts"), r.say("subscriptions.nextRunColumn"),
			r.say("exports.csv.subscriptions.ends"), r.say("subscriptions.autopay"), r.say("subscriptions.status"),
		},
		n: len(r.subscriptions),
		row: func(i int) []string {
			sub := &r.subscriptions[i]
			ends := deref(sub.EndsOn)
			if cancelled(sub) {
				ends = *sub.CancelEndsOn
			}
			paying := r.say("subscriptions.autopayings.emailed")
			if sub.ChargeItself {
				paying = r.say("subscriptions.autopayings.charged")
			}
			standing, next := sub.Status, deref(subscriptions.NextOn(*sub))
			if cancelled(sub) {
				standing, next = "cancelled", ""
			}
			return []string{
				r.customerName(&sub.CustomerID), sub.Name, r.per(sub), sub.Currency, money(sub.Amount, sub.Currency),
				sub.StartsOn, next, ends, paying, r.status("subscriptions.statuses", standing),
			}
		},
	}
}

// deref is the day s points to, "" for none.
func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// productsTable is products.csv, in the list of products' columns: each
// product's name, its SKU, its kind, the unit it is sold by, whether it is
// taxed, its price in its currency, the words printed under its line, and
// the day it was archived, "" while it is offered.
func productsTable(r *records) table {
	return table{
		name: "products.csv",
		head: []string{
			r.say("products.product"), r.say("products.sku"), r.say("products.kind"), r.say("products.unit"),
			r.say("products.taxable"), r.say("exports.csv.currency"), r.say("products.price"), r.say("products.description"),
			r.say("exports.csv.archived"),
		},
		n: len(r.products),
		row: func(i int) []string {
			p := &r.products[i]
			return []string{
				p.Name, p.SKU, r.status("products.kinds", p.Kind), p.Unit, r.yes(p.Taxable), p.Currency,
				money(p.Price, p.Currency), p.Description, r.day(p.ArchivedAt),
			}
		},
	}
}

// projectsTable is projects.csv, in the list of projects' columns: each
// project's name, whose it is, "" for one of the business's own, how it is
// billed and at what rate an hour, in its currency, "" when not by the
// hour; its budget in hours, the days it started and is due, who leads it,
// where it stands, and the hours logged to it. Then what it holds in each
// custom field on projects, a column each, headed by the field's name: the
// import file has no place for them, so this is where they are kept.
func projectsTable(r *records) table {
	logged := map[uint64]int{}
	for _, e := range r.entries {
		if e.ProjectID != nil {
			logged[*e.ProjectID] += e.Minutes
		}
	}
	var fields []models.CustomField
	for _, f := range r.fields {
		if f.RecordKind == models.FieldOnProject {
			fields = append(fields, f)
		}
	}
	head := []string{
		r.say("projects.project"), r.say("projects.customer"), r.say("projects.billing"), r.say("exports.csv.currency"),
		r.say("exports.csv.projects.rate"), r.say("exports.csv.projects.budget"), r.say("exports.csv.projects.started"),
		r.say("projects.due"), r.say("exports.csv.projects.lead"), r.say("projects.status"),
		r.say("exports.csv.projects.logged"),
	}
	for _, f := range fields {
		head = append(head, f.Name)
	}
	return table{
		name: "projects.csv",
		head: head,
		n:    len(r.projects),
		row: func(i int) []string {
			p := &r.projects[i]
			rate, budget, lead := "", "", ""
			if p.Billing == models.ProjectHourly {
				rate = money(p.Rate, p.Currency)
			}
			if p.BudgetMinutes != nil {
				budget = hours(*p.BudgetMinutes)
			}
			if p.LeadID != nil {
				lead = r.staff[*p.LeadID]
			}
			row := []string{
				p.Name, r.customerName(p.CustomerID), r.status("projects.window.billings", p.Billing), p.Currency, rate,
				budget, p.StartedOn, p.DueOn, lead, r.status("projects.statuses", p.Status), hours(logged[p.ID]),
			}
			return append(row, r.shown(fields, models.FieldOnProject, p.ID)...)
		},
	}
}

// shown is what the record of kind with id holds in each of fields, as a
// person reads it: yes or no, the choices of a list one after another, and
// anything else as it was entered; "" for nothing.
func (r *records) shown(fields []models.CustomField, kind string, id uint64) []string {
	kept := map[uint64]string{}
	for _, v := range r.values[held{kind, id}] {
		kept[v.FieldID] = v.Value
	}
	out := make([]string, len(fields))
	for i := range fields {
		switch f, v := &fields[i], kept[fields[i].ID]; {
		case v == "":
		case f.Kind == models.FieldYesNo:
			out[i] = r.yes(v == models.FieldYes)
		default:
			out[i] = strings.Join(models.FieldChoices(f.Kind, v), ", ")
		}
	}
	return out
}

// timeTable is time.csv: each entry of time logged, the latest day first:
// the day it was worked, who worked it, for whom, on what project and task,
// for how many hours, whether it is billable, the invoice that billed it,
// "" while none has, and the note written with it.
func timeTable(r *records) table {
	return table{
		name: "time.csv",
		head: []string{
			r.say("exports.csv.time.date"), r.say("time.who"), r.say("projects.customer"), r.say("projects.project"),
			r.say("exports.csv.time.task"), r.say("time.hours"), r.say("time.billableKey"), r.say("exports.csv.time.invoice"),
			r.say("exports.csv.time.note"),
		},
		n: len(r.entries),
		row: func(i int) []string {
			e := &r.entries[i]
			project, customer, task := "", "", ""
			if e.ProjectID != nil {
				if p, ok := r.project[*e.ProjectID]; ok {
					project, customer = p.Name, r.customerName(p.CustomerID)
				}
			}
			if e.TaskID != nil {
				task = r.tasks[*e.TaskID]
			}
			return []string{
				e.WorkedOn, r.staff[e.StaffID], customer, project, task, hours(e.Minutes), r.yes(e.Billable),
				r.invoiceNumber(e.InvoiceID), e.Note,
			}
		},
	}
}

// hours is minutes as hours a spreadsheet adds up, to the hundredth:
// "1.5", "0.33", "8".
func hours(minutes int) string {
	h := strconv.FormatFloat(float64(minutes)/60, 'f', 2, 64)
	return strings.TrimSuffix(strings.TrimRight(h, "0"), ".")
}
