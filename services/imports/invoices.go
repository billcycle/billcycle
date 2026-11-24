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

package imports

import (
	"context"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/taxes"
)

// The most of each part an invoice may have, as the invoice's editor allows
// it: lines, a quantity in thousandths (a million), and an amount in minor
// units (ten billion in major units), within which every sum an import adds
// stays well inside int64.
const (
	maxLines          = 200
	maxQuantity int64 = 1_000_000_000
	maxAmount   int64 = 1_000_000_000_000
)

// feeLines are the lines an invoice of a file may have beyond its editor's
// own, as BillCycle's export of everything writes what the file has no
// place for: one for the deposit it takes off, and a line for each late
// fee that may stand on one (settings.MaxLateFees), as it wrote them
// before the file had late fees of their own, which such a file still
// imports as.
const feeLines = settings.MaxLateFees + 1

// invoice is an invoice of the file, checked, as it will be written: the
// row, its customer, its lines, with the product each names by the file's
// id, its taxes, the late fee's rule it was sent under, nil for none, and
// its late fees; the subscription whose run made it and the quote whose
// approval did, either nil when none did; the project whose work it bills,
// or nil; and what the payments and the credit notes brought it, less
// what refunds took off it, as they are checked.
type invoice struct {
	file     *importfile.Invoice
	customer *customer
	row      models.Invoice
	lines    []models.InvoiceLine
	products []string
	taxes    []models.InvoiceTax
	rule     *models.SentLateFee
	fees     []models.LateFee
	sub      *subscription
	quote    *quote
	project  *project
	values   []value
	// summed is whether every amount on it was read, without which its
	// sums and what was paid of it say nothing.
	summed bool
	// paid is what the payments and the credit notes brought it, less
	// what refunds took off it (refunded), credit what of that was account
	// credit, noted what of that the credit notes brought, and lastIn the
	// day the last of it came in.
	paid, credit, noted, refunded int64
	lastIn                        string
}

// name is how the dry run names the invoice: by its number, or by the
// file's id while it is a draft.
func (inv *invoice) name() string {
	if inv.row.Number != nil {
		return *inv.row.Number
	}
	return inv.file.ID
}

// checkInvoices works out each invoice as it will be written, with its
// lines and taxes as the file gives them, never worked out again, and
// notes what stops the import: sums that do not add up, a number another
// invoice has, a status its number, its dates or its void disagree with,
// a currency other than its customer's, a part out of what the editor
// allows, a run or a quote that could not have made it. What payments and
// credit notes paid of each is checked once they are (checkPaid).
func (w *work) checkInvoices() {
	numbers := map[string]*importfile.Invoice{}
	made := &makers{runs: map[[2]string]*importfile.Invoice{}, ran: map[*subscription]int{},
		quoted: map[*quote]*importfile.Invoice{}}
	// What the sent quotes show of the business is said with what the sent
	// invoices do, as both are frozen alike.
	sent := 0
	for _, q := range w.quotes {
		if q.row.Status != models.QuoteDraft {
			sent++
		}
	}
	for i := range w.file.Invoices {
		f := &w.file.Invoices[i]
		bad := func(format string, args ...any) { w.problem("invoices", f.At, f.ID, format, args...) }
		c := w.customerByID[f.Customer]
		inv := &invoice{file: f, customer: c, row: models.Invoice{
			Status: f.Status, Title: oneLine(f.Title), IssuedOn: f.IssuedOn, TermsDays: f.TermsDays, DueOn: f.DueOn,
			Currency: f.Currency, SendTo: slices.Clone(c.row.SendTo), Note: strings.TrimSpace(f.Note),
			TermsText: strings.TrimSpace(f.TermsText), CreatedBy: w.user(f.CreatedBy).name,
			CreatedAt: instant(f.CreatedAt, w.now), UpdatedAt: w.now, SentAt: instantOrNil(f.SentAt),
			VoidedAt: instantOrNil(f.VoidedAt), VoidReason: strings.TrimSpace(f.VoidReason),
			RemindersOff: f.RemindersOff, LateFeesOff: f.LateFeesOff, PartsOff: f.PartsOff,
		}}
		r := &inv.row
		for _, way := range f.WaysOff {
			if !slices.Contains(models.InvoiceWays, way) {
				bad("ways_off has %q, and the ways to pay are %s.", way, strings.Join(models.InvoiceWays, ", "))
			}
		}
		r.TurnOff(f.WaysOff)
		if p, ok := w.batch.Paid[f.ID]; ok {
			inv.paid, inv.credit, inv.noted, inv.lastIn = p.Amount, p.Credit, p.Noted, p.On
		}
		if f.Number != "" {
			number := f.Number
			r.Number = &number
			// Numbers are told apart without regard to case, as some
			// engines' unique indexes are.
			key := strings.ToLower(number)
			if first, ok := numbers[key]; ok {
				bad("its number is that of %s, on line %d: each invoice's number is its own.", first.ID, first.At)
			} else {
				numbers[key] = f
			}
		}
		if len(f.SendTo) > 0 {
			r.SendTo = sendTo(f.SendTo, "")
		}
		if len(r.SendTo) > models.MaxSendTo {
			bad("send_to has %d addresses, and invoices go to %d at most.", len(r.SendTo), models.MaxSendTo)
		}
		if f.SentBy != "" {
			r.SentBy = w.user(f.SentBy).name
		}
		if f.VoidedBy != "" {
			r.VoidedBy = w.user(f.VoidedBy).name
		}
		if f.Currency != c.row.Currency {
			bad("currency is %s, and %s is billed in %s.", f.Currency, c.row.Name, c.row.Currency)
		}
		if f.DueOn < f.IssuedOn {
			bad("due_on is before issued_on.")
		}
		if f.TermsDays < 0 || f.TermsDays > maxTermsDays {
			bad("terms_days is %d, and terms are from 0 days to %d.", f.TermsDays, maxTermsDays)
		}
		w.checkStatus(inv, bad)
		inv.summed = w.checkLines(inv, bad)
		w.checkRun(inv, made, bad)
		w.checkQuoted(inv, made, bad)
		w.checkInvoiceProject(inv, bad)
		if f.Status != models.InvoiceDraft {
			sent++
		}
		if f.Status == models.InvoiceVoid {
			w.warn(WarnVoid).example(map[string]string{"number": inv.name(), "reason": r.VoidReason})
		}
		if f.RemindersOff {
			w.warn(WarnOptOuts).Count++
		}
		inv.values = w.values("invoices", f.At, f.ID, models.FieldOnInvoice, f.Fields)
		w.invoiceByID[f.ID] = inv
		w.invoices = append(w.invoices, inv)
	}
	w.checkRuns(made)
	// An approved quote that leaves what it bills once to an invoice of its
	// own, none naming it, is one whose page offers staff to invoice that,
	// as it does when an approval leaves it to them: the dry run names each,
	// so that a quote the system it came from invoiced is not invoiced
	// twice.
	for _, q := range w.quotes {
		if q.file.Status == models.QuoteApproved && q.row.Total > 0 &&
			q.row.OneTimeAs != models.QuoteOnceSubscription && made.quoted[q] == nil {
			w.warn(WarnQuotesUninvoiced).example(map[string]string{"number": q.row.Number})
		}
	}
	if len(w.invoices) > 0 {
		x := w.warn(WarnTaxesKept)
		x.Count, x.Values = len(w.invoices), map[string]string{"by": w.v.Taxes.By}
	}
	if sent > 0 {
		g := w.v.General
		x := w.warn(WarnBusiness)
		x.Count, x.Values = sent, map[string]string{"business": g.BusinessName, "address": oneLine(strings.Join(
			strings.FieldsFunc(g.Address, func(r rune) bool { return r == '\n' || r == '\r' }), ", "))}
	}
}

// checkStatus notes what an invoice's status disagrees with, of what the
// invoice says itself: a draft was never sent and has no number yet; every
// other invoice was sent, with a number; a void invoice says when and why,
// and no other does.
func (w *work) checkStatus(inv *invoice, bad func(string, ...any)) {
	f := inv.file
	if f.Status == models.InvoiceDraft {
		if f.Number != "" {
			bad("number is given, and a draft has none until it is sent.")
		}
		if f.SentAt != "" {
			bad("sent_at is given, and a draft was never sent.")
		}
	} else {
		if f.Number == "" {
			bad("number is missing: every invoice but a draft has one.")
		}
		if f.SentAt == "" {
			bad("sent_at is missing: every invoice but a draft was sent.")
		}
	}
	if f.Status == models.InvoiceVoid {
		if f.VoidedAt == "" {
			bad("voided_at is missing: a void invoice says when it was voided.")
		}
		if inv.row.VoidReason == "" {
			bad("void_reason is missing: a void invoice says why.")
		}
		return
	}
	if f.VoidedAt != "" {
		bad("voided_at is given, and only a void invoice has one.")
	}
	if f.VoidReason != "" {
		bad("void_reason is given, and only a void invoice has one.")
	}
}

// makers is what the invoices checked so far say made them: the invoice
// of each run, by the subscription's id in the file and the run's day; how
// many of each subscription's runs come; and the invoice of each quote's
// one-time part.
type makers struct {
	runs   map[[2]string]*importfile.Invoice
	ran    map[*subscription]int
	quoted map[*quote]*importfile.Invoice
}

// checkRun notes what an invoice's run disagrees with, as BillCycle makes
// one: a subscription's run bills its customer, on a day from the day the
// subscription starts and before its next run, or else no later than the
// day it ended or its cancellation ran to, and makes one invoice, which
// its runs count. Which runs the file brings is its own to say: the
// subscription's page lists those it does.
func (w *work) checkRun(inv *invoice, made *makers, bad func(string, ...any)) {
	f := inv.file
	switch {
	case f.Subscription == "" && f.RunOn == "":
		return
	case f.RunOn == "":
		bad("run_on is missing: an invoice a subscription's run made says the day of the run.")
		return
	case f.Subscription == "":
		bad("run_on is given, and only an invoice a subscription's run made has one.")
		return
	}
	s := w.subscriptionByID[f.Subscription]
	inv.sub = s
	sf := s.file
	if s.customer != inv.customer {
		bad("subscription is %s's, and the invoice is %s's: a run bills its subscription's customer.",
			s.customer.row.Name, inv.customer.row.Name)
	}
	switch {
	case sf.Status == models.SubscriptionScheduled:
		bad("subscription is %s, which is scheduled, and has made no run yet.", sf.ID)
	case f.RunOn < sf.StartsOn:
		bad("run_on is before %s starts, on %s.", sf.ID, sf.StartsOn)
	case sf.NextRunOn != "" && f.RunOn >= sf.NextRunOn:
		bad("run_on is not before %s's next run, on %s.", sf.ID, sf.NextRunOn)
	case sf.NextRunOn == "" && sf.EndedOn != "" && f.RunOn > sf.EndedOn:
		bad("run_on is after %s ended, on %s.", sf.ID, sf.EndedOn)
	case sf.NextRunOn == "" && sf.EndedOn == "" && sf.CancelEndsOn != "" && f.RunOn > sf.CancelEndsOn:
		bad("run_on is after %s's last day, %s, as it was cancelled.", sf.ID, sf.CancelEndsOn)
	}
	key := [2]string{sf.ID, f.RunOn}
	if first, ok := made.runs[key]; ok {
		bad("it is %s's run on %s, as %s on line %d is: a run makes one invoice.", sf.ID, f.RunOn, first.ID,
			first.At)
		return
	}
	made.runs[key] = f
	made.ran[s]++
}

// checkRuns notes each subscription that the invoices say made more runs
// than it counts, once the invoices are checked: runs counts every run it
// made, those whose invoices come and those that do not.
func (w *work) checkRuns(made *makers) {
	for _, s := range w.subscriptions {
		if n := made.ran[s]; n > s.file.Runs && s.file.Status != models.SubscriptionScheduled {
			w.problem("subscriptions", s.file.At, s.file.ID, "runs is %d, and %d invoices are of its runs: runs "+
				"counts every run it made.", s.file.Runs, n)
		}
	}
}

// checkQuoted notes what the quote an invoice names disagrees with, as
// BillCycle invoices one: its approval made one invoice, of all the quote
// bills once, for its customer, unless a subscription bills that with its
// next run, as a line billed once, which makes its invoice then.
func (w *work) checkQuoted(inv *invoice, made *makers, bad func(string, ...any)) {
	f := inv.file
	if f.Quote == "" {
		return
	}
	q := w.quoteByID[f.Quote]
	inv.quote = q
	if q.customer != inv.customer {
		bad("quote is %s's, and the invoice is %s's: a quote's invoice bills its customer.", q.customer.row.Name,
			inv.customer.row.Name)
	}
	switch {
	case q.file.Status != models.QuoteApproved:
		bad("quote is %s, which is %s: only a quote that was approved makes an invoice.", q.file.Number,
			q.file.Status)
	case q.row.Total <= 0:
		bad("quote is %s, which bills nothing once: the invoice a quote makes bills what it bills once.",
			q.file.Number)
	case w.billing[q] != nil:
		bad("quote is %s, whose one-time part %s still bills with its next run: its invoice is made then.",
			q.file.Number, w.billing[q].file.ID)
	}
	if first, ok := made.quoted[q]; ok {
		bad("quote is %s, whose one-time part %s on line %d bills already: a quote makes one invoice of it.",
			q.file.Number, first.ID, first.At)
		return
	}
	made.quoted[q] = f
}

// checkLines reads an invoice's lines, taxes, late fees and sums, as
// written, noting what is out of what the editor allows and sums that do
// not add up: the lines to the subtotal, or to the total less the late
// fees standing where the prices included the tax; the taxes to the tax;
// the subtotal, the tax and those fees to the total, as BillCycle's total
// counts the fees standing on an invoice, which it keeps apart in
// AmountFees. It reports whether every amount was read.
func (w *work) checkLines(inv *invoice, bad func(string, ...any)) bool {
	f := inv.file
	m := &amounts{w: w, bad: bad, currency: f.Currency, read: true}
	var summed int64
	inv.lines, inv.products = w.linesOf(inv.name(), "an invoice", maxLines+feeLines, f.Lines, m)
	for _, l := range inv.lines {
		summed += l.Amount
	}
	var taxed int64
	inv.taxes, taxed = w.taxesOf(f.Taxes, m)
	r := &inv.row
	inv.rule = w.lateFeeRuleOf(inv, m)
	inv.fees, r.AmountFees = w.lateFeesOf(inv, m)
	r.Subtotal, r.TaxTotal, r.Total = m.sum("subtotal", f.Subtotal), m.sum("tax", f.Tax), m.sum("total", f.Total)
	if !m.read {
		return false
	}
	w.checkSums(bad, f.Currency, summed, taxed, r.Subtotal, r.TaxTotal, r.Total, r.AmountFees)
	return true
}

// checkSums notes a document's sums that do not add up, in currency: its
// lines, summed, to its subtotal, or to its total less the late fees
// standing on it, fees, where the prices included the tax; its taxes,
// taxed, to its tax; its subtotal, tax and fees to its total, which is
// never below 0. A quote takes no late fee, and has fees of 0.
func (w *work) checkSums(bad func(string, ...any), currency string, summed, taxed, subtotal, tax, total, fees int64) {
	money := func(n int64) importfile.Money { return importfile.MoneyOf(n, currency) }
	if summed != subtotal && summed != total-fees {
		bad("its lines come to %s, not its subtotal of %s.", money(summed), money(subtotal))
	}
	if taxed != tax {
		bad("its taxes come to %s, not its tax of %s.", money(taxed), money(tax))
	}
	switch {
	case fees == 0 && subtotal+tax != total:
		bad("its subtotal and tax come to %s, not its total of %s.", money(subtotal+tax), money(total))
	case subtotal+tax+fees != total:
		bad("its subtotal, tax and late fees standing come to %s, not its total of %s.", money(subtotal+tax+fees),
			money(total))
	}
	if total < 0 {
		bad("total is below 0.")
	}
}

// amounts reads the amounts of one record, in its currency, noting each
// that cannot be read through bad; read is whether every one so far could
// be, without which its sums say nothing.
type amounts struct {
	w        *work
	bad      func(string, ...any)
	currency string
	read     bool
}

// of is m, the field named, in minor units, and whether it could be read.
func (a *amounts) of(field string, m importfile.Money) (int64, bool) {
	n, ok := a.w.amount(a.bad, field, m, a.currency)
	a.read = a.read && ok
	return n, ok
}

// sum is m, the field named, in minor units, or 0 when it could not be
// read.
func (a *amounts) sum(field string, m importfile.Money) int64 {
	n, _ := a.of(field, m)
	return n
}

// linesOf reads a document's lines, as written, noting what is out of what
// the editor allows: the lines, as an invoice keeps them, most of them at
// most, and the product each names by the file's id. name is how the dry
// run names the document, and what it is, as "an invoice", how a problem
// says what it allows.
func (w *work) linesOf(name, what string, most int, ls []importfile.Line, m *amounts,
) ([]models.InvoiceLine, []string) {
	if len(ls) > most {
		m.bad("it has %d lines, and %s has %d at most.", len(ls), what, most)
	}
	lines := make([]models.InvoiceLine, 0, len(ls))
	products := make([]string, 0, len(ls))
	for j, l := range ls {
		at := "lines[" + strconv.Itoa(j+1) + "]"
		line := models.InvoiceLine{
			LineNo: j + 1, Kind: l.Kind, Description: oneLine(l.Description), Details: strings.TrimSpace(l.Details),
			Taxable: l.Taxable,
		}
		var ok bool
		line.Amount, ok = m.of(at+".amount", l.Amount)
		if l.Kind == models.LineItem {
			w.checkItem(name, m.currency, &line, l, at, m, ok)
		} else {
			w.checkDiscount(&line, l, at, m)
		}
		lines = append(lines, line)
		products = append(products, l.Product)
	}
	return lines, products
}

// taxesOf reads a document's taxes, as written, each with the name and rate
// of the rate it names, and what they come to.
func (w *work) taxesOf(ts []importfile.Tax, m *amounts) ([]models.InvoiceTax, int64) {
	var taxed int64
	out := make([]models.InvoiceTax, 0, len(ts))
	for j, t := range ts {
		at := "taxes[" + strconv.Itoa(j+1) + "]"
		rate := w.rates[t.TaxRate]
		tax := models.InvoiceTax{
			LineNo: j + 1, Kind: taxes.KindRate, Name: rate.name, Rate: rate.thousandths,
			Base: m.sum(at+".base", t.Base), Amount: m.sum(at+".amount", t.Amount),
		}
		if tax.Base < 0 {
			m.bad("%s.base is below 0.", at)
		}
		if tax.Amount < 0 {
			m.bad("%s.amount is below 0.", at)
		}
		taxed += tax.Amount
		out = append(out, tax)
	}
	return out, taxed
}

// checkItem reads the item l, at, of the document the dry run names name,
// in currency, into line: what it is for, its quantity and its price,
// which every item gives, and nothing of a discount's. An amount that is
// not its quantity times its price, rounded, is kept as written, and the
// dry run says so; read is whether the amount was.
func (w *work) checkItem(name, currency string, line *models.InvoiceLine, l importfile.Line, at string, m *amounts,
	read bool) {
	if line.Description == "" {
		m.bad("%s.description is missing: every item says what it is for.", at)
	}
	quantity, priced := true, false
	if l.Quantity == "" {
		m.bad("%s.quantity is missing: every item has one.", at)
		quantity = false
	} else {
		// The reader has checked it is a quantity.
		line.Quantity, _ = l.Quantity.Thousandths()
		if line.Quantity <= 0 || line.Quantity > maxQuantity {
			m.bad("%s.quantity is %s: a quantity is above 0, and a million at most.", at, l.Quantity)
			quantity = false
		}
	}
	if l.UnitPrice == "" {
		m.bad("%s.unit_price is missing: every item has one.", at)
	} else if line.UnitPrice, priced = m.of(at+".unit_price", l.UnitPrice); line.UnitPrice < 0 {
		m.bad("%s.unit_price is below 0: a price never is, and a discount takes money off.", at)
		priced = false
	}
	if l.DiscountPercent != "" || l.DiscountAmount != "" {
		m.bad("%s gives a discount, and only a discount's line does.", at)
	}
	if line.Amount < 0 {
		m.bad("%s.amount is below 0, and only a discount's is.", at)
	}
	if !quantity || !priced || !read {
		return
	}
	if want := times(line.Quantity, line.UnitPrice); want != line.Amount {
		w.warn(WarnItemAmounts).example(map[string]string{
			"number": name, "line": strconv.Itoa(line.LineNo), "amount": strconv.FormatInt(line.Amount, 10),
			"quantity": string(l.Quantity), "unit_price": strconv.FormatInt(line.UnitPrice, 10),
			"currency": currency,
		})
	}
}

// checkDiscount reads the discount l, at, into line: a share of the lines
// above it or an amount, one of the two, above 0, and nothing of an
// item's; it comes to 0 or below.
func (w *work) checkDiscount(line *models.InvoiceLine, l importfile.Line, at string, m *amounts) {
	if l.Quantity != "" || l.UnitPrice != "" {
		m.bad("%s gives a quantity or a price, and only an item's line does.", at)
	}
	switch {
	case l.DiscountPercent != "" && l.DiscountAmount != "":
		m.bad("%s gives discount_percent and discount_amount: a discount gives one of them.", at)
	case l.DiscountPercent == "" && l.DiscountAmount == "":
		m.bad("%s gives neither discount_percent nor discount_amount: a discount gives one of them.", at)
	case l.DiscountPercent != "":
		// The reader has checked it is a percentage.
		line.DiscountPercent, _ = l.DiscountPercent.Thousandths()
		if line.DiscountPercent == 0 {
			m.bad("%s.discount_percent is 0: a discount is above 0.", at)
		}
	default:
		var ok bool
		if line.DiscountAmount, ok = m.of(at+".discount_amount", l.DiscountAmount); ok && line.DiscountAmount <= 0 {
			m.bad("%s.discount_amount is %s: a discount is above 0.", at, l.DiscountAmount)
		}
	}
	if line.Amount > 0 {
		m.bad("%s.amount is above 0, and a discount's is 0 or below.", at)
	}
}

// amount is m, the field named of a record, in minor units of currency,
// noting a problem through bad, and reporting false, when it has more
// places than currency has or is beyond what BillCycle keeps either side
// of 0.
func (w *work) amount(bad func(string, ...any), field string, m importfile.Money, currency string) (int64, bool) {
	n, ok := m.Minor(currency)
	switch {
	case !ok:
		bad("%s has more places than %s has.", field, currency)
	case n > maxAmount || n < -maxAmount:
		bad("%s is %s, and an amount is %s at most either side of 0.", field, m, importfile.MoneyOf(maxAmount, currency))
	default:
		return n, true
	}
	return 0, false
}

// times is quantity, in thousandths, times price, in minor units, rounded
// half up as the invoice's editor rounds an item's amount, worked out in
// as many digits as it needs.
func times(quantity, price int64) int64 {
	n := new(big.Int).Mul(big.NewInt(quantity), big.NewInt(price))
	n.Add(n, big.NewInt(500)).Quo(n, big.NewInt(1000))
	return n.Int64()
}

// checkPaid notes each invoice whose status disagrees with what the
// payments and the credit notes brought it, less what refunds took off it,
// once they are checked: a draft and a void invoice are paid nothing, a
// due one less than its total, a paid one all of it, and none more. Each
// keeps what it was paid, what of it was account credit, and, once paid,
// the day the last of it came in, as recording a payment, applying credit
// and giving a refund leave them (payments' PaidInFullOn and takeOff).
func (w *work) checkPaid() {
	for _, inv := range w.invoices {
		f, r := inv.file, &inv.row
		if !inv.summed {
			continue
		}
		money := func(n int64) importfile.Money { return importfile.MoneyOf(n, f.Currency) }
		bad := func(format string, args ...any) { w.problem("invoices", f.At, f.ID, format, args...) }
		pay := inv.paidBy()
		switch {
		case inv.paid > 0 && f.Status == models.InvoiceDraft:
			bad("%s %s of it, and a draft is paid nothing.", pay, money(inv.paid))
		case inv.paid > 0 && f.Status == models.InvoiceVoid:
			bad("%s %s of it, and a void invoice is paid nothing.", pay, money(inv.paid))
		case inv.paid > r.Total:
			bad("%s %s of it, more than its total of %s.", pay, money(inv.paid), money(r.Total))
		case f.Status == models.InvoiceDue && inv.paid == r.Total:
			bad("%s all of its %s, so it is paid, not due.", pay, money(r.Total))
		case f.Status == models.InvoicePaid && inv.paid < r.Total:
			bad("%s %s of its %s, so it is due, not paid.", pay, money(inv.paid), money(r.Total))
		}
		r.AmountPaid, r.AmountCredit = inv.paid, inv.credit
		if f.Status == models.InvoicePaid {
			r.PaidOn = inv.lastIn
		}
	}
}

// paidBy is what paid an invoice, as a problem with what it was paid names
// it: its payments, its credit notes, or both, less what refunds took off
// it.
func (inv *invoice) paidBy() string {
	by := "payments and credit notes"
	switch {
	case inv.noted == 0:
		by = "payments"
	case inv.noted == inv.paid && inv.refunded == 0:
		by = "credit notes"
	}
	if inv.refunded > 0 {
		return by + ", less refunds, pay"
	}
	return by + " pay"
}

// writeInvoices writes the invoices through tx: each one at a time, so
// that it is certain of its ID on every engine, each sent one frozen as it
// would be sent now (SentAs) but for the late fee's rule, which is the one
// it was sent under, then their lines, taxes and late fees together, read
// back by their invoices.
func (w *work) writeInvoices(ctx context.Context, tx *gorm.DB) error {
	var lines []models.InvoiceLine
	var taxed []models.InvoiceTax
	var fees []models.LateFee
	for _, inv := range w.invoices {
		inv.row.CustomerID = inv.customer.row.ID
		if inv.sub != nil {
			id, on := inv.sub.row.ID, inv.file.RunOn
			inv.row.SubscriptionID, inv.row.RunOn = &id, &on
		}
		if inv.quote != nil {
			id := inv.quote.row.ID
			inv.row.QuoteID, inv.row.QuotePart = &id, models.QuotePartOneTime
		}
		if inv.project != nil {
			inv.row.ProjectID = &inv.project.row.ID
		}
		if err := tx.WithContext(ctx).Create(&inv.row).Error; err != nil {
			return fmt.Errorf("write invoice %s: %w", inv.file.ID, err)
		}
		w.setID("invoices", inv.file.ID, inv.row.ID)
		w.noteRow("invoices", inv.row.ID, inv.file.ID)
		if err := w.writeValues(ctx, tx, "what invoice "+inv.file.ID+" holds in custom fields", inv.row.ID,
			inv.values); err != nil {
			return err
		}
		if inv.row.Status != models.InvoiceDraft {
			// What it says is frozen once it is written, as its custom
			// fields are read by its ID.
			as, err := w.s.uses.Invoices.SentAsFor(ctx, tx, inv.customer.row, inv.row)
			if err != nil {
				return err
			}
			as.LateFee = inv.rule
			if err := tx.WithContext(ctx).Model(&inv.row).Select("sent_as").Updates(&models.Invoice{SentAs: as}).
				Error; err != nil {
				return fmt.Errorf("freeze invoice %s as sent: %w", inv.file.ID, err)
			}
		}
		for j, l := range inv.lines {
			l.InvoiceID = inv.row.ID
			if product := inv.products[j]; product != "" {
				id := w.ids["products"][product]
				l.ProductID = &id
			}
			lines = append(lines, l)
		}
		for _, t := range inv.taxes {
			t.InvoiceID = inv.row.ID
			taxed = append(taxed, t)
		}
		for _, fee := range inv.fees {
			fee.InvoiceID = inv.row.ID
			fees = append(fees, fee)
		}
	}
	if err := writeChildren(ctx, tx, "the invoices' lines", lines); err != nil {
		return err
	}
	if err := writeChildren(ctx, tx, "the invoices' taxes", taxed); err != nil {
		return err
	}
	if err := writeChildren(ctx, tx, "the invoices' late fees", fees); err != nil {
		return err
	}
	for _, table := range []string{"invoice_lines", "invoice_taxes", "late_fees"} {
		if err := w.readBack(ctx, tx, table, "invoice_id", w.idsOf("invoices")); err != nil {
			return err
		}
	}
	return nil
}
