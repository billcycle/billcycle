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

package stripe_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v87/webhook"

	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/services/payments/stripe"
)

func event(id, typ string, object map[string]any) []byte {
	body, err := json.Marshal(map[string]any{
		"id": id, "object": "event", "type": typ, "created": now.Unix(), "api_version": "2020-08-27",
		"data": map[string]any{"object": object},
	})
	if err != nil {
		panic(err)
	}
	return body
}

func signed(body []byte, secret string, at time.Time) http.Header {
	sp := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: body, Secret: secret, Timestamp: at})
	h := http.Header{}
	h.Set(stripe.SignatureHeader, sp.Header)
	return h
}

func TestVerifyWebhook(t *testing.T) {
	p, _ := newProvider(t, "")
	body := event("evt_1", "payment_intent.succeeded", map[string]any{"id": "pi_1", "object": "payment_intent"})
	tests := []struct {
		name   string
		header http.Header
		body   []byte
		ok     bool
	}{
		{"signed", signed(body, webhookSecret, time.Now()), body, true},
		{"unsigned", http.Header{}, body, false},
		{"another secret", signed(body, "whsec_other", time.Now()), body, false},
		{"changed after signing", signed(body, webhookSecret, time.Now()), append(slices.Clone(body), ' '), false},
		{"replayed later", signed(body, webhookSecret, time.Now().Add(-time.Hour)), body, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := p.VerifyWebhook(context.Background(), tt.header, tt.body); (err == nil) != tt.ok {
				t.Fatalf("VerifyWebhook = %v, want ok %v", err, tt.ok)
			}
		})
	}
}

func TestParseEvent(t *testing.T) {
	p, _ := newProvider(t, "")
	paymentIntent := map[string]any{"id": "pi_1", "object": "payment_intent", "customer": "cus_1"}
	paymentWant := provider.Event{Kind: provider.EventPayment, PaymentID: "pi_1", CustomerID: "cus_1"}
	tests := []struct {
		name string
		typ  string
		obj  map[string]any
		want provider.Event
	}{
		{"paid", "payment_intent.succeeded", paymentIntent, paymentWant},
		{"failed", "payment_intent.payment_failed", paymentIntent, paymentWant},
		{"given up", "payment_intent.canceled", paymentIntent, paymentWant},
		{"waiting for the customer", "payment_intent.requires_action", paymentIntent, paymentWant},
		{"processing", "payment_intent.processing", paymentIntent, paymentWant},
		{"a payment, its customer expanded", "payment_intent.succeeded",
			map[string]any{"id": "pi_1", "object": "payment_intent", "customer": map[string]any{"id": "cus_1", "object": "customer"}},
			paymentWant},
		{"a card its network updated", "payment_method.automatically_updated",
			map[string]any{"id": "pm_1", "object": "payment_method", "customer": "cus_1"},
			provider.Event{Kind: provider.EventCardChanged, PaymentMethodID: "pm_1", CustomerID: "cus_1"}},
		{"a card updated", "payment_method.updated",
			map[string]any{"id": "pm_1", "object": "payment_method", "customer": nil},
			provider.Event{Kind: provider.EventCardChanged, PaymentMethodID: "pm_1"}},
		{"a saved method taken off its customer", "payment_method.detached",
			map[string]any{"id": "pm_bank", "object": "payment_method", "customer": nil},
			provider.Event{Kind: provider.EventMethodRemoved, PaymentMethodID: "pm_bank"}},
		{"refunded", "charge.refunded",
			map[string]any{"id": "ch_1", "object": "charge", "customer": "cus_1", "payment_intent": "pi_1"},
			provider.Event{Kind: provider.EventRefunded, ChargeID: "ch_1", PaymentID: "pi_1", CustomerID: "cus_1"}},
		{"a charge changed, as its fee came", "charge.updated",
			map[string]any{"id": "ch_1", "object": "charge", "customer": "cus_1", "payment_intent": "pi_1",
				"balance_transaction": "txn_1"},
			provider.Event{Kind: provider.EventChargeChanged, ChargeID: "ch_1", PaymentID: "pi_1", CustomerID: "cus_1"}},
		{"disputed", "charge.dispute.created",
			map[string]any{"id": "dp_1", "object": "dispute", "charge": "ch_1", "payment_intent": "pi_1"},
			provider.Event{Kind: provider.EventDisputed, ChargeID: "ch_1", PaymentID: "pi_1"}},
		{"a dispute decided", "charge.dispute.closed",
			map[string]any{"id": "dp_1", "object": "dispute", "charge": "ch_1", "payment_intent": "pi_1", "status": "lost"},
			provider.Event{Kind: provider.EventDisputeClosed, ChargeID: "ch_1", PaymentID: "pi_1"}},
		{"a dispute's money back", "charge.dispute.funds_reinstated",
			map[string]any{"id": "dp_1", "object": "dispute", "charge": "ch_1", "payment_intent": "pi_1", "status": "won"},
			provider.Event{Kind: provider.EventDisputeClosed, ChargeID: "ch_1", PaymentID: "pi_1"}},
		{"something else", "customer.updated",
			map[string]any{"id": "cus_1", "object": "customer"},
			provider.Event{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := p.ParseEvent(event("evt_1", tt.typ, tt.obj))
			if err != nil {
				t.Fatal(err)
			}
			tt.want.ID, tt.want.Type, tt.want.OccurredAt = "evt_1", tt.typ, now
			if got != tt.want {
				t.Fatalf("ParseEvent = %+v, want %+v", got, tt.want)
			}
		})
	}
	for _, bad := range []string{`not json`, `{"id":"evt_1","object":"charge","type":"charge.refunded"}`,
		`{"id":"","object":"event","type":"charge.refunded"}`,
		`{"id":"evt_1","object":"event","type":"charge.refunded","data":{"object":"ch_1"}}`,
		`{"id":"evt_1","object":"event","type":"charge.refunded","data":{"object":{"id":"ch_1","payment_intent":5}}}`} {
		if _, err := p.ParseEvent([]byte(bad)); err == nil {
			t.Fatalf("ParseEvent(%s) read it", bad)
		}
	}
}

func TestEventTypes(t *testing.T) {
	want := []string{
		"charge.dispute.closed", "charge.dispute.created", "charge.dispute.funds_reinstated", "charge.refunded",
		"charge.updated",
		"payment_intent.canceled", "payment_intent.payment_failed", "payment_intent.processing",
		"payment_intent.requires_action", "payment_intent.succeeded",
		"payment_method.automatically_updated", "payment_method.detached", "payment_method.updated",
	}
	if got := stripe.EventTypes(); !slices.Equal(got, want) {
		t.Fatalf("EventTypes = %v", got)
	}
}

func TestEvents(t *testing.T) {
	p, f := newProvider(t, "")
	pages := 0
	f.on(http.MethodGet, "/v1/events", func(form url.Values) (int, any) {
		pages++
		if form.Get("starting_after") == "" {
			page := list(
				json.RawMessage(event("evt_3", "payment_intent.succeeded",
					map[string]any{"id": "pi_1", "object": "payment_intent", "customer": "cus_1"})),
				json.RawMessage(event("evt_2", "charge.dispute.created",
					map[string]any{"id": "dp_1", "object": "dispute", "charge": "ch_2", "payment_intent": "pi_2"})),
			)
			page["has_more"] = true
			return http.StatusOK, page
		}
		return http.StatusOK, list(
			json.RawMessage(event("evt_1", "charge.refunded", map[string]any{"id": "ch_1", "object": "charge",
				"customer": "cus_1", "payment_intent": "pi_1", "billing_details": map[string]any{"name": "Jo"}})),
		)
	})
	since, until := now.Add(-2*time.Hour), now.Add(-5*time.Minute)
	bodies, err := p.Events(context.Background(), since, until)
	if err != nil || len(bodies) != 3 || pages != 2 {
		t.Fatalf("Events = %d, %v after %d pages", len(bodies), err, pages)
	}
	sent := f.called(http.MethodGet, "/v1/events")[0].form
	want := map[string]string{
		"created[gte]": strconv.FormatInt(since.Unix(), 10), "created[lt]": strconv.FormatInt(until.Unix(), 10),
	}
	for i, typ := range stripe.EventTypes() {
		want["types["+strconv.Itoa(i)+"]"] = typ
	}
	wantForm(t, sent, want, []string{"types[" + strconv.Itoa(len(stripe.EventTypes())) + "]"})

	// Each reads as the event delivered would have.
	wantEvents := []provider.Event{
		{ID: "evt_3", Type: "payment_intent.succeeded", Kind: provider.EventPayment, PaymentID: "pi_1", CustomerID: "cus_1", OccurredAt: now},
		{ID: "evt_2", Type: "charge.dispute.created", Kind: provider.EventDisputed, ChargeID: "ch_2", PaymentID: "pi_2", OccurredAt: now},
		{ID: "evt_1", Type: "charge.refunded", Kind: provider.EventRefunded, ChargeID: "ch_1", PaymentID: "pi_1", CustomerID: "cus_1", OccurredAt: now},
	}
	for i, body := range bodies {
		got, err := p.ParseEvent(body)
		if err != nil || got != wantEvents[i] {
			t.Fatalf("event %d = %+v, %v; want %+v", i, got, err, wantEvents[i])
		}
	}

	f.on(http.MethodGet, "/v1/events", stripeError(http.StatusInternalServerError, "api_error", "", "down", nil))
	_, err = p.Events(context.Background(), since, until)
	wantErr(t, err, provider.ErrUnavailable)

	before := f.requests()
	if got, err := p.Events(context.Background(), until, until); err != nil || got != nil || f.requests() != before {
		t.Fatalf("an empty window = %v, %v after %d requests", got, err, f.requests()-before)
	}
}
