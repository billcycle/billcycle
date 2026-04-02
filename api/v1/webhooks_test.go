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

package v1_test

import (
	"bytes"
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
)

// sentEvent is an event the stand-in sent, as it sent it.
type sentEvent struct {
	header http.Header
	body   []byte
}

// catchEvents has the stand-in send its events to the test rather than
// nowhere, and returns what it sent of type typ, once a test has made it
// send them.
func (a *api) catchEvents() func(typ string) []sentEvent {
	a.t.Helper()
	var (
		mu   sync.Mutex
		sent []sentEvent
	)
	a.bank.Attach(func(_ context.Context, header http.Header, body []byte) error {
		mu.Lock()
		defer mu.Unlock()
		sent = append(sent, sentEvent{header: header, body: body})
		return nil
	})
	return func(typ string) []sentEvent {
		a.t.Helper()
		if err := a.bank.Flush(a.t.Context()); err != nil {
			a.t.Fatal(err)
		}
		mu.Lock()
		defer mu.Unlock()
		var out []sentEvent
		for _, s := range sent {
			if bytes.Contains(s.body, []byte(`"type":"`+typ+`"`)) {
				out = append(out, s)
			}
		}
		return out
	}
}

// The stand-in's events are taken in at the address its name gives, needing
// no sign-in, as the body as it came: each is kept once, and answered with no
// content however often it comes. One changed on the way, one sent to another
// provider's address, and one too large are refused, and nothing is kept of
// them.
func TestTakingInPaymentEvents(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	sent := sentDraft(t, a, sam)
	events := a.catchEvents()
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel,
		body: paying(sent.Number, cardPays)}), http.StatusCreated, "")
	succeeded := events("payment_intent.succeeded")
	if len(succeeded) != 1 {
		t.Fatalf("the stand-in sent %d events of the payment, want 1", len(succeeded))
	}
	ev := succeeded[0]
	signed := map[string]string{devpay.SignatureHeader: ev.header.Get(devpay.SignatureHeader)}

	for range 2 {
		rec := a.do(request{method: http.MethodPost, path: "/api/v1/webhooks/dev", raw: ev.body, header: signed})
		expect(t, rec, http.StatusNoContent, "")
	}
	if n := a.rows(&models.PaymentEvent{}, "event_type = ? AND status = ?", "payment_intent.succeeded",
		models.EventPending); n != 1 {
		t.Fatalf("%d events kept, want the one", n)
	}

	changed := bytes.Replace(ev.body, []byte(`"payment_intent.succeeded"`), []byte(`"payment_intent.canceled"`), 1)
	tests := []struct {
		name, path string
		body       []byte
		status     int
		code       string
	}{
		{"changed on the way", "/api/v1/webhooks/dev", changed, http.StatusBadRequest, "invalid_signature"},
		{"sent to another provider's address", "/api/v1/webhooks/stripe", ev.body, http.StatusNotFound, "not_found"},
		{"too large", "/api/v1/webhooks/dev", bytes.Repeat([]byte(" "), payments.MaxEvent+1),
			http.StatusRequestEntityTooLarge, "too_large"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := a.do(request{method: http.MethodPost, path: tt.path, raw: tt.body, header: signed})
			expect(t, rec, tt.status, tt.code)
		})
	}
	if n := a.rows(&models.PaymentEvent{}); n != 1 {
		t.Errorf("%d events kept, want the one", n)
	}
}

// A server whose Stripe keys are not saved yet asks Stripe to send its events
// again later, by when they may be.
func TestPaymentEventsWaitForStripesKeys(t *testing.T) {
	a := newAPI(t, "https://billing.fjordworks.example")
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/webhooks/stripe",
		raw:    []byte(`{"id":"evt_1QdXr2Ke8bT4Lw2e","object":"event","type":"payment_intent.succeeded"}`),
		header: map[string]string{"Stripe-Signature": "t=1796320920,v1=00"}})
	expect(t, rec, http.StatusServiceUnavailable, "unavailable")
	if n := a.rows(&models.PaymentEvent{}); n != 0 {
		t.Errorf("%d events kept, want none", n)
	}
}
