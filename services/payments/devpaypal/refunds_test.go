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

package devpaypal_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/payments/paypal"
	"github.com/billcycle/billcycle/services/payments/provider"
)

// events are the events the stand-in handed over since last asked, as
// PayPal's adapter reads them.
func (s *sent) events(t *testing.T, p *devpaypal.Provider) []provider.Event {
	t.Helper()
	if err := p.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]provider.Event, 0, len(s.body))
	for i, b := range s.body {
		if err := p.VerifyWebhook(t.Context(), s.header[i], b); err != nil {
			t.Fatal(err)
		}
		ev, err := paypal.ReadEvent(b)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, ev)
	}
	s.header, s.body = nil, nil
	return out
}

// paid is an order of $2,337.30 made with reference ref, which the payer
// approved and PayPal captured, its event handed over and forgotten.
func paid(t *testing.T, p *devpaypal.Provider, s *sent, ref string) provider.Result {
	t.Helper()
	res := order(t, p, ref)
	if _, err := p.Approve(t.Context(), res.ID, devpaypal.AnswerApprove, ""); err != nil {
		t.Fatal(err)
	}
	done, err := p.Complete(t.Context(), res.ID)
	if err != nil || done.Status != provider.Succeeded {
		t.Fatalf("Complete = %+v, %v", done, err)
	}
	s.events(t, p)
	return done
}

// A capture is refunded through the stand-in as PayPal refunds one: part of
// it, then all that is left, each with PayPal's event, which names the
// capture alone. The same reference is the same refund, and once all of it
// went back, nothing is left to give.
func TestRefund(t *testing.T) {
	p, s := stand(t)
	res := paid(t, p, s, "ref-1")
	part, err := p.Refund(t.Context(), provider.RefundRequest{
		Reference: "PAY-1:0", PaymentID: res.ID, ChargeID: res.ChargeID, Amount: 100000, Currency: "usd",
	})
	if err != nil || !strings.HasPrefix(part.ID, "REFDEV") || part.Amount != 100000 || part.Currency != "USD" ||
		part.Pending {
		t.Fatalf("Refund = %+v, %v", part, err)
	}
	again, err := p.Refund(t.Context(), provider.RefundRequest{
		Reference: "PAY-1:0", PaymentID: res.ID, ChargeID: res.ChargeID, Amount: 100000, Currency: "usd",
	})
	if err != nil || again != part {
		t.Errorf("Refund asked again = %+v, %v", again, err)
	}
	rest, err := p.Refund(t.Context(), provider.RefundRequest{
		Reference: "PAY-1:100000", PaymentID: res.ID, ChargeID: res.ChargeID,
	})
	if err != nil || rest.Amount != 133730 {
		t.Fatalf("Refund of the rest = %+v, %v", rest, err)
	}
	_, err = p.Refund(t.Context(), provider.RefundRequest{
		Reference: "PAY-1:233730", PaymentID: res.ID, ChargeID: res.ChargeID, Amount: 1, Currency: "USD",
	})
	if !errors.Is(err, provider.ErrNothingToRefund) {
		t.Errorf("Refund of nothing left = %v", err)
	}
	got, err := p.Charge(t.Context(), res.ChargeID)
	want := provider.Charge{
		ID: res.ChargeID, PaymentID: res.ID, Amount: 233730, AmountRefunded: 233730, Currency: "USD",
		Refunds: []provider.Refund{part, rest},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Charge = %+v, %v; want %+v", got, err, want)
	}
	events := s.events(t, p)
	if len(events) != 2 {
		t.Fatalf("events %+v", events)
	}
	for _, ev := range events {
		if ev.Type != paypal.EventCaptureRefunded || ev.Kind != provider.EventRefunded || ev.ChargeID != res.ChargeID ||
			ev.PaymentID != "" {
			t.Errorf("event %+v", ev)
		}
	}
	if paid, err := p.Payment(t.Context(), res.ID); err != nil || paid.Status != provider.Succeeded {
		t.Errorf("refunded, the order reads %+v, %v", paid, err)
	}
}

// What PayPal would refuse the stand-in refuses: more than is left, a capture
// still held back, and a request that is no refund. A capture it does not
// remember is recorded from the request, unless it asks for all of it,
// which only PayPal could know.
func TestRefundRefuses(t *testing.T) {
	p, s := stand(t)
	res := paid(t, p, s, "ref-1")
	held := order(t, p, "ref-2")
	if _, err := p.Approve(t.Context(), held.ID, devpaypal.AnswerPending, ""); err != nil {
		t.Fatal(err)
	}
	held, err := p.Complete(t.Context(), held.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		req  provider.RefundRequest
		is   error
	}{
		{"more than is left", provider.RefundRequest{Reference: "a", ChargeID: res.ChargeID, Amount: 233731, Currency: "USD"},
			provider.ErrNothingToRefund},
		{"a capture held back", provider.RefundRequest{Reference: "b", ChargeID: held.ChargeID, Amount: 100, Currency: "USD"},
			provider.ErrNothingToRefund},
		{"all of one forgotten", provider.RefundRequest{Reference: "c", PaymentID: "PPDEVFORGOTTEN01", ChargeID: "CAPDEVFORGOTTEN1"},
			provider.ErrNotFound},
		{"none of a capture", provider.RefundRequest{Reference: "d", Amount: 100, Currency: "USD"}, provider.ErrNotFound},
		{"no reference", provider.RefundRequest{ChargeID: res.ChargeID, Amount: 100, Currency: "USD"}, nil},
		{"less than nothing", provider.RefundRequest{Reference: "e", ChargeID: res.ChargeID, Amount: -1}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := p.Refund(t.Context(), tt.req)
			if err == nil || (tt.is != nil && !errors.Is(err, tt.is)) {
				t.Errorf("Refund = %+v, %v; want %v", got, err, tt.is)
			}
		})
	}

	r, err := p.Refund(t.Context(), provider.RefundRequest{
		Reference: "PAY-2:0", PaymentID: "PPDEVFORGOTTEN01", ChargeID: "CAPDEVFORGOTTEN1", Amount: 5000, Currency: "usd",
	})
	if err != nil || r.Amount != 5000 || r.Currency != "USD" {
		t.Fatalf("Refund of one forgotten = %+v, %v", r, err)
	}
	got, err := p.Charge(t.Context(), "CAPDEVFORGOTTEN1")
	if err != nil || got.PaymentID != "PPDEVFORGOTTEN01" || got.Amount != 5000 || got.AmountRefunded != 5000 {
		t.Errorf("Charge of one forgotten = %+v, %v", got, err)
	}
	if _, err := p.Charge(t.Context(), "CAPDEVNOSUCHONE1"); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("Charge of none = %v", err)
	}
	if _, err := p.Charge(t.Context(), ""); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("Charge of no ID = %v", err)
	}
}

// A refund made as if in PayPal's own pages gives back what is asked, or all
// that is left, and BillCycle has PayPal's event of it once it returns. A
// payment it has forgotten is recorded again from what BillCycle stored.
func TestRefundAtPayPal(t *testing.T) {
	p, s := stand(t)
	res := paid(t, p, s, "ref-1")
	byOrder := devpaypal.Paid{Order: res.ID}
	if err := p.RefundAtPayPal(t.Context(), byOrder, 50000); err != nil {
		t.Fatal(err)
	}
	if events := s.events(t, p); len(events) != 1 || events[0].Kind != provider.EventRefunded ||
		events[0].ChargeID != res.ChargeID {
		t.Errorf("events %+v", events)
	}
	for _, tt := range []struct {
		name   string
		paid   devpaypal.Paid
		amount int64
		code   apierr.Code
	}{
		{"less than nothing", byOrder, -1, apierr.CodeValidation},
		{"more than is left", byOrder, 183731, apierr.CodeValidation},
		{"a payment forgotten, of nothing left", devpaypal.Paid{Order: "PPDEVFORGOTTEN01", Capture: "CAPDEVFORGOTTEN1"},
			0, apierr.CodeNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if e, ok := apierr.As(p.RefundAtPayPal(t.Context(), tt.paid, tt.amount)); !ok || e.Code != tt.code {
				t.Errorf("RefundAtPayPal = %v", e)
			}
		})
	}
	if err := p.RefundAtPayPal(t.Context(), devpaypal.Paid{Capture: res.ChargeID}, 0); err != nil {
		t.Fatal(err)
	}
	if e, ok := apierr.As(p.RefundAtPayPal(t.Context(), byOrder, 0)); !ok || e.Code != apierr.CodeConflict {
		t.Errorf("RefundAtPayPal of nothing left = %v", e)
	}
	if got, _ := p.Charge(t.Context(), res.ChargeID); got.AmountRefunded != 233730 || len(got.Refunds) != 2 {
		t.Errorf("Charge = %+v", got)
	}

	forgotten := devpaypal.Paid{Order: "PPDEVFORGOTTEN01", Capture: "CAPDEVFORGOTTEN1", Currency: "usd", Left: 9900}
	if err := p.RefundAtPayPal(t.Context(), forgotten, 0); err != nil {
		t.Fatal(err)
	}
	got, err := p.Charge(t.Context(), forgotten.Capture)
	if err != nil || got.PaymentID != forgotten.Order || got.AmountRefunded != 9900 || got.Currency != "USD" {
		t.Errorf("Charge of one forgotten = %+v, %v", got, err)
	}
}

// A dispute made as if in PayPal's own pages names the capture, and holds
// it: nothing of it goes back while PayPal decides, and it is disputed once.
// A capture PayPal holds back has taken nothing to dispute.
func TestDispute(t *testing.T) {
	p, s := stand(t)
	res := paid(t, p, s, "ref-1")
	if err := p.Dispute(t.Context(), devpaypal.Paid{Order: res.ID}); err != nil {
		t.Fatal(err)
	}
	if events := s.events(t, p); len(events) != 1 || events[0].Type != paypal.EventDisputeCreated ||
		events[0].Kind != provider.EventDisputed || events[0].ChargeID != res.ChargeID {
		t.Errorf("events %+v", events)
	}
	if got, err := p.Charge(t.Context(), res.ChargeID); err != nil || !got.Disputed {
		t.Errorf("Charge = %+v, %v", got, err)
	}
	if _, err := p.Refund(t.Context(), provider.RefundRequest{
		Reference: "PAY-1:0", ChargeID: res.ChargeID, Amount: 100, Currency: "USD",
	}); !errors.Is(err, provider.ErrNothingToRefund) {
		t.Errorf("Refund of a disputed capture = %v", err)
	}

	held := order(t, p, "ref-2")
	if _, err := p.Approve(t.Context(), held.ID, devpaypal.AnswerPending, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Complete(t.Context(), held.ID); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		paid devpaypal.Paid
		code apierr.Code
	}{
		{"twice", devpaypal.Paid{Capture: res.ChargeID}, apierr.CodeConflict},
		{"held back", devpaypal.Paid{Order: held.ID}, apierr.CodeConflict},
		{"forgotten, of nothing left", devpaypal.Paid{Order: "PPDEVFORGOTTEN01", Capture: "CAPDEVFORGOTTEN1"},
			apierr.CodeNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if e, ok := apierr.As(p.Dispute(t.Context(), tt.paid)); !ok || e.Code != tt.code {
				t.Errorf("Dispute = %v", e)
			}
		})
	}

	forgotten := devpaypal.Paid{Capture: "CAPDEVFORGOTTEN1", Currency: "USD", Left: 9900}
	if err := p.Dispute(t.Context(), forgotten); err != nil {
		t.Fatal(err)
	}
	if got, err := p.Charge(t.Context(), forgotten.Capture); err != nil || !got.Disputed || got.PaymentID == "" ||
		got.Amount != 9900 {
		t.Errorf("Charge of one forgotten = %+v, %v", got, err)
	}
}
