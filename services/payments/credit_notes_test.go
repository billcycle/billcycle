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

package payments_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/testsupport"
)

// note keeps a credit note of total to c, issued on day at the moment at and
// holding all of it, as one is issued.
func (w *world) note(t *testing.T, c models.Customer, number string, total int64, day string, at time.Time,
) models.CreditNote {
	t.Helper()
	n := models.CreditNote{
		CustomerID: c.ID, Number: number, Status: models.CreditNoteOpen, Reason: "Website down, " + number,
		IssuedOn: day, Currency: c.Currency, Amount: total, Total: total, Unused: total, IssuedBy: "Sam Ortiz",
		IssuedAt: at, UpdatedAt: at,
	}
	if err := w.db.Create(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// noteNow is the credit note with id as it stands.
func (w *world) noteNow(t *testing.T, id uint64) models.CreditNote {
	t.Helper()
	var n models.CreditNote
	if err := w.db.Take(&n, id).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// noteShares are the shares of credit notes inv was paid with, the first
// first.
func (w *world) noteShares(t *testing.T, inv models.Invoice) []models.CreditNoteAllocation {
	t.Helper()
	var out []models.CreditNoteAllocation
	if err := w.db.Where("invoice_id = ?", inv.ID).Order("id").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// saidJSON is the newest entry's details, as JSON.
func (w *world) saidJSON(t *testing.T) string {
	t.Helper()
	_, details := w.lastSaid(t)
	b, err := json.Marshal(details)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// What of a credit note no invoice has taken is the customer's account
// credit, as what a payment left over is, while the credit note is open and
// in the currency they are billed in. It is spent with the payments' credit,
// the oldest first, whatever it came from: by the day it came to be, and on
// one day by the moment, a payment before a credit note of the same moment.
// A credit note's share of an invoice is a share of its own, and one that
// gives all it holds is applied; the trail names each credit note it came
// from as one.
func TestCreditNotesAreAccountCredit(t *testing.T) {
	w := newWorld(t)
	c := w.copperline(t)
	paid := w.credited(t, c, 5000, "2026-12-01")
	oldest := w.note(t, c, "CN-2026-0001", 3000, "2026-11-20", now.Add(-500*time.Hour))
	sameDay := w.note(t, c, "CN-2026-0002", 2000, "2026-12-01", now.Add(time.Minute))
	// Neither a credit note used up, one in another currency, nor another
	// customer's is this customer's credit to spend.
	used := w.note(t, c, "CN-2026-0003", 1000, "2026-11-01", now)
	euros := w.note(t, c, "CN-2026-0004", 1000, "2026-11-01", now)
	for id, change := range map[uint64]map[string]any{
		used.ID:  {"unused": 0, "status": models.CreditNoteApplied},
		euros.ID: {"currency": "EUR"},
	} {
		if err := w.db.Model(&models.CreditNote{}).Where("id = ?", id).Updates(change).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := w.db.Create(&models.CreditNoteAllocation{
		CreditNoteID: used.ID, InvoiceID: w.invoice(t, c, "INV-2026-0300", 1000, "2026-11-30").ID, Amount: 1000,
		AppliedOn: "2026-11-01", AppliedAt: now, AppliedBy: "Sam Ortiz",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&models.Invoice{}).Where("number = ?", "INV-2026-0300").Updates(map[string]any{
		"amount_paid": 1000, "amount_credit": 1000, "status": models.InvoicePaid, "paid_on": "2026-11-01",
	}).Error; err != nil {
		t.Fatal(err)
	}
	w.note(t, w.customer(t, "Harbor Supply", "USD"), "CN-2026-0005", 4000, "2026-11-01", now)
	inv := w.invoice(t, c, "INV-2026-0410", 10000, "2026-12-20")

	credit, err := w.svc.CreditOf(t.Context(), c)
	if err != nil || credit.Amount != 10000 || len(credit.On) != 1 || credit.On[0].ID != paid.ID ||
		len(credit.Notes) != 2 || credit.Notes[0].ID != oldest.ID || credit.Notes[1].ID != sameDay.ID {
		t.Fatalf("credit = %+v, %v", credit, err)
	}
	var order []string
	for _, h := range credit.Held() {
		order = append(order, h.Number())
	}
	if strings.Join(order, " ") != "CN-2026-0001 PAY-2026-0001 CN-2026-0002" {
		t.Errorf("held in the order %v", order)
	}

	w.clock = now.Add(24 * time.Hour)
	got := w.applied(t, "INV-2026-0410", 6000)
	if got.AmountPaid != 6000 || got.AmountCredit != 6000 || got.Status != models.InvoiceDue {
		t.Errorf("the invoice after = %+v", got)
	}
	shares := w.noteShares(t, inv)
	if len(shares) != 1 || shares[0].CreditNoteID != oldest.ID || shares[0].Amount != 3000 ||
		shares[0].AppliedOn != "2026-12-09" || !shares[0].AppliedAt.Equal(w.clock) || shares[0].AppliedBy != "Sam Ortiz" {
		t.Errorf("the credit notes' shares = %+v", shares)
	}
	if n := w.noteNow(t, oldest.ID); n.Unused != 0 || n.Status != models.CreditNoteApplied || !n.UpdatedAt.Equal(w.clock) {
		t.Errorf("the credit note used up = %+v", n)
	}
	if p := w.payment(t, paid.ID); p.Unapplied != 2000 {
		t.Errorf("the payment holds %d", p.Unapplied)
	}
	want := `{"amount":6000,"currency":"USD","customer":"Copperline Logistics","from":[` +
		`{"amount":3000,"credit_note":true,"number":"CN-2026-0001"},{"amount":3000,"number":"PAY-2026-0001"}],` +
		`"how":"staff","left":4000,"number":"INV-2026-0410","paid":false}`
	if got := w.saidJSON(t); got != want {
		t.Errorf("the trail's details = %s,\nwant %s", got, want)
	}

	// The rest pays it on the day it is applied, from the payment and then
	// the credit note of the same day.
	w.clock = now.Add(48 * time.Hour)
	if got := w.applied(t, "INV-2026-0410", 4000); got.Status != models.InvoicePaid || got.PaidOn != "2026-12-10" ||
		got.AmountCredit != 10000 {
		t.Errorf("the invoice paid = %+v", got)
	}
	if n := w.noteNow(t, sameDay.ID); n.Unused != 0 || n.Status != models.CreditNoteApplied {
		t.Errorf("the second credit note = %+v", n)
	}
	if credit, _ := w.svc.CreditOf(t.Context(), c); credit.Amount != 0 || len(credit.Notes) != 0 {
		t.Errorf("credit left = %+v", credit)
	}
}

// An invoice credit notes alone paid is paid on the day the last of their
// credit was applied, as no payment's money came in for it; one a credit
// note paid the last of is paid on that day, though a payment came in days
// before.
func TestCreditNotesPayInvoicesInFull(t *testing.T) {
	w := newWorld(t)
	c := w.copperline(t)
	w.note(t, c, "CN-2026-0001", 4000, "2026-12-01", now)
	w.invoice(t, c, "INV-2026-0410", 3000, "2026-12-20")
	w.clock = now.Add(24 * time.Hour)
	if got := w.applied(t, "INV-2026-0410", 3000); got.Status != models.InvoicePaid || got.PaidOn != "2026-12-09" {
		t.Errorf("the invoice the credit note paid = %+v", got)
	}

	part := w.invoice(t, c, "INV-2026-0411", 5000, "2026-12-20")
	w.record(t, check(c, part, 4000))
	w.clock = now.Add(72 * time.Hour)
	if got := w.applied(t, "INV-2026-0411", 1000); got.Status != models.InvoicePaid || got.PaidOn != "2026-12-11" {
		t.Errorf("the invoice paid last by the credit note = %+v", got)
	}
}

// A credit note issued for an invoice and applied as it is issued gives the
// invoice all it credits, from it alone, whatever older credit the customer
// has, which stays for their next invoice; the trail says it came off as the
// credit note was issued, and what credit is left.
func TestApplyingACreditNoteAsItIsIssued(t *testing.T) {
	w := newWorld(t)
	c := w.copperline(t)
	older := w.credited(t, c, 5000, "2026-12-01")
	inv := w.invoice(t, c, "INV-2026-0410", 10000, "2026-12-20")
	n := w.note(t, c, "CN-2026-0007", 3000, "2026-12-08", now)

	if err := db.WithTx(t.Context(), w.db, db.DefaultRetries, func(tx *gorm.DB) error {
		return w.svc.ApplyNote(t.Context(), tx, sam, inv, c, n)
	}); err != nil {
		t.Fatal(err)
	}
	if got := w.reread(t, inv); got.AmountPaid != 3000 || got.AmountCredit != 3000 || got.Status != models.InvoiceDue {
		t.Errorf("the invoice = %+v", got)
	}
	if shares := w.noteShares(t, inv); len(shares) != 1 || shares[0].CreditNoteID != n.ID || shares[0].Amount != 3000 {
		t.Errorf("shares = %+v", shares)
	}
	if p := w.payment(t, older.ID); p.Unapplied != 5000 {
		t.Errorf("the older credit was spent: %+v", p)
	}
	want := `{"amount":3000,"currency":"USD","customer":"Copperline Logistics","from":[` +
		`{"amount":3000,"credit_note":true,"number":"CN-2026-0007"}],"how":"issued","left":5000,` +
		`"number":"INV-2026-0410","paid":false}`
	if got := w.saidJSON(t); got != want {
		t.Errorf("the trail's details = %s,\nwant %s", got, want)
	}
}

// A credit note is applied as it is issued only to an invoice still owed, in
// its currency, and no more than can be paid of it now; anything else is
// refused, and changes nothing.
func TestApplyingACreditNoteAsItIsIssuedRefuses(t *testing.T) {
	w := newWorld(t)
	c := w.copperline(t)
	paid := w.invoice(t, c, "INV-2026-0411", 3000, "2026-12-20")
	w.record(t, check(c, paid, 3000))
	paid = w.reread(t, paid)
	small := w.invoice(t, c, "INV-2026-0412", 2000, "2026-12-20")
	clearing := w.invoice(t, c, "INV-2026-0413", 6000, "2026-12-20")
	euros := w.invoice(t, c, "INV-2026-0414", 9000, "2026-12-20")
	for id, change := range map[uint64]map[string]any{
		clearing.ID: {"amount_clearing": 4000}, euros.ID: {"currency": "EUR"},
	} {
		if err := w.db.Model(&models.Invoice{}).Where("id = ?", id).Updates(change).Error; err != nil {
			t.Fatal(err)
		}
	}
	clearing, euros = w.reread(t, clearing), w.reread(t, euros)
	n := w.note(t, c, "CN-2026-0007", 3000, "2026-12-08", now)

	tests := []struct {
		name  string
		inv   models.Invoice
		code  apierr.Code
		field string
		says  string
	}{
		{"a paid invoice", paid, apierr.CodeConflict, "", "INV-2026-0411 is not owed, so no credit can be applied to it."},
		{"an invoice in another currency", euros, apierr.CodeConflict, "",
			"INV-2026-0414 is in EUR and the credit note in USD, so it cannot be applied to it."},
		{"more than the invoice is owed", small, apierr.CodeValidation, "amount",
			"INV-2026-0412 is owed $20.00, so no more than that can be applied."},
		{"more than is left while a bank payment clears", clearing, apierr.CodeValidation, "amount",
			"INV-2026-0413 is owed $60.00, and a bank payment of $40.00 towards it is clearing, so no more than " +
				"$20.00 can be applied."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := w.snapshot(t)
			err := db.WithTx(t.Context(), w.db, db.DefaultRetries, func(tx *gorm.DB) error {
				return w.svc.ApplyNote(t.Context(), tx, sam, tt.inv, c, n)
			})
			e, field := refusal(t, err)
			if e.Code != tt.code || field != tt.field || e.Message != tt.says {
				t.Errorf("refused %s %q (%s)", e.Code, e.Message, field)
			}
			if after := w.snapshot(t); after != before {
				t.Error("a refusal changed something")
			}
		})
	}
}

// The customer's contact uses a credit note's credit from the portal as they
// use a payment's.
func TestCustomersUseCreditNotes(t *testing.T) {
	w := newWorld(t)
	c := w.copperline(t)
	n := w.note(t, c, "CN-2026-0007", 15000, "2026-12-02", now)
	inv := w.invoice(t, c, "INV-2026-0432", 12000, "2026-12-16")
	got, used, err := w.svc.UseCredit(t.Context(), audit.Contact(c), c, "INV-2026-0432")
	if err != nil || used != 12000 || got.Status != models.InvoicePaid || got.AmountCredit != 12000 {
		t.Fatalf("used %d: %+v, %v", used, got, err)
	}
	if left := w.noteNow(t, n.ID); left.Unused != 3000 || left.Status != models.CreditNoteOpen {
		t.Errorf("the credit note after = %+v", left)
	}
	if shares := w.noteShares(t, inv); len(shares) != 1 || shares[0].AppliedBy != "Ines Duarte" {
		t.Errorf("shares = %+v", shares)
	}
}

// A payment's receipt says what was left to pay of each invoice once it was
// paid, counting what credit notes applied before it had paid, and not what
// one applied after it did.
func TestReceiptsCountCreditNotesAppliedBefore(t *testing.T) {
	w := newWorld(t)
	c := w.copperline(t)
	w.note(t, c, "CN-2026-0001", 1000, "2026-12-01", now)
	inv := w.invoice(t, c, "INV-2026-0410", 10000, "2026-12-20")
	w.applied(t, "INV-2026-0410", 1000)
	w.clock = now.Add(time.Hour)
	f := w.record(t, check(c, inv, 4000))
	w.note(t, c, "CN-2026-0002", 2000, "2026-12-08", w.clock)
	w.clock = now.Add(2 * time.Hour)
	w.applied(t, "INV-2026-0410", 2000)

	if _, err := w.svc.Receipt(t.Context(), f.Payment.Number); err != nil {
		t.Fatal(err)
	}
	r := w.paper.drawn[len(w.paper.drawn)-1]
	if len(r.Lines) != 1 || r.Lines[0].Paid != 4000 || r.Lines[0].Left != 5000 {
		t.Errorf("the receipt's lines = %+v", r.Lines)
	}
}

// Each statement reading or spending a credit note's credit sends, failed in
// turn, is an error that says what was being done, never the client's
// fault, and leaves everything as it was.
func TestEveryStatementSpendingCreditNotesFailsChangesNothing(t *testing.T) {
	// do is what is done in the world, whose customer, invoice and credit
	// note are given.
	type do func(w *world, c models.Customer, inv models.Invoice, n models.CreditNote) error
	var apply do = func(w *world, _ models.Customer, _ models.Invoice, _ models.CreditNote) error {
		_, err := w.svc.ApplyCredit(t.Context(), sam, "INV-2026-0410", 3000)
		return err
	}
	var issue do = func(w *world, c models.Customer, inv models.Invoice, n models.CreditNote) error {
		return db.WithTx(t.Context(), w.db, db.DefaultRetries, func(tx *gorm.DB) error {
			return w.svc.ApplyNote(t.Context(), tx, sam, inv, c, n)
		})
	}
	var receipt do = func(w *world, _ models.Customer, _ models.Invoice, _ models.CreditNote) error {
		_, err := w.svc.Receipt(t.Context(), "PAY-2026-0001")
		return err
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    do
		says  string
	}{
		{"the credit notes", testsupport.Fault{Op: testsupport.Query, Table: "credit_notes"}, apply,
			"find Copperline Logistics's credit notes"},
		{"the credit notes, as one is issued", testsupport.Fault{Op: testsupport.Query, Table: "credit_notes"}, issue,
			"find Copperline Logistics's credit notes"},
		{"the share", testsupport.Fault{Op: testsupport.Create, Table: "credit_note_allocations"}, apply,
			"record the credit CN-2026-0001 applied"},
		{"spending it", testsupport.Fault{Op: testsupport.Update, Table: "credit_notes"}, apply,
			"spend the credit CN-2026-0001 holds"},
		{"the day it was paid", testsupport.Fault{Op: testsupport.Row, Table: "credit_note_allocations"}, apply,
			"find the day credit notes paid INV-2026-0410"},
		{"what the receipt's invoice had been paid", testsupport.Fault{Op: testsupport.Query,
			Table: "credit_note_allocations"}, receipt, "find what credit notes had paid of the invoices"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.copperline(t)
			n := w.note(t, c, "CN-2026-0001", 3000, "2026-12-01", now)
			inv := w.invoice(t, c, "INV-2026-0410", 3000, "2026-12-20")
			w.record(t, check(c, w.invoice(t, c, "INV-2026-0411", 3000, "2026-12-20"), 1000))
			before := w.snapshot(t)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(w, c, inv, n)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.snapshot(t); after != before {
				t.Error("a failed statement left something changed")
			}
		})
	}
}
