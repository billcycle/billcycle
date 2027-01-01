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

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
)

// refund is a refund of the file, checked, as it will be written: the
// row, the payment it gave back from, the credit note whose credit it gave
// back, nil for none, and what of it came off each invoice.
type refund struct {
	file    *importfile.Refund
	payment *payment
	note    *creditNote
	row     models.Refund
	offs    []refundOff
}

// refundOff is what of a refund came off one invoice.
type refundOff struct {
	invoice *invoice
	row     models.RefundAllocation
}

// checkRefunds works out each refund as it will be written, as giving one
// in BillCycle leaves it: what it took off each invoice its payment paid
// and off the account credit the payment left, or, for a credit note's
// credit, off the credit note; and what it gave back besides of the card
// fee the payment carried on top, which came off nothing; and notes what
// stops the import: an amount that is not above 0, but for a refund of the
// fee alone, a day before its payment came in, a reason that does not say
// what it gave back, and more than could go back, of either. A payment's
// refunds are checked in the file's order, each against what those before
// it left, which comes to the same as the sum of them would, as each only
// takes away. A lost dispute's money that came back takes nothing away
// (checkReversed).
func (w *work) checkRefunds() {
	for i := range w.file.Refunds {
		f := &w.file.Refunds[i]
		bad := func(format string, args ...any) { w.problem("refunds", f.At, f.ID, format, args...) }
		p := w.paymentByID[f.Payment]
		r := &refund{file: f, payment: p, row: models.Refund{
			Reason: f.Reason, Note: oneLine(f.Note), RefundedOn: f.RefundedOn, RefundedBy: w.user(f.RefundedBy).name,
			CreatedAt: instant(f.CreatedAt, w.now),
		}}
		amount, read := w.amount(bad, "amount", f.Amount, p.file.Currency)
		fee, feeRead := w.refundFee(r, bad)
		// A refund of the card fee alone gave back none of the payment's
		// own money.
		if read && (amount < 0 || amount == 0 && fee == 0) {
			bad("amount is %s: a refund is above 0.", f.Amount)
		}
		r.row.Amount, r.row.Fee = amount, fee
		if f.RefundedOn < p.file.ReceivedOn {
			bad("refunded_on is before %s's received_on: a payment is refunded once it came in.", p.file.ID)
		}
		switch {
		case f.CreditNote != "" && f.Reason != models.RefundCreditNote:
			bad("reason is %s, and a refund that names a credit note gave back its credit: its reason is "+
				"credit_note.", f.Reason)
		case f.CreditNote == "" && f.Reason == models.RefundCreditNote:
			bad("reason is credit_note, and credit_note is missing: a credit note's refund names it.")
		case f.Reason == models.RefundOther && r.row.Note == "":
			bad("note is missing: a refund for another reason says what it was.")
		}
		read = read && feeRead && amount >= 0 && amount+fee > 0 && p.read
		switch {
		case f.ReversedOn != "" || f.ReversedAt != "":
			w.checkReversed(r, read, bad)
		case f.CreditNote != "":
			w.checkNoteBack(r, read, bad)
		default:
			w.checkRefundOffs(r, read, bad)
		}
		// BillCycle keeps all that went back as the refund's amount, the
		// card fee in it, as the payment provider gave the two back
		// together; the checks above held what it gave of each to what
		// was left of it.
		r.row.Amount += r.row.Fee
		w.refunds = append(w.refunds, r)
	}
}

// refundFee is what refund r gave back of the card fee its payment carried
// on top, as the file gives it, 0 where it gives none; noting through bad a
// fee below 0, and one given back with a credit note's credit, which
// carries none. It reports whether the fee was read.
func (w *work) refundFee(r *refund, bad func(string, ...any)) (int64, bool) {
	f := r.file
	if f.Fee == "" {
		return 0, true
	}
	fee, read := w.amount(bad, "fee", f.Fee, r.payment.file.Currency)
	switch {
	case !read:
	case fee < 0:
		bad("fee is %s: what went back of a card fee is 0 or more.", f.Fee)
	case fee > 0 && f.CreditNote != "":
		bad("fee is %s, and a credit note's credit goes back with no card fee.", f.Fee)
	default:
		return fee, true
	}
	return 0, false
}

// checkReversed works out refund r, a lost dispute's money that came back,
// as BillCycle keeps one once the card holder's bank decided for the
// business after all: the refund stands as the loss made it, with the day
// the money came back and the moment that was recorded, the moment of the
// import when the file gives none; it comes off no invoice and takes
// nothing of the payment, as the money is its again. It notes through bad
// a day it came back without the day, a refund that was no dispute's
// loss, a day before the loss, allocations, and, its amounts read, more
// than the payment, or than the card fee it carried, which no dispute
// takes.
func (w *work) checkReversed(r *refund, read bool, bad func(string, ...any)) {
	f, p := r.file, r.payment
	switch {
	case f.ReversedOn == "":
		bad("reversed_at is given, and reversed_on is missing: a lost dispute's money that came back says the " +
			"day it did.")
	case f.Reason != models.RefundDisputeLost:
		bad("reversed_on is given, and reason is %s: only the money a lost dispute took comes back.", f.Reason)
	case f.ReversedOn < f.RefundedOn:
		bad("reversed_on is before refunded_on: a lost dispute's money comes back after it went.")
	case len(f.Allocations) > 0:
		bad("allocations are given, and a lost dispute's money that came back comes off no invoice.")
	case read && r.row.Amount > p.row.Amount:
		bad("amount is %s, more than %s's %s: a dispute takes no more than its payment.", f.Amount, p.file.ID,
			importfile.MoneyOf(p.row.Amount, p.file.Currency))
	case read && r.row.Fee > p.row.Fee:
		bad("fee is %s, more than %s's card fee of %s: a dispute takes no more than its payment.", f.Fee,
			p.file.ID, importfile.MoneyOf(p.row.Fee, p.file.Currency))
	}
	at := instant(f.ReversedAt, w.now)
	r.row.ReversedOn, r.row.ReversedAt = f.ReversedOn, &at
}

// checkRefundOffs works out refund r of its payment's own money: what came
// off each invoice the payment paid, which is owed that much again, and
// the rest, which came off the account credit the payment left; noting
// through bad an allocation to an invoice the payment did not pay, or of
// more than is left of what it paid it, allocations that come to more than
// r, more off the credit than is left of it, and more of the card fee
// than is left of that. What comes off an invoice comes off what the
// payment paid it as it came in first, then off the credit it applied, as
// BillCycle's refunds take it (payments' takeOff); the fee comes off
// nothing. read says r's amounts, and its payment's, were read.
func (w *work) checkRefundOffs(r *refund, read bool, bad func(string, ...any)) {
	f, p := r.file, r.payment
	money := func(x int64) importfile.Money { return importfile.MoneyOf(x, p.file.Currency) }
	var off int64
	for j, a := range f.Allocations {
		at := "allocations[" + strconv.Itoa(j+1) + "]"
		inv := w.invoiceByID[a.Invoice]
		amount, ok := w.amount(bad, at+".amount", a.Amount, p.file.Currency)
		if ok && amount <= 0 {
			bad("%s.amount is %s: an allocation is above 0.", at, a.Amount)
		}
		read = read && ok && amount > 0
		room := p.rooms[inv]
		switch {
		case room == nil:
			bad("%s is to %s, which %s did not pay: a refund comes off what its payment paid.", at, inv.name(),
				p.file.ID)
			read = false
		case read && amount > room.left:
			bad("%s.amount is %s, and %s of what %s paid %s is left to come off.", at, money(amount),
				money(room.left), p.file.ID, inv.name())
			read = false
		case read:
			credit := amount - min(amount, room.direct)
			room.left, room.direct = room.left-amount, max(room.direct-amount, 0)
			inv.paid, inv.credit, inv.refunded = inv.paid-amount, inv.credit-credit, inv.refunded+amount
			r.offs = append(r.offs, refundOff{invoice: inv, row: models.RefundAllocation{Amount: amount}})
			off += amount
		}
	}
	if !read {
		return
	}
	rest := r.row.Amount - off
	switch {
	case rest < 0:
		bad("its allocations come to %s, more than its amount of %s.", money(off), money(r.row.Amount))
	case off > p.toInvoices:
		// Only once a credit note's credit went back through the payment:
		// that came out of what it paid invoices, which then has less left
		// to come off them.
		bad("its allocations come to %s, and %s of what %s paid invoices is left to go back, as credit notes' "+
			"credit went back through it.", money(off), money(p.toInvoices), p.file.ID)
	case rest > p.row.Unapplied:
		bad("%s of it comes off no invoice, and %s of the credit %s left is left to give back.", money(rest),
			money(p.row.Unapplied), p.file.ID)
	case r.row.Fee > p.row.Fee-p.feeBack:
		bad("fee is %s, and %s of %s's card fee is left to go back.", money(r.row.Fee),
			money(p.row.Fee-p.feeBack), p.file.ID)
	default:
		p.row.Unapplied -= rest
		p.toInvoices -= off
		p.refunded += r.row.Amount
		p.feeBack += r.row.Fee
	}
}

// checkNoteBack works out refund r of a credit note's credit, which went
// back through its payment, as BillCycle gives one back
// (payments.RefundNote): it comes off no invoice, and the credit note
// holds that much less; noting through bad allocations, which it has none
// of, a credit note of another customer than the payment's, a day before
// the credit note was issued or after it was voided, more than is left of
// the credit note, and more than what the payment paid invoices that has
// not gone back, which is all a credit note's credit goes back through.
// Its note is the credit note's reason, when the file gives none, as
// BillCycle keeps it. read says r's amount, and its payment's, were read.
func (w *work) checkNoteBack(r *refund, read bool, bad func(string, ...any)) {
	f, p := r.file, r.payment
	n := w.creditNoteByID[f.CreditNote]
	r.note = n
	if r.row.Note == "" {
		r.row.Note = n.row.Reason
	}
	money := func(x int64) importfile.Money { return importfile.MoneyOf(x, p.file.Currency) }
	if len(f.Allocations) > 0 {
		bad("allocations are given, and a credit note's credit comes off no invoice as it goes back.")
	}
	if n.customer != p.customer {
		bad("credit_note is %s, a credit note of %s: its credit goes back through its own customer's payment.",
			n.file.Number, n.customer.row.Name)
	}
	switch {
	case f.RefundedOn < n.file.IssuedOn:
		bad("refunded_on is before %s's issued_on: a credit note's credit goes back once it is issued.", n.file.ID)
	case n.file.VoidedOn != "" && f.RefundedOn > n.file.VoidedOn:
		bad("refunded_on is after %s's voided_on: nothing of a credit note goes back once it is void.", n.file.ID)
	}
	n.refunds++
	if !read || !n.read {
		return
	}
	switch left := n.row.Total - n.applied - n.refunded; {
	case r.row.Amount > left:
		bad("amount is %s, and %s of %s is left to go back.", money(r.row.Amount), money(left), n.file.Number)
	case r.row.Amount > p.toInvoices:
		bad("amount is %s, and %s of what %s paid invoices is left to go back: a credit note's credit goes back "+
			"through what a payment paid.", money(r.row.Amount), money(p.toInvoices), p.file.ID)
	default:
		p.toInvoices -= r.row.Amount
		p.refunded += r.row.Amount
		n.refunded += r.row.Amount
	}
}

// checkRefunded notes each payment whose status disagrees with what its
// refunds gave back, once they are checked, as BillCycle marks a payment
// as it is refunded: one none of which went back succeeded, one some of
// which went back is part refunded, and one all of which went back, the
// card fee it carried on top too, is refunded. It keeps the status.
func (w *work) checkRefunded() {
	for _, p := range w.payments {
		f := p.file
		p.row.Status = f.Status
		if !p.read {
			continue
		}
		money := func(x int64) string { return string(importfile.MoneyOf(x, f.Currency)) }
		want, went := models.PaymentPartRefunded, "its refunds gave back "+money(p.refunded)+" of its "+
			money(p.row.Amount)
		fee := ""
		if p.row.Fee > 0 {
			went += " and " + money(p.feeBack) + " of its card fee of " + money(p.row.Fee)
			fee = " and its card fee"
		}
		switch {
		case p.refunded == 0 && p.feeBack == 0:
			want, went = models.PaymentSucceeded, "none of it went back"
		case p.refunded == p.row.Amount && p.feeBack == p.row.Fee:
			want, went = models.PaymentRefunded, "its refunds gave back all of its "+money(p.row.Amount)+fee
		}
		if f.Status != want {
			w.problem("payments", f.At, f.ID, "status is %s, and %s: it is %s.", f.Status, went, want)
		}
	}
}

// writeRefunds writes the refunds through tx: each one at a time, so that
// it is certain of its ID on every engine, then what they came off each
// invoice together, read back by their refunds.
func (w *work) writeRefunds(ctx context.Context, tx *gorm.DB) error {
	var offs []models.RefundAllocation
	for _, r := range w.refunds {
		r.row.PaymentID = r.payment.row.ID
		if r.note != nil {
			r.row.CreditNoteID = &r.note.row.ID
		}
		if err := tx.WithContext(ctx).Create(&r.row).Error; err != nil {
			return fmt.Errorf("write refund %s: %w", r.file.ID, err)
		}
		w.setID("refunds", r.file.ID, r.row.ID)
		w.noteRow("refunds", r.row.ID, r.file.ID)
		for _, o := range r.offs {
			o.row.RefundID, o.row.InvoiceID = r.row.ID, o.invoice.row.ID
			offs = append(offs, o.row)
		}
	}
	if err := writeChildren(ctx, tx, "what the refunds came off", offs); err != nil {
		return err
	}
	return w.readBack(ctx, tx, "refund_allocations", "refund_id", w.idsOf("refunds"))
}
