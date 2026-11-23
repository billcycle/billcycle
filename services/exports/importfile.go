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
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/utils"
)

// importName is what the import file is called in an export of everything,
// as an import file BillCycle offers always is (imports.SampleName).
const importName = "billcycle-import.zip"

// carrier makes the import file of an export of everything from its
// records, as docs/import-file.md says one holds them, so that another
// BillCycle imports the business whole.
//
// The file carries what its records hold, and nothing else: what anyone
// signs in with, the payment providers' keys and IDs, saved cards and bank
// accounts, document links, sessions and mail have no place in one. What
// it holds is what BillCycle itself would make, so that its import finds
// no problem with it: a draft deposit, held for its quote, comes not at
// all, as a quote that asked for a deposit comes without one, billing its
// one-time lines whole once approved (oneTimeAs); the deposit a later
// invoice takes off is a discount on it, as the file has no place for one
// of its own; a payment still clearing, or one that failed, brought no
// money, and comes not at all; the card fee a payment carried on top is
// not the file's, so a refund gives back what it gave of the payment's own
// (net), and one that gave back the fee alone comes not at all; a custom
// field on projects, which the file has no place for the values of, comes
// not at all, as projects.csv holds them (fieldCarried); and a link from
// one record to another that the import would refuse, which BillCycle
// would not have kept, is left out rather than the record.
type carrier struct {
	r     *records
	words Words
	file  importfile.File
	// rates are the tax rates the documents' taxes name, by the name and
	// rate each was charged at, the first named first.
	rates map[rateKey]string
	// carried are the invoices and the payments the file carries, by
	// their IDs.
	carried map[held]bool
	// deposits are the numbers of the deposit invoices of quotes, by the
	// quote's ID, which the rest of each names as it takes the deposit
	// off.
	deposits map[uint64]string
	// billed is where each invoice line that billed time or a milestone
	// is, by the reference they share (models.InvoiceLine.TimeRef).
	billed map[string]place
	// taskOf and milestoneOf are the project each task and milestone is
	// of, by its ID.
	taskOf, milestoneOf map[uint64]uint64
	// fieldOf are the custom fields by their IDs, and heldBy the choices
	// the records hold of each field that offers a list, by its ID.
	fieldOf map[uint64]*models.CustomField
	heldBy  map[uint64][]string
	totals  sums
}

// rateKey is a tax rate as a document charged it: its name and its rate,
// in thousandths of a percent.
type rateKey struct {
	name string
	rate int
}

// place is an invoice's line: the invoice, and the line's place among its
// lines, from 1.
type place struct {
	invoice uint64
	line    int
}

// sums are what the file's records come to, in minor units of each
// currency, as the import adds them up once it has written them
// (services/imports' compareTotals): the manifest says them, and the
// import is held to them.
type sums struct {
	// billed, outstanding and open are the invoices', credit what came to
	// those due towards what they owe, received and unapplied the
	// payments', noted and unused the credit notes', refunded the
	// refunds', quoted the quotes', runs the subscriptions', and minutes
	// the time's.
	billed, outstanding, credit, received, unapplied map[string]int64
	noted, unused, refunded, quoted, runs            map[string]int64
	open                                             map[string]int
	minutes                                          int
}

// importFile is the import file of r, written by version: its records,
// each kind in the order it was made, and the manifest, which says what
// they come to.
func (s *Service) importFile(r *records, version string) *importfile.File {
	c := &carrier{
		r: r, words: s.sources.Words, rates: map[rateKey]string{}, carried: map[held]bool{},
		deposits: map[uint64]string{}, billed: map[string]place{}, taskOf: map[uint64]uint64{},
		milestoneOf: map[uint64]uint64{}, fieldOf: map[uint64]*models.CustomField{}, heldBy: map[uint64][]string{},
		totals: sums{
			billed: map[string]int64{}, outstanding: map[string]int64{}, credit: map[string]int64{},
			received: map[string]int64{}, unapplied: map[string]int64{}, noted: map[string]int64{},
			unused: map[string]int64{}, refunded: map[string]int64{}, quoted: map[string]int64{},
			runs: map[string]int64{}, open: map[string]int{},
		},
	}
	c.index()
	c.customers()
	c.products()
	c.fields()
	c.quotes()
	c.subscriptions()
	c.invoices()
	c.projects()
	c.time()
	c.payments()
	c.creditNotes()
	c.refunds()
	c.outstanding()
	c.file.Manifest = importfile.Manifest{
		WrittenBy: "BillCycle " + version, WrittenAt: c.instant(s.now()), Totals: c.totals.manifest(),
	}
	return &c.file
}

// index keeps what the records say of one another, as the file's records
// are made from them: the deposit of each quote, where each line that
// billed time or a milestone is, the project of each task and milestone,
// and the custom fields with the choices records hold of them.
func (c *carrier) index() {
	for _, inv := range c.r.invoices {
		if inv.QuoteID != nil && inv.QuotePart == models.QuotePartDeposit && inv.Number != nil {
			c.deposits[*inv.QuoteID] = *inv.Number
		}
	}
	for id, lines := range c.r.lines {
		for i, l := range lines {
			if l.TimeRef != "" && l.Kind == models.LineItem {
				c.billed[l.TimeRef] = place{id, i + 1}
			}
		}
	}
	for project, tasks := range c.r.taskLists {
		for _, t := range tasks {
			c.taskOf[t.ID] = project
		}
	}
	for project, milestones := range c.r.milestones {
		for _, m := range milestones {
			c.milestoneOf[m.ID] = project
		}
	}
	for i := range c.r.fields {
		f := &c.r.fields[i]
		c.fieldOf[f.ID] = f
	}
	for _, values := range c.r.values {
		for _, v := range values {
			f := c.fieldOf[v.FieldID]
			if f.Kind == models.FieldOneOf || f.Kind == models.FieldSeveralOf {
				c.heldBy[f.ID] = append(c.heldBy[f.ID], models.FieldChoices(f.Kind, v.Value)...)
			}
		}
	}
}

// ref is the file's id of the record of kind with id: "invoice-42".
func ref(kind string, id uint64) string { return kind + "-" + strconv.FormatUint(id, 10) }

// refOf is ref of the record id names, "" for none.
func refOf(kind string, id *uint64) string {
	if id == nil {
		return ""
	}
	return ref(kind, *id)
}

// user is the username of the member of the team called name, by which
// the file names who did something; "" for a name nobody on the team has
// now, as BillCycle's own, which the import gives the Admin who imports
// it, or leaves without, as each field says.
func (c *carrier) user(name string) string { return c.r.named[name] }

// userOf is the username of the member of the team with id, or, for none,
// of whoever is called name.
func (c *carrier) userOf(id uint64, name string) string {
	return cmp.Or(c.r.usernames[id], c.user(name))
}

// instant is t as the file writes a moment: where the business is, with
// its offset.
func (c *carrier) instant(t time.Time) string { return t.In(c.r.zone).Format(time.RFC3339) }

// instantOf is instant of the moment t names, "" for none.
func (c *carrier) instantOf(t *time.Time) string {
	if t == nil {
		return ""
	}
	return c.instant(*t)
}

// amount is minor units of currency as the file writes money.
func amount(minor int64, currency string) importfile.Money {
	return importfile.MoneyOf(minor, currency)
}

// inOrder are rows in the order they were made, by their IDs.
func inOrder[T any](rows []T, id func(*T) uint64) []*T {
	out := make([]*T, len(rows))
	for i := range rows {
		out[i] = &rows[i]
	}
	slices.SortFunc(out, func(a, b *T) int { return cmp.Compare(id(a), id(b)) })
	return out
}

// customers are the customers, each with its people, the contact first,
// and its notes.
func (c *carrier) customers() {
	for _, cu := range inOrder(c.r.customers, func(cu *models.Customer) uint64 { return cu.ID }) {
		f := importfile.Customer{
			ID: ref("customer", cu.ID), Name: cu.Name, Contact: importfile.Contact{Name: cu.Contact, Email: cu.Email},
			SendTo: cu.SendTo, Phone: cu.Phone, TaxID: cu.TaxID, TermsDays: cu.TermsDays, Currency: cu.Currency,
			Language: cu.Language, Since: cu.Since, TaxExempt: cu.TaxExempt, ExemptionNumber: cu.ExemptionCertificate,
			ExemptionExpires: cu.ExemptionExpires, RemindersOff: cu.RemindersOff, LateFeesOff: cu.LateFeesOff,
			FeesOff: cu.FeesOff, ArchivedAt: c.instantOf(cu.ArchivedAt), CreatedAt: c.instant(cu.CreatedAt),
			AddedBy: c.user(cu.AddedBy), Fields: c.values(models.FieldOnCustomer, cu.ID),
		}
		a := importfile.Address{
			Line1: cu.AddressLine1, Line2: cu.AddressLine2, City: cu.City, Region: cu.Region, Postcode: cu.Postcode,
			Country: cu.Country,
		}
		if a != (importfile.Address{}) {
			f.Address = &a
		}
		for _, m := range c.r.members[cu.ID] {
			if m.Membership.Contact {
				f.Contact = contactOf(m)
				f.Contact.Name, f.Contact.Email = cmp.Or(cu.Contact, m.Person.Name), cmp.Or(cu.Email, m.Person.Email)
				continue
			}
			f.People = append(f.People, importfile.Person{Contact: contactOf(m), Role: m.Membership.Role})
		}
		// A contact known by their address alone is named by it, as a
		// person with no name is.
		f.Contact.Name = cmp.Or(f.Contact.Name, f.Contact.Email)
		for _, n := range c.r.notes[cu.ID] {
			f.Notes = append(f.Notes, importfile.Note{
				Body: n.Body, Pinned: n.Pinned, Author: c.userOf(n.AuthorID, n.AuthorName),
				WrittenAt: c.instant(n.CreatedAt),
			})
		}
		c.file.Customers = append(c.file.Customers, f)
	}
}

// contactOf is m as one of a customer's people: who they are, what they
// do there, whether they came into the portal, and what they are not
// sent. One who signed in, chose a password, or was invited or came for
// the customer had a login, which the import can invite them to the
// portal for again.
func contactOf(m models.Member) importfile.Contact {
	p, at := m.Person, m.Membership
	return importfile.Contact{
		Name: p.Name, Email: p.Email, Title: at.Title, ReceiptsOff: at.ReceiptsOff, QuotesOff: at.QuotesOff,
		RemindersOff: at.RemindersOff,
		HadLogin:     p.SignedInAt != nil || p.PasswordAt != nil || at.InvitedAt != nil || at.VisitedAt != nil,
	}
}

// products are the products and services.
func (c *carrier) products() {
	for _, p := range inOrder(c.r.products, func(p *models.Product) uint64 { return p.ID }) {
		c.carried[held{"product", p.ID}] = true
		c.file.Products = append(c.file.Products, importfile.Product{
			ID: ref("product", p.ID), Name: p.Name, SKU: p.SKU, Kind: p.Kind, Unit: p.Unit,
			Price: amount(p.Price, p.Currency), Currency: p.Currency, Taxable: p.Taxable, Description: p.Description,
			ArchivedAt: c.instantOf(p.ArchivedAt), CreatedAt: c.instant(p.CreatedAt),
		})
	}
}

// fields are the custom fields, in the order Settings lists them. A
// choice taken off a field's list that a record still holds is listed
// again, after the rest, as the import keeps a record's choice only when
// its field offers it.
func (c *carrier) fields() {
	for _, f := range c.r.fields {
		if !fieldCarried(f.RecordKind) {
			continue
		}
		choices := slices.Clone(f.Choices)
		for _, held := range c.heldBy[f.ID] {
			listed := slices.ContainsFunc(choices, func(choice string) bool {
				return utils.FoldName(choice) == utils.FoldName(held)
			})
			if !listed {
				choices = append(choices, held)
			}
		}
		cf := importfile.CustomField{
			ID: ref("field", f.ID), Record: f.RecordKind, Name: f.Name, Kind: f.Kind, Choices: choices,
			OnPDF: f.OnPDF, InPortal: f.InPortal, InEmails: f.InEmails, CustomerEdits: f.CustomerEdits,
			Required: f.Required, AddedBy: c.userOf(f.AddedByID, f.AddedBy),
		}
		// One required only while a customer's yes-or-no field says yes
		// names that field, which is on customers, and so carried. One
		// whose condition names no such field, which Settings never lets
		// be, is asked for on no record, and comes as not required, rather
		// than required on every one.
		if by := f.RequiredWhenID; by != nil && f.Required {
			when := c.fieldOf[*by]
			switch {
			case when != nil && when.ID != f.ID && when.RecordKind == models.FieldOnCustomer &&
				when.Kind == models.FieldYesNo:
				cf.RequiredWhen = ref("field", *by)
			default:
				cf.Required = false
			}
		}
		c.file.CustomFields = append(c.file.CustomFields, cf)
	}
}

// fieldCarried reports whether the file carries the custom fields on
// records of kind, and what records hold in them: those on every record
// but a project, which the file has no place for the values of.
// projects.csv holds those (projectsTable).
func fieldCarried(kind string) bool { return kind != models.FieldOnProject }

// values are what the record of kind with id holds in custom fields, as
// the file writes them: yes as true, several of a list as a list, and the
// rest as text.
func (c *carrier) values(kind string, id uint64) importfile.Fields {
	values := c.r.values[held{kind, id}]
	if len(values) == 0 {
		return nil
	}
	out := importfile.Fields{}
	for _, v := range values {
		f := c.fieldOf[v.FieldID]
		switch f.Kind {
		case models.FieldYesNo:
			out[ref("field", f.ID)] = v.Value == models.FieldYes
		case models.FieldSeveralOf:
			out[ref("field", f.ID)] = models.FieldChoices(f.Kind, v.Value)
		default:
			out[ref("field", f.ID)] = v.Value
		}
	}
	return out
}

// line is a document's line in currency, as the file writes it: an item
// with its quantity and price, or a discount by a share or an amount; and
// the product it was, while the file carries it.
func (c *carrier) line(l models.InvoiceLine, currency string) importfile.Line {
	out := importfile.Line{
		Kind: l.Kind, Description: l.Description, Details: l.Details, Taxable: l.Taxable,
		Amount: amount(l.Amount, currency),
	}
	if l.ProductID != nil && c.carried[held{"product", *l.ProductID}] {
		out.Product = ref("product", *l.ProductID)
	}
	switch {
	case l.Kind == models.LineItem:
		out.Quantity, out.UnitPrice = importfile.QtyOf(l.Quantity), amount(l.UnitPrice, currency)
	case l.DiscountPercent != 0:
		out.DiscountPercent = importfile.PctOf(l.DiscountPercent)
	default:
		out.DiscountAmount = amount(l.DiscountAmount, currency)
	}
	return out
}

// tax is a document's tax in currency, which names its rate (rateOf).
func (c *carrier) tax(x models.InvoiceTax, base, taxed int64, currency string) importfile.Tax {
	return importfile.Tax{TaxRate: c.rateOf(x), Base: amount(base, currency), Amount: amount(taxed, currency)}
}

// rateOf is the file's id of the rate a tax was charged at, x, which names
// it by the name and rate it was charged at: the first tax that names it
// adds it to the file's rates.
func (c *carrier) rateOf(x models.InvoiceTax) string {
	k := rateKey{c.words.TaxName("en", x), x.Rate}
	id, ok := c.rates[k]
	if !ok {
		id = "tax-" + strconv.Itoa(len(c.rates)+1)
		c.rates[k] = id
		c.file.TaxRates = append(c.file.TaxRates, importfile.TaxRate{ID: id, Name: k.name, Rate: importfile.PctOf(x.Rate)})
	}
	return id
}

// quotes are the quotes, each with its lines, taxes and answer.
func (c *carrier) quotes() {
	for _, q := range inOrder(c.r.quotes, func(q *models.Quote) uint64 { return q.ID }) {
		cur := q.Currency
		f := importfile.Quote{
			ID: ref("quote", q.ID), Customer: ref("customer", q.CustomerID), Number: q.Number, Status: q.Status,
			Title: q.Title, Note: q.Note, IssuedOn: q.IssuedOn, ValidUntil: q.ValidUntil, Currency: cur,
			SendTo: q.SendTo, PreparedBy: c.userOf(q.PreparedByID, ""), Subtotal: amount(q.Subtotal, cur),
			Tax: amount(q.TaxTotal, cur), Total: amount(q.Total, cur), MonthlyTotal: amount(q.MonthlyTotal, cur),
			OneTimeAs: oneTimeAs(q.OneTimeAs), MonthlyAs: q.MonthlyAs, CreatedBy: c.user(q.CreatedBy),
			CreatedAt:         c.instant(q.CreatedAt),
			EarlierLinkHashes: c.r.earlier[held{models.LinkQuote, q.ID}], Fields: c.values(models.FieldOnQuote, q.ID),
		}
		for _, l := range c.r.quoteLines[q.ID] {
			f.Lines = append(f.Lines, importfile.QuoteLine{Line: c.line(models.InvoiceLine{
				Kind: l.Kind, ProductID: l.ProductID, Description: l.Description, Details: l.Details,
				Quantity: l.Quantity, UnitPrice: l.UnitPrice, Taxable: l.Taxable, DiscountPercent: l.DiscountPercent,
				DiscountAmount: l.DiscountAmount, Amount: l.Amount,
			}, cur), Monthly: l.Monthly})
		}
		for _, x := range c.r.quoteTaxes[q.ID] {
			f.Taxes = append(f.Taxes, c.tax(models.InvoiceTax{
				Kind: x.Kind, Region: x.Region, Town: x.Town, Name: x.Name, Rate: x.Rate,
			}, x.Base, x.Amount, cur))
		}
		// A draft was never offered, whatever an earlier version was: one
		// sent again once it was changed is sent as it now stands.
		if q.Status != models.QuoteDraft {
			f.SentAt, f.SentBy, f.ViewedAt = c.instantOf(q.SentAt), c.user(q.SentBy), c.instantOf(q.ViewedAt)
			c.totals.quoted[cur] += q.Total
		}
		if q.Status == models.QuoteApproved || q.Status == models.QuoteDeclined {
			f.Decision = c.decision(q)
		}
		c.file.Quotes = append(c.file.Quotes, f)
	}
}

// oneTimeAs is how the file says a quote's one-time lines are billed once
// it is approved, as BillCycle keeps it; but for a deposit asked for, which
// the file has no place for: such a quote comes without one, and bills its
// one-time lines whole, on an invoice of their own.
func oneTimeAs(kept string) string {
	if kept == models.QuoteOnceDeposit {
		return models.QuoteOnceInvoice
	}
	return kept
}

// decision is the answer q stands on, nil for none.
func (c *carrier) decision(q *models.Quote) *importfile.Decision {
	d, ok := c.r.decision[q.ID]
	if !ok || d.Answer != q.Status {
		return nil
	}
	out := &importfile.Decision{
		ByName: cmp.Or(d.ByName, d.TypedName, c.r.customer[q.CustomerID].Contact), CameThrough: d.Through,
		GivenOn: d.GivenOn, DecidedAt: c.instant(d.DecidedAt), TypedName: d.TypedName, Terms: d.Terms,
		IPAddress: d.IPAddress, UserAgent: d.UserAgent,
	}
	if d.Through == models.QuoteThroughStaff {
		out.GivenAs, out.RecordedBy = d.GivenAs, c.userOf(deref64(d.RecordedByID), d.RecordedBy)
	}
	if q.Status == models.QuoteDeclined {
		out.Reason = d.Reason
	}
	return out
}

// subscriptions are the subscriptions, each with its lines, where it
// stands, and the days it was paused and ended, as its history has them.
func (c *carrier) subscriptions() {
	for _, sub := range inOrder(c.r.subscriptions, func(s *models.Subscription) uint64 { return s.ID }) {
		cur := sub.Currency
		f := importfile.Subscription{
			ID: ref("subscription", sub.ID), Customer: ref("customer", sub.CustomerID), Name: sub.Name,
			Status: sub.Status, Currency: cur, EveryCount: sub.EveryCount, EveryUnit: sub.EveryUnit, OnDay: sub.OnDay,
			StartsOn: sub.StartsOn, EndsOn: deref(sub.EndsOn), TermsDays: sub.TermsDays, SendItself: sub.SendItself,
			Note: sub.Note, Amount: amount(sub.Amount, cur), Runs: sub.Runs, Quote: refOf("quote", sub.QuoteID),
			CreatedBy: c.user(sub.CreatedBy), CreatedAt: c.instant(sub.CreatedAt),
		}
		if sub.EndsAfter != nil {
			f.EndsAfter = *sub.EndsAfter
		}
		// One that ended, or that its customer cancelled, has no next run:
		// the cancelled one runs to its last day.
		if sub.Status != models.SubscriptionEnded && sub.CancelledAt == nil {
			f.NextRunOn = deref(sub.NextRunOn)
		}
		if sub.CancelledAt != nil {
			f.CancelledAt, f.CancelledBy = c.instant(*sub.CancelledAt), sub.CancelledBy
			f.CancelReason, f.CancelEndsOn = sub.CancelReason, deref(sub.CancelEndsOn)
		}
		switch sub.Status {
		case models.SubscriptionPaused:
			f.PausedOn = cmp.Or(c.happened(sub, models.RecurringPaused), sub.StartsOn)
			f.PausedUntil, f.PausedBy = deref(sub.PausedUntil), c.user(sub.PausedBy)
		case models.SubscriptionEnded:
			f.EndedOn = cmp.Or(c.happened(sub, models.RecurringEnded), c.r.day(&sub.UpdatedAt))
		}
		for _, l := range c.r.subLines[sub.ID] {
			f.Lines = append(f.Lines, importfile.SubscriptionLine{Line: c.line(models.InvoiceLine{
				Kind: l.Kind, ProductID: l.ProductID, Description: l.Description, Details: l.Details,
				Quantity: l.Quantity, UnitPrice: l.UnitPrice, Taxable: l.Taxable, DiscountPercent: l.DiscountPercent,
				DiscountAmount: l.DiscountAmount, Amount: l.Amount,
			}, cur), Once: l.Once, StartsOn: deref(l.StartsOn), Quote: refOf("quote", l.QuoteID)})
		}
		c.totals.runs[cur] += sub.Amount
		c.file.Subscriptions = append(c.file.Subscriptions, f)
	}
}

// happened is the day sub last changed as kind says, "" when its history
// has no such change.
func (c *carrier) happened(sub *models.Subscription, kind string) string {
	changes := c.r.changes[sub.ID]
	for i := len(changes) - 1; i >= 0; i-- {
		if changes[i].Kind == kind {
			return changes[i].HappenedOn
		}
	}
	return ""
}

// invoices are the invoices, each with its lines and taxes; all but a
// deposit still held as a draft for its quote, which a quote that comes
// without its deposit has no use for.
func (c *carrier) invoices() {
	for _, inv := range inOrder(c.r.invoices, func(inv *models.Invoice) uint64 { return inv.ID }) {
		if inv.QuotePart == models.QuotePartDeposit && inv.Status == models.InvoiceDraft {
			continue
		}
		c.carried[held{"invoice", inv.ID}] = true
		f := importfile.Invoice{
			ID: ref("invoice", inv.ID), Customer: ref("customer", inv.CustomerID), Status: inv.Status,
			Number: deref(inv.Number), Title: inv.Title, IssuedOn: inv.IssuedOn, DueOn: inv.DueOn,
			TermsDays: inv.TermsDays, Currency: inv.Currency, SendTo: inv.SendTo, Note: inv.Note,
			TermsText: inv.TermsText, RemindersOff: inv.RemindersOff, LateFeesOff: inv.LateFeesOff,
			WaysOff: inv.TurnedOff(), PartsOff: inv.PartsOff,
			CreatedBy: c.user(inv.CreatedBy), CreatedAt: c.instant(inv.CreatedAt), Project: refOf("project", inv.ProjectID),
			EarlierLinkHashes: c.r.earlier[held{models.LinkInvoice, inv.ID}],
			Fields:            c.values(models.FieldOnInvoice, inv.ID),
		}
		if inv.Status != models.InvoiceDraft {
			f.SentAt, f.SentBy = c.instantOf(inv.SentAt), c.user(inv.SentBy)
			f.LateFeeRule = lateFeeRule(inv)
		}
		if inv.Status == models.InvoiceVoid {
			f.VoidedAt, f.VoidedBy, f.VoidReason = c.instantOf(inv.VoidedAt), c.user(inv.VoidedBy), inv.VoidReason
		}
		if inv.SubscriptionID != nil && inv.RunOn != nil {
			f.Subscription, f.RunOn = ref("subscription", *inv.SubscriptionID), *inv.RunOn
		}
		if inv.QuotePart == models.QuotePartOneTime {
			f.Quote = refOf("quote", inv.QuoteID)
		}
		c.sum(&f, inv)
		if inv.Status == models.InvoiceDue || inv.Status == models.InvoicePaid {
			c.totals.billed[inv.Currency] += inv.Total
		}
		c.file.Invoices = append(c.file.Invoices, f)
	}
}

// sum gives f inv's lines, taxes and late fees, and what they come to. Every
// fee added to inv is carried, those removed among them, as BillCycle
// keeps them; the deposit inv takes off is a discount after its lines, as
// the file has no place for one. What it comes to stays as it is, the fees
// standing among it, and its subtotal is what is left of that once they
// and its taxes are taken off.
func (c *carrier) sum(f *importfile.Invoice, inv *models.Invoice) {
	cur := inv.Currency
	var taxed, fees int64
	for _, l := range c.r.lines[inv.ID] {
		f.Lines = append(f.Lines, c.line(l, cur))
	}
	for _, x := range c.r.taxes[inv.ID] {
		f.Taxes = append(f.Taxes, c.tax(x, x.Base, x.Amount, cur))
		taxed += x.Amount
	}
	for _, fee := range c.r.feesAdded[inv.ID] {
		f.LateFees = append(f.LateFees, c.lateFee(fee, cur))
		if fee.Standing() {
			fees += fee.Total
		}
	}
	if inv.Deposit > 0 {
		words := say("exports.file.deposit")
		if n := c.deposits[deref64(inv.QuoteID)]; n != "" {
			words = say("exports.file.depositOn", "number", n)
		}
		f.Lines = append(f.Lines, importfile.Line{
			Kind: models.LineDiscount, Description: words, DiscountAmount: amount(inv.Deposit, cur),
			Amount: amount(-inv.Deposit, cur),
		})
	}
	f.Subtotal, f.Tax, f.Total = amount(inv.Total-fees-taxed, cur), amount(taxed, cur), amount(inv.Total, cur)
}

// lateFeeRule is the late fee's rule inv was sent under, as the file
// writes it, and nil when it was sent under none: the percent, or the
// smallest fee, where the rule had one.
func lateFeeRule(inv *models.Invoice) *importfile.LateFeeRule {
	if inv.SentAs == nil || inv.SentAs.LateFee == nil {
		return nil
	}
	r := inv.SentAs.LateFee
	out := &importfile.LateFeeRule{After: r.After, Every: r.Every, Most: r.Most}
	if r.Rate > 0 {
		out.Rate = importfile.PctOf(r.Rate)
	}
	if r.Smallest > 0 {
		out.Smallest = amount(r.Smallest, inv.Currency)
	}
	return out
}

// lateFee is the late fee fee of an invoice in currency, as the file writes
// it: what the rule it was worked out by gave, and its tax, where it had
// any; each rate it was taxed at named as the invoice's own taxes name
// theirs; and, once removed, when and by whom.
func (c *carrier) lateFee(fee models.LateFee, currency string) importfile.LateFee {
	out := importfile.LateFee{
		Number: fee.FeeNo, AddedOn: fee.AddedOn, AddedAt: c.instant(fee.AddedAt), Amount: amount(fee.Amount, currency),
		Total: amount(fee.Total, currency), RemovedAt: c.instantOf(fee.RemovedAt),
	}
	if fee.Base > 0 {
		out.Base = amount(fee.Base, currency)
	}
	if fee.Rate > 0 {
		out.Rate = importfile.PctOf(fee.Rate)
	}
	if fee.Smallest > 0 {
		out.Smallest = amount(fee.Smallest, currency)
	}
	if fee.Tax > 0 {
		out.Tax = amount(fee.Tax, currency)
	}
	for _, x := range fee.Taxes {
		out.Taxes = append(out.Taxes, importfile.LateFeeTax{
			TaxRate: c.rateOf(models.InvoiceTax{Kind: x.Kind, Region: x.Region, Town: x.Town, Name: x.Name, Rate: x.Rate}),
			Amount:  amount(x.Amount, currency),
		})
	}
	if fee.RemovedAt != nil {
		out.RemovedBy = c.user(fee.RemovedBy)
	}
	return out
}

// deref64 is the ID id names, 0 for none.
func deref64(id *uint64) uint64 {
	if id == nil {
		return 0
	}
	return *id
}

// projects are the projects, each with its tasks and milestones, and the
// line of the invoice that billed each milestone that one did.
func (c *carrier) projects() {
	for _, p := range inOrder(c.r.projects, func(p *models.Project) uint64 { return p.ID }) {
		f := importfile.Project{
			ID: ref("project", p.ID), Name: p.Name, Billing: p.Billing, DueOn: p.DueOn, StartedOn: p.StartedOn,
			Status: p.Status, CreatedBy: c.userOf(p.CreatedByID, p.CreatedBy), CreatedAt: c.instant(p.CreatedAt),
		}
		if p.BudgetMinutes != nil {
			f.BudgetMinutes = *p.BudgetMinutes
		}
		if p.LeadID != nil {
			f.Lead = c.userOf(*p.LeadID, "")
		}
		// An internal project is the business's own, in its currency,
		// whatever that has become since: it bills nobody.
		if p.Billing != models.ProjectInternal {
			f.Customer, f.Currency, f.Product = refOf("customer", p.CustomerID), p.Currency, refOf("product", p.ProductID)
		}
		if p.Billing == models.ProjectHourly {
			f.Rate = amount(p.Rate, p.Currency)
			if q, ok := c.r.quote[deref64(p.QuoteID)]; ok &&
				(q.Status == models.QuotePending || q.Status == models.QuoteApproved) {
				f.Quote = ref("quote", q.ID)
			}
		}
		if p.Status == models.ProjectDone {
			f.DoneAt = c.instantOf(p.DoneAt)
		}
		for _, t := range c.r.taskLists[p.ID] {
			task := importfile.Task{ID: ref("task", t.ID), Name: t.Name, Done: t.Done}
			if t.Done {
				task.DoneAt = c.instantOf(t.DoneAt)
			}
			f.Tasks = append(f.Tasks, task)
		}
		if p.Billing == models.ProjectFixed {
			for _, m := range c.r.milestones[p.ID] {
				ms := importfile.Milestone{
					ID: ref("milestone", m.ID), Name: m.Name, Amount: amount(m.Amount, p.Currency), DueOn: m.DueOn,
					WaitsFor: m.WaitsFor,
				}
				if at, ok := c.billedBy(m.InvoiceID, m.Ref(), p.ID); ok {
					ms.Invoice, ms.InvoiceLine = ref("invoice", at.invoice), at.line
				}
				f.Milestones = append(f.Milestones, ms)
			}
		}
		c.file.Projects = append(c.file.Projects, f)
	}
}

// billedBy is the line of the invoice with id, which bills project, that
// billed the time or the milestone timeRef names; false when there is
// none, or when the invoice is void, as a void invoice bills nothing.
func (c *carrier) billedBy(id *uint64, timeRef string, project uint64) (place, bool) {
	at, ok := c.billed[timeRef]
	if !ok || id == nil || at.invoice != *id || !c.carried[held{"invoice", at.invoice}] {
		return place{}, false
	}
	inv := c.r.invoice[at.invoice]
	return at, inv.Status != models.InvoiceVoid && deref64(inv.ProjectID) == project
}

// time is the time worked, each entry with what it was on and the line of
// the invoice that billed it, if one did.
func (c *carrier) time() {
	for _, e := range inOrder(c.r.entries, func(e *models.TimeEntry) uint64 { return e.ID }) {
		f := importfile.TimeEntry{
			ID: ref("time", e.ID), Staff: c.userOf(e.StaffID, ""), WorkedOn: e.WorkedOn, Minutes: e.Minutes,
			Note: e.Note, Billable: e.Billable, CreatedAt: c.instant(e.CreatedAt),
		}
		if e.CreatedByID != e.StaffID {
			f.CreatedBy = c.userOf(e.CreatedByID, "")
		}
		if p, ok := c.r.project[deref64(e.ProjectID)]; ok {
			f.Project = ref("project", p.ID)
			if e.TaskID != nil && c.taskOf[*e.TaskID] == p.ID {
				f.Task = ref("task", *e.TaskID)
			}
			if e.MilestoneID != nil && c.milestoneOf[*e.MilestoneID] == p.ID && p.Billing == models.ProjectFixed {
				f.Milestone = ref("milestone", *e.MilestoneID)
			}
			if p.Billing == models.ProjectHourly && e.Billable {
				if at, ok := c.billedBy(e.InvoiceID, e.TimeRef, p.ID); ok {
					f.Invoice, f.InvoiceLine = ref("invoice", at.invoice), at.line
				}
			}
		}
		c.totals.minutes += e.Minutes
		c.file.TimeEntries = append(c.file.TimeEntries, f)
	}
}

// payments are the payments whose money came: each with what it paid, as
// it came and from the credit it left, the card fee it carried on top and
// the terms it was worked out by, its status as its refunds leave it, the
// day its money came in, which for a bank payment is the day it cleared,
// with the day it started and the moment it cleared, what of what went to
// no invoice staff marked to give back as they recorded it, which is no
// credit, and what the payment provider kept of it and for its disputes.
// One still clearing, or one that failed, brought nothing. Its amount is
// what it paid, without the fee, as its refunds' amounts are what they
// gave back of that (net), each with what it gave back of the fee beside
// it.
func (c *carrier) payments() {
	refunded, feeBack := map[uint64]int64{}, map[uint64]int64{}
	for i := range c.r.refunds {
		if rf := &c.r.refunds[i]; !rf.Reversed() {
			refunded[rf.PaymentID] += net(rf)
			feeBack[rf.PaymentID] += rf.Fee
		}
	}
	for _, p := range inOrder(c.r.payments, func(p *models.Payment) uint64 { return p.ID }) {
		if !paymentCarried(p.Status) {
			continue
		}
		c.carried[held{"payment", p.ID}] = true
		cur := p.Currency
		f := importfile.Payment{
			ID: ref("payment", p.ID), Customer: ref("customer", p.CustomerID), Number: p.Number, Method: p.Method,
			Reference: p.Reference, Amount: amount(p.Amount, cur), Currency: cur, ReceivedOn: p.CameInOn(),
			Status: paymentStatus(p.Amount, p.Fee, refunded[p.ID], feeBack[p.ID]), RecordedBy: c.user(p.RecordedBy),
			CreatedAt: c.instant(p.CreatedAt), Fields: c.values(models.FieldOnPayment, p.ID),
		}
		// A bank payment that cleared came in that day, and its page and its
		// receipt say the day it started too.
		if p.ClearedOn != "" {
			f.StartedOn, f.ClearedAt = p.ReceivedOn, c.instantOf(p.ClearedAt)
		}
		// The fee on top, named on its page and receipt by its terms as
		// they were when it was paid.
		if p.Fee > 0 {
			f.Fee = amount(p.Fee, cur)
			if p.FeeRate > 0 {
				f.FeeRate = importfile.PctOf(p.FeeRate)
			}
			if p.FeeFixed > 0 {
				f.FeeFixed = amount(p.FeeFixed, cur)
			}
		}
		left := p.Amount
		for _, a := range c.r.allocations[p.ID] {
			if !c.carried[held{"invoice", a.InvoiceID}] {
				continue
			}
			share := importfile.Allocation{
				Invoice: ref("invoice", a.InvoiceID), Amount: amount(a.Amount, cur), FromCredit: a.FromCredit,
			}
			if a.FromCredit {
				share.AppliedOn, share.AppliedBy = a.AppliedOn, c.user(a.AppliedBy)
			}
			f.Allocations = append(f.Allocations, share)
			c.credit(a.InvoiceID, a.Amount)
			left -= a.Amount
		}
		// What is left of the money marked to give back, once refunds took
		// theirs of it: 0.00 once they took it all, as the payment's
		// receipt still says it was to be given back.
		if p.LeftOver == models.LeftGiveBack || p.GiveBack > 0 {
			f.GiveBack = amount(p.GiveBack, cur)
		}
		// What the provider kept of the payment as its own fee, and for its
		// disputes, each in the currency it kept it in, as the payment's page
		// shows them.
		if p.ProviderFee != nil {
			f.ProviderFee, f.ProviderFeeCurrency = amount(*p.ProviderFee, p.ProviderFeeCurrency), p.ProviderFeeCurrency
		}
		if p.DisputeFee != nil {
			f.DisputeFee, f.DisputeFeeCurrency = amount(*p.DisputeFee, p.DisputeFeeCurrency), p.DisputeFeeCurrency
		}
		c.totals.received[cur] += p.Amount
		c.totals.unapplied[cur] += left
		c.file.Payments = append(c.file.Payments, f)
	}
}

// paymentCarried reports whether the file carries a payment kept with
// status: one whose money came, which one still clearing, or one that
// failed, never did.
func paymentCarried(status string) bool {
	return status != models.PaymentPending && status != models.PaymentFailed
}

// paymentStatus is the status the file gives a payment of amount, with fee
// on top, of which refunded and feeBack went back, as the import holds it
// to: succeeded while none of either did, refunded once all of both did,
// and part refunded between, as BillCycle marks a payment refunded. A
// payment disputed stands so too, as the file has no place for a dispute.
func paymentStatus(amount, fee, refunded, feeBack int64) string {
	switch {
	case refunded == 0 && feeBack == 0:
		return models.PaymentSucceeded
	case refunded == amount && feeBack == fee:
		return models.PaymentRefunded
	}
	return models.PaymentPartRefunded
}

// net is what refund rf gave back of its payment's own money, which the
// file's amount says it gave: all of it but the card fee the payment
// carried on top, which went back with it when staff asked for that too,
// and which the file gives beside it, as BillCycle takes a refund off the
// invoices and the credit (payments' takeOff).
func net(rf *models.Refund) int64 { return rf.Amount - rf.Fee }

// credit notes what came to the invoice with id towards what it owes:
// paid, applied from a credit note, or, below 0, taken off again by a
// refund.
func (c *carrier) credit(id uint64, n int64) {
	if inv, ok := c.r.invoice[id]; ok && inv.Status == models.InvoiceDue {
		c.totals.credit[inv.Currency] += n
	}
}

// creditNotes are the credit notes, each with its taxes and where it was
// applied.
func (c *carrier) creditNotes() {
	back := map[uint64]int64{}
	for i := range c.r.refunds {
		if rf := &c.r.refunds[i]; rf.CreditNoteID != nil {
			back[*rf.CreditNoteID] += net(rf)
		}
	}
	for _, n := range inOrder(c.r.creditNotes, func(n *models.CreditNote) uint64 { return n.ID }) {
		cur := n.Currency
		f := importfile.CreditNote{
			ID: ref("credit-note", n.ID), Customer: ref("customer", n.CustomerID), Number: n.Number, Status: n.Status,
			Reason: n.Reason, IssuedOn: n.IssuedOn, Currency: cur, Amount: amount(n.Amount, cur), Taxable: n.Taxable,
			Tax: amount(n.TaxTotal, cur), Total: amount(n.Total, cur), IssuedBy: c.user(n.IssuedBy),
			IssuedAt: c.instant(n.IssuedAt),
		}
		if n.InvoiceID != nil && c.carried[held{"invoice", *n.InvoiceID}] {
			f.Invoice = ref("invoice", *n.InvoiceID)
		}
		if n.Taxable {
			for _, x := range c.r.noteTaxes[n.ID] {
				f.Taxes = append(f.Taxes, c.tax(models.InvoiceTax{
					Kind: x.Kind, Region: x.Region, Town: x.Town, Name: x.Name, Rate: x.Rate,
				}, x.Base, x.Amount, cur))
			}
		}
		left := n.Total - back[n.ID]
		for _, a := range c.r.noteShares[n.ID] {
			if !c.carried[held{"invoice", a.InvoiceID}] {
				continue
			}
			f.Allocations = append(f.Allocations, importfile.CreditNoteAllocation{
				Invoice: ref("invoice", a.InvoiceID), Amount: amount(a.Amount, cur), AppliedOn: a.AppliedOn,
				AppliedBy: c.user(a.AppliedBy),
			})
			c.credit(a.InvoiceID, a.Amount)
			left -= a.Amount
		}
		if n.Status == models.CreditNoteVoid {
			f.VoidedOn, f.VoidedBy = n.VoidedOn, c.user(n.VoidedBy)
		} else {
			c.totals.noted[cur] += n.Total
		}
		if n.Status == models.CreditNoteOpen {
			c.totals.unused[cur] += left
		}
		c.file.CreditNotes = append(c.file.CreditNotes, f)
	}
}

// refunds are the refunds of the payments the file carries, each with
// what it came off, and what it gave back besides of the card fee its
// payment carried on top, which came off nothing: one of the fee alone
// gave back none of the payment's own money. A credit note's credit given
// back comes off none. A lost dispute's money that came back comes with
// the day it came back, off no invoice, and gives nothing back of the
// payment.
func (c *carrier) refunds() {
	for _, rf := range inOrder(c.r.refunds, func(rf *models.Refund) uint64 { return rf.ID }) {
		if !c.carried[held{"payment", rf.PaymentID}] {
			continue
		}
		cur := c.r.payment[rf.PaymentID].Currency
		f := importfile.Refund{
			ID: ref("refund", rf.ID), Payment: ref("payment", rf.PaymentID), Amount: amount(net(rf), cur),
			Reason: rf.Reason, Note: rf.Note, RefundedOn: rf.RefundedOn, RefundedBy: c.user(rf.RefundedBy),
			CreatedAt: c.instant(rf.CreatedAt), CreditNote: refOf("credit-note", rf.CreditNoteID),
		}
		if rf.Fee > 0 {
			f.Fee = amount(rf.Fee, cur)
		}
		if rf.Reversed() {
			f.ReversedOn = rf.ReversedOn
			if rf.ReversedAt != nil {
				f.ReversedAt = c.instant(*rf.ReversedAt)
			}
			c.file.Refunds = append(c.file.Refunds, f)
			continue
		}
		if rf.CreditNoteID == nil {
			rest := net(rf)
			for _, a := range c.r.refundOffs[rf.ID] {
				if !c.carried[held{"invoice", a.InvoiceID}] {
					continue
				}
				f.Allocations = append(f.Allocations, importfile.RefundAllocation{
					Invoice: ref("invoice", a.InvoiceID), Amount: amount(a.Amount, cur),
				})
				c.credit(a.InvoiceID, -a.Amount)
				rest -= a.Amount
			}
			// What came off no invoice gave back the credit the payment
			// left.
			c.totals.unapplied[cur] -= rest
		}
		c.totals.refunded[cur] += net(rf)
		c.file.Refunds = append(c.file.Refunds, f)
	}
}

// outstanding adds up what is left to pay of the invoices due, and how
// many there are, once everything that paid them is counted.
func (c *carrier) outstanding() {
	for _, inv := range c.r.invoices {
		if inv.Status == models.InvoiceDue && c.carried[held{"invoice", inv.ID}] {
			c.totals.outstanding[inv.Currency] += inv.Total
			c.totals.open[inv.Currency]++
		}
	}
	for cur, n := range c.totals.credit {
		c.totals.outstanding[cur] -= n
	}
}

// manifest are the sums as the manifest says them: each kind's, by
// currency, for each currency it has records in.
func (s *sums) manifest() importfile.Totals {
	out := importfile.Totals{TimeEntries: importfile.TimeTotals{Minutes: s.minutes}}
	for cur, n := range s.billed {
		if out.Invoices == nil {
			out.Invoices = map[string]importfile.InvoiceTotals{}
		}
		out.Invoices[cur] = importfile.InvoiceTotals{
			Total: amount(n, cur), Outstanding: amount(s.outstanding[cur], cur), Open: s.open[cur],
		}
	}
	for cur, n := range s.received {
		if out.Payments == nil {
			out.Payments = map[string]importfile.PaymentTotals{}
		}
		out.Payments[cur] = importfile.PaymentTotals{Amount: amount(n, cur), Unapplied: amount(s.unapplied[cur], cur)}
	}
	for cur, n := range s.noted {
		if out.CreditNotes == nil {
			out.CreditNotes = map[string]importfile.CreditNoteTotals{}
		}
		out.CreditNotes[cur] = importfile.CreditNoteTotals{Total: amount(n, cur), Unused: amount(s.unused[cur], cur)}
	}
	for cur, n := range s.refunded {
		if out.Refunds == nil {
			out.Refunds = map[string]importfile.RefundTotals{}
		}
		out.Refunds[cur] = importfile.RefundTotals{Amount: amount(n, cur)}
	}
	for cur, n := range s.quoted {
		if out.Quotes == nil {
			out.Quotes = map[string]importfile.QuoteTotals{}
		}
		out.Quotes[cur] = importfile.QuoteTotals{Total: amount(n, cur)}
	}
	for cur, n := range s.runs {
		if out.Subscriptions == nil {
			out.Subscriptions = map[string]importfile.SubscriptionTotals{}
		}
		out.Subscriptions[cur] = importfile.SubscriptionTotals{Amount: amount(n, cur)}
	}
	return out
}

// writeImportFile writes f into z as the export's import file, telling m
// of each of its records. It is stored as it is: a ZIP is compressed
// already.
func (s *Service) writeImportFile(ctx context.Context, z *zip.Writer, f *importfile.File, m *meter) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	w, err := s.create(z, importName, zip.Store)
	if err != nil {
		return err
	}
	if err := importfile.Write(w, f); err != nil {
		return fmt.Errorf("add %s to the export: %w", importName, err)
	}
	m.did(int64(fileRecords(f)))
	return nil
}

// fileRecords is how many records f holds, which is how far writing it
// takes an export.
func fileRecords(f *importfile.File) int {
	n := 0
	for _, kind := range importfile.Kinds() {
		n += f.Len(kind)
	}
	return n
}
