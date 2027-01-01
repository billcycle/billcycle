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

package invoices_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/testsupport"
)

// notesPaid is Harbor & Pine Dental's invoice INV-2026-0001, of 110000, paid
// 30000 by credit note CN-2026-0001, which that used up, and 2000 and then
// 3000 by CN-2026-0002, of 20000, voided since, which took back the 15000
// left of it.
func (w *world) notesPaid(t *testing.T) (models.Invoice, models.CreditNote, models.CreditNote) {
	t.Helper()
	harbor := w.customer(t, "Harbor & Pine Dental", "Portland", "ME")
	inv := w.kept(t, harbor, 1, "2026-10-01", "2026-10-31", 110000)
	pay := payments.New(w.db, w.rules, w.counters, payments.Receipts{},
		payments.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
	used := w.creditNote(t, harbor, "CN-2026-0001", 30000, today)
	if _, err := pay.ApplyCredit(t.Context(), sam, *inv.Number, 30000); err != nil {
		t.Fatal(err)
	}
	voided := w.creditNote(t, harbor, "CN-2026-0002", 20000, today)
	for _, amount := range []int64{2000, 3000} {
		if _, err := pay.ApplyCredit(t.Context(), sam, *inv.Number, amount); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.db.Model(&voided).Updates(map[string]any{
		"status": models.CreditNoteVoid, "unused": 0, "taken_back": 15000, "voided_on": today, "voided_at": w.clock,
		"voided_by": "Sam Ortiz",
	}).Error; err != nil {
		t.Fatal(err)
	}
	return inv, used, voided
}

// notesNow is the credit notes, their shares and the invoices as they
// stand, as a test compares them.
func (w *world) notesNow(t *testing.T) string {
	t.Helper()
	var (
		notes  []models.CreditNote
		shares []models.CreditNoteAllocation
		invs   []models.Invoice
		n      int64
	)
	for _, read := range []error{
		w.db.Order("id").Find(&notes).Error,
		w.db.Order("id").Find(&shares).Error,
		w.db.Order("id").Find(&invs).Error,
		w.db.Model(&models.Activity{}).Count(&n).Error,
	} {
		if read != nil {
			t.Fatal(read)
		}
	}
	return fmt.Sprintf("%s\n%s\n%s\n%d entries", said(t, notes), said(t, shares), said(t, invs), n)
}

// Voiding an invoice credit notes paid some of gives each its shares back,
// together: one that is not void holds them again, open, and a void one
// takes them back with the rest of it. The invoice is then paid nothing, and
// each credit note's trail says what it got back of which invoice.
func TestVoidingGivesTheCreditNotesTheirSharesBack(t *testing.T) {
	w := newWorld(t)
	inv, used, voided := w.notesPaid(t)

	w.clock = now.Add(time.Hour)
	s, err := w.svc.Void(t.Context(), sam, *inv.Number, "Billed twice.", *inv.Number)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Invoice; got.Status != models.InvoiceVoid || got.AmountPaid != 0 || got.AmountCredit != 0 ||
		got.PaidOn != "" || len(s.Payments) != 0 {
		t.Errorf("the invoice voided is %+v, paid by %+v", got, s.Payments)
	}
	var notes []models.CreditNote
	if err := w.db.Order("id").Find(&notes).Error; err != nil {
		t.Fatal(err)
	}
	if n := notes[0]; n.ID != used.ID || n.Status != models.CreditNoteOpen || n.Unused != 30000 || n.TakenBack != 0 ||
		!n.UpdatedAt.Equal(w.clock) {
		t.Errorf("the credit note it used up is %+v, want it open, holding its share again", n)
	}
	if n := notes[1]; n.ID != voided.ID || n.Status != models.CreditNoteVoid || n.Unused != 0 || n.TakenBack != 20000 {
		t.Errorf("the void credit note is %+v, want its shares taken back too", n)
	}
	var shares int64
	if err := w.db.Model(&models.CreditNoteAllocation{}).Count(&shares).Error; err != nil || shares != 0 {
		t.Errorf("%d shares are left, %v", shares, err)
	}
	var back []entry
	for _, e := range w.entries(t) {
		if e.Action == invoices.ActionNoteGivenBack {
			back = append(back, e)
		}
	}
	want := []string{
		fmt.Sprintf(`{"amount":30000,"currency":"USD","invoice":"INV-2026-0001","invoice_id":%d,"number":"CN-2026-0001",`+
			`"void":false}`, inv.ID),
		fmt.Sprintf(`{"amount":5000,"currency":"USD","invoice":"INV-2026-0001","invoice_id":%d,"number":"CN-2026-0002",`+
			`"void":true}`, inv.ID),
	}
	if len(back) != 2 || said(t, back[0].Details) != want[0] || said(t, back[1].Details) != want[1] ||
		back[0].Actor != "Sam Ortiz" {
		t.Errorf("the trail says %+v, want %v", back, want)
	}
	if last := w.last(t); last.Action != invoices.ActionVoided {
		t.Errorf("the last entry is %s, want the invoice voided", last.Action)
	}
}

// Money a payment paid, or credit a payment left, still stops an invoice
// being voided, however much of it credit notes paid, and says how much of
// it there is to refund first, changing nothing; and a database that fails
// as the shares go back leaves everything as it was.
func TestVoidingWhatCreditNotesPaidRefusedOrFailing(t *testing.T) {
	w := newWorld(t)
	inv, _, _ := w.notesPaid(t)
	harbor := w.customerOf(t, &invoices.Draft{Invoice: inv})
	w.pay(t, harbor, today, share(*inv.Number, 1000))
	before := w.notesNow(t)
	_, err := w.svc.Void(t.Context(), sam, *inv.Number, "Billed twice.", *inv.Number)
	if e, _ := refusal(t, err); e.Code != apierr.CodeConflict ||
		e.Message != "INV-2026-0001 has been paid $10.00, so it cannot be voided: refund the payment first." {
		t.Errorf("voiding it = %v", err)
	}
	if after := w.notesNow(t); after != before {
		t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
	}

	tests := []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"the shares", testsupport.Fault{Op: testsupport.Query, Table: "credit_note_allocations"},
			"read the credit notes that paid INV-2026-0001"},
		{"a credit note", testsupport.Fault{Op: testsupport.Query, Table: "credit_notes"},
			"find the credit notes that paid INV-2026-0001"},
		{"giving one back", testsupport.Fault{Op: testsupport.Update, Table: "credit_notes"},
			"give credit note CN-2026-0001 back its share of INV-2026-0001"},
		{"the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"},
			"record credit_notes.given_back"},
		{"taking them off", testsupport.Fault{Op: testsupport.Delete, Table: "credit_note_allocations"},
			"take the credit notes' shares off INV-2026-0001"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			inv, _, _ := w.notesPaid(t)
			before := w.notesNow(t)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				_, err := w.svc.Void(t.Context(), sam, *inv.Number, "Billed twice.", *inv.Number)
				if err == nil || !strings.Contains(err.Error(), tt.says) {
					t.Errorf("err = %v, want it to say %q", err, tt.says)
				}
			})
			if after := w.notesNow(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}
