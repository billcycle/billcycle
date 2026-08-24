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

// Staged is an upload as a source reads it: its name and its bytes.
type Staged struct {
	Name string
	Data []byte
}

// Choices are what the counts step chose to bring: every kind the file
// holds, but those left out.
type Choices struct {
	// Leave are the kinds left out, by the names the file counts them by.
	Leave []string `json:"leave,omitempty"`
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
	// by its id in the file, when they are left out and the invoices are
	// not: the invoices keep it, paid or owing as they were, with no
	// payment or credit note to show for it.
	Paid map[string]Paid
}

// Paid is what payments and credit notes paid of an invoice: in all, what
// of it was account credit, what of it the credit notes brought, and the
// day the last of it came in.
type Paid struct {
	Amount, Credit, Noted int64
	On                    string
}

// Source reads an upload into a batch: the file BillCycle documents, and
// others in time, each of which gets the same checks, dry run and undo.
type Source interface {
	// Name is the source as an import keeps it (models.Import.Source).
	Name() string
	// Read reads staged into a batch, the kinds choices leave out taken out
	// of it, with the problems that stop its import; or an error when it
	// could not be read at all for a reason of BillCycle's own.
	Read(ctx context.Context, staged Staged, choices Choices) (*Batch, Problems, error)
}

// needs are the kinds each kind cannot come without, as its records name
// theirs: leaving a kind out leaves out every kind that needs it.
var needs = map[string][]string{
	"quotes":       {"customers", "tax_rates"},
	"invoices":     {"customers", "tax_rates"},
	"payments":     {"customers", "invoices"},
	"credit_notes": {"customers", "tax_rates", "invoices"},
}

// Needs are the kinds kind cannot come without, in the order the file
// holds them.
func Needs(kind string) []string { return slices.Clone(needs[kind]) }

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
		for _, need := range needs[kind] {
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
// them, which are optional.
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
	for _, kind := range kinds {
		if !slices.Contains(kinds, "invoices") {
			switch kind {
			case "payments":
				b.keepPaid(kind, paidByPayments(f.Payments))
			case "credit_notes":
				b.keepPaid(kind, paidByNotes(f.CreditNotes))
			}
		}
		f.Drop(kind)
		if kind == "products" {
			b.unlinkProducts()
		}
	}
	return b, Problems{}, nil
}

// paidIn is what a record of a kind left out paid of an invoice, by the
// invoice's id in the file: how much, in its currency, whether it was
// account credit, and the day it came in.
type paidIn struct {
	invoice  string
	amount   importfile.Money
	currency string
	credit   bool
	on       string
}

// paidByPayments is what the payments, pays, paid of each invoice: as they
// came in, or later from the account credit they left.
func paidByPayments(pays []importfile.Payment) []paidIn {
	var out []paidIn
	for _, p := range pays {
		for _, a := range p.Allocations {
			on := p.ReceivedOn
			if a.FromCredit {
				on = max(on, a.AppliedOn)
			}
			out = append(out, paidIn{a.Invoice, a.Amount, p.Currency, a.FromCredit, on})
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
			out = append(out, paidIn{a.Invoice, a.Amount, n.Currency, true, a.AppliedOn})
		}
	}
	return out
}

// keepPaid keeps what the records of kind paid of each invoice, paid, they
// being left out, counting the invoices they paid. An amount their own
// checks would refuse brings nothing, and the invoice's status then says
// what it disagrees with.
func (b *Batch) keepPaid(kind string, paid []paidIn) {
	if b.Paid == nil {
		b.Paid = map[string]Paid{}
	}
	invoices := map[string]bool{}
	for _, x := range paid {
		n, ok := x.amount.Minor(x.currency)
		if !ok || n <= 0 || n > maxAmount {
			continue
		}
		p := b.Paid[x.invoice]
		p.Amount += n
		if x.credit {
			p.Credit += n
		}
		if kind == "credit_notes" {
			p.Noted += n
		}
		p.On = max(p.On, x.on)
		b.Paid[x.invoice], invoices[x.invoice] = p, true
	}
	if len(invoices) > 0 {
		b.Unlinked["invoice_"+kind] = len(invoices)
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
