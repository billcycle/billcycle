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
	"net/http"
	"testing"
	"time"

	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

func TestEventsAreSignedAndRead(t *testing.T) {
	p, s, _ := newProvider(t)
	r := paid(t, p, "pay_1", 1499)
	flush(t, p)
	s.mu.Lock()
	header, body := s.headers[0], s.bodies[0]
	s.mu.Unlock()

	if err := p.VerifyWebhook(context.Background(), header, body); err != nil {
		t.Fatalf("VerifyWebhook = %v", err)
	}
	tampered := append([]byte(nil), body...)
	tampered[len(tampered)-2] ^= 1
	if err := p.VerifyWebhook(context.Background(), header, tampered); err == nil {
		t.Error("a changed body verified")
	}
	if err := p.VerifyWebhook(context.Background(), http.Header{}, body); err == nil {
		t.Error("a body with no signature verified")
	}
	other, _, _ := newProvider(t)
	if err := other.VerifyWebhook(context.Background(), header, body); err == nil {
		t.Error("another provider's signature verified: each signs with its own secret")
	}

	e, err := p.ParseEvent(body)
	if err != nil {
		t.Fatal(err)
	}
	if e.Type != "payment_intent.succeeded" || e.Kind != provider.EventPayment || e.PaymentID != r.ID ||
		e.CustomerID != r.Customer || !e.OccurredAt.Equal(start) || e.ID == "" {
		t.Errorf("ParseEvent = %+v", e)
	}
}

func TestParseEvent(t *testing.T) {
	p, _, _ := newProvider(t)
	tests := []struct {
		name, body string
		kind       provider.EventKind
		bad        bool
	}{
		{"a payment failing", `{"id":"evt_1","type":"payment_intent.payment_failed","created":1,"payment_intent":"pi_1"}`, provider.EventPayment, false},
		{"a payment given up", `{"id":"evt_1","type":"payment_intent.canceled","created":1,"payment_intent":"pi_1"}`, provider.EventPayment, false},
		{"a refund", `{"id":"evt_1","type":"charge.refunded","created":1,"charge":"ch_1"}`, provider.EventRefunded, false},
		{"a chargeback", `{"id":"evt_1","type":"charge.dispute.created","created":1,"charge":"ch_1"}`, provider.EventDisputed, false},
		{"a chargeback decided", `{"id":"evt_1","type":"charge.dispute.closed","created":1,"charge":"ch_1"}`, provider.EventDisputeClosed, false},
		{"a card updated", `{"id":"evt_1","type":"payment_method.automatically_updated","created":1,"payment_method":"pm_1"}`, provider.EventCardChanged, false},
		{"a card saved", `{"id":"evt_1","type":"setup_intent.succeeded","created":1,"setup_intent":"seti_1"}`, "", false},
		{"something else", `{"id":"evt_1","type":"customer.created","created":1}`, "", false},
		{"not JSON", `nope`, "", true},
		{"a field it doesn't know", `{"id":"evt_1","type":"charge.refunded","created":1,"amount":5}`, "", true},
		{"no ID", `{"type":"charge.refunded","created":1}`, "", true},
		{"no type", `{"id":"evt_1","created":1}`, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, err := p.ParseEvent([]byte(tt.body))
			if tt.bad {
				if err == nil {
					t.Errorf("ParseEvent read %+v", e)
				}
				return
			}
			if err != nil || e.Kind != tt.kind {
				t.Errorf("ParseEvent = %+v, %v; want kind %q", e, err, tt.kind)
			}
		})
	}
}

func TestEventsListsAWindow(t *testing.T) {
	ctx := context.Background()
	c := &clock{t: start}
	p := devpay.New(devpay.Options{Now: c.now}, testsupport.Logger())
	// Not attached yet: the event is kept for the catch-up, and delivered to
	// nobody.
	first := paid(t, p, "pay_1", 1499)
	s := &sink{}
	p.Attach(s.deliver)
	c.advance(time.Hour)
	second := paid(t, p, "pay_2", 1499)
	cus := customer(t, p)
	if _, err := p.SaveMethod(ctx, provider.SetupRequest{Customer: cus, ConfirmationToken: token(visa)}); err != nil {
		t.Fatal(err)
	}
	if got := s.events(t, p); len(got) != 2 || got[0].PaymentID != second.ID {
		t.Errorf("delivered = %+v, want the second payment and the card saved", got)
	}

	payments := func(since, until time.Time) []string {
		t.Helper()
		bodies, err := p.Events(ctx, since, until)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, b := range bodies {
			e, err := p.ParseEvent(b)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, e.PaymentID)
		}
		return out
	}
	later := start.Add(time.Hour)
	tests := []struct {
		name         string
		since, until time.Time
		want         []string
	}{
		{"both, and not the card saved, which BillCycle ignores", start, later.Add(time.Second), []string{first.ID, second.ID}},
		{"the first", start, start.Add(time.Minute), []string{first.ID}},
		{"until is not in it", start, later, []string{first.ID}},
		{"since is", later, later.Add(time.Second), []string{second.ID}},
		{"after both", later.Add(time.Second), later.Add(time.Hour), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := payments(tt.since, tt.until)
			if len(got) != len(tt.want) {
				t.Fatalf("Events = %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("Events = %v, want %v", got, tt.want)
				}
			}
		})
	}
}

// TestDeliveryIsNotTheCallers checks that a payment is answered while its
// event waits to be delivered: BillCycle may ask for one while it holds a
// transaction that the intake, storing the event, would wait for.
func TestDeliveryIsNotTheCallers(t *testing.T) {
	c := &clock{t: start}
	p := devpay.New(devpay.Options{Now: c.now}, testsupport.Logger())
	release := make(chan struct{})
	var order []string
	p.Attach(func(_ context.Context, _ http.Header, body []byte) error {
		<-release
		e, err := p.ParseEvent(body)
		if err != nil {
			return err
		}
		order = append(order, e.PaymentID)
		return nil
	})
	answered := make(chan []string, 1)
	go func() {
		var ids []string
		for _, ref := range []string{"pay_1", "pay_2", "pay_3"} {
			r, err := p.Pay(context.Background(), provider.Request{
				Reference: ref, Customer: "cus_dev_jo", Amount: 1499, Currency: "usd", ConfirmationToken: token(visa),
			})
			if err != nil {
				t.Error(err)
			}
			ids = append(ids, r.ID)
		}
		answered <- ids
	}()
	var ids []string
	select {
	case ids = <-answered:
	case <-time.After(5 * time.Second):
		t.Fatal("Pay waited for its event to be delivered")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := p.Flush(ctx); err == nil {
		t.Error("Flush returned while the events were still waiting")
	}
	close(release)
	flush(t, p)
	if len(order) != 3 || order[0] != ids[0] || order[1] != ids[1] || order[2] != ids[2] {
		t.Errorf("delivered %v, want %v in that order", order, ids)
	}
}
