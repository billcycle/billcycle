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

package devpay_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/provider"
)

// paid makes a payment of amount that goes through.
func paid(t *testing.T, p *devpay.Provider, ref string, amount int64) provider.Result {
	t.Helper()
	r, err := p.Pay(context.Background(), provider.Request{
		Reference: ref, Customer: customer(t, p), Amount: amount, Currency: "usd", ConfirmationToken: token(visa),
	})
	if err != nil || r.Status != provider.Succeeded {
		t.Fatalf("Pay = %+v, %v", r, err)
	}
	return r
}

func TestRefund(t *testing.T) {
	ctx := context.Background()
	t.Run("part, then the rest", func(t *testing.T) {
		p, s, _ := newProvider(t)
		r := paid(t, p, "pay_1", 1000)
		part, err := p.Refund(ctx, provider.RefundRequest{Reference: "ref_1", PaymentID: r.ID, Amount: 300})
		if err != nil || part.Amount != 300 || part.Currency != "usd" || !strings.HasPrefix(part.ID, "re_dev_") {
			t.Fatalf("Refund = %+v, %v", part, err)
		}
		again, err := p.Refund(ctx, provider.RefundRequest{Reference: "ref_1", PaymentID: r.ID, Amount: 300})
		if err != nil || again.ID != part.ID {
			t.Errorf("sent again = %+v, %v; want %s", again, err, part.ID)
		}
		if _, err := p.Refund(ctx, provider.RefundRequest{Reference: "ref_2", PaymentID: r.ID, Amount: 701}); err == nil ||
			errors.Is(err, provider.ErrNothingToRefund) {
			t.Errorf("more than is left = %v, want a mistake of BillCycle's", err)
		}
		rest, err := p.Refund(ctx, provider.RefundRequest{Reference: "ref_3", PaymentID: r.ID})
		if err != nil || rest.Amount != 700 {
			t.Errorf("the rest = %+v, %v; want 700", rest, err)
		}
		if _, err := p.Refund(ctx, provider.RefundRequest{Reference: "ref_4", PaymentID: r.ID}); !errors.Is(err, provider.ErrNothingToRefund) {
			t.Errorf("nothing left = %v, want ErrNothingToRefund", err)
		}
		ch, err := p.Charge(ctx, r.ChargeID)
		if err != nil || ch.ID != r.ChargeID || ch.PaymentID != r.ID || ch.Amount != 1000 || ch.AmountRefunded != 1000 ||
			len(ch.Refunds) != 2 || ch.Refunds[0].ID != part.ID || ch.Refunds[1].ID != rest.ID || ch.Disputed {
			t.Errorf("Charge = %+v, %v", ch, err)
		}
		events := s.events(t, p)
		var refunds []provider.Event
		for _, e := range events {
			if e.Type == "charge.refunded" {
				refunds = append(refunds, e)
			}
		}
		if len(refunds) != 2 || refunds[0].Kind != provider.EventRefunded || refunds[0].ChargeID != r.ChargeID ||
			refunds[0].PaymentID != r.ID || refunds[0].CustomerID != r.Customer {
			t.Errorf("refund events = %+v", refunds)
		}
	})
	t.Run("a payment from before a restart", func(t *testing.T) {
		p, _, _ := newProvider(t)
		got, err := p.Refund(ctx, provider.RefundRequest{Reference: "ref_1", PaymentID: "pi_dev_old", Amount: 500})
		if err != nil || got.Amount != 500 {
			t.Fatalf("Refund = %+v, %v", got, err)
		}
		// Recorded as of what was refunded, so nothing is left.
		if _, err := p.Refund(ctx, provider.RefundRequest{Reference: "ref_2", PaymentID: "pi_dev_old"}); !errors.Is(err, provider.ErrNothingToRefund) {
			t.Errorf("again = %v, want ErrNothingToRefund", err)
		}
		if _, err := p.Refund(ctx, provider.RefundRequest{Reference: "ref_3", PaymentID: "pi_dev_older"}); !errors.Is(err, provider.ErrNotFound) {
			t.Errorf("all of a payment nobody remembers = %v, want ErrNotFound", err)
		}
	})
	t.Run("less than nothing", func(t *testing.T) {
		p, _, _ := newProvider(t)
		r := paid(t, p, "pay_1", 1000)
		_, err := p.Refund(ctx, provider.RefundRequest{Reference: "ref_1", PaymentID: r.ID, Amount: -1})
		if err == nil || errors.Is(err, provider.ErrNothingToRefund) || errors.Is(err, provider.ErrNotFound) {
			t.Errorf("Refund = %v, want a mistake of BillCycle's", err)
		}
	})
	t.Run("a payment that never went through", func(t *testing.T) {
		p, _, _ := newProvider(t)
		r, _ := p.Pay(ctx, provider.Request{
			Reference: "pay_1", Customer: customer(t, p), Amount: 1000, Currency: "usd", ConfirmationToken: token(declinedCard),
		})
		if _, err := p.Refund(ctx, provider.RefundRequest{Reference: "ref_1", PaymentID: r.ID}); !errors.Is(err, provider.ErrNothingToRefund) {
			t.Errorf("Refund = %v, want ErrNothingToRefund", err)
		}
	})
	if _, err := (func() (provider.Charge, error) {
		p, _, _ := newProvider(t)
		return p.Charge(ctx, "ch_dev_nothing")
	})(); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("Charge of nothing = %v, want ErrNotFound", err)
	}
}

func TestSimulate(t *testing.T) {
	ctx := context.Background()
	t.Run("a refund in the dashboard", func(t *testing.T) {
		p, s, _ := newProvider(t)
		r := paid(t, p, "pay_1", 1499)
		if err := p.Simulate(ctx, devpay.Simulation{Kind: devpay.SimulateRefund, PaymentID: r.ID}); err != nil {
			t.Fatal(err)
		}
		// Delivered before Simulate returned: not flushed here.
		s.mu.Lock()
		last := string(s.bodies[len(s.bodies)-1])
		s.mu.Unlock()
		if !strings.Contains(last, `"charge.refunded"`) {
			t.Errorf("the last event delivered when Simulate returned = %s", last)
		}
		ch, _ := p.Charge(ctx, r.ChargeID)
		if ch.AmountRefunded != 1499 {
			t.Errorf("refunded %d, want all of it", ch.AmountRefunded)
		}
		if err := p.Simulate(ctx, devpay.Simulation{Kind: devpay.SimulateRefund, ChargeID: r.ChargeID}); status(err) != http.StatusConflict {
			t.Errorf("refunding again = %v, want 409", err)
		}
	})
	t.Run("a chargeback", func(t *testing.T) {
		p, s, _ := newProvider(t)
		r := paid(t, p, "pay_1", 1499)
		if err := p.Simulate(ctx, devpay.Simulation{Kind: devpay.SimulateDispute, ChargeID: r.ChargeID}); err != nil {
			t.Fatal(err)
		}
		ch, _ := p.Charge(ctx, r.ChargeID)
		if !ch.Disputed {
			t.Error("the charge is not disputed")
		}
		events := s.events(t, p)
		last := events[len(events)-1]
		// Stripe's dispute names the charge and its payment, not the
		// customer.
		if last.Type != "charge.dispute.created" || last.Kind != provider.EventDisputed || last.ChargeID != r.ChargeID ||
			last.PaymentID != r.ID || last.CustomerID != "" {
			t.Errorf("event = %+v", last)
		}
		if _, err := p.Refund(ctx, provider.RefundRequest{Reference: "ref_1", PaymentID: r.ID}); !errors.Is(err, provider.ErrNothingToRefund) {
			t.Errorf("refunding a disputed payment = %v, want ErrNothingToRefund", err)
		}
		if err := p.Simulate(ctx, devpay.Simulation{Kind: devpay.SimulateDispute, PaymentID: r.ID}); status(err) != http.StatusConflict {
			t.Errorf("disputing twice = %v, want 409", err)
		}
	})
	// The bank decides a dispute as Stripe's test mode does with the evidence
	// it is given: won, the charge can be refunded again; lost, it cannot, as
	// the money is the card holder's. Either way Stripe says so with
	// charge.dispute.closed, and the charge read back says how it ended.
	for _, tt := range []struct {
		kind       string
		status     provider.DisputeStatus
		refundable bool
	}{
		{devpay.SimulateDisputeWon, provider.DisputeWon, true},
		{devpay.SimulateDisputeLost, provider.DisputeLost, false},
	} {
		t.Run("a chargeback "+string(tt.status), func(t *testing.T) {
			p, s, _ := newProvider(t)
			r := paid(t, p, "pay_1", 1499)
			if err := p.Simulate(ctx, devpay.Simulation{Kind: tt.kind, PaymentID: r.ID}); status(err) != http.StatusConflict {
				t.Errorf("deciding a dispute never made = %v, want 409", err)
			}
			if err := p.Simulate(ctx, devpay.Simulation{Kind: devpay.SimulateRefund, PaymentID: r.ID, Amount: 499}); err != nil {
				t.Fatal(err)
			}
			if err := p.Simulate(ctx, devpay.Simulation{Kind: devpay.SimulateDispute, PaymentID: r.ID}); err != nil {
				t.Fatal(err)
			}
			if ch, _ := p.Charge(ctx, r.ChargeID); ch.Dispute == nil || ch.Dispute.Status != provider.DisputeOpen ||
				ch.Dispute.Amount != 1000 || !strings.HasPrefix(ch.Dispute.ID, "du_dev_") {
				t.Errorf("the charge disputed is %+v", ch)
			}
			if err := p.Simulate(ctx, devpay.Simulation{Kind: tt.kind, PaymentID: r.ID}); err != nil {
				t.Fatal(err)
			}
			events := s.events(t, p)
			if last := events[len(events)-1]; last.Type != "charge.dispute.closed" ||
				last.Kind != provider.EventDisputeClosed || last.ChargeID != r.ChargeID || last.PaymentID != r.ID {
				t.Errorf("event = %+v", last)
			}
			ch, _ := p.Charge(ctx, r.ChargeID)
			if !ch.Disputed || ch.Dispute == nil || ch.Dispute.Status != tt.status || ch.Dispute.Amount != 1000 {
				t.Errorf("the charge decided is %+v", ch)
			}
			if err := p.Simulate(ctx, devpay.Simulation{Kind: tt.kind, PaymentID: r.ID}); status(err) != http.StatusConflict {
				t.Errorf("deciding it twice = %v, want 409", err)
			}
			_, err := p.Refund(ctx, provider.RefundRequest{Reference: "ref_2", PaymentID: r.ID, Amount: 100})
			if refunded := err == nil; refunded != tt.refundable {
				t.Errorf("refunding it after = %v", err)
			}
		})
	}
	// A loss undone later, by a late win or a dispute withdrawn late, reads
	// as won, which Stripe tells of with charge.dispute.funds_reinstated, and
	// the charge can be refunded again. Only a loss is undone.
	t.Run("a chargeback lost, then reversed", func(t *testing.T) {
		p, s, _ := newProvider(t)
		r := paid(t, p, "pay_1", 1499)
		reverse := devpay.Simulation{Kind: devpay.SimulateDisputeReversed, PaymentID: r.ID}
		if err := p.Simulate(ctx, reverse); status(err) != http.StatusConflict {
			t.Errorf("reversing a dispute never made = %v, want 409", err)
		}
		for _, kind := range []string{devpay.SimulateDispute, devpay.SimulateDisputeLost} {
			if err := p.Simulate(ctx, devpay.Simulation{Kind: kind, PaymentID: r.ID}); err != nil {
				t.Fatal(err)
			}
		}
		if err := p.Simulate(ctx, reverse); err != nil {
			t.Fatal(err)
		}
		events := s.events(t, p)
		if last := events[len(events)-1]; last.Type != "charge.dispute.funds_reinstated" ||
			last.Kind != provider.EventDisputeClosed || last.ChargeID != r.ChargeID {
			t.Errorf("event = %+v", last)
		}
		if ch, _ := p.Charge(ctx, r.ChargeID); ch.Dispute == nil || ch.Dispute.Status != provider.DisputeWon {
			t.Errorf("the charge reversed is %+v", ch)
		}
		if err := p.Simulate(ctx, reverse); status(err) != http.StatusConflict {
			t.Errorf("reversing it twice = %v, want 409", err)
		}
		if _, err := p.Refund(ctx, provider.RefundRequest{Reference: "ref_2", PaymentID: r.ID, Amount: 100}); err != nil {
			t.Errorf("refunding it after = %v", err)
		}
	})
	t.Run("a chargeback reversed after a restart", func(t *testing.T) {
		p, s, _ := newProvider(t)
		err := p.Simulate(ctx, devpay.Simulation{
			Kind: devpay.SimulateDisputeReversed, PaymentID: "pi_dev_old", Customer: "cus_dev_old", Currency: "USD",
			Amount: 800,
		})
		if err != nil {
			t.Fatal(err)
		}
		events := s.events(t, p)
		if len(events) != 1 || events[0].Type != "charge.dispute.funds_reinstated" {
			t.Fatalf("events = %+v", events)
		}
		if ch, err := p.Charge(ctx, events[0].ChargeID); err != nil || ch.Dispute == nil ||
			ch.Dispute.Status != provider.DisputeWon || ch.Dispute.Amount != 800 {
			t.Errorf("Charge = %+v, %v", ch, err)
		}
	})
	t.Run("a chargeback decided after a restart", func(t *testing.T) {
		p, s, _ := newProvider(t)
		err := p.Simulate(ctx, devpay.Simulation{
			Kind: devpay.SimulateDisputeLost, PaymentID: "pi_dev_old", Customer: "cus_dev_old", Currency: "USD", Amount: 800,
		})
		if err != nil {
			t.Fatal(err)
		}
		events := s.events(t, p)
		if len(events) != 1 || events[0].Type != "charge.dispute.closed" || events[0].PaymentID != "pi_dev_old" {
			t.Fatalf("events = %+v", events)
		}
		if ch, err := p.Charge(ctx, events[0].ChargeID); err != nil || ch.Dispute == nil ||
			ch.Dispute.Status != provider.DisputeLost || ch.Dispute.Amount != 800 {
			t.Errorf("Charge = %+v, %v", ch, err)
		}
	})
	t.Run("a payment from before a restart", func(t *testing.T) {
		p, s, _ := newProvider(t)
		err := p.Simulate(ctx, devpay.Simulation{
			Kind: devpay.SimulateRefund, PaymentID: "pi_dev_old", ChargeID: "ch_dev_old", Customer: "cus_dev_old",
			Currency: "USD", Amount: 800,
		})
		if err != nil {
			t.Fatal(err)
		}
		ch, err := p.Charge(ctx, "ch_dev_old")
		if err != nil || ch.PaymentID != "pi_dev_old" || ch.Amount != 800 || ch.AmountRefunded != 800 || ch.Currency != "usd" {
			t.Errorf("Charge = %+v, %v", ch, err)
		}
		events := s.events(t, p)
		if len(events) != 1 || events[0].ChargeID != "ch_dev_old" || events[0].CustomerID != "cus_dev_old" {
			t.Errorf("events = %+v", events)
		}
		err = p.Simulate(ctx, devpay.Simulation{Kind: devpay.SimulateDispute, PaymentID: "pi_dev_old"})
		if err != nil {
			t.Errorf("disputing the recorded payment = %v", err)
		}
	})
	t.Run("a payment from before a restart, named without its charge", func(t *testing.T) {
		p, s, _ := newProvider(t)
		err := p.Simulate(ctx, devpay.Simulation{
			Kind: devpay.SimulateRefund, PaymentID: "pi_dev_old", Customer: "cus_dev_old", Currency: "USD", Amount: 800,
		})
		if err != nil {
			t.Fatal(err)
		}
		events := s.events(t, p)
		if len(events) != 1 || !strings.HasPrefix(events[0].ChargeID, "ch_dev_") || events[0].PaymentID != "pi_dev_old" {
			t.Fatalf("events = %+v, want one naming a charge made for it", events)
		}
		if ch, err := p.Charge(ctx, events[0].ChargeID); err != nil || ch.Amount != 800 || ch.AmountRefunded != 800 {
			t.Errorf("Charge = %+v, %v", ch, err)
		}
	})
	t.Run("what it refuses", func(t *testing.T) {
		p, _, _ := newProvider(t)
		r := paid(t, p, "pay_1", 1499)
		tests := []struct {
			name   string
			sim    devpay.Simulation
			status int
		}{
			{"no kind", devpay.Simulation{PaymentID: r.ID}, http.StatusUnprocessableEntity},
			{"a kind it doesn't know", devpay.Simulation{Kind: "autopay", PaymentID: r.ID}, http.StatusUnprocessableEntity},
			{"a dispute decided, of nothing named", devpay.Simulation{Kind: devpay.SimulateDisputeWon, Amount: 100}, http.StatusNotFound},
			{"below zero", devpay.Simulation{Kind: devpay.SimulateRefund, PaymentID: r.ID, Amount: -1}, http.StatusUnprocessableEntity},
			{"more than it was", devpay.Simulation{Kind: devpay.SimulateRefund, PaymentID: r.ID, Amount: 1500}, http.StatusUnprocessableEntity},
			{"nobody remembers it, and no amount", devpay.Simulation{Kind: devpay.SimulateRefund, PaymentID: "pi_dev_old"}, http.StatusNotFound},
			{"nothing named", devpay.Simulation{Kind: devpay.SimulateDispute, Amount: 100}, http.StatusNotFound},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if err := p.Simulate(ctx, tt.sim); status(err) != tt.status {
					t.Errorf("Simulate = %v, want %d", err, tt.status)
				}
			})
		}
	})
}

func TestTheDisputedCard(t *testing.T) {
	ctx := context.Background()
	t.Run("paid with", func(t *testing.T) {
		p, s, _ := newProvider(t)
		r, err := p.Pay(ctx, provider.Request{
			Reference: "pay_1", Customer: customer(t, p), Amount: 1499, Currency: "usd", ConfirmationToken: token(disputed),
		})
		if err != nil || r.Status != provider.Succeeded || r.ChargeID == "" {
			t.Fatalf("Pay = %+v, %v; want it gone through", r, err)
		}
		events := s.events(t, p)
		if len(events) != 2 || events[0].Type != "payment_intent.succeeded" {
			t.Fatalf("events = %+v, want the payment's and then the dispute's", events)
		}
		if e := events[1]; e.Type != "charge.dispute.created" || e.ChargeID != r.ChargeID || e.PaymentID != r.ID {
			t.Errorf("the dispute's event = %+v", e)
		}
		if ch, err := p.Charge(ctx, r.ChargeID); err != nil || !ch.Disputed {
			t.Errorf("Charge = %+v, %v; want it disputed", ch, err)
		}
		if _, err := p.Refund(ctx, provider.RefundRequest{Reference: "ref_1", PaymentID: r.ID}); !errors.Is(err, provider.ErrNothingToRefund) {
			t.Errorf("refunding it = %v, want ErrNothingToRefund", err)
		}
	})
	t.Run("saved, and charged with nobody there", func(t *testing.T) {
		p, s, _ := newProvider(t)
		cus := customer(t, p)
		card := saved(t, p, cus, token(disputed))
		r, err := p.Pay(ctx, provider.Request{
			Reference: "pay_1", Customer: cus, Amount: 1499, Currency: "usd", PaymentMethod: card, OffSession: true,
		})
		if err != nil || r.Status != provider.Succeeded {
			t.Fatalf("Pay = %+v, %v", r, err)
		}
		if got := s.types(t, p); strings.Join(got, " ") != "setup_intent.succeeded payment_intent.succeeded charge.dispute.created" {
			t.Errorf("events = %v", got)
		}
	})
	t.Run("expired since it was saved", func(t *testing.T) {
		// A payment that never went through has nothing to dispute.
		p, s, c := newProvider(t)
		cus := customer(t, p)
		card := saved(t, p, cus, devpay.Token(disputed, 12, 2026))
		c.advance(31 * 24 * time.Hour)
		r, err := p.Pay(ctx, provider.Request{
			Reference: "pay_1", Customer: cus, Amount: 1499, Currency: "usd", PaymentMethod: card,
		})
		if err != nil || r.Status != provider.Failed {
			t.Fatalf("Pay = %+v, %v; want it declined", r, err)
		}
		if got := s.types(t, p); strings.Join(got, " ") != "setup_intent.succeeded payment_intent.payment_failed" {
			t.Errorf("events = %v", got)
		}
	})
}
