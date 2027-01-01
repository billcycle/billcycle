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
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
)

// A check given back in full leaves its payment refunded and the invoice it
// paid due again for all of it, with no day it was paid; the refund says
// who gave it back, on which day, and why, and the trail says so too.
func TestRefundingAllOfAPayment(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Copperline Logistics", "USD")
	inv := w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")
	w.record(t, check(c, inv, 147500))

	f, err := w.svc.Refund(t.Context(), sam, " PAY-2026-0001 ", payments.RefundInput{
		Amount: 147500, Reason: models.RefundBilledByMistake, Note: "  Sent  to the wrong   office ",
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.Payment.Status != models.PaymentRefunded || !f.Payment.UpdatedAt.Equal(now) || f.Refunded() != 147500 {
		t.Errorf("payment = %+v, %d refunded", f.Payment, f.Refunded())
	}
	if len(f.Refunds) != 1 {
		t.Fatalf("refunds = %+v", f.Refunds)
	}
	r := f.Refunds[0]
	if r.Refund.Amount != 147500 || r.Refund.Reason != models.RefundBilledByMistake ||
		r.Refund.Note != "Sent to the wrong office" || r.Refund.RefundedOn != "2026-12-08" ||
		r.Refund.RefundedBy != "Sam Ortiz" || r.Refund.PaymentID != f.Payment.ID || !r.Refund.CreatedAt.Equal(now) {
		t.Errorf("refund = %+v", r.Refund)
	}
	if len(r.Off) != 1 || *r.Off[0].Invoice.Number != "INV-2026-0358" || r.Off[0].Amount != 147500 {
		t.Errorf("came off %+v", r.Off)
	}
	if got := w.reread(t, inv); got.Status != models.InvoiceDue || got.AmountPaid != 0 || got.PaidOn != "" ||
		got.Balance() != 147500 || !got.UpdatedAt.Equal(now) {
		t.Errorf("the invoice = %+v", got)
	}

	if len(f.Trail) != 2 || f.Trail[0].Action != payments.ActionRefunded || f.Trail[0].ActorName != "Sam Ortiz" ||
		f.Trail[0].SubjectKind != models.SubjectPayment || *f.Trail[0].SubjectID != f.Payment.ID ||
		*f.Trail[0].CustomerID != c.ID {
		t.Fatalf("trail = %+v", f.Trail)
	}
	var details map[string]any
	if err := json.Unmarshal([]byte(f.Trail[0].Details), &details); err != nil {
		t.Fatal(err)
	}
	want := `{"amount":147500,"currency":"USD","customer":"Copperline Logistics","fee":0,` +
		`"invoices":[{"amount":147500,"due":true,"number":"INV-2026-0358"}],"note":"Sent to the wrong office",` +
		`"number":"PAY-2026-0001","reason":"billed_by_mistake"}`
	if got, _ := json.Marshal(details); string(got) != want {
		t.Errorf("details = %s\nwant      %s", got, want)
	}

	// Read again, the payment is as the refund answered it.
	got, err := w.svc.Get(t.Context(), "PAY-2026-0001")
	if err != nil || got.Refunded() != 147500 || len(got.Refunds) != 1 || len(got.Refunds[0].Off) != 1 {
		t.Errorf("Get = %+v, %v", got, err)
	}

	// Nothing is left to give back.
	_, err = w.svc.Refund(t.Context(), sam, "PAY-2026-0001", payments.RefundInput{
		Amount: 100, Reason: models.RefundCustomerAsked,
	})
	if e, _ := refusal(t, err); e.Code != apierr.CodeConflict ||
		e.Message != "PAY-2026-0001 has been refunded in full already." {
		t.Errorf("refunding it again = %v", err)
	}
}

// Part of a payment shared between invoices comes off the last it paid
// first, unless it is asked for from an invoice, which it then comes off
// first; each comes off an invoice no more than the payment paid it. An
// invoice that was paid is due again; one part paid stays due, owed more.
func TestRefundingPartOfAPaymentSharedBetweenInvoices(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Copperline Logistics", "USD")
	late := w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")
	soon := w.invoice(t, c, "INV-2026-0402", 145000, "2026-12-15")
	w.record(t, payments.Input{
		Customer: c.Slug, Amount: 200000, ReceivedOn: "2026-12-06", Method: models.MethodCheck, Reference: "10482",
		Invoices: []payments.Apply{{Number: "INV-2026-0358", Amount: 147500}, {Number: "INV-2026-0402", Amount: 52500}},
	})

	// $600 back: all $525 it paid of the second, then $75 of the first.
	f, err := w.svc.Refund(t.Context(), sam, "PAY-2026-0001", payments.RefundInput{
		Amount: 60000, Reason: models.RefundNotDelivered,
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.Payment.Status != models.PaymentPartRefunded || f.Refunded() != 60000 {
		t.Errorf("payment = %s, %d refunded", f.Payment.Status, f.Refunded())
	}
	off := f.Refunds[0].Off
	if len(off) != 2 || *off[0].Invoice.Number != "INV-2026-0402" || off[0].Amount != 52500 ||
		*off[1].Invoice.Number != "INV-2026-0358" || off[1].Amount != 7500 {
		t.Errorf("came off %+v", off)
	}
	if got := w.reread(t, late); got.Status != models.InvoiceDue || got.AmountPaid != 140000 || got.PaidOn != "" {
		t.Errorf("the invoice it paid = %+v", got)
	}
	if got := w.reread(t, soon); got.Status != models.InvoiceDue || got.AmountPaid != 0 {
		t.Errorf("the invoice it part paid = %+v", got)
	}

	// $100 asked for from the first comes off it.
	f, err = w.svc.Refund(t.Context(), sam, "PAY-2026-0001", payments.RefundInput{
		Amount: 10000, Reason: models.RefundOther, Note: "Goodwill", Invoice: " INV-2026-0358 ",
	})
	if err != nil {
		t.Fatal(err)
	}
	if off := f.Refunds[1].Off; len(off) != 1 || *off[0].Invoice.Number != "INV-2026-0358" || off[0].Amount != 10000 {
		t.Errorf("came off %+v", off)
	}
	// Asked for from the second, which has nothing of it left, it comes off
	// the first.
	f, err = w.svc.Refund(t.Context(), sam, "PAY-2026-0001", payments.RefundInput{
		Amount: 130000, Reason: models.RefundCustomerAsked, Invoice: "INV-2026-0402",
	})
	if err != nil {
		t.Fatal(err)
	}
	if off := f.Refunds[2].Off; len(off) != 1 || *off[0].Invoice.Number != "INV-2026-0358" || off[0].Amount != 130000 {
		t.Errorf("came off %+v", off)
	}
	if f.Payment.Status != models.PaymentRefunded || f.Refunded() != 200000 || len(f.Refunds) != 3 {
		t.Errorf("payment = %s, %d refunded in %d", f.Payment.Status, f.Refunded(), len(f.Refunds))
	}
	if got := w.reread(t, late); got.AmountPaid != 0 || got.Balance() != 147500 {
		t.Errorf("the first, at the end = %+v", got)
	}
}

// What cannot be given back is refused, saying why, and nothing changes.
func TestRefundingRefuses(t *testing.T) {
	tests := []struct {
		name   string
		number string
		in     payments.RefundInput
		// status is the payment's, before the refund is asked for.
		status string
		code   apierr.Code
		field  string
		says   string
	}{
		{"nothing", "PAY-2026-0001", payments.RefundInput{Reason: models.RefundCustomerAsked}, "",
			apierr.CodeValidation, "amount", "Type how much goes back."},
		{"too much to be a payment", "PAY-2026-0001",
			payments.RefundInput{Amount: 1 << 50, Reason: models.RefundCustomerAsked}, "",
			apierr.CodeValidation, "amount", "That is more than a payment can be."},
		{"more than it paid", "PAY-2026-0001", payments.RefundInput{Amount: 5001, Reason: models.RefundCustomerAsked}, "",
			apierr.CodeValidation, "amount", "No more than $50.00 of PAY-2026-0001 can go back."},
		{"no reason", "PAY-2026-0001", payments.RefundInput{Amount: 100}, "",
			apierr.CodeValidation, "reason", "Choose why it goes back."},
		{"a reason there is not", "PAY-2026-0001", payments.RefundInput{Amount: 100, Reason: "whim"}, "",
			apierr.CodeValidation, "reason", "Choose why it goes back."},
		{"other, unsaid", "PAY-2026-0001", payments.RefundInput{Amount: 100, Reason: models.RefundOther, Note: "  "}, "",
			apierr.CodeValidation, "note", "Say why it goes back."},
		{"a note too long", "PAY-2026-0001",
			payments.RefundInput{Amount: 100, Reason: models.RefundOther, Note: strings.Repeat("x", 1001)}, "",
			apierr.CodeValidation, "note", "That is too long: 1000 characters at most."},
		{"a note that is not text", "PAY-2026-0001",
			payments.RefundInput{Amount: 100, Reason: models.RefundOther, Note: "\xff"}, "",
			apierr.CodeValidation, "note", "That is not text."},
		{"an invoice it did not pay", "PAY-2026-0001",
			payments.RefundInput{Amount: 100, Reason: models.RefundCustomerAsked, Invoice: "INV-2026-0999"}, "",
			apierr.CodeValidation, "invoice", "PAY-2026-0001 paid nothing towards INV-2026-0999."},
		{"a payment there is not", "PAY-2026-0099",
			payments.RefundInput{Amount: 100, Reason: models.RefundCustomerAsked}, "",
			apierr.CodeNotFound, "", "There is no payment PAY-2026-0099."},
		{"one still clearing", "PAY-2026-0001",
			payments.RefundInput{Amount: 100, Reason: models.RefundCustomerAsked}, models.PaymentPending,
			apierr.CodeConflict, "", "PAY-2026-0001 has not cleared yet: it can be refunded once it has."},
		{"one that failed", "PAY-2026-0001",
			payments.RefundInput{Amount: 100, Reason: models.RefundCustomerAsked}, models.PaymentFailed,
			apierr.CodeConflict, "", "PAY-2026-0001 failed, so no money came in to give back."},
		{"one disputed", "PAY-2026-0001",
			payments.RefundInput{Amount: 100, Reason: models.RefundCustomerAsked}, models.PaymentDisputed,
			apierr.CodeConflict, "", "PAY-2026-0001 is disputed: answer the dispute at the payment provider, which " +
				"holds the money until the card's bank decides."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Copperline Logistics", "USD")
			inv := w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")
			f := w.record(t, check(c, inv, 5000))
			if tt.status != "" {
				if err := w.db.Model(&f.Payment).Update("status", tt.status).Error; err != nil {
					t.Fatal(err)
				}
			}
			before := w.snapshot(t)
			_, err := w.svc.Refund(t.Context(), sam, tt.number, tt.in)
			e, field := refusal(t, err)
			if e.Code != tt.code || field != tt.field || e.Message != tt.says {
				t.Errorf("got %s %q on %q, want %s %q on %q", e.Code, e.Message, field, tt.code, tt.says, tt.field)
			}
			if after := w.snapshot(t); after != before {
				t.Error("a refused refund changed something")
			}
		})
	}
}
