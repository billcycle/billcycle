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
	"slices"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
)

// Problem is one thing wrong with what is imported, which stops the import:
// where it is in the file, and what is wrong.
type Problem = importfile.Problem

// Problems are what stop an import: the first importfile.MaxProblems found,
// and how many more there were.
type Problems = importfile.Problems

// Staged is an upload as a source reads it: its name and its bytes, and
// for a source of one kind of record, the kind it holds.
type Staged struct {
	Name  string
	Data  []byte
	Holds string
}

// Choices are what the counts step chose to bring: every kind the file
// holds, but those left out, and the earlier links of the invoices and
// quotes that come, unless they are left out too; and whether the people
// who had a login are invited to the portal as the import ends. For a CSV
// file, they are where each of its columns goes, and what a row whose
// record BillCycle holds already does.
type Choices struct {
	// Leave are the kinds left out, by the names the file counts them by.
	Leave []string `json:"leave,omitempty"`
	// LeaveLinks leaves the earlier links out: the documents come without
	// them, and they open nothing in BillCycle.
	LeaveLinks bool `json:"leave_links,omitempty"`
	// Invite invites the people who had a login to the portal as the
	// import ends (toInvite), after which it can no longer be undone.
	Invite bool `json:"invite,omitempty"`
	// Columns are where each of a CSV file's columns goes, in its order:
	// the key of a field (csvColumns, FoundField), or "" for one left out.
	Columns []string `json:"columns,omitempty"`
	// Existing is ExistingUpdate when a CSV file's row whose record
	// BillCycle holds already updates it, where the row's empty cells
	// change nothing; else the record is left as it is, and the row
	// skipped.
	Existing string `json:"existing,omitempty"`
}

// Batch is what a source read, one batch of records per kind, in the
// import file's types whichever source it came from; and what choosing
// took out of it, for the dry run to say.
type Batch struct {
	File *importfile.File
	// Left are the kinds left out, those chosen and those that need them.
	Left []string
	// Unlinked counts the records that named one of a kind left out, by
	// what they named: their link is dropped, and they come without it.
	Unlinked map[string]int
	// Paid is what the payments and the credit notes paid of each invoice,
	// less what refunds took off it, by its id in the file, when they are
	// left out and the invoices are not: the invoices keep it, paid or
	// owing as they were, with no payment or credit note to show for it.
	Paid map[string]Paid
	// NotesBack is what refunds that are left out gave back of each credit
	// note's credit, by its id in the file, when the credit notes are not:
	// the credit notes hold that much less, with no refund to show for it.
	NotesBack map[string]int64
	// Partly are the kinds some of whose records are left out with a
	// record they cannot come without, as a payment with its refunds:
	// their totals are not compared, as the file's are of them all.
	Partly []string
	// CSV is what a CSV file holds, whose rows become records as the
	// import is worked out (readCSV): nil for an import file.
	CSV *CSV
}

// Paid is what payments and credit notes paid of an invoice: in all, what
// of it was account credit, what of it the credit notes brought, and the
// day the last of it came in.
type Paid struct {
	Amount, Credit, Noted int64
	On                    string
}

// Source reads an upload into a batch: the file BillCycle documents, and a
// CSV file of one kind of record, each of which gets the same checks, dry
// run and undo.
type Source interface {
	// Name is the source as an import keeps it (models.Import.Source).
	Name() string
	// Read reads staged into a batch, the kinds choices leave out taken out
	// of it, with the problems that stop its import; or an error when it
	// could not be read at all for a reason of BillCycle's own.
	Read(ctx context.Context, staged Staged, choices Choices) (*Batch, Problems, error)
}

// needs are the kinds each kind cannot come without, as its records name
// theirs: leaving a kind out leaves out every kind that needs it. Some need
// a kind only when the file's records name one of it (names).
var needs = map[string][]string{
	"quotes":        {"customers", "tax_rates"},
	"subscriptions": {"customers"},
	"invoices":      {"customers", "tax_rates"},
	"projects":      {"customers", "invoices"},
	"time_entries":  {"projects", "invoices"},
	"payments":      {"customers", "invoices"},
	"credit_notes":  {"customers", "tax_rates", "invoices"},
	"refunds":       {"invoices", "payments"},
}

// names reports whether the records of kind in f name one of need, which
// they then cannot come without. A project names a customer unless it is
// internal, the business's own, and an invoice once one billed one of its
// milestones; time names a project unless it was worked on none, and an
// invoice once one billed it. A milestone or time billed coming without
// its invoice would be offered to bill again. The records of every other
// kind need what needs says of them.
func names(f *importfile.File, kind, need string) bool {
	switch kind {
	case "projects":
		return slices.ContainsFunc(f.Projects, func(p importfile.Project) bool {
			if need == "customers" {
				return p.Customer != ""
			}
			return slices.ContainsFunc(p.Milestones, func(m importfile.Milestone) bool { return m.Invoice != "" })
		})
	case "time_entries":
		return slices.ContainsFunc(f.TimeEntries, func(e importfile.TimeEntry) bool {
			if need == "projects" {
				return e.Project != ""
			}
			return e.Invoice != ""
		})
	}
	return true
}

// Needs are the kinds the records of kind in f cannot come without, in the
// order the file holds them.
func Needs(f *importfile.File, kind string) []string {
	var out []string
	for _, need := range needs[kind] {
		if names(f, kind, need) {
			out = append(out, need)
		}
	}
	return out
}

// left are the kinds choices leave out of what f holds, with every kind
// that needs one of them, in the order the file holds them; or a refusal of
// a kind the file does not hold.
func left(f *importfile.File, choices Choices) ([]string, error) {
	out := map[string]bool{}
	for _, kind := range choices.Leave {
		if f.Len(kind) == 0 {
			return nil, apierr.Validation("The file holds no %s to leave out.", kind).
				WithDetails(map[string]any{"field": "leave"})
		}
		out[kind] = true
	}
	// A kind's needs come before it in the file's order, so one pass in
	// that order leaves out what needs a kind left out, however deep.
	var kinds []string
	for _, kind := range importfile.Kinds() {
		for _, need := range Needs(f, kind) {
			if out[need] {
				out[kind] = true
			}
		}
		if out[kind] && f.Len(kind) > 0 {
			kinds = append(kinds, kind)
		}
	}
	return kinds, nil
}

// file is the source that reads an import file (importfile).
type file struct{}

// FileSource is the source that reads an import file.
func FileSource() Source { return file{} }

func (file) Name() string { return models.ImportSourceFile }

// Read reads staged as an import file, and takes out of it the kinds
// choices leave out: their records, and the links other records have to
// them, which are optional. What payments, credit notes and refunds left
// out did to the records that come stays done (Paid, NotesBack). Earlier
// links left out are taken out of the documents that carry them.
func (file) Read(_ context.Context, staged Staged, choices Choices) (*Batch, Problems, error) {
	f, ps := importfile.Read(staged.Data)
	if ps.Count() > 0 {
		return nil, ps, nil
	}
	kinds, err := left(f, choices)
	if err != nil {
		return nil, Problems{}, err
	}
	b := &Batch{File: f, Left: kinds, Unlinked: map[string]int{}}
	currencies := map[string]string{}
	for _, p := range f.Payments {
		currencies[p.ID] = p.Currency
	}
	pays, refunds := b.payingLeft(kinds)
	if !slices.Contains(kinds, "invoices") {
		b.keepPaid("payments", paidByPayments(pays, refunds))
		if slices.Contains(kinds, "credit_notes") {
			b.keepPaid("credit_notes", paidByNotes(f.CreditNotes))
		}
	}
	if !slices.Contains(kinds, "credit_notes") {
		b.keepNotesBack(refunds, currencies)
	}
	for _, kind := range kinds {
		f.Drop(kind)
	}
	// The links are dropped once every kind left out is, so that what is
	// counted unlinked is only what comes.
	if slices.Contains(kinds, "products") {
		b.unlinkProducts()
	}
	if slices.Contains(kinds, "quotes") {
		b.unlinkQuotes()
	}
	if slices.Contains(kinds, "subscriptions") {
		b.unlinkSubscriptions()
	}
	if slices.Contains(kinds, "projects") {
		b.unlinkProjects()
	}
	if slices.Contains(kinds, "custom_fields") {
		b.unlinkValues()
	}
	if choices.LeaveLinks {
		for i := range f.Invoices {
			f.Invoices[i].EarlierLinks, f.Invoices[i].EarlierLinkHashes = nil, nil
		}
		for i := range f.Quotes {
			f.Quotes[i].EarlierLinks, f.Quotes[i].EarlierLinkHashes = nil, nil
		}
	}
	return b, Problems{}, nil
}

// payingLeft are the payments and the refunds that are left out: every
// one of a kind left out, and the payments that cannot come without a
// refund left out, with all their refunds, which it takes out of the file.
// A payment comes with all its refunds or not at all: BillCycle knows
// what can still go back of a payment from its refunds alone, and one
// without them would give back what went back before. So leaving the
// refunds out leaves out each payment refunded, and leaving the credit
// notes out each that gave back a credit note's credit.
func (b *Batch) payingLeft(kinds []string) ([]importfile.Payment, []importfile.Refund) {
	f := b.File
	drop, link := map[string]bool{}, ""
	switch {
	case slices.Contains(kinds, "payments"):
		return f.Payments, f.Refunds
	case slices.Contains(kinds, "refunds"):
		for _, r := range f.Refunds {
			drop[r.Payment] = true
		}
		link = "payment_refunds"
	case slices.Contains(kinds, "credit_notes"):
		for _, r := range f.Refunds {
			if r.CreditNote != "" {
				drop[r.Payment] = true
			}
		}
		link = "payment_credit_notes"
	}
	if len(drop) == 0 {
		return nil, nil
	}
	var pays []importfile.Payment
	var refunds []importfile.Refund
	f.Payments = slices.DeleteFunc(f.Payments, func(p importfile.Payment) bool {
		if drop[p.ID] {
			pays = append(pays, p)
		}
		return drop[p.ID]
	})
	f.Refunds = slices.DeleteFunc(f.Refunds, func(r importfile.Refund) bool {
		if drop[r.Payment] {
			refunds = append(refunds, r)
		}
		return drop[r.Payment]
	})
	b.Unlinked[link] = len(pays)
	b.Partly = append(b.Partly, "payments")
	if !slices.Contains(kinds, "refunds") {
		b.Partly = append(b.Partly, "refunds")
	}
	return pays, refunds
}

// paidIn is what a record left out paid of an invoice, by the invoice's id
// in the file: how much, in minor units of its currency, whether it was
// account credit, and the day it came in.
type paidIn struct {
	invoice string
	amount  int64
	credit  bool
	on      string
}

// minor is m in minor units of currency, and whether it is an amount above
// 0 that its own record's checks would let through: one they would refuse
// brings nothing, and the status of what it would have paid then says
// what it disagrees with.
func minor(m importfile.Money, currency string) (int64, bool) {
	n, ok := m.Minor(currency)
	return n, ok && n > 0 && n <= maxAmount
}

// paidByPayments is what the payments, pays, paid of each invoice, as they
// came in or later from the account credit they left, less what their
// refunds, among refunds, took off it: off what came in first, then off
// the credit, as BillCycle's refunds take it.
func paidByPayments(pays []importfile.Payment, refunds []importfile.Refund) []paidIn {
	type part struct {
		direct, credit, off int64
		on, creditOn        string
	}
	var out []paidIn
	for _, p := range pays {
		parts := map[string]*part{}
		var order []string
		for _, a := range p.Allocations {
			n, ok := minor(a.Amount, p.Currency)
			if !ok {
				continue
			}
			pt := parts[a.Invoice]
			if pt == nil {
				pt = &part{}
				parts[a.Invoice], order = pt, append(order, a.Invoice)
			}
			if a.FromCredit {
				pt.credit, pt.creditOn = pt.credit+n, max(pt.creditOn, p.ReceivedOn, a.AppliedOn)
			} else {
				pt.direct, pt.on = pt.direct+n, p.ReceivedOn
			}
		}
		for _, r := range refunds {
			for _, a := range r.Allocations {
				if n, ok := minor(a.Amount, p.Currency); ok && r.Payment == p.ID && parts[a.Invoice] != nil {
					parts[a.Invoice].off += n
				}
			}
		}
		for _, inv := range order {
			pt := parts[inv]
			direct := min(pt.off, pt.direct)
			if n := pt.direct - direct; n > 0 {
				out = append(out, paidIn{inv, n, false, pt.on})
			}
			if n := pt.credit - min(pt.off-direct, pt.credit); n > 0 {
				out = append(out, paidIn{inv, n, true, pt.creditOn})
			}
		}
	}
	return out
}

// paidByNotes is what the credit notes, notes, paid of each invoice, all
// of it account credit.
func paidByNotes(notes []importfile.CreditNote) []paidIn {
	var out []paidIn
	for _, n := range notes {
		for _, a := range n.Allocations {
			if amount, ok := minor(a.Amount, n.Currency); ok {
				out = append(out, paidIn{a.Invoice, amount, true, a.AppliedOn})
			}
		}
	}
	return out
}

// keepPaid keeps what the records of kind left out paid of each invoice,
// paid, counting the invoices they paid.
func (b *Batch) keepPaid(kind string, paid []paidIn) {
	if len(paid) == 0 {
		return
	}
	if b.Paid == nil {
		b.Paid = map[string]Paid{}
	}
	invoices := map[string]bool{}
	for _, x := range paid {
		p := b.Paid[x.invoice]
		p.Amount += x.amount
		if x.credit {
			p.Credit += x.amount
		}
		if kind == "credit_notes" {
			p.Noted += x.amount
		}
		p.On = max(p.On, x.on)
		b.Paid[x.invoice], invoices[x.invoice] = p, true
	}
	b.Unlinked["invoice_"+kind] = len(invoices)
}

// keepNotesBack keeps what the refunds left out, refunds, gave back of
// each credit note's credit, each in the currency of its payment, by the
// payments' currencies.
func (b *Batch) keepNotesBack(refunds []importfile.Refund, currencies map[string]string) {
	for _, r := range refunds {
		if n, ok := minor(r.Amount, currencies[r.Payment]); ok && r.CreditNote != "" {
			if b.NotesBack == nil {
				b.NotesBack = map[string]int64{}
			}
			b.NotesBack[r.CreditNote] += n
		}
	}
}

// unlinkProducts drops the products documents' lines name, the products
// being left out, counting the documents of each kind that named one.
func (b *Batch) unlinkProducts() {
	for i := range b.File.Invoices {
		if unlinkLines(b.File.Invoices[i].Lines, func(l *importfile.Line) *importfile.Line { return l }) {
			b.Unlinked["invoice_products"]++
		}
	}
	for i := range b.File.Quotes {
		if unlinkLines(b.File.Quotes[i].Lines, func(l *importfile.QuoteLine) *importfile.Line { return &l.Line }) {
			b.Unlinked["quote_products"]++
		}
	}
	for i := range b.File.Subscriptions {
		if unlinkLines(b.File.Subscriptions[i].Lines,
			func(l *importfile.SubscriptionLine) *importfile.Line { return &l.Line }) {
			b.Unlinked["subscription_products"]++
		}
	}
	for i := range b.File.Projects {
		if p := &b.File.Projects[i]; p.Product != "" {
			p.Product = ""
			b.Unlinked["project_products"]++
		}
	}
}

// unlinkQuotes drops the quotes the subscriptions name, as the one whose
// approval started each and those that added its lines, those the invoices
// name, as the one whose approval made each, and those the projects name,
// as the one each started from, the quotes being left out, counting the
// subscriptions, the invoices and the projects that named one.
func (b *Batch) unlinkQuotes() {
	for i := range b.File.Invoices {
		if inv := &b.File.Invoices[i]; inv.Quote != "" {
			inv.Quote = ""
			b.Unlinked["invoice_quotes"]++
		}
	}
	for i := range b.File.Projects {
		if p := &b.File.Projects[i]; p.Quote != "" {
			p.Quote = ""
			b.Unlinked["project_quotes"]++
		}
	}
	for i := range b.File.Subscriptions {
		s := &b.File.Subscriptions[i]
		named := s.Quote != ""
		s.Quote = ""
		for j := range s.Lines {
			named = named || s.Lines[j].Quote != ""
			s.Lines[j].Quote = ""
		}
		if named {
			b.Unlinked["subscription_quotes"]++
		}
	}
}

// unlinkSubscriptions drops the subscription the invoices name, as the one
// whose run made each, with the run's day, the subscriptions being left
// out, counting the invoices that named one: each comes as one made by
// hand.
func (b *Batch) unlinkSubscriptions() {
	for i := range b.File.Invoices {
		if inv := &b.File.Invoices[i]; inv.Subscription != "" {
			inv.Subscription, inv.RunOn = "", ""
			b.Unlinked["invoice_subscriptions"]++
		}
	}
}

// unlinkProjects drops the project the invoices name, as the one whose
// work each bills, the projects being left out, counting the invoices that
// named one: each comes as one made by hand.
func (b *Batch) unlinkProjects() {
	for i := range b.File.Invoices {
		if inv := &b.File.Invoices[i]; inv.Project != "" {
			inv.Project = ""
			b.Unlinked["invoice_projects"]++
		}
	}
}

// unlinkValues drops what the records hold in custom fields, the custom
// fields being left out, counting the records that held something there:
// customers, quotes, invoices and payments.
func (b *Batch) unlinkValues() {
	drop := func(fields *importfile.Fields) {
		if len(*fields) > 0 {
			b.Unlinked["custom_values"]++
		}
		*fields = nil
	}
	for i := range b.File.Customers {
		drop(&b.File.Customers[i].Fields)
	}
	for i := range b.File.Quotes {
		drop(&b.File.Quotes[i].Fields)
	}
	for i := range b.File.Invoices {
		drop(&b.File.Invoices[i].Fields)
	}
	for i := range b.File.Payments {
		drop(&b.File.Payments[i].Fields)
	}
}

// unlinkLines drops the product each of lines names, each a line as line
// finds it, and reports whether any named one.
func unlinkLines[T any](lines []T, line func(*T) *importfile.Line) bool {
	named := false
	for j := range lines {
		if l := line(&lines[j]); l.Product != "" {
			l.Product, named = "", true
		}
	}
	return named
}
