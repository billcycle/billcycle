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
	"strconv"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
)

// creditNote is a credit note of the file, checked, as it will be written:
// the row, its customer, the invoice it was issued for, nil for none, its
// taxes, and what of it each invoice took.
type creditNote struct {
	file     *importfile.CreditNote
	customer *customer
	invoice  *invoice
	row      models.CreditNote
	taxes    []models.CreditNoteTax
	shares   []noteShare
	// read says its amounts were read, which its status is held to once
	// its refunds are checked: applied is what invoices took of it, and
	// refunded what went back to its customer, by refunds many of.
	read     bool
	applied  int64
	refunded int64
	refunds  int
}

// noteShare is what of a credit note went to one invoice.
type noteShare struct {
	invoice *invoice
	row     models.CreditNoteAllocation
}

// checkCreditNotes works out each credit note as it will be written, as
// issuing one and applying it leave it, with its taxes as the file gives
// them, and what it brought each invoice it was applied to; and notes what
// stops the import: a number another credit note has, sums that do not
// add up, a currency other than its customer's, an invoice of another
// customer, or one never sent, more credit than the invoice it was issued
// for came to, more of it applied than it holds, and a status that
// disagrees with what is left of it, once refunds took theirs
// (checkNotesLeft). What is left of an open one is its customer's account
// credit, which their next invoice takes as it is sent. What refunds left
// out gave back of one is gone from it still (Batch.NotesBack).
func (w *work) checkCreditNotes() {
	numbers := map[string]*importfile.CreditNote{}
	for i := range w.file.CreditNotes {
		f := &w.file.CreditNotes[i]
		bad := func(format string, args ...any) { w.problem("credit_notes", f.At, f.ID, format, args...) }
		c := w.customerByID[f.Customer]
		n := &creditNote{file: f, customer: c, row: models.CreditNote{
			Number: f.Number, Status: f.Status, Reason: strings.TrimSpace(f.Reason), IssuedOn: f.IssuedOn,
			Currency: f.Currency, Taxable: f.Taxable, IssuedBy: w.user(f.IssuedBy).name,
			IssuedAt: instant(f.IssuedAt, w.now), UpdatedAt: w.now,
		}}
		key := strings.ToLower(f.Number)
		if first, ok := numbers[key]; ok {
			bad("its number is that of %s, on line %d: each credit note's number is its own.", first.ID, first.At)
		} else {
			numbers[key] = f
		}
		if f.Currency != c.row.Currency {
			bad("currency is %s, and %s is billed in %s.", f.Currency, c.row.Name, c.row.Currency)
		}
		read := w.checkNoteSums(n, bad)
		if f.Invoice != "" {
			n.invoice = w.invoiceByID[f.Invoice]
			w.checkNotesInvoice(n, read, bad)
		}
		for j, a := range f.Allocations {
			amount, ok := w.checkNoteShare(n, j+1, a, bad)
			read = read && ok
			n.applied += amount
		}
		if read && n.applied > n.row.Total {
			bad("its allocations come to %s, more than its total of %s.", importfile.MoneyOf(n.applied, f.Currency),
				importfile.MoneyOf(n.row.Total, f.Currency))
		}
		if back, ok := w.batch.NotesBack[f.ID]; ok {
			n.refunded, n.refunds = back, 1
		}
		n.read = read && n.applied <= n.row.Total
		w.creditNotes = append(w.creditNotes, n)
		w.creditNoteByID[f.ID] = n
	}
}

// checkNoteSums reads credit note n's amount, taxes and sums, as written,
// noting through bad an amount that is not above 0, taxes on one that is
// not taxable, and sums that do not add up: the taxes to its tax, and its
// amount and tax to its total. It reports whether every amount was read.
func (w *work) checkNoteSums(n *creditNote, bad func(string, ...any)) bool {
	f, r := n.file, &n.row
	m := &amounts{w: w, bad: bad, currency: f.Currency, read: true}
	r.Amount, r.TaxTotal, r.Total = m.sum("amount", f.Amount), m.sum("tax", f.Tax), m.sum("total", f.Total)
	taxed, sum := w.taxesOf(f.Taxes, m)
	for _, t := range taxed {
		n.taxes = append(n.taxes, models.CreditNoteTax{
			Kind: t.Kind, Name: t.Name, Rate: t.Rate, Base: t.Base, Amount: t.Amount,
		})
	}
	if len(f.Taxes) > 0 && !f.Taxable {
		bad("taxes are given, and only a taxable credit note has them.")
	}
	if !m.read {
		return false
	}
	money := func(x int64) importfile.Money { return importfile.MoneyOf(x, f.Currency) }
	if r.Amount <= 0 {
		bad("amount is %s: a credit note is for more than 0.", money(r.Amount))
	}
	if sum != r.TaxTotal {
		bad("its taxes come to %s, not its tax of %s.", money(sum), money(r.TaxTotal))
	}
	if r.TaxTotal < 0 {
		bad("tax is below 0.")
	}
	if r.Amount+r.TaxTotal != r.Total {
		bad("its amount and tax come to %s, not its total of %s.", money(r.Amount+r.TaxTotal), money(r.Total))
	}
	return true
}

// checkNotesInvoice notes through bad what is wrong with the invoice credit
// note n was issued for, as issuing it refuses: one of another customer's,
// a draft, which was never sent, and, once n's sums are read, one that came
// to less than n does.
func (w *work) checkNotesInvoice(n *creditNote, read bool, bad func(string, ...any)) {
	inv := n.invoice
	switch {
	case inv.customer != n.customer:
		bad("invoice is %s, an invoice of %s: a credit note is for its own customer's invoice.", inv.name(),
			inv.customer.row.Name)
	case inv.file.Status == models.InvoiceDraft:
		bad("invoice is %s, a draft: a credit note is for an invoice that was sent.", inv.name())
	case read && inv.summed && n.row.Total > inv.row.Total:
		bad("total is %s, more than %s's total of %s: a credit note for an invoice comes to no more than it.",
			importfile.MoneyOf(n.row.Total, n.file.Currency), inv.name(),
			importfile.MoneyOf(inv.row.Total, inv.row.Currency))
	}
}

// checkNoteShare reads the nth allocation of credit note n, a, noting what
// stops the import through bad: an amount that is not above 0, an invoice
// of another customer, and a day applied before n was issued, or after it
// was voided. What it brings the invoice is account credit, which came in
// on the day it was applied. It reports the amount, and whether it was
// read.
func (w *work) checkNoteShare(n *creditNote, j int, a importfile.CreditNoteAllocation,
	bad func(string, ...any)) (int64, bool) {
	f := n.file
	at := "allocations[" + strconv.Itoa(j) + "]"
	inv := w.invoiceByID[a.Invoice]
	amount, read := w.amount(bad, at+".amount", a.Amount, f.Currency)
	if read && amount <= 0 {
		bad("%s.amount is %s: an allocation is above 0.", at, a.Amount)
	}
	if inv.customer != n.customer {
		bad("%s is to %s, an invoice of %s: a credit note pays its own customer's invoices.", at, inv.name(),
			inv.customer.row.Name)
	}
	switch {
	case a.AppliedOn < f.IssuedOn:
		bad("%s.applied_on is before issued_on: a credit note is applied once it is issued.", at)
	case f.VoidedOn != "" && a.AppliedOn > f.VoidedOn:
		bad("%s.applied_on is after voided_on: nothing of a credit note is applied once it is void.", at)
	}
	row := models.CreditNoteAllocation{
		Amount: amount, AppliedOn: a.AppliedOn, AppliedAt: w.appliedAt(a.AppliedOn, n.row.IssuedAt),
	}
	if a.AppliedBy != "" {
		row.AppliedBy = w.user(a.AppliedBy).name
	}
	inv.paid += amount
	inv.credit += amount
	inv.noted += amount
	inv.lastIn = max(inv.lastIn, a.AppliedOn)
	n.shares = append(n.shares, noteShare{invoice: inv, row: row})
	return amount, read
}

// checkNotesLeft notes each credit note whose status disagrees with what is
// left of it once its allocations and its refunds took theirs, as they are
// checked (checkNoteStatus).
func (w *work) checkNotesLeft() {
	for _, n := range w.creditNotes {
		if n.read {
			f := n.file
			w.checkNoteStatus(n, func(format string, args ...any) {
				w.problem("credit_notes", f.At, f.ID, format, args...)
			})
		}
	}
}

// checkNoteStatus notes through bad a status of credit note n that
// disagrees with what is left of it once its allocations and refunds took
// theirs: an open one has some left; an applied one none, the last of it
// applied, and a refunded one none, the last of it given back, as
// BillCycle marks one by what used up the last of it, so either fits one
// that was both; and a void one had some left to take back as it was
// voided, on a day it says, which no other does. It keeps what is left as
// n's, and for a void one what voiding took back.
func (w *work) checkNoteStatus(n *creditNote, bad func(string, ...any)) {
	f, r := n.file, &n.row
	money := func(x int64) importfile.Money { return importfile.MoneyOf(x, f.Currency) }
	left := r.Total - n.applied - n.refunded
	switch f.Status {
	case models.CreditNoteOpen:
		if left <= 0 {
			bad("status is open, and %s all of its %s: an open credit note has some left.", n.used(),
				money(r.Total))
		}
		r.Unused = left
	case models.CreditNoteApplied, models.CreditNoteRefunded:
		w.checkUsedUp(n, left, bad)
	case models.CreditNoteVoid:
		if left <= 0 {
			bad("status is void, and %s all of its %s: a credit note is voided while some of it is left.", n.used(),
				money(r.Total))
		}
		r.TakenBack = left
	}
	if f.Status != models.CreditNoteVoid {
		if f.VoidedOn != "" {
			bad("voided_on is given, and only a void credit note has one.")
		}
		if f.VoidedBy != "" {
			bad("voided_by is given, and only a void credit note has one.")
		}
		return
	}
	switch {
	case f.VoidedOn == "":
		bad("voided_on is missing: a void credit note says when it was voided.")
	case f.VoidedOn < f.IssuedOn:
		bad("voided_on is before issued_on: a credit note is voided once it is issued.")
	default:
		at := w.appliedAt(f.VoidedOn, r.IssuedAt)
		r.VoidedOn, r.VoidedAt, r.VoidedBy = f.VoidedOn, &at, w.user(f.VoidedBy).name
	}
}

// checkUsedUp notes through bad an applied or a refunded credit note n,
// with left of it, that is not used up as its status says: one with some
// left, an applied one none of which was applied, and a refunded one none
// of which went back.
func (w *work) checkUsedUp(n *creditNote, left int64, bad func(string, ...any)) {
	f := n.file
	money := func(x int64) importfile.Money { return importfile.MoneyOf(x, f.Currency) }
	switch {
	case left > 0 && f.Status == models.CreditNoteApplied:
		bad("status is applied, and %s of its %s is left: an applied credit note was used in full.", money(left),
			money(n.row.Total))
	case left > 0:
		bad("status is refunded, and %s of its %s is left: a refunded credit note was used in full.", money(left),
			money(n.row.Total))
	case f.Status == models.CreditNoteApplied && n.applied == 0:
		bad("status is applied, and none of it was applied: a credit note all of which went back is refunded.")
	case f.Status == models.CreditNoteRefunded && n.refunds == 0:
		bad("status is refunded, and none of it went back: a credit note all of which was applied is applied.")
	}
}

// used says what used credit note n: its allocations, its refunds, or both.
func (n *creditNote) used() string {
	switch {
	case n.refunded == 0:
		return "its allocations use"
	case n.applied == 0:
		return "its refunds use"
	}
	return "its allocations and refunds use"
}

// writeCreditNotes writes the credit notes through tx: each one at a time,
// so that it is certain of its ID on every engine, then their taxes and
// what each invoice took of them together, read back by their credit
// notes.
func (w *work) writeCreditNotes(ctx context.Context, tx *gorm.DB) error {
	var taxed []models.CreditNoteTax
	var shares []models.CreditNoteAllocation
	for _, n := range w.creditNotes {
		n.row.CustomerID = n.customer.row.ID
		if n.invoice != nil {
			n.row.InvoiceID = &n.invoice.row.ID
		}
		if err := tx.WithContext(ctx).Create(&n.row).Error; err != nil {
			return fmt.Errorf("write credit note %s: %w", n.file.ID, err)
		}
		w.setID("credit_notes", n.file.ID, n.row.ID)
		w.noteRow("credit_notes", n.row.ID, n.file.ID)
		for _, t := range n.taxes {
			t.CreditNoteID = n.row.ID
			taxed = append(taxed, t)
		}
		for _, s := range n.shares {
			s.row.CreditNoteID, s.row.InvoiceID = n.row.ID, s.invoice.row.ID
			shares = append(shares, s.row)
		}
	}
	if err := writeChildren(ctx, tx, "the credit notes' taxes", taxed); err != nil {
		return err
	}
	if err := writeChildren(ctx, tx, "what the credit notes paid", shares); err != nil {
		return err
	}
	if err := w.readBack(ctx, tx, "credit_note_taxes", "credit_note_id", w.idsOf("credit_notes")); err != nil {
		return err
	}
	return w.readBack(ctx, tx, "credit_note_allocations", "credit_note_id", w.idsOf("credit_notes"))
}
