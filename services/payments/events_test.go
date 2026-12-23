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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// notOurs is why an event from a provider the server no longer takes
// payments through failed.
const notOurs = "The event came from a payment provider this server no longer takes payments through, so it " +
	"cannot be read back."

// takeIn takes in each event of type typ the stand-in of prov has sent, as
// its deliveries would reach svc.
func (o *outbox) takeIn(t *testing.T, prov online, svc *payments.Service, typ string) {
	t.Helper()
	got := o.of(t, prov, typ)
	if len(got) == 0 {
		t.Fatalf("the stand-in sent no %s", typ)
	}
	for _, ev := range got {
		if err := svc.Receive(t.Context(), devpay.Name, ev.header, bytes.NewReader(ev.body)); err != nil {
			t.Fatal(err)
		}
	}
}

// tell takes ev in as if prov had sent it: an event the stand-in would never
// send, which the test writes itself.
func tell(t *testing.T, w *world, prov online, ev provider.Event) {
	t.Helper()
	prov.verify = func(http.Header, []byte) error { return nil }
	prov.parse = func([]byte) (provider.Event, error) { return ev, nil }
	if err := paying(t, w, prov).Receive(t.Context(), prov.name, nil, strings.NewReader(ev.ID)); err != nil {
		t.Fatal(err)
	}
}

// apply has svc try the events whose time has come, as one look of the
// worker's, and fails the test unless it tried tried of them.
func apply(t *testing.T, svc *payments.Service, tried int) {
	t.Helper()
	pass, err := svc.ApplyEvents(t.Context())
	if err != nil || pass.Tried != tried || pass.More {
		t.Fatalf("ApplyEvents = %+v, %v; want %d tried", pass, err, tried)
	}
}

// eventOf is the first event kept of type typ.
func (w *world) eventOf(t *testing.T, typ string) models.PaymentEvent {
	t.Helper()
	var e models.PaymentEvent
	if err := w.db.Where("event_type = ?", typ).Order("id").Limit(1).Find(&e).Error; err != nil || e.ID == 0 {
		t.Fatalf("no %s kept: %v", typ, err)
	}
	return e
}

// triedAt is every try at e, the first first.
func (w *world) triedAt(t *testing.T, e models.PaymentEvent) []models.PaymentEventTry {
	t.Helper()
	var out []models.PaymentEventTry
	if err := w.db.Where("payment_event_id = ?", e.ID).Order("id").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// made is every payment kept, the first first.
func (w *world) made(t *testing.T) []models.Payment {
	t.Helper()
	var out []models.Payment
	if err := w.db.Order("id").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// payment is the payment with id as it is now.
func (w *world) payment(t *testing.T, id uint64) models.Payment {
	t.Helper()
	var p models.Payment
	if err := w.db.Take(&p, id).Error; err != nil {
		t.Fatal(err)
	}
	return p
}

// waitAgain makes e wait for a try now, as replaying it will.
func (w *world) waitAgain(t *testing.T, e models.PaymentEvent) {
	t.Helper()
	if err := w.db.Model(&models.PaymentEvent{}).Where("id = ?", e.ID).
		Updates(map[string]any{"status": models.EventPending, "next_attempt_at": w.clock}).Error; err != nil {
		t.Fatal(err)
	}
}

// detailsOf is what an entry of the trail says.
func detailsOf(t *testing.T, a models.Activity) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(a.Details), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// approving is Harbor paying both invoices by the card whose bank wants the
// payment approved, and the page going away before it heard back, once the
// bank has had the customer's answer, approve or not: the try as the page
// left it. What the stand-in sent of it waits for the test to take it in.
func approving(t *testing.T, w *world, prov online, svc *payments.Service, harbor models.Customer,
	approve bool,
) models.PaymentTry {
	t.Helper()
	_, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, both(cardApproves, 0))
	e, try := w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction)
	secret, _ := e.Details["client_secret"].(string)
	if err := prov.Authenticate(t.Context(), secret, approve); err != nil {
		t.Fatal(err)
	}
	return try
}

// A payment whose page went away before it heard back from the bank is
// landed by its events, as the customer's return would have landed it: it
// becomes a payment, with its receipt, and the trail says the customer paid,
// and where from, as the try kept it. However a late return and the events
// race, it lands once, and both have it. Each event is processed, once, with
// whose it is, its money and its card.
func TestAPaymentWhosePageWentAwayIsLandedByItsEvents(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	try := approving(t, w, prov, svc, harbor, true)
	if err := w.db.Model(&try).Update("came_through", models.TryThroughLink).Error; err != nil {
		t.Fatal(err)
	}
	box.takeIn(t, prov, svc, "payment_intent.requires_action")
	box.takeIn(t, prov, svc, "payment_intent.succeeded")

	var (
		wg              sync.WaitGroup
		pass            payments.EventsPass
		back            *payments.Outcome
		applied, landed error
	)
	wg.Go(func() { pass, applied = svc.ApplyEvents(t.Context()) })
	wg.Go(func() { back, landed = svc.Returned(t.Context(), audit.Contact(harbor), harbor, try.Reference) })
	wg.Wait()
	if applied != nil || pass.Tried != 2 || landed != nil {
		t.Fatalf("ApplyEvents = %+v, %v; Returned = %v", pass, applied, landed)
	}
	made := w.made(t)
	if len(made) != 1 || made[0].Number != "PAY-2026-0001" || made[0].Last4 != "3155" ||
		back.Payment.Payment.ID != made[0].ID {
		t.Fatalf("made %+v; the page was answered %+v", made, back.Payment)
	}
	p := made[0]
	if trail := w.trailOf(t, payments.ActionPaidOnline); len(trail) != 1 || trail[0].ActorKind != models.ActorCustomer ||
		detailsOf(t, trail[0])["through"] != models.TryThroughLink || len(w.outbox(t)) != 1 {
		t.Errorf("the trail says %+v, with %d emails", trail, len(w.outbox(t)))
	}
	for _, e := range w.events(t) {
		if e.Status != models.EventProcessed || e.Attempts != 1 || e.NextAttemptAt != nil || e.ProcessedAt == nil ||
			!e.ProcessedAt.Equal(now) || e.LastError != "" || e.TryID == nil || *e.TryID != try.ID ||
			e.PaymentID == nil || *e.PaymentID != p.ID || e.CustomerID == nil || *e.CustomerID != harbor.ID ||
			e.Amount != p.Gross() || e.Currency != "USD" || e.CardBrand != "visa" || e.Last4 != "3155" {
			t.Errorf("%s came to %+v", e.EventType, e)
		}
		if tries := w.triedAt(t, e); len(tries) != 1 || tries[0].Outcome != models.EventTryProcessed ||
			!tries[0].TriedAt.Equal(now) || tries[0].Problem != "" || tries[0].TriedBy != "" {
			t.Errorf("%s was tried %+v", e.EventType, tries)
		}
	}
	apply(t, svc, 0)
}

// A payment the bank refused once its page had gone away is kept refused by
// its event, which is processed: the event did its work, and the refusal is
// the customer's to see when they come back, not staff's to replay.
func TestADeclineIsKeptByItsEvent(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	try := approving(t, w, prov, svc, harbor, false)
	box.takeIn(t, prov, svc, "payment_intent.payment_failed")
	apply(t, svc, 1)

	try, _ = w.tryOf(t, try.Reference)
	if try.Status != models.TryFailed || try.FailureCode != "payment_intent_authentication_failure" || try.PaymentID != nil {
		t.Errorf("the try is %+v", try)
	}
	if e := w.eventOf(t, "payment_intent.payment_failed"); e.Status != models.EventProcessed || e.TryID == nil ||
		*e.TryID != try.ID || e.PaymentID != nil || e.Amount != try.Gross() || e.LastError != "" {
		t.Errorf("the event came to %+v", e)
	}
	if made := w.made(t); len(made) != 0 {
		t.Errorf("made %+v", made)
	}
}

// A payment BillCycle never asked for, such as one another system made
// through the same account at the provider, is the business's affair there:
// its events are ignored, as are a dispute and a refund of it, and a dispute
// of a charge made without a payment, which BillCycle never makes. A payment the provider
// answers without BillCycle's reference is found by its own ID.
func TestWhatIsNotBillCyclesIsIgnored(t *testing.T) {
	t.Run("a stranger's payment, its dispute and its refund", func(t *testing.T) {
		w := newWorld(t)
		prov := stand()
		box := catching(prov)
		svc := paying(t, w, prov)
		res, err := prov.Provider.Pay(t.Context(), provider.Request{
			Reference: "elsewhere-1", Amount: 5000, Currency: "USD",
			Description: "Paid elsewhere", ConfirmationToken: card(cardPays),
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, kind := range []string{devpay.SimulateRefund, devpay.SimulateDispute} {
			if err := prov.Provider.Simulate(t.Context(), devpay.Simulation{Kind: kind, PaymentID: res.ID}); err != nil {
				t.Fatal(err)
			}
		}
		for _, typ := range []string{"payment_intent.succeeded", "charge.dispute.created", "charge.refunded"} {
			box.takeIn(t, prov, svc, typ)
		}
		apply(t, svc, 3)
		for _, e := range w.events(t) {
			if e.Status != models.EventIgnored || e.ProcessedAt == nil || e.TryID != nil || e.PaymentID != nil ||
				e.CustomerID != nil || len(w.triedAt(t, e)) != 1 {
				t.Errorf("%s came to %+v", e.EventType, e)
			}
		}
		if made := w.made(t); len(made) != 0 {
			t.Errorf("made %+v", made)
		}
	})

	t.Run("a charge without a payment", func(t *testing.T) {
		w := newWorld(t)
		prov := stand()
		box := catching(prov)
		svc := paying(t, w, prov)
		if err := prov.Provider.Simulate(t.Context(), devpay.Simulation{
			Kind: devpay.SimulateDispute, ChargeID: "ch_dev_alone", Currency: "USD", Amount: 5000,
		}); err != nil {
			t.Fatal(err)
		}
		box.takeIn(t, prov, svc, "charge.dispute.created")
		apply(t, svc, 1)
		if e := w.eventOf(t, "charge.dispute.created"); e.Status != models.EventIgnored || e.PaymentID != nil {
			t.Errorf("the dispute came to %+v", e)
		}
	})

	t.Run("a payment answered without its reference", func(t *testing.T) {
		w := newWorld(t)
		prov := stand()
		box := catching(prov)
		_, harbor, _, p := paidOnline(t, w, prov)
		bare := prov
		bare.read = &provider.Result{ID: p.ProviderPayment, Status: provider.Succeeded, Amount: p.Gross(), Currency: "usd"}
		svc := paying(t, w, bare)
		box.takeIn(t, prov, svc, "payment_intent.succeeded")
		apply(t, svc, 1)
		if e := w.eventOf(t, "payment_intent.succeeded"); e.Status != models.EventProcessed || e.PaymentID == nil ||
			*e.PaymentID != p.ID || *e.CustomerID != harbor.ID || len(w.made(t)) != 1 {
			t.Errorf("the payment's event came to %+v", e)
		}
	})
}

// Money given back at the provider, in its own dashboard, is recorded from
// the refund's event as a refund made there, by the provider, with the card
// fee's share of it: part of a payment, then all that is left, with the rest
// of the fee to the cent. Each is recorded once, the invoice owes again what
// went back of it, and each event says how much went back.
func TestARefundMadeAtTheProvider(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	box := catching(prov)
	svc, harbor, sooner, p := paidOnline(t, w, prov)
	for i, tt := range []struct {
		ask, amount, fee int64
		status           string
	}{
		{ask: 100000, amount: 100000, fee: 2925, status: models.PaymentPartRefunded},
		{ask: 0, amount: soonerPaid + soonerFee - 100000, fee: soonerFee - 2925, status: models.PaymentRefunded},
	} {
		if err := prov.Provider.Simulate(t.Context(), devpay.Simulation{
			Kind: devpay.SimulateRefund, PaymentID: p.ProviderPayment, Amount: tt.ask,
		}); err != nil {
			t.Fatal(err)
		}
		box.takeIn(t, prov, svc, "charge.refunded")
		apply(t, svc, 1)

		var refunds []models.Refund
		if err := w.db.Order("id").Find(&refunds).Error; err != nil {
			t.Fatal(err)
		}
		if len(refunds) != i+1 {
			t.Fatalf("%d refunds recorded, want %d", len(refunds), i+1)
		}
		r := refunds[i]
		if r.Amount != tt.amount || r.Fee != tt.fee || r.Reason != models.RefundAtProvider || r.RefundedBy != "Stripe stand-in" ||
			!strings.HasPrefix(r.ProviderRefund, "re_dev_") || r.PaymentID != p.ID || r.RefundedOn != "2026-12-08" {
			t.Errorf("refund %d is %+v", i+1, r)
		}
		if got := w.payment(t, p.ID); got.Status != tt.status {
			t.Errorf("after refund %d, %s is %s", i+1, p.Number, got.Status)
		}
		trail := w.trailOf(t, payments.ActionRefunded)
		if len(trail) != i+1 || trail[i].ActorKind != models.ActorSystem || trail[i].ActorName != "Stripe stand-in" ||
			trail[i].ActorID != nil {
			t.Fatalf("the trail says %+v", trail)
		}
		if d := detailsOf(t, trail[i]); d["provider"] != devpay.Name || d["provider_refund"] != r.ProviderRefund ||
			d["reason"] != models.RefundAtProvider || d["amount"] != float64(tt.amount) || d["fee"] != float64(tt.fee) {
			t.Errorf("the trail's entry says %v", d)
		}
		if e := w.events(t)[i]; e.Status != models.EventProcessed || e.Amount != tt.amount || e.Currency != "USD" ||
			e.PaymentID == nil || *e.PaymentID != p.ID || *e.CustomerID != harbor.ID {
			t.Errorf("refund %d's event came to %+v", i+1, e)
		}
	}
	if got := w.reread(t, sooner); got.Status != models.InvoiceDue || got.AmountPaid != 0 {
		t.Errorf("INV-2026-0406 is %s, with %d paid", got.Status, got.AmountPaid)
	}
}

// A refund BillCycle asked the provider for is recorded already when its
// event comes: the event records nothing more, and says how much the refund
// gave back.
func TestARefundBillCycleAskedForIsNotRecordedAgain(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	box := catching(prov)
	svc, _, _, p := paidOnline(t, w, prov)
	if _, err := svc.Refund(t.Context(), sam, p.Number, payments.RefundInput{Amount: 50000, Reason: models.RefundCustomerAsked}); err != nil {
		t.Fatal(err)
	}
	box.takeIn(t, prov, svc, "charge.refunded")
	apply(t, svc, 1)
	var n int64
	if err := w.db.Model(&models.Refund{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if e := w.eventOf(t, "charge.refunded"); n != 1 || len(w.trailOf(t, payments.ActionRefunded)) != 1 ||
		e.Status != models.EventProcessed || e.Amount != 50000 {
		t.Errorf("%d refunds; the event came to %+v", n, e)
	}
}

// A payment the card holder's bank disputed is marked disputed from the
// dispute's event, and the trail says the provider told of it, for staff to
// answer at the provider. Told again, as when the event is replayed, it stays
// as it is, with the one entry.
func TestADisputedPayment(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	box := catching(prov)
	svc, harbor, _, p := paidOnline(t, w, prov)
	if err := prov.Provider.Simulate(t.Context(), devpay.Simulation{Kind: devpay.SimulateDispute, PaymentID: p.ProviderPayment}); err != nil {
		t.Fatal(err)
	}
	box.takeIn(t, prov, svc, "charge.dispute.created")
	want := map[string]any{
		"number": "PAY-2026-0001", "customer": "Harbor Pine Dental", "amount": float64(p.Gross()), "currency": "USD",
		"method": models.MethodCard, "reference": p.Reference, "card": "visa", "last4": "4242", "provider": devpay.Name,
		"was": models.PaymentSucceeded,
	}
	for told := 1; told <= 2; told++ {
		apply(t, svc, 1)
		trail := w.trailOf(t, payments.ActionDisputed)
		if got := w.payment(t, p.ID); got.Status != models.PaymentDisputed || len(trail) != 1 ||
			trail[0].ActorKind != models.ActorSystem || trail[0].ActorName != "Stripe stand-in" || trail[0].CustomerID == nil ||
			*trail[0].CustomerID != harbor.ID {
			t.Fatalf("told %d times, the payment is %s and the trail says %+v", told, got.Status, trail)
		}
		if d := detailsOf(t, trail[0]); !reflect.DeepEqual(d, want) {
			t.Errorf("the trail's entry says %v, want %v", d, want)
		}
		e := w.eventOf(t, "charge.dispute.created")
		if e.Status != models.EventProcessed || e.Amount != p.Gross() || e.PaymentID == nil || *e.PaymentID != p.ID ||
			!strings.HasPrefix(e.ProviderCharge, "ch_dev_") || len(w.triedAt(t, e)) != told {
			t.Errorf("told %d times, the event came to %+v", told, e)
		}
		w.waitAgain(t, e)
	}
}

// A dispute or a refund of a payment still clearing cannot be recorded
// against it yet: the event fails, saying why in words staff can act on, and
// is tried again after its wait, by when the payment has cleared, and it is.
func TestARefundOrADisputeOfAPaymentStillClearing(t *testing.T) {
	for _, tt := range []struct {
		name, kind, typ string
		says            string
		status          string
		trail           string
	}{
		{
			"a dispute", devpay.SimulateDispute, "charge.dispute.created",
			"PAY-2026-0050 was still clearing when the dispute arrived, so it could not be attached. Once the " +
				"payment has cleared, a replay attaches it.",
			models.PaymentDisputed, payments.ActionDisputed,
		},
		{
			"a refund", devpay.SimulateRefund, "charge.refunded",
			"PAY-2026-0050 has not cleared yet: it can be refunded once it has.",
			models.PaymentRefunded, payments.ActionRefunded,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			prov := stand()
			box := catching(prov)
			svc := paying(t, w, prov)
			harbor := w.customer(t, "Harbor Pine Dental", "USD")
			clearing := models.Payment{
				Number: "PAY-2026-0050", CustomerID: harbor.ID, Status: models.PaymentPending,
				Method: models.MethodBankAccount, Amount: 99900, Currency: "USD", ReceivedOn: "2026-12-07",
				Provider: devpay.Name, ProviderPayment: "pi_dev_clearing", BankName: "STRIPE TEST BANK", Last4: "6789",
				Unapplied: 99900, CreatedAt: now, UpdatedAt: now,
			}
			if err := w.db.Create(&clearing).Error; err != nil {
				t.Fatal(err)
			}
			if err := prov.Provider.Simulate(t.Context(), devpay.Simulation{
				Kind: tt.kind, PaymentID: "pi_dev_clearing", Customer: "cus_dev_harbor", Currency: "USD", Amount: 99900,
			}); err != nil {
				t.Fatal(err)
			}
			box.takeIn(t, prov, svc, tt.typ)
			apply(t, svc, 1)

			e := w.eventOf(t, tt.typ)
			if e.Status != models.EventPending || e.Attempts != 1 || e.NextAttemptAt == nil ||
				!e.NextAttemptAt.Equal(now.Add(5*time.Minute)) || e.LastError != tt.says || e.ProcessedAt != nil ||
				e.PaymentID == nil || *e.PaymentID != clearing.ID || e.BankName != "STRIPE TEST BANK" {
				t.Errorf("the event came to %+v", e)
			}
			if tries := w.triedAt(t, e); len(tries) != 1 || tries[0].Outcome != models.EventTryFailed ||
				tries[0].Problem != tt.says || !tries[0].TriedAt.Equal(now) {
				t.Errorf("it was tried %+v", tries)
			}
			if got := w.payment(t, clearing.ID); got.Status != models.PaymentPending || len(w.trailOf(t, tt.trail)) != 0 {
				t.Errorf("the payment is %s", got.Status)
			}

			if err := w.db.Model(&clearing).Update("status", models.PaymentSucceeded).Error; err != nil {
				t.Fatal(err)
			}
			w.clock = now.Add(5 * time.Minute)
			apply(t, svc, 1)
			e = w.eventOf(t, tt.typ)
			if e.Status != models.EventProcessed || e.Attempts != 2 || e.LastError != "" || e.NextAttemptAt != nil ||
				!e.ProcessedAt.Equal(w.clock) {
				t.Errorf("once cleared, the event came to %+v", e)
			}
			trail := w.trailOf(t, tt.trail)
			if got := w.payment(t, clearing.ID); got.Status != tt.status || len(trail) != 1 ||
				trail[0].ActorName != "Stripe stand-in" {
				t.Errorf("once cleared, the payment is %s and the trail says %+v", got.Status, trail)
			}
		})
	}
}

// A refund the provider made of more than BillCycle has left of the payment
// fails, saying how much is left, as BillCycle and the provider disagree,
// which is for staff to look into.
func TestARefundOfMoreThanIsLeft(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	box := catching(prov)
	svc, _, sooner, p := paidOnline(t, w, prov)
	byHand := models.Refund{
		PaymentID: p.ID, Amount: 200000, Reason: models.RefundCustomerAsked, RefundedOn: "2026-12-08",
		RefundedBy: "Sam Ortiz", CreatedAt: now,
	}
	if err := w.db.Create(&byHand).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Create(&models.RefundAllocation{RefundID: byHand.ID, InvoiceID: sooner.ID, Amount: 200000}).
		Error; err != nil {
		t.Fatal(err)
	}
	if err := prov.Provider.Simulate(t.Context(), devpay.Simulation{
		Kind: devpay.SimulateRefund, PaymentID: p.ProviderPayment, Amount: 100000,
	}); err != nil {
		t.Fatal(err)
	}
	box.takeIn(t, prov, svc, "charge.refunded")
	apply(t, svc, 1)
	if e := w.eventOf(t, "charge.refunded"); e.Status != models.EventPending ||
		e.LastError != "No more than $407.72 of PAY-2026-0001 can go back." {
		t.Errorf("the refund came to %+v", e)
	}
}

// A refund or a dispute whose event comes before its payment's, of a payment
// whose page went away before it heard back, lands the payment first, from
// what the provider says of it, as its own event would have, and then is
// recorded against it.
func TestARefundOrADisputeBeforeItsPayment(t *testing.T) {
	for _, tt := range []struct {
		name, typ string
		kind      string
		status    string
		trail     string
	}{
		{"a refund", "charge.refunded", devpay.SimulateRefund, models.PaymentPartRefunded, payments.ActionRefunded},
		{"a dispute", "charge.dispute.created", devpay.SimulateDispute, models.PaymentDisputed, payments.ActionDisputed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			prov := stand()
			box := catching(prov)
			svc := paying(t, w, prov)
			try := approving(t, w, prov, svc, harbor, true)
			if err := prov.Provider.Simulate(t.Context(), devpay.Simulation{
				Kind: tt.kind, PaymentID: try.ProviderPayment, Amount: 100000,
			}); err != nil {
				t.Fatal(err)
			}
			box.takeIn(t, prov, svc, tt.typ)
			apply(t, svc, 1)

			made := w.made(t)
			if len(made) != 1 || made[0].Number != "PAY-2026-0001" || made[0].Status != tt.status {
				t.Fatalf("made %+v", made)
			}
			if len(w.trailOf(t, payments.ActionPaidOnline)) != 1 || len(w.trailOf(t, tt.trail)) != 1 {
				t.Errorf("the trail says %+v and %+v", w.trailOf(t, payments.ActionPaidOnline), w.trailOf(t, tt.trail))
			}
			if e := w.eventOf(t, tt.typ); e.Status != models.EventProcessed || e.TryID == nil || *e.TryID != try.ID ||
				e.PaymentID == nil || *e.PaymentID != made[0].ID || e.ProviderPayment != try.ProviderPayment {
				t.Errorf("the event came to %+v", e)
			}
		})
	}
}

// Money the provider gave back before a dispute whose event came first is
// recorded all the same, and the payment stays disputed, as the card's bank
// still decides.
func TestARefundOfAPaymentDisputedSince(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	box := catching(prov)
	svc, _, _, p := paidOnline(t, w, prov)
	for _, kind := range []string{devpay.SimulateRefund, devpay.SimulateDispute} {
		if err := prov.Provider.Simulate(t.Context(), devpay.Simulation{Kind: kind, PaymentID: p.ProviderPayment, Amount: 100000}); err != nil {
			t.Fatal(err)
		}
	}
	box.takeIn(t, prov, svc, "charge.dispute.created")
	apply(t, svc, 1)
	box.takeIn(t, prov, svc, "charge.refunded")
	apply(t, svc, 1)
	var refunds []models.Refund
	if err := w.db.Find(&refunds).Error; err != nil {
		t.Fatal(err)
	}
	if got := w.payment(t, p.ID); got.Status != models.PaymentDisputed || len(refunds) != 1 || refunds[0].Amount != 100000 {
		t.Errorf("the payment is %s, with refunds %+v", got.Status, refunds)
	}
	if e := w.eventOf(t, "charge.refunded"); e.Status != models.EventProcessed {
		t.Errorf("the refund came to %+v", e)
	}
}

// An event that cannot be applied is tried again five minutes after it came,
// and again twenty-five minutes after that, and then waits, failed, for
// staff, saying why each time; while it waits for its next try it is not
// tried.
func TestAnEventIsTriedThreeTimesThenWaits(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	box := catching(prov)
	svc, _, _, _ := paidOnline(t, w, prov)
	down := prov
	down.readErr = fmt.Errorf("dial tcp: %w", provider.ErrUnavailable)
	stopped := paying(t, w, down)
	box.takeIn(t, prov, svc, "payment_intent.succeeded")

	const says = "The payment provider could not be reached."
	for _, step := range []struct {
		at       time.Duration
		tried    int
		status   string
		attempts int
		next     time.Duration
	}{
		{0, 1, models.EventPending, 1, 5 * time.Minute},
		{5*time.Minute - time.Second, 0, models.EventPending, 1, 5 * time.Minute},
		{5 * time.Minute, 1, models.EventPending, 2, 30 * time.Minute},
		{30*time.Minute - time.Second, 0, models.EventPending, 2, 30 * time.Minute},
		{30 * time.Minute, 1, models.EventFailed, 3, 0},
		{24 * time.Hour, 0, models.EventFailed, 3, 0},
	} {
		w.clock = now.Add(step.at)
		apply(t, stopped, step.tried)
		e := w.eventOf(t, "payment_intent.succeeded")
		next := e.NextAttemptAt != nil && e.NextAttemptAt.Equal(now.Add(step.next))
		if step.next == 0 {
			next = e.NextAttemptAt == nil
		}
		if e.Status != step.status || e.Attempts != step.attempts || !next || e.LastError != says || e.ProcessedAt != nil {
			t.Errorf("at %v, the event is %+v", step.at, e)
		}
	}
	tries := w.triedAt(t, w.eventOf(t, "payment_intent.succeeded"))
	if len(tries) != 3 {
		t.Fatalf("tried %d times, want 3", len(tries))
	}
	for i, at := range []time.Duration{0, 5 * time.Minute, 30 * time.Minute} {
		if tries[i].Outcome != models.EventTryFailed || tries[i].Problem != says || !tries[i].TriedAt.Equal(now.Add(at)) {
			t.Errorf("try %d is %+v", i+1, tries[i])
		}
	}
}

// An event that failed while the provider was out of reach is applied at its
// next try once the provider answers again, and its trouble is forgotten.
func TestAnEventIsAppliedOnceTheProviderAnswersAgain(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	box := catching(prov)
	svc, _, _, p := paidOnline(t, w, prov)
	down := prov
	down.readErr = provider.ErrUnavailable
	box.takeIn(t, prov, svc, "payment_intent.succeeded")
	apply(t, paying(t, w, down), 1)
	w.clock = now.Add(5 * time.Minute)
	apply(t, svc, 1)

	e := w.eventOf(t, "payment_intent.succeeded")
	if e.Status != models.EventProcessed || e.Attempts != 2 || e.LastError != "" || e.NextAttemptAt != nil ||
		!e.ProcessedAt.Equal(w.clock) || e.PaymentID == nil || *e.PaymentID != p.ID {
		t.Errorf("the event came to %+v", e)
	}
	if tries := w.triedAt(t, e); len(tries) != 2 || tries[0].Outcome != models.EventTryFailed ||
		tries[1].Outcome != models.EventTryProcessed || tries[1].Problem != "" {
		t.Errorf("it was tried %+v", tries)
	}
}

// Instances sharing the database never try an event together: each holds
// the event it tries, and another passes it by, trying the next.
func TestInstancesTryEachEventOnce(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	approving(t, w, prov, svc, harbor, true)
	box.takeIn(t, prov, svc, "payment_intent.requires_action")
	box.takeIn(t, prov, svc, "payment_intent.succeeded")

	// While this instance reads the first event back, another looks: it
	// passes the first by, held, and tries the second, which this one then
	// passes by.
	var (
		once  sync.Once
		other payments.EventsPass
		err   error
	)
	slow := prov
	slow.reading = func() {
		once.Do(func() { other, err = paying(t, w, prov).ApplyEvents(t.Context()) })
	}
	apply(t, paying(t, w, slow), 1)
	if err != nil || other.Tried != 1 {
		t.Fatalf("the other instance's look = %+v, %v", other, err)
	}
	for _, e := range w.events(t) {
		if e.Status != models.EventProcessed || e.Attempts != 1 || len(w.triedAt(t, e)) != 1 {
			t.Errorf("%s came to %+v", e.EventType, e)
		}
	}
	if made := w.made(t); len(made) != 1 {
		t.Errorf("made %+v", made)
	}
}

// An event held by an instance that stopped mid-try is tried by another once
// the hold has run out, and not before.
func TestAnEventLeftByAnInstanceThatStopped(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	box := catching(prov)
	svc, _, _, _ := paidOnline(t, w, prov)
	box.takeIn(t, prov, svc, "payment_intent.succeeded")
	e := w.eventOf(t, "payment_intent.succeeded")
	held := now.Add(5 * time.Minute)
	if err := w.db.Model(&models.PaymentEvent{}).Where("id = ?", e.ID).
		Updates(map[string]any{"attempts": 1, "next_attempt_at": held}).Error; err != nil {
		t.Fatal(err)
	}
	apply(t, svc, 0)
	w.clock = held
	apply(t, svc, 1)
	e = w.eventOf(t, "payment_intent.succeeded")
	if e.Status != models.EventProcessed || e.Attempts != 2 || len(w.triedAt(t, e)) != 1 {
		t.Errorf("the event came to %+v", e)
	}
}

// An instance whose try outlasts its hold leaves the event to the instance
// that took it meanwhile: it applies nothing, and keeps nothing of its try,
// whether the provider answered it or not.
func TestAnEventTakenByAnotherInstanceMidTry(t *testing.T) {
	for _, tt := range []struct {
		name    string
		readErr error
	}{
		{"answered", nil},
		{"unanswered", provider.ErrUnavailable},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			prov := stand()
			box := catching(prov)
			svc := paying(t, w, prov)
			try := approving(t, w, prov, svc, harbor, true)
			box.takeIn(t, prov, svc, "payment_intent.succeeded")
			slow := prov
			slow.readErr = tt.readErr
			slow.reading = func() {
				if err := w.db.Model(&models.PaymentEvent{}).Where("event_type = ?", "payment_intent.succeeded").
					Update("attempts", gorm.Expr("attempts + 1")).Error; err != nil {
					t.Error(err)
				}
			}
			apply(t, paying(t, w, slow), 1)

			e := w.eventOf(t, "payment_intent.succeeded")
			if e.Status != models.EventPending || e.Attempts != 2 || e.LastError != "" || len(w.triedAt(t, e)) != 0 {
				t.Errorf("the event is %+v", e)
			}
			if got, _ := w.tryOf(t, try.Reference); got.Status != models.TryRequiresAction || len(w.made(t)) != 0 {
				t.Errorf("the try is %+v", got)
			}
		})
	}
}

// Hurried, each event waiting for its next try is tried at once, as if its
// wait had passed, until it is out of tries and left for staff; one an
// instance is trying is left to it, so that its try is kept.
func TestHurriedEventsAreTriedAtOnce(t *testing.T) {
	// failedOnce is an event whose first try failed with the provider out of
	// reach, the service that reaches it, and one that does not.
	failedOnce := func(t *testing.T) (*world, *payments.Service, *payments.Service, models.Payment) {
		w := newWorld(t)
		prov := stand()
		box := catching(prov)
		svc, _, _, p := paidOnline(t, w, prov)
		down := prov
		down.readErr = fmt.Errorf("dial tcp: %w", provider.ErrUnavailable)
		stopped := paying(t, w, down)
		box.takeIn(t, prov, svc, "payment_intent.succeeded")
		apply(t, stopped, 1)
		return w, svc, stopped, p
	}
	hurry := func(t *testing.T, w *world, svc *payments.Service, tried int) models.PaymentEvent {
		t.Helper()
		pass, err := svc.HurryEvents(t.Context())
		if err != nil || pass.Tried != tried || pass.More {
			t.Fatalf("HurryEvents = %+v, %v; want %d tried", pass, err, tried)
		}
		return w.eventOf(t, "payment_intent.succeeded")
	}

	t.Run("until it is out of tries", func(t *testing.T) {
		w, svc, stopped, _ := failedOnce(t)
		if e := hurry(t, w, stopped, 1); e.Status != models.EventPending || e.Attempts != 2 ||
			!e.NextAttemptAt.Equal(now.Add(25*time.Minute)) {
			t.Errorf("hurried once, the event is %+v", e)
		}
		if e := hurry(t, w, stopped, 1); e.Status != models.EventFailed || e.Attempts != 3 || e.NextAttemptAt != nil {
			t.Errorf("hurried twice, the event is %+v", e)
		}
		e := hurry(t, w, svc, 0)
		if e.Status != models.EventFailed {
			t.Errorf("out of tries, the event is %+v, want it left for staff", e)
		}
		if tries := w.triedAt(t, e); len(tries) != 3 {
			t.Errorf("tried %+v, want 3 tries kept", tries)
		}
	})
	t.Run("once the provider answers", func(t *testing.T) {
		w, svc, _, p := failedOnce(t)
		if e := hurry(t, w, svc, 1); e.Status != models.EventProcessed || e.Attempts != 2 || *e.PaymentID != p.ID {
			t.Errorf("hurried, the event is %+v", e)
		}
	})
	t.Run("mid-try at another instance", func(t *testing.T) {
		w, svc, _, _ := failedOnce(t)
		e := w.eventOf(t, "payment_intent.succeeded")
		// Its second try is counted, and not yet kept.
		if err := w.db.Model(&models.PaymentEvent{}).Where("id = ?", e.ID).Update("attempts", 2).Error; err != nil {
			t.Fatal(err)
		}
		if got := hurry(t, w, svc, 0); got.Attempts != 2 || !got.NextAttemptAt.Equal(*e.NextAttemptAt) {
			t.Errorf("the event came to %+v", got)
		}
	})
	t.Run("the database failing", func(t *testing.T) {
		w, svc, _, _ := failedOnce(t)
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Update, Table: "payment_events"})
		if _, err := svc.HurryEvents(t.Context()); !errors.Is(err, testsupport.ErrInjected) ||
			!strings.Contains(err.Error(), "bring the payment events waiting forward") {
			t.Errorf("HurryEvents = %v", err)
		}
	})
}

// Why a try failed is said in words staff can act on: the provider out of
// reach, or without what the event names; an event from a provider the
// server no longer takes payments through; and anything else as it was
// said, cut short where it runs long, the log having the rest.
func TestWhyATryFailed(t *testing.T) {
	long := strings.Repeat("x", 3000)
	for _, tt := range []struct {
		name string
		// through is what the server takes payments through when it tries.
		through func(online) payments.Online
		says    func(p models.Payment) string
	}{
		{
			"out of reach",
			func(o online) payments.Online { o.readErr = provider.ErrUnavailable; return o },
			func(models.Payment) string { return "The payment provider could not be reached." },
		},
		{
			"without it",
			func(o online) payments.Online { o.readErr = fmt.Errorf("payment: %w", provider.ErrNotFound); return o },
			func(models.Payment) string { return "The payment provider has no record of what the event names." },
		},
		{
			"another provider",
			func(o online) payments.Online { o.name = "stripe"; return o },
			func(models.Payment) string { return notOurs },
		},
		{
			"no provider",
			func(online) payments.Online { return nil },
			func(models.Payment) string { return notOurs },
		},
		{
			"anything else",
			func(o online) payments.Online { o.readErr = errors.New("the line went dead"); return o },
			func(p models.Payment) string {
				return "BillCycle could not apply it: read payment " + p.ProviderPayment + " back: the line went dead"
			},
		},
		{
			"at length",
			func(o online) payments.Online { o.readErr = errors.New(long); return o },
			func(p models.Payment) string {
				return ("BillCycle could not apply it: read payment " + p.ProviderPayment + " back: " + long)[:1000]
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			prov := stand()
			box := catching(prov)
			svc, _, _, p := paidOnline(t, w, prov)
			box.takeIn(t, prov, svc, "payment_intent.succeeded")
			apply(t, paying(t, w, tt.through(prov)), 1)
			e := w.eventOf(t, "payment_intent.succeeded")
			says := tt.says(p)
			if e.Status != models.EventPending || e.LastError != says {
				t.Errorf("the event is %s, saying %q, want %q", e.Status, e.LastError, says)
			}
			if tries := w.triedAt(t, e); len(tries) != 1 || tries[0].Problem != says {
				t.Errorf("it was tried %+v", tries)
			}
		})
	}
}

// An event naming a charge the provider has no record of fails, saying so,
// as does one naming a charge of a payment neither BillCycle nor the provider
// knows, which could not be landed first.
func TestAnEventTheProviderHasNoRecordOf(t *testing.T) {
	const says = "The payment provider has no record of what the event names."
	t.Run("the charge", func(t *testing.T) {
		w := newWorld(t)
		prov := stand()
		svc, _, _, p := paidOnline(t, w, prov)
		tell(t, w, prov, provider.Event{
			ID: "evt_dev_gone", Type: "charge.refunded", Kind: provider.EventRefunded, ChargeID: "ch_dev_gone",
			PaymentID: p.ProviderPayment,
		})
		apply(t, svc, 1)
		if e := w.eventOf(t, "charge.refunded"); e.Status != models.EventPending || e.LastError != says {
			t.Errorf("the refund is %+v", e)
		}
	})

	t.Run("the charge's payment", func(t *testing.T) {
		w := newWorld(t)
		prov := stand()
		box := catching(prov)
		svc := paying(t, w, prov)
		if err := prov.Provider.Simulate(t.Context(), devpay.Simulation{
			Kind: devpay.SimulateDispute, PaymentID: "pi_dev_forgotten", Currency: "USD", Amount: 5000,
		}); err != nil {
			t.Fatal(err)
		}
		box.takeIn(t, prov, svc, "charge.dispute.created")
		apply(t, svc, 1)
		if e := w.eventOf(t, "charge.dispute.created"); e.Status != models.EventPending || e.LastError != says {
			t.Errorf("the dispute is %+v", e)
		}
	})
}

// An event of a kind BillCycle does not use, made to wait again as a replay
// makes it, is ignored again, without asking the provider anything.
func TestAnEventNotUsedIsIgnoredAgain(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	prov.verify = func(http.Header, []byte) error { return nil }
	prov.parse = func([]byte) (provider.Event, error) {
		return provider.Event{ID: "evt_dev_customer", Type: "customer.updated"}, nil
	}
	if err := paying(t, w, prov).Receive(t.Context(), devpay.Name, nil, strings.NewReader("{}")); err != nil {
		t.Fatal(err)
	}
	e := w.eventOf(t, "customer.updated")
	w.waitAgain(t, e)
	asked := online{name: devpay.Name, ready: true, readErr: errors.New("asked to read")}
	apply(t, paying(t, w, asked), 1)
	if e := w.eventOf(t, "customer.updated"); e.Status != models.EventIgnored || e.LastError != "" {
		t.Errorf("the event came to %+v", e)
	}
}

// looks keeps how each of the workers' runs went, for a test to wait on, and
// says how the catch-up and autopay last ran, or any other worker in kept, as
// a test sets it.
type looks struct {
	ran     chan string
	catchUp *models.JobRun
	autopay *models.JobRun
	kept    map[string]models.JobRun
	lastErr error
}

func newLooks() *looks { return &looks{ran: make(chan string, 8)} }

func (l *looks) tell(ctx context.Context, s string) {
	select {
	case l.ran <- s:
	case <-ctx.Done():
	}
}

func (l *looks) Done(ctx context.Context, name string) { l.tell(ctx, name+": done") }
func (l *looks) Counted(ctx context.Context, name string, n int) {
	l.tell(ctx, fmt.Sprintf("%s: counted %d", name, n))
}

func (l *looks) Went(ctx context.Context, name, day string, n int) {
	l.tell(ctx, fmt.Sprintf("%s: %s, counted %d", name, day, n))
}

func (l *looks) Failed(ctx context.Context, name string, err error) {
	l.tell(ctx, fmt.Sprintf("%s: failed: %v", name, err))
}

func (l *looks) Last(_ context.Context, name string) (models.JobRun, bool, error) {
	if r, ok := l.kept[name]; ok {
		return r, true, nil
	}
	if name == jobs.Autopay && l.autopay != nil {
		return *l.autopay, true, nil
	}
	if name != jobs.CatchUp || l.catchUp == nil {
		return models.JobRun{}, false, l.lastErr
	}
	return *l.catchUp, true, nil
}

// next fails the test unless the next run went as want says.
func (l *looks) next(t *testing.T, want string) {
	t.Helper()
	select {
	case got := <-l.ran:
		if got != want {
			t.Errorf("the run: %q, want %q", got, want)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("no run, want %q", want)
	}
}

// working is the paying world's service through prov, its worker's looks
// kept in l.
func working(t *testing.T, w *world, prov payments.Online, l *looks) *payments.Service {
	t.Helper()
	paying(t, w, prov) // for the paying world's settings, which it sets
	return payments.New(w.db, w.rules, w.counts, w.receipts, payments.Options{
		Cards: prov, PayPage: payPage, Now: func() time.Time { return w.clock }, Runs: l,
	}, testsupport.Logger())
}

// run runs a worker until the test ends, and stops it then, failing the test
// if it does not stop.
func run(t *testing.T, worker func(context.Context)) {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		worker(ctx)
	}()
	t.Cleanup(func() {
		stop()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("the worker did not stop")
		}
	})
}

// waiting is n events about payments the provider does not know, waiting for
// their first try, which fails.
func (w *world) waiting(t *testing.T, n int) {
	t.Helper()
	for i := range n {
		e := models.PaymentEvent{
			Provider: devpay.Name, EventID: fmt.Sprintf("evt_dev_%03d", i), EventType: "payment_intent.succeeded",
			Kind: string(provider.EventPayment), OccurredAt: now, ReceivedAt: now, Payload: "{}",
			Status: models.EventPending, NextAttemptAt: &now, ProviderPayment: fmt.Sprintf("pi_dev_unknown_%03d", i),
			CreatedAt: now, UpdatedAt: now,
		}
		if err := w.db.Create(&e).Error; err != nil {
			t.Fatal(err)
		}
	}
}

// The worker looks at once, and again whenever an event comes, without
// waiting for its next look, and keeps how each look went for Settings ›
// Server: idle, how many it tried, or that it could not read what waits. A
// look that finds a full batch looks again at once. It stops with the
// server, keeping what came of a try it was making.
func TestTheEventsWorker(t *testing.T) {
	t.Run("nudged", func(t *testing.T) {
		w := newWorld(t)
		prov := stand()
		box := catching(prov)
		paidOnline(t, w, prov)
		l := newLooks()
		svc := working(t, w, prov, l)
		run(t, svc.RunEvents)
		l.next(t, "payment_events: done")
		box.takeIn(t, prov, svc, "payment_intent.succeeded")
		l.next(t, "payment_events: counted 1")
		if e := w.eventOf(t, "payment_intent.succeeded"); e.Status != models.EventProcessed {
			t.Errorf("the event is %+v", e)
		}
	})

	t.Run("a full batch", func(t *testing.T) {
		w := newWorld(t)
		w.waiting(t, 21)
		l := newLooks()
		run(t, working(t, w, stand(), l).RunEvents)
		l.next(t, "payment_events: counted 20")
		l.next(t, "payment_events: counted 1")
	})

	t.Run("unread", func(t *testing.T) {
		w := newWorld(t)
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "payment_events"})
		l := newLooks()
		run(t, working(t, w, stand(), l).RunEvents)
		l.next(t, "payment_events: failed: read the payment events waiting: "+testsupport.ErrInjected.Error())
	})

	t.Run("stopped mid-look", func(t *testing.T) {
		w := newWorld(t)
		prov := stand()
		box := catching(prov)
		svc, _, _, _ := paidOnline(t, w, prov)
		box.takeIn(t, prov, svc, "payment_intent.succeeded")
		ctx, stop := context.WithCancel(t.Context())
		slow := prov
		slow.reading = stop
		l := newLooks()
		worker := working(t, w, slow, l)
		done := make(chan struct{})
		go func() {
			defer close(done)
			worker.RunEvents(ctx)
		}()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("the worker did not stop")
		}
		// What came of the try is kept all the same; the look is not.
		if e := w.eventOf(t, "payment_intent.succeeded"); e.Status != models.EventProcessed {
			t.Errorf("the event is %+v", e)
		}
		select {
		case got := <-l.ran:
			t.Errorf("the look was kept: %q", got)
		default:
		}
	})

	t.Run("keeping no record", func(t *testing.T) {
		w := newWorld(t)
		prov := stand()
		box := catching(prov)
		svc, _, _, _ := paidOnline(t, w, prov)
		run(t, svc.RunEvents)
		box.takeIn(t, prov, svc, "payment_intent.succeeded")
		deadline := time.Now().Add(10 * time.Second)
		for w.eventOf(t, "payment_intent.succeeded").Status != models.EventProcessed {
			if time.Now().After(deadline) {
				t.Fatal("the worker did not apply the event")
			}
			time.Sleep(10 * time.Millisecond)
		}
	})
}

// Each statement the worker sends, failed in turn, fails the look, saying
// what was being done, or fails the event's try, which is kept on the event
// in words that say what was being done, to be tried again.
func TestEveryStatementTheEventsWorkerSendsThatFails(t *testing.T) {
	// Each is an event waiting, from a world of the payments test's own.
	paid := func(t *testing.T, w *world, prov online, box *outbox) *payments.Service {
		svc, _, _, _ := paidOnline(t, w, prov)
		box.takeIn(t, prov, svc, "payment_intent.succeeded")
		return svc
	}
	simulated := func(kind, typ string) func(*testing.T, *world, online, *outbox) *payments.Service {
		return func(t *testing.T, w *world, prov online, box *outbox) *payments.Service {
			svc, _, _, p := paidOnline(t, w, prov)
			if err := prov.Provider.Simulate(t.Context(), devpay.Simulation{Kind: kind, PaymentID: p.ProviderPayment, Amount: 100000}); err != nil {
				t.Fatal(err)
			}
			box.takeIn(t, prov, svc, typ)
			return svc
		}
	}
	disputed := simulated(devpay.SimulateDispute, "charge.dispute.created")
	refunded := simulated(devpay.SimulateRefund, "charge.refunded")
	early := func(t *testing.T, w *world, prov online, box *outbox) *payments.Service {
		harbor, _, _ := harborOwes(t, w)
		svc := paying(t, w, prov)
		try := approving(t, w, prov, svc, harbor, true)
		if err := prov.Provider.Simulate(t.Context(), devpay.Simulation{Kind: devpay.SimulateDispute, PaymentID: try.ProviderPayment}); err != nil {
			t.Fatal(err)
		}
		box.takeIn(t, prov, svc, "charge.dispute.created")
		return svc
	}
	const couldNot = "BillCycle could not apply it: "
	for _, tt := range []struct {
		name  string
		event func(*testing.T, *world, online, *outbox) *payments.Service
		fault testsupport.Fault
		// look is what the look fails with, and why what the try does, the
		// look then failing with nothing.
		look, why string
	}{
		{"reading what waits", paid, testsupport.Fault{Op: testsupport.Query, Table: "payment_events"}, "read the payment events waiting", ""},
		{"holding it", paid, testsupport.Fault{Op: testsupport.Update, Table: "payment_events"}, "hold payment event", ""},
		{"locking it", paid, testsupport.Fault{Op: testsupport.Query, Table: "payment_events", After: 1}, "", couldNot + "find payment event"},
		{"keeping what came of it", paid, testsupport.Fault{Op: testsupport.Update, Table: "payment_events", After: 1}, "keep why payment event", ""},
		{"recording the try", paid, testsupport.Fault{Op: testsupport.Create, Table: "payment_event_tries"}, "record the try at payment event", ""},
		{"finding the try", paid, testsupport.Fault{Op: testsupport.Query, Table: "payment_tries"}, "find the try event", ""},
		{"locking the try", paid, testsupport.Fault{Op: testsupport.Query, Table: "payment_tries", After: 1}, "find the try event", ""},
		{"finding whose the try is", paid, testsupport.Fault{Op: testsupport.Query, Table: "customers"}, "", couldNot + "find the customer of try"},
		{"finding the charge's payment", disputed, testsupport.Fault{Op: testsupport.Query, Table: "payments"}, "find the payment event", ""},
		{"locking the payment", disputed, testsupport.Fault{Op: testsupport.Query, Table: "payments", After: 1}, "find the payment event", ""},
		{"marking it disputed", disputed, testsupport.Fault{Op: testsupport.Update, Table: "payments"}, "", couldNot + "mark PAY-2026-0001 disputed"},
		{"finding whose it is", disputed, testsupport.Fault{Op: testsupport.Query, Table: "customers"}, "", couldNot + "find the payment's customer"},
		{"telling the trail", disputed, testsupport.Fault{Op: testsupport.Create, Table: "activity"}, "", couldNot},
		{"landing the payment first", early, testsupport.Fault{Op: testsupport.Query, Table: "customers"}, "", couldNot + "find the customer of try"},
		{"recording the payment first", early, testsupport.Fault{Op: testsupport.Create, Table: "payments"}, "", couldNot + "record the payment"},
		{"reading the refunds", refunded, testsupport.Fault{Op: testsupport.Query, Table: "refunds"}, "", couldNot + "read the refunds of PAY-2026-0001"},
		{"reading them again", refunded, testsupport.Fault{Op: testsupport.Query, Table: "refunds", After: 1}, "", couldNot + "read the payment's refunds so far"},
		{"reading the payment again", refunded, testsupport.Fault{Op: testsupport.Query, Table: "payments", After: 3}, "find the payment event", ""},
		{"reading what it paid", refunded, testsupport.Fault{Op: testsupport.Query, Table: "payment_allocations"}, "", couldNot + "read what the payment paid"},
		{"recording the refund", refunded, testsupport.Fault{Op: testsupport.Create, Table: "refunds"}, "", couldNot + "record the refund"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			prov := stand()
			box := catching(prov)
			svc := tt.event(t, w, prov, box)
			testsupport.Fail(t, w.db, tt.fault)
			pass, err := svc.ApplyEvents(t.Context())
			if tt.look != "" {
				if err == nil || !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.look) {
					t.Errorf("the look failed with %v, want %q", err, tt.look)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("%v is the client's fault", err)
				}
				return
			}
			if err != nil || pass.Tried != 1 {
				t.Fatalf("ApplyEvents = %+v, %v", pass, err)
			}
			// The event is read through the row chain, which a fault on reading
			// the events through the query chain does not stop.
			var e struct {
				Attempts      int
				LastError     string
				NextAttemptAt *time.Time
			}
			if err := w.db.Raw("SELECT attempts, last_error, next_attempt_at FROM payment_events WHERE status = ?",
				models.EventPending).Scan(&e).Error; err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(e.LastError, tt.why) || !strings.Contains(e.LastError, testsupport.ErrInjected.Error()) ||
				e.Attempts != 1 || e.NextAttemptAt == nil || !e.NextAttemptAt.Equal(now.Add(5*time.Minute)) {
				t.Errorf("the event is %+v, want it to say %q", e, tt.why)
			}
			var tries []models.PaymentEventTry
			if err := w.db.Find(&tries).Error; err != nil || len(tries) != 1 ||
				tries[0].Outcome != models.EventTryFailed || tries[0].Problem != e.LastError {
				t.Errorf("tried %+v, %v", tries, err)
			}
		})
	}
}
