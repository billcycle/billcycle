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
	"net/http"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/payments/paypal"
)

// paid is Harbor paying INV-2026-0406 with PayPal, approved on PayPal's
// page and captured once back, PayPal's event of it taken in: the payment.
func (p *palWorld) paid(t *testing.T) models.Payment {
	t.Helper()
	try, _ := p.pays(t, "INV-2026-0406")
	p.answers(t, try, devpaypal.AnswerApprove, "office@harborpine.example")
	out, err := p.svc.Returned(t.Context(), audit.Contact(p.harbor), p.harbor, try.Reference)
	if err != nil || out.Payment == nil {
		t.Fatalf("Returned = %+v, %v", out, err)
	}
	p.events(t)
	return out.Payment.Payment
}

// atPayPal is pay as BillCycle stored it, for PayPal's stand-in to find, or
// record again, with left of it.
func atPayPal(pay models.Payment, left int64) devpaypal.Paid {
	return devpaypal.Paid{Order: pay.ProviderPayment, Capture: pay.ProviderCharge, Currency: pay.Currency, Left: left}
}

// given is how much of pay PayPal's stand-in has given back.
func (p *palWorld) given(t *testing.T, pay models.Payment) int64 {
	t.Helper()
	ch, err := p.pal.Charge(t.Context(), pay.ProviderCharge)
	if err != nil {
		t.Fatal(err)
	}
	return ch.AmountRefunded
}

// refundsMade are the refunds recorded, the first first.
func (p *palWorld) refundsMade(t *testing.T) []models.Refund {
	t.Helper()
	var out []models.Refund
	if err := p.db.Order("id").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// A PayPal payment goes back through PayPal, from the capture that took its
// money, as asked: all of it or part, PayPal's fee with it when staff ask for
// that too, and otherwise kept. PayPal's event of the refund finds it
// recorded already, by PayPal's ID for it, and records nothing again.
func TestRefundingPayPal(t *testing.T) {
	tests := []struct {
		name string
		// ask is what goes back of pay, and fee whether PayPal's fee goes
		// with it.
		ask    func(pay models.Payment) int64
		fee    bool
		status string
	}{
		{"all of it, the fee too", func(pay models.Payment) int64 { return pay.Gross() }, true, models.PaymentRefunded},
		{"all it paid, the fee kept", func(pay models.Payment) int64 { return pay.Amount }, false,
			models.PaymentPartRefunded},
		{"part, the fee too", func(models.Payment) int64 { return 100000 }, true, models.PaymentPartRefunded},
		{"part, the fee kept", func(models.Payment) int64 { return 100000 }, false, models.PaymentPartRefunded},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := withPayPal(t)
			pay := p.paid(t)
			ask := tt.ask(pay)
			f, err := p.svc.Refund(t.Context(), sam, pay.Number, payments.RefundInput{
				Amount: ask, Fee: tt.fee, Reason: models.RefundCustomerAsked,
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(f.Refunds) != 1 {
				t.Fatalf("refunds = %+v", f.Refunds)
			}
			r := f.Refunds[0].Refund
			if r.Amount != ask || !strings.HasPrefix(r.ProviderRefund, "REFDEV") || r.RefundedBy != "Sam Ortiz" ||
				(r.Fee > 0) != tt.fee || r.Fee > pay.Fee || (tt.fee && ask == pay.Gross() && r.Fee != pay.Fee) {
				t.Errorf("refund = %+v, of %d with the fee %v", r, ask, tt.fee)
			}
			if f.Payment.Status != tt.status {
				t.Errorf("the payment is %s, want %s", f.Payment.Status, tt.status)
			}
			if got := p.given(t, pay); got != ask {
				t.Errorf("PayPal gave back %d, want %d", got, ask)
			}

			p.events(t)
			if got := p.refundsMade(t); len(got) != 1 {
				t.Errorf("after PayPal's event, %d refunds", len(got))
			}
			var e models.PaymentEvent
			if err := p.db.Where("event_type = ?", paypal.EventCaptureRefunded).Take(&e).Error; err != nil {
				t.Fatal(err)
			}
			if e.Status != models.EventProcessed || e.PaymentID == nil || *e.PaymentID != pay.ID || e.Amount != ask ||
				e.ProviderPayment != pay.ProviderPayment || e.PayerEmail != "office@harborpine.example" {
				t.Errorf("the refund's event came to %+v", e)
			}
		})
	}
}

// A refund made in PayPal's own pages reaches BillCycle as PayPal's event,
// which names the capture alone, and is recorded as one made at the provider,
// by PayPal, its share of the fee with it. Asked for more than PayPal has
// left, as when a refund there has yet to reach BillCycle, PayPal refuses,
// and staff are told why in PayPal's words.
func TestARefundMadeAtPayPal(t *testing.T) {
	p := withPayPal(t)
	pay := p.paid(t)
	if err := p.pal.RefundAtPayPal(t.Context(), atPayPal(pay, pay.Gross()), 50000); err != nil {
		t.Fatal(err)
	}
	p.events(t)
	got := p.refundsMade(t)
	if len(got) != 1 {
		t.Fatalf("%d refunds recorded", len(got))
	}
	if r := got[0]; r.Amount != 50000 || r.Reason != models.RefundAtProvider || r.RefundedBy != "PayPal stand-in" ||
		!strings.HasPrefix(r.ProviderRefund, "REFDEV") || r.PaymentID != pay.ID || r.Fee <= 0 || r.Fee >= pay.Fee {
		t.Errorf("refund = %+v", r)
	}
	if got := p.payment(t, pay.ID); got.Status != models.PaymentPartRefunded {
		t.Errorf("the payment is %s", got.Status)
	}
	trail := p.trailOf(t, payments.ActionRefunded)
	if len(trail) != 1 || trail[0].ActorKind != models.ActorSystem || trail[0].ActorName != "PayPal stand-in" {
		t.Errorf("the trail says %+v", trail)
	}
	var e models.PaymentEvent
	if err := p.db.Where("event_type = ?", paypal.EventCaptureRefunded).Take(&e).Error; err != nil {
		t.Fatal(err)
	}
	if e.Status != models.EventProcessed || e.PaymentID == nil || *e.PaymentID != pay.ID || e.Amount != 50000 ||
		e.ProviderCharge != pay.ProviderCharge {
		t.Errorf("the refund's event came to %+v", e)
	}

	if err := p.pal.RefundAtPayPal(t.Context(), atPayPal(pay, pay.Gross()-50000), 0); err != nil {
		t.Fatal(err)
	}
	_, err := p.svc.Refund(t.Context(), sam, pay.Number, payments.RefundInput{
		Amount: 1000, Reason: models.RefundCustomerAsked,
	})
	if e, ok := apierr.As(err); !ok || e.Status != http.StatusConflict || e.Message != "PayPal has less of "+
		pay.Number+" left to give back than that: some of it may have been refunded in PayPal, or held for a dispute." {
		t.Errorf("refunding what PayPal gave back already: %v", err)
	}
}

// A credit note's credit goes back to the PayPal account a payment came
// from, through PayPal, and is recorded as a refund of the payment naming
// the credit note; PayPal's event of it records nothing again.
func TestRefundingACreditNoteToPayPal(t *testing.T) {
	p := withPayPal(t)
	pay := p.paid(t)
	n := p.note(t, p.harbor, "CN-2026-0001", 10000, "2026-12-08", now)
	back, err := p.svc.NoteBackFor(t.Context(), p.db, p.harbor.ID, "USD", nil)
	if err != nil || back == nil || back.Payment.ID != pay.ID {
		t.Fatalf("a refund goes back through %+v (%v), want %s", back, err, pay.Number)
	}
	r, after, err := p.svc.RefundNote(t.Context(), p.db, sam, n, pay.Number, 10000)
	if err != nil {
		t.Fatal(err)
	}
	if r.CreditNoteID == nil || *r.CreditNoteID != n.ID || !strings.HasPrefix(r.ProviderRefund, "REFDEV") ||
		r.Reason != models.RefundCreditNote || r.Amount != 10000 || r.Fee != 0 ||
		after.Status != models.PaymentPartRefunded {
		t.Fatalf("refunded %+v, the payment %s", r, after.Status)
	}
	if got := p.given(t, pay); got != 10000 {
		t.Errorf("PayPal gave back %d, want 10000", got)
	}
	p.events(t)
	if got := p.refundsMade(t); len(got) != 1 {
		t.Errorf("after PayPal's event, %d refunds", len(got))
	}
}

// A payment its payer disputed with PayPal is marked disputed from PayPal's
// event, which names the capture alone, and Home lists it, by PayPal, for
// staff to answer in PayPal; nothing of it can be refunded meanwhile, which
// staff are told in PayPal's words.
func TestAPayPalDispute(t *testing.T) {
	p := withPayPal(t)
	pay := p.paid(t)
	if err := p.pal.Dispute(t.Context(), atPayPal(pay, pay.Gross())); err != nil {
		t.Fatal(err)
	}
	p.events(t)
	if got := p.payment(t, pay.ID); got.Status != models.PaymentDisputed {
		t.Fatalf("the payment is %s", got.Status)
	}
	trail := p.trailOf(t, payments.ActionDisputed)
	if len(trail) != 1 || trail[0].ActorName != "PayPal stand-in" {
		t.Fatalf("the trail says %+v", trail)
	}
	if d := detailsOf(t, trail[0]); d["provider"] != devpaypal.Name || d["method"] != models.MethodPayPal ||
		d["amount"] != float64(pay.Gross()) {
		t.Errorf("the trail's entry says %v", d)
	}
	var e models.PaymentEvent
	if err := p.db.Where("event_type = ?", paypal.EventDisputeCreated).Take(&e).Error; err != nil {
		t.Fatal(err)
	}
	if e.Status != models.EventProcessed || e.PaymentID == nil || *e.PaymentID != pay.ID || e.Amount != pay.Gross() {
		t.Errorf("the dispute's event came to %+v", e)
	}
	listed, err := p.svc.Disputed(t.Context(), p.clock.AddDate(0, 0, -1))
	if err != nil || len(listed) != 1 || listed[0].Number != pay.Number || listed[0].Provider != devpaypal.Name {
		t.Errorf("Home lists %+v, %v", listed, err)
	}
	_, err = p.svc.Refund(t.Context(), sam, pay.Number, payments.RefundInput{
		Amount: 1000, Reason: models.RefundCustomerAsked,
	})
	if e, ok := apierr.As(err); !ok || e.Status != http.StatusConflict ||
		e.Message != pay.Number+" is disputed: answer the dispute in PayPal, which holds the money until it decides." {
		t.Errorf("refunding a disputed PayPal payment: %v", err)
	}
}
