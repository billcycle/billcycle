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

package creditnotes_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/creditnotes"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/testsupport"
)

// Voiding a credit note takes back what is left of it, once its number is
// typed, and what an invoice took of it before stays that invoice's. A void
// one is offered nothing to apply or refund, is not voided or sent again,
// and its history tells of it; and once the invoice is voided and gives its
// share back, the history still tells what that invoice took.
func TestVoidTakesBackWhatIsLeft(t *testing.T) {
	w := newWorld(t)
	summit := w.customer(t, "Summit Peak HOA")
	inv := w.invoice(t, summit, "INV-2026-0432", 30000, 0)
	n := w.issue(t, creditnotes.Input{Customer: summit.Slug, Reason: "Down a day", Amount: 20000})
	w.clock = now.Add(time.Minute)
	if _, err := w.pays.ApplyCredit(t.Context(), sam, *inv.Number, 5000); err != nil {
		t.Fatal(err)
	}

	w.clock = now.Add(time.Hour)
	_, err := w.svc.Void(t.Context(), sam, n.Note.Number, "CN-2026-0002")
	refused(t, err, 422, "confirm", "Type CN-2026-0001 to confirm.")
	o, err := w.svc.Void(t.Context(), sam, n.Note.Number, " CN-2026-0001 ")
	if err != nil {
		t.Fatal(err)
	}
	if got := o.Note; got.Status != models.CreditNoteVoid || got.Unused != 0 || got.TakenBack != 15000 ||
		got.VoidedOn != "2026-12-08" || got.VoidedBy != "Sam Ortiz" || got.VoidedAt == nil ||
		!got.VoidedAt.Equal(w.clock) || !got.UpdatedAt.Equal(w.clock) {
		t.Fatalf("voided, the credit note is %+v", got)
	}
	if o.Back != nil || o.UseOn != nil || o.Next != nil || len(o.Applied) != 1 || o.Applied[0].Amount != 5000 {
		t.Errorf("voided, it offers back %+v, use on %v, next %+v, and was applied %+v", o.Back, o.UseOn, o.Next,
			o.Applied)
	}
	if got := w.reread(t, inv); got.AmountPaid != 5000 {
		t.Errorf("the invoice it paid has %d paid, want its share kept", got.AmountPaid)
	}
	trail := w.trail(t, creditnotes.ActionVoided)
	want := map[string]any{"number": "CN-2026-0001", "customer": "Summit Peak HOA", "amount": 15000.0, "currency": "USD"}
	if len(trail) != 1 || fmt.Sprint(trail[0]) != fmt.Sprint(want) {
		t.Errorf("the trail says %v, want %v", trail, want)
	}
	if len(o.History) != 3 || o.History[0].Action != creditnotes.ActionVoided ||
		o.History[1].Action != payments.ActionCreditApplied || o.History[2].Action != creditnotes.ActionIssued {
		t.Errorf("the history is %+v, want voided, applied and issued", o.History)
	}
	// Issued counts what it credited that voiding did not take back.
	f, err := w.svc.Figures(t.Context())
	if err != nil || f.Issued.Count != 1 || f.Issued.Amounts[0].Amount != 5000 {
		t.Errorf("the figures are %+v, %v, want 5000 issued", f, err)
	}
	_, err = w.svc.Void(t.Context(), sam, n.Note.Number, n.Note.Number)
	refused(t, err, 409, "", "CN-2026-0001 was voided already.")
	_, err = w.svc.SendAgain(t.Context(), sam, n.Note.Number)
	refused(t, err, 409, "", "CN-2026-0001 is void, so it is not sent again.")

	// The invoice voided gives its share back, which voiding takes too.
	w.clock = now.Add(2 * time.Hour)
	if err := w.db.Where("invoice_id = ?", inv.ID).Delete(&models.CreditNoteAllocation{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&models.CreditNote{}).Where("id = ?", n.Note.ID).Update("taken_back", 20000).Error; err != nil {
		t.Fatal(err)
	}
	if err := audit.Record(t.Context(), w.db, w.clock, audit.Event{
		Actor: sam, Action: invoices.ActionNoteGivenBack, About: audit.CreditNote(n.Note.ID, summit.ID),
		Details: map[string]any{"number": n.Note.Number, "invoice": *inv.Number, "invoice_id": inv.ID, "amount": 5000,
			"currency": "USD", "void": true},
	}); err != nil {
		t.Fatal(err)
	}
	o, err = w.svc.One(t.Context(), n.Note.Number)
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Applied) != 0 || len(o.History) != 4 || o.History[0].Action != invoices.ActionNoteGivenBack ||
		o.History[2].Action != payments.ActionCreditApplied {
		t.Errorf("given back, it was applied %+v, and its history is %+v", o.Applied, o.History)
	}
	if f, err := w.svc.Figures(t.Context()); err != nil || f.Issued.Count != 0 || f.Issued.Amounts[0].Amount != 0 {
		t.Errorf("the figures are %+v, %v, want nothing issued", f, err)
	}
}

// What has nothing left is not voided: a credit note used up, or refunded;
// nor is one nobody has.
func TestVoidRefuses(t *testing.T) {
	w := newWorld(t)
	willow := w.customer(t, "Willow Creek Vineyard")
	w.invoice(t, willow, "INV-2026-0401", 50000, 0)
	w.invoice(t, willow, "INV-2026-0402", 30000, 0)
	w.paid(t, willow, "INV-2026-0401", "2026-12-01", 50000)
	applied := w.issue(t, creditnotes.Input{
		Customer: willow.Slug, Invoice: "INV-2026-0402", Reason: "Late", Amount: 1000, Apply: true,
	})
	refunded := w.issue(t, creditnotes.Input{Customer: willow.Slug, Reason: "Later", Amount: 1000, Refund: true})
	tests := []struct {
		name, number string
		status       int
		says         string
	}{
		{"used up", applied.Note.Number, 409, "Nothing is left of " + applied.Note.Number + " to void."},
		{"refunded", refunded.Note.Number, 409, "Nothing is left of " + refunded.Note.Number + " to void."},
		{"nobody's", "CN-1999-0001", 404, `There is no credit note "CN-1999-0001".`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := w.svc.Void(t.Context(), sam, tt.number, tt.number)
			refused(t, err, tt.status, "", tt.says)
		})
	}
}

// A void the database fails to make, or a page that fails to read what an
// invoice voided gave back, is refused as the server's fault, leaving
// nothing written.
func TestVoidWhenTheDatabaseFails(t *testing.T) {
	type do func(w *world) error
	void := func(w *world) error {
		_, err := w.svc.Void(t.Context(), sam, "CN-2026-0001", "CN-2026-0001")
		return err
	}
	one := func(w *world) error {
		_, err := w.svc.One(t.Context(), "CN-2026-0001")
		return err
	}
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    do
		says  string
	}{
		{"the credit note", q("credit_notes", 0), void, "find credit note CN-2026-0001"},
		{"its customer", q("customers", 0), void, "find credit note CN-2026-0001's customer"},
		{"voiding it", testsupport.Fault{Op: testsupport.Update, Table: "credit_notes"}, void,
			"void credit note CN-2026-0001"},
		{"the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, void, "record credit_notes.voided"},
		{"the invoices it paid", q("credit_note_allocations", 1), one, "find the invoices credit note CN-2026-0001 paid"},
		{"what they took", q("activity", 2), one, "read what invoices took of credit note CN-2026-0001"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			summit := w.customer(t, "Summit Peak HOA")
			w.invoice(t, summit, "INV-2026-0432", 30000, 0)
			w.issue(t, creditnotes.Input{Customer: summit.Slug, Reason: "Down a day", Amount: 20000})
			if _, err := w.pays.ApplyCredit(t.Context(), sam, "INV-2026-0432", 5000); err != nil {
				t.Fatal(err)
			}
			before := w.notes(t)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(w)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.notes(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// notes are the credit notes as they stand, and how many entries the trail
// has, as a test compares them.
func (w *world) notes(t *testing.T) string {
	t.Helper()
	var ns []models.CreditNote
	var entries int64
	if err := w.db.Order("id").Find(&ns).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&models.Activity{}).Count(&entries).Error; err != nil {
		t.Fatal(err)
	}
	out := fmt.Sprintf("%d entries", entries)
	for _, n := range ns {
		out += fmt.Sprintf("\n%s %s %d %d %q", n.Number, n.Status, n.Unused, n.TakenBack, n.VoidedOn)
	}
	return out
}
