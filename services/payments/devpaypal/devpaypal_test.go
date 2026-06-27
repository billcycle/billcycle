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
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/payments/paypal"
	"github.com/billcycle/billcycle/services/payments/provider"
)

const site = "https://billing.example"

var now = time.Date(2026, 12, 8, 20, 0, 0, 0, time.UTC)

// sent is the events the stand-in handed over, in order.
type sent struct {
	mu     sync.Mutex
	header []http.Header
	body   [][]byte
}

func (s *sent) types(t *testing.T, p *devpaypal.Provider) []string {
	t.Helper()
	if err := p.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for i, b := range s.body {
		if err := p.VerifyWebhook(t.Context(), s.header[i], b); err != nil {
			t.Fatal(err)
		}
		ev, err := p.ParseEvent(b)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, ev.Type)
	}
	return out
}

func stand(t *testing.T) (*devpaypal.Provider, *sent) {
	t.Helper()
	p := devpaypal.New(devpaypal.Options{Now: func() time.Time { return now }, PublicURL: site + "/"},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	s := &sent{}
	p.Attach(func(_ context.Context, header http.Header, body []byte) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.header, s.body = append(s.header, header), append(s.body, body)
		return nil
	})
	return p, s
}

// same is whether a and b say the same, what was kept of them by its
// amount: each answer has a fee of its own.
func same(a, b provider.Result) bool {
	if (a.ProviderFee == nil) != (b.ProviderFee == nil) || a.ProviderFee != nil && *a.ProviderFee != *b.ProviderFee {
		return false
	}
	a.ProviderFee, b.ProviderFee = nil, nil
	return a == b
}

// kept is whether res says the stand-in kept what it keeps of $2,337.30,
// 3.49% of it and 49¢: $81.57 and $0.49, once its capture has completed,
// and nothing before.
func kept(res provider.Result) bool {
	if res.Status != provider.Succeeded {
		return res.ProviderFee == nil && res.ProviderFeeCurrency == ""
	}
	return res.ProviderFee != nil && *res.ProviderFee == 8206 && res.ProviderFeeCurrency == "USD"
}

// order is a payment of $2,337.30 with PayPal, made with reference ref.
func order(t *testing.T, p *devpaypal.Provider, ref string) provider.Result {
	t.Helper()
	res, err := p.Pay(t.Context(), provider.Request{
		Reference: ref, Amount: 233730, Currency: "usd", Description: "Invoice INV-2026-0406", Business: "Fjord Works",
		Method: provider.MethodPayPal, ReturnURL: site + "/pay?paying=" + ref, CancelURL: site + "/pay?paying=" + ref + "&cancelled=1",
	})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// An order waits for the payer on the stand-in's page, the same order for
// the same reference, and shows there what it is for.
func TestPay(t *testing.T) {
	p, _ := stand(t)
	res := order(t, p, "ref-1")
	if res.Status != provider.RequiresAction || res.ApproveURL != site+devpaypal.PagePath+res.ID || len(res.ID) != 17 ||
		res.Amount != 233730 || res.Currency != "USD" || res.Reference != "ref-1" || res.PayerEmail != "" {
		t.Fatalf("Pay = %+v", res)
	}
	if again := order(t, p, "ref-1"); again.ID != res.ID {
		t.Errorf("the same reference made order %s, then %s", res.ID, again.ID)
	}
	got, err := p.Order(t.Context(), res.ID)
	want := devpaypal.Order{
		Token: res.ID, Amount: 233730, Currency: "USD", Description: "Invoice INV-2026-0406", Business: "Fjord Works",
		Open: true,
	}
	if err != nil || got != want {
		t.Errorf("Order = %+v, %v", got, err)
	}
	for name, change := range map[string]func(*provider.Request){
		"a card":           func(r *provider.Request) { r.Method = provider.MethodCard },
		"no account saved": func(r *provider.Request) { r.PaymentMethod = "x" },
		"nobody there":     func(r *provider.Request) { r.OffSession = true },
		"no way back":      func(r *provider.Request) { r.CancelURL = "" },
		"nothing to pay":   func(r *provider.Request) { r.Amount = 0 },
	} {
		t.Run(name, func(t *testing.T) {
			req := provider.Request{
				Reference: "ref-2", Amount: 100, Currency: "USD", Method: provider.MethodPayPal,
				ReturnURL: site + "/pay", CancelURL: site + "/pay",
			}
			change(&req)
			if res, err := p.Pay(t.Context(), req); err == nil {
				t.Fatalf("Pay = %+v", res)
			}
		})
	}
}

// What becomes of an order follows the payer's answer: approved, it is
// captured once they are back, with PayPal's event; declined, PayPal refuses
// the funding; pending, PayPal holds the capture; and a payer who must act
// again waits, as one who never answered does.
func TestAnswers(t *testing.T) {
	tests := []struct {
		name   string
		answer string
		payer  string
		status provider.Status
		code   string
		events []string
	}{
		{"approved", devpaypal.AnswerApprove, "office@harborpine.example", provider.Succeeded, "",
			[]string{paypal.EventCaptureCompleted}},
		{"declined", devpaypal.AnswerDecline, "", provider.Failed, "instrument_declined", nil},
		{"pending", devpaypal.AnswerPending, "", provider.Processing, "", nil},
		{"the payer must act", devpaypal.AnswerApprove, "action@harborpine.example", provider.RequiresAction, "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, s := stand(t)
			res := order(t, p, "ref-1")
			if waiting, err := p.Complete(t.Context(), res.ID); err != nil || waiting.Status != provider.RequiresAction {
				t.Fatalf("Complete before any answer = %+v, %v", waiting, err)
			}
			back, err := p.Approve(t.Context(), res.ID, tt.answer, tt.payer)
			if err != nil {
				t.Fatal(err)
			}
			u, _ := url.Parse(back)
			if q := u.Query(); u.Path != "/pay" || q.Get("paying") != "ref-1" || q.Get("token") != res.ID ||
				len(q.Get("PayerID")) != 13 || q.Has("cancelled") {
				t.Errorf("sent back to %s", back)
			}
			got, err := p.Complete(t.Context(), res.ID)
			payer := tt.payer
			if payer == "" {
				payer = devpaypal.DefaultPayer
			}
			if err != nil || got.Status != tt.status || got.FailureCode != tt.code || got.PayerEmail != payer ||
				(got.ChargeID != "") != (tt.status == provider.Succeeded || tt.status == provider.Processing) ||
				!kept(got) {
				t.Fatalf("Complete = %+v, %v", got, err)
			}
			if again, err := p.Complete(t.Context(), res.ID); err != nil || !same(again, got) {
				t.Errorf("completed again = %+v, %v, want %+v", again, err, got)
			}
			if types := s.types(t, p); strings.Join(types, ",") != strings.Join(tt.events, ",") {
				t.Errorf("events %v, want %v", types, tt.events)
			}
			// The capture's event says what was kept of it, as PayPal's
			// does.
			if tt.events != nil && !strings.Contains(string(s.body[0]),
				`"seller_receivable_breakdown":{"paypal_fee":{"currency_code":"USD","value":"82.06"}}`) {
				t.Errorf("the capture's event, %s", s.body[0])
			}
			if o, _ := p.Order(t.Context(), res.ID); o.Open != (tt.status == provider.RequiresAction) {
				t.Errorf("Order = %+v", o)
			}
		})
	}
}

// A payer who gives up is sent to the cancel address, and the order waits as
// it was; one who must act again approves it again.
func TestGivingUpAndActingAgain(t *testing.T) {
	p, s := stand(t)
	res := order(t, p, "ref-1")
	back, err := p.Approve(t.Context(), res.ID, devpaypal.AnswerCancel, "")
	if u, _ := url.Parse(back); err != nil || u.Query().Get("cancelled") != "1" || u.Query().Get("token") != res.ID {
		t.Fatalf("given up, sent back to %s, %v", back, err)
	}
	if got, _ := p.Payment(t.Context(), res.ID); got.Status != provider.RequiresAction {
		t.Errorf("given up, the order is %+v", got)
	}
	if _, err := p.Approve(t.Context(), res.ID, devpaypal.AnswerApprove, "action@harborpine.example"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Approve(t.Context(), res.ID, devpaypal.AnswerApprove, "office@harborpine.example"); err != nil {
		t.Fatal(err)
	}
	got, err := p.Complete(t.Context(), res.ID)
	if err != nil || got.Status != provider.Succeeded || got.PayerEmail != "office@harborpine.example" {
		t.Fatalf("approved again, Complete = %+v, %v", got, err)
	}
	// Answered for good, the page sends the payer back again, whatever
	// they answer.
	back, err = p.Approve(t.Context(), res.ID, devpaypal.AnswerCancel, "")
	if err != nil || strings.Contains(back, "cancelled") {
		t.Errorf("answered again, sent back to %s, %v", back, err)
	}
	if types := s.types(t, p); len(types) != 1 {
		t.Errorf("events %v", types)
	}
}

// PayPal settles a capture it left pending later, completed or denied, by
// its order or by itself, with its event; nothing else is settled so.
func TestSimulate(t *testing.T) {
	for _, tt := range []struct {
		kind   string
		status provider.Status
		event  string
	}{
		{devpaypal.SimulateComplete, provider.Succeeded, paypal.EventCaptureCompleted},
		{devpaypal.SimulateDeny, provider.Failed, paypal.EventCaptureDenied},
	} {
		t.Run(tt.kind, func(t *testing.T) {
			p, s := stand(t)
			res := order(t, p, "ref-1")
			if _, err := p.Approve(t.Context(), res.ID, devpaypal.AnswerPending, ""); err != nil {
				t.Fatal(err)
			}
			held, err := p.Complete(t.Context(), res.ID)
			if err != nil {
				t.Fatal(err)
			}
			id := res.ID
			if tt.kind == devpaypal.SimulateDeny {
				id = held.ChargeID
			}
			if err := p.Simulate(t.Context(), id, tt.kind); err != nil {
				t.Fatal(err)
			}
			if !kept(held) {
				t.Errorf("held, %+v", held)
			}
			got, _ := p.Payment(t.Context(), res.ID)
			if got.Status != tt.status || got.ChargeID != held.ChargeID || !kept(got) {
				t.Errorf("settled, %+v", got)
			}
			if types := s.types(t, p); len(types) != 1 || types[0] != tt.event {
				t.Errorf("events %v", types)
			}
			if e, ok := apierr.As(p.Simulate(t.Context(), res.ID, tt.kind)); !ok || e.Code != apierr.CodeConflict {
				t.Errorf("settled twice: %v", e)
			}
		})
	}
	p, _ := stand(t)
	res := order(t, p, "ref-1")
	if _, err := p.Approve(t.Context(), res.ID, devpaypal.AnswerPending, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Complete(t.Context(), res.ID); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, id, kind string
		code           apierr.Code
	}{
		{"what PayPal does not", res.ID, "refund", apierr.CodeValidation},
		{"no order", "PPDEVNOSUCHORDER", devpaypal.SimulateComplete, apierr.CodeNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if e, ok := apierr.As(p.Simulate(t.Context(), tt.id, tt.kind)); !ok || e.Code != tt.code {
				t.Errorf("Simulate = %v", e)
			}
		})
	}
	if err := p.Simulate(t.Context(), "PPDEVNOSUCHORDER", devpaypal.SimulateComplete); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("Simulate of no order = %v", err)
	}
}

// An order the stand-in never made is not found, and an answer the page has
// no button for is refused.
func TestUnknown(t *testing.T) {
	p, _ := stand(t)
	ctx := t.Context()
	for name, call := range map[string]func() error{
		"Payment":  func() error { _, err := p.Payment(ctx, "PPDEVX"); return err },
		"Complete": func() error { _, err := p.Complete(ctx, "PPDEVX"); return err },
		"Order":    func() error { _, err := p.Order(ctx, "PPDEVX"); return err },
		"Approve":  func() error { _, err := p.Approve(ctx, "PPDEVX", devpaypal.AnswerApprove, ""); return err },
	} {
		t.Run(name, func(t *testing.T) {
			err := call()
			if !errors.Is(err, provider.ErrNotFound) {
				t.Fatalf("%s = %v", name, err)
			}
			// The page's two answer whoever named the order; the service's
			// two tell it a provider's mistake from its own.
			if _, ok := apierr.As(err); ok != (name == "Order" || name == "Approve") {
				t.Errorf("%s answered %v", name, err)
			}
		})
	}
	res := order(t, p, "ref-1")
	if _, err := p.Approve(ctx, res.ID, "shrug", ""); err == nil {
		t.Error("answered with no answer")
	} else if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeValidation {
		t.Errorf("an answer with no button = %v", err)
	}
	// An address that is none is handed back as it is.
	odd, err := p.Pay(ctx, provider.Request{
		Reference: "ref-odd", Amount: 100, Currency: "USD", Method: provider.MethodPayPal, ReturnURL: "%zz", CancelURL: "%zz",
	})
	if err != nil {
		t.Fatal(err)
	}
	if back, err := p.Approve(ctx, odd.ID, devpaypal.AnswerApprove, ""); err != nil || back != "%zz" {
		t.Errorf("sent back to %q, %v", back, err)
	}
}

// Only the stand-in's own signature passes; its events are listed for the
// catch-up by when they were made; and what PayPal is not asked through
// BillCycle is refused, as the adapter refuses it.
func TestTheRest(t *testing.T) {
	p, s := stand(t)
	res := order(t, p, "ref-1")
	if _, err := p.Approve(t.Context(), res.ID, devpaypal.AnswerApprove, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Complete(t.Context(), res.ID); err != nil {
		t.Fatal(err)
	}
	if types := s.types(t, p); len(types) != 1 {
		t.Fatalf("events %v", types)
	}
	if err := p.VerifyWebhook(t.Context(), http.Header{devpaypal.SignatureHeader: {"00"}}, s.body[0]); err == nil {
		t.Error("a signature not the stand-in's passed")
	}
	if got, err := p.Events(t.Context(), now, now.Add(time.Minute)); err != nil || len(got) != 1 {
		t.Errorf("Events = %q, %v", got, err)
	}
	if got, err := p.Events(t.Context(), now.Add(time.Minute), now.Add(time.Hour)); err != nil || len(got) != 0 {
		t.Errorf("Events after = %q, %v", got, err)
	}
	if p.Name() != devpaypal.Name || p.PublishableKey() != "" || p.DashboardURL(provider.LinkPayment, res.ID) != "" ||
		p.CancelPayment(t.Context(), res.ID) != nil {
		t.Error("the stand-in names itself, or cancels, unlike PayPal's adapter")
	}
	ctx := t.Context()
	for name, call := range map[string]func() error{
		"SaveCustomer": func() error { _, err := p.SaveCustomer(ctx, provider.Customer{}); return err },
		"Card":         func() error { _, err := p.Card(ctx, "x"); return err },
	} {
		t.Run(name, func(t *testing.T) {
			if err := call(); !errors.Is(err, errors.ErrUnsupported) {
				t.Fatalf("%s = %v", name, err)
			}
		})
	}
}

// Events are handed over one at a time, after the request that made them;
// Flush waits for them, or for its context; and an event BillCycle refuses
// is logged, and the next handed over all the same.
func TestDelivery(t *testing.T) {
	p := devpaypal.New(devpaypal.Options{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := p.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	// Made before anything is attached, an event is kept for the catch-up
	// alone.
	early := order(t, p, "ref-0")
	if _, err := p.Approve(t.Context(), early.ID, devpaypal.AnswerApprove, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Complete(t.Context(), early.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := p.Events(t.Context(), time.Time{}, time.Now().Add(time.Hour)); err != nil || len(got) != 1 {
		t.Fatalf("Events = %q, %v", got, err)
	}
	release := make(chan struct{})
	var delivered []string
	p.Attach(func(_ context.Context, _ http.Header, body []byte) error {
		<-release
		delivered = append(delivered, string(body))
		return errors.New("refused")
	})
	for _, ref := range []string{"ref-1", "ref-2"} {
		res := order(t, p, ref)
		if _, err := p.Approve(t.Context(), res.ID, devpaypal.AnswerApprove, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := p.Complete(t.Context(), res.ID); err != nil {
			t.Fatal(err)
		}
	}
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if err := p.Flush(gone); !errors.Is(err, context.Canceled) {
		t.Errorf("Flush of a context gone = %v", err)
	}
	close(release)
	if err := p.Flush(t.Context()); err != nil || len(delivered) != 2 {
		t.Errorf("Flush = %v, after %d delivered", err, len(delivered))
	}
}
