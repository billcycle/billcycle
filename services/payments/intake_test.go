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
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// sent is an event the stand-in sent, as it sent it.
type sent struct {
	header http.Header
	body   []byte
}

// outbox keeps the events the stand-in sends, for a test to take in when it
// says.
type outbox struct {
	mu   sync.Mutex
	sent []sent
}

// catching has the stand-in of prov send its events to an outbox of the
// test's own, rather than nowhere.
func catching(prov online) *outbox {
	o := &outbox{}
	prov.Provider.Attach(func(_ context.Context, header http.Header, body []byte) error {
		o.mu.Lock()
		defer o.mu.Unlock()
		o.sent = append(o.sent, sent{header: header, body: body})
		return nil
	})
	return o
}

// of is the events of type typ sent so far, once each has been delivered.
func (o *outbox) of(t *testing.T, prov online, typ string) []sent {
	t.Helper()
	if err := prov.Provider.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	var out []sent
	for _, s := range o.sent {
		if bytes.Contains(s.body, []byte(`"type":"`+typ+`"`)) {
			out = append(out, s)
		}
	}
	return out
}

// events is every payment event kept, the first first.
func (w *world) events(t *testing.T) []models.PaymentEvent {
	t.Helper()
	var out []models.PaymentEvent
	if err := w.db.Order("id").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// An event the provider sent is kept once, however often it arrives and
// however many arrive at once, as it was sent, with whose it is: the try
// that asked for the payment, the payment it became, its customer, and its
// money and card. It waits for its first try at once.
func TestAnEventIsKeptOnce(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	out, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, both(cardPays, 0))
	if err != nil {
		t.Fatal(err)
	}
	got := box.of(t, prov, "payment_intent.succeeded")
	if len(got) != 1 {
		t.Fatalf("the stand-in sent %d events of the payment, want 1", len(got))
	}
	ev := got[0]

	// Each arrival after the first is refused by the index on the event's
	// ID, which is how it is found kept, and no error in the server's log.
	failed := testsupport.Failures(t, w.db)
	var wg sync.WaitGroup
	errs := make([]error, 3)
	for i := range 3 {
		wg.Go(func() { errs[i] = svc.Receive(t.Context(), devpay.Name, ev.header, bytes.NewReader(ev.body)) })
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatalf("Receive = %v", err)
	}
	if err := svc.Receive(t.Context(), devpay.Name, ev.header, bytes.NewReader(ev.body)); err != nil {
		t.Fatalf("Receive again = %v", err)
	}
	testsupport.Answered(t, failed())

	kept := w.events(t)
	if len(kept) != 1 {
		t.Fatalf("%d events kept, want 1", len(kept))
	}
	e, p := kept[0], out.Payment.Payment
	if e.Provider != devpay.Name || !strings.HasPrefix(e.EventID, "evt_dev_") ||
		e.EventType != "payment_intent.succeeded" || e.Kind != string(provider.EventPayment) ||
		e.Status != models.EventPending || e.Attempts != 0 || e.NextAttemptAt == nil || !e.NextAttemptAt.Equal(now) ||
		!e.ReceivedAt.Equal(now) || e.CaughtUp || e.Payload != string(ev.body) || e.ProviderPayment != p.ProviderPayment ||
		e.TryID == nil || *e.TryID != out.Try.ID || e.PaymentID == nil || *e.PaymentID != p.ID ||
		e.CustomerID == nil || *e.CustomerID != harbor.ID || e.Amount != p.Gross() || e.Currency != "USD" ||
		e.CardBrand != "visa" || e.Last4 != "4242" || e.ProcessedAt != nil {
		t.Errorf("kept %+v", e)
	}
}

// An event about a payment that was declined is kept with the try that asked
// for it, and the try's money, as there is no payment; a refund's money is
// what went back, which only the provider's charge says, and its row waits
// for a try to read it; and one about a payment BillCycle never asked for is
// kept with nobody's name on it.
func TestWhoseAnEventIs(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	if _, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, both(cardDeclined, 0)); err == nil {
		t.Fatal("the declined card went through")
	}
	declined := box.of(t, prov, "payment_intent.payment_failed")
	if len(declined) != 1 {
		t.Fatalf("the stand-in sent %d declines, want 1", len(declined))
	}
	if err := svc.Receive(t.Context(), devpay.Name, declined[0].header, bytes.NewReader(declined[0].body)); err != nil {
		t.Fatal(err)
	}
	paid, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, both(cardPays, 5000))
	if err != nil {
		t.Fatal(err)
	}

	// The refund and the stranger's payment are events the stand-in would
	// never send of a payment it did not make, so the test reads them itself;
	// so are a dispute that names the charge alone, as PayPal's name the
	// capture and not the order, and one of a charge BillCycle has none of.
	p := paid.Payment.Payment
	events := map[string]provider.Event{
		"refund":   {ID: "evt_dev_refund", Type: "charge.refunded", Kind: provider.EventRefunded, ChargeID: "ch_dev_1", PaymentID: p.ProviderPayment},
		"stranger": {ID: "evt_dev_stranger", Type: "payment_intent.succeeded", Kind: provider.EventPayment, PaymentID: "pi_dev_someone_else"},
		"dispute":  {ID: "evt_dev_dispute", Type: "charge.dispute.created", Kind: provider.EventDisputed, ChargeID: p.ProviderCharge},
		"unknown":  {ID: "evt_dev_unknown", Type: "charge.dispute.created", Kind: provider.EventDisputed, ChargeID: "ch_dev_nobody"},
	}
	read := prov
	read.verify = func(http.Header, []byte) error { return nil }
	read.parse = func(body []byte) (provider.Event, error) { return events[string(body)], nil }
	reading := paying(t, w, read)
	for _, name := range []string{"refund", "stranger", "dispute", "unknown"} {
		if err := reading.Receive(t.Context(), devpay.Name, nil, strings.NewReader(name)); err != nil {
			t.Fatal(err)
		}
	}

	kept := w.events(t)
	if len(kept) != 5 {
		t.Fatalf("%d events kept, want 5", len(kept))
	}
	var try models.PaymentTry
	if err := w.db.Where("status = ?", models.TryFailed).Take(&try).Error; err != nil {
		t.Fatal(err)
	}
	if e := kept[0]; e.TryID == nil || *e.TryID != try.ID || e.PaymentID != nil || *e.CustomerID != harbor.ID ||
		e.Amount != try.Gross() || e.Currency != "USD" || e.CardBrand != "" {
		t.Errorf("the decline kept %+v", e)
	}
	if e := kept[1]; e.PaymentID == nil || *e.PaymentID != p.ID || *e.CustomerID != harbor.ID || e.Amount != 0 ||
		e.Currency != "" || e.Last4 != "4242" || e.ProviderCharge != "ch_dev_1" || e.Kind != string(provider.EventRefunded) {
		t.Errorf("the refund kept %+v", e)
	}
	if e := kept[2]; e.TryID != nil || e.PaymentID != nil || e.CustomerID != nil || e.Amount != 0 {
		t.Errorf("the stranger's payment kept %+v", e)
	}
	if e := kept[3]; e.PaymentID == nil || *e.PaymentID != p.ID || *e.CustomerID != harbor.ID ||
		e.ProviderPayment != p.ProviderPayment || e.ProviderCharge != p.ProviderCharge || e.Amount != p.Gross() ||
		e.Currency != "USD" || e.Last4 != "4242" {
		t.Errorf("the dispute of the charge alone kept %+v", e)
	}
	if e := kept[4]; e.TryID != nil || e.PaymentID != nil || e.CustomerID != nil || e.ProviderPayment != "" ||
		e.ProviderCharge != "ch_dev_nobody" {
		t.Errorf("the dispute of a charge BillCycle has none of kept %+v", e)
	}
}

// An event BillCycle does not use is kept all the same, so that staff see all
// the provider said, as ignored from the start, and never tried.
func TestAnEventBillCycleDoesNotUseIsKeptIgnored(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	prov.verify = func(http.Header, []byte) error { return nil }
	prov.parse = func([]byte) (provider.Event, error) {
		return provider.Event{ID: "evt_1QcUstomer", Type: "customer.updated"}, nil
	}
	svc := paying(t, w, prov)
	if err := svc.Receive(t.Context(), devpay.Name, nil, strings.NewReader(`{"id":"evt_1QcUstomer"}`)); err != nil {
		t.Fatal(err)
	}
	kept := w.events(t)
	if len(kept) != 1 || kept[0].Status != models.EventIgnored || kept[0].NextAttemptAt != nil ||
		kept[0].ProcessedAt == nil || !kept[0].ProcessedAt.Equal(now) || kept[0].Kind != "" ||
		!kept[0].OccurredAt.Equal(now) {
		t.Errorf("kept %+v", kept)
	}
}

// The largest event taken in is kept whole, on every engine.
func TestTheLargestEventIsKeptWhole(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	prov.verify = func(http.Header, []byte) error { return nil }
	prov.parse = func([]byte) (provider.Event, error) {
		return provider.Event{ID: "evt_dev_large", Type: "payment_intent.succeeded", Kind: provider.EventPayment,
			PaymentID: "pi_dev_large"}, nil
	}
	svc := paying(t, w, prov)
	body := `{"id":"evt_dev_large","pad":"` + strings.Repeat("é", (payments.MaxEvent-40)/2) + `"}`
	body += strings.Repeat(" ", payments.MaxEvent-len(body))
	if err := svc.Receive(t.Context(), devpay.Name, nil, strings.NewReader(body)); err != nil {
		t.Fatal(err)
	}
	kept := w.events(t)
	if len(kept) != 1 || kept[0].Payload != body {
		t.Fatalf("kept %d events, the first %d bytes long, want the %d sent", len(kept), len(kept[0].Payload), len(body))
	}
}

// An event is refused, and nothing kept, when this server takes no payments
// through the provider named, has none in force yet, or the signature does
// not check out, which the provider sends again later; and when it is too
// large, not an event, or not text, which it is no use sending again.
func TestReceivingAnEventRefuses(t *testing.T) {
	signed := func(http.Header, []byte) error { return nil }
	tests := []struct {
		name     string
		provider string
		prov     func(online) online
		body     string
		status   int
		code     apierr.Code
		says     string
	}{
		{"another provider's", "stripe", nil, "{}", http.StatusNotFound, apierr.CodeNotFound,
			`This server takes no payments through "stripe".`},
		{"no provider in force", devpay.Name, func(o online) online {
			o.verify = func(http.Header, []byte) error { return fmt.Errorf("check: %w", provider.ErrUnavailable) }
			return o
		}, "{}", http.StatusServiceUnavailable, apierr.CodeUnavailable,
			"Payments are not set up on this server yet. Send the event again later."},
		{"a signature that does not check out", devpay.Name, nil, `{"id":"evt_dev_1","type":"payment_intent.succeeded"}`,
			http.StatusBadRequest, apierr.CodeInvalidSignature,
			"The event's signature does not check out with the signing secret this server has."},
		{"too large", devpay.Name, nil, strings.Repeat(" ", payments.MaxEvent+1),
			http.StatusRequestEntityTooLarge, apierr.CodeTooLarge, "An event is 1048576 bytes at most."},
		{"not an event", devpay.Name, func(o online) online { o.verify = signed; return o }, "nothing to read",
			http.StatusBadRequest, apierr.CodeBadRequest, "That is not an event BillCycle can read."},
		{"an ID longer than an event's", devpay.Name, func(o online) online {
			o.verify = signed
			o.parse = func([]byte) (provider.Event, error) {
				return provider.Event{ID: strings.Repeat("e", 192), Type: "charge.refunded"}, nil
			}
			return o
		}, "{}", http.StatusBadRequest, apierr.CodeBadRequest, "The event's ID or type is longer than an event's can be."},
		{"a type longer than an event's", devpay.Name, func(o online) online {
			o.verify = signed
			o.parse = func([]byte) (provider.Event, error) {
				return provider.Event{ID: "evt_dev_1", Type: strings.Repeat("t", 129)}, nil
			}
			return o
		}, "{}", http.StatusBadRequest, apierr.CodeBadRequest, "The event's ID or type is longer than an event's can be."},
		{"not text", devpay.Name, func(o online) online {
			o.verify = signed
			o.parse = func([]byte) (provider.Event, error) {
				return provider.Event{ID: "evt_dev_1", Type: "charge.refunded"}, nil
			}
			return o
		}, "{\"id\":\"\xff\"}", http.StatusBadRequest, apierr.CodeBadRequest, "The event is not text."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			prov := stand()
			if tt.prov != nil {
				prov = tt.prov(prov)
			}
			svc := paying(t, w, prov)
			err := svc.Receive(t.Context(), tt.provider, http.Header{devpay.SignatureHeader: {"00"}},
				strings.NewReader(tt.body))
			e, _ := refusal(t, err)
			if e.Status != tt.status || e.Code != tt.code || e.Message != tt.says {
				t.Errorf("got %d %s %q", e.Status, e.Code, e.Message)
			}
			if kept := w.events(t); len(kept) != 0 {
				t.Errorf("kept %d events", len(kept))
			}
		})
	}
}

// With no payment provider at all, no event is taken in.
func TestNoEventIsTakenInWithoutAProvider(t *testing.T) {
	w := newWorld(t)
	err := w.svc.Receive(t.Context(), devpay.Name, nil, strings.NewReader("{}"))
	if e, _ := refusal(t, err); e.Code != apierr.CodeNotFound {
		t.Errorf("Receive = %v", err)
	}
}

// An event whose body breaks as it is read is refused; one the database
// cannot keep is an error that says what was being done, and the provider
// sends it again.
func TestReceivingAnEventFails(t *testing.T) {
	refunded := provider.Event{ID: "evt_dev_1", Type: "charge.refunded", Kind: provider.EventRefunded, PaymentID: "pi_dev_1"}
	receiving := func(w *world, ev provider.Event) *payments.Service {
		prov := stand()
		prov.verify = func(http.Header, []byte) error { return nil }
		prov.parse = func([]byte) (provider.Event, error) { return ev, nil }
		return paying(t, w, prov)
	}
	broken := errors.New("the cable came out")
	err := receiving(newWorld(t), refunded).Receive(t.Context(), devpay.Name, nil, failingReader{broken})
	if e, _ := refusal(t, err); !errors.Is(err, broken) || e.Code != apierr.CodeBadRequest {
		t.Errorf("Receive of a body that breaks = %v, want a bad request", err)
	}
	// A refund that names the charge alone, as PayPal's name the capture.
	ofCharge := provider.Event{ID: "evt_dev_1", Type: "charge.refunded", Kind: provider.EventRefunded, ChargeID: "ch_dev_1"}
	tests := []struct {
		name  string
		ev    provider.Event
		fault testsupport.Fault
		says  string
	}{
		{"finding the try", refunded, testsupport.Fault{Op: testsupport.Query, Table: "payment_tries"},
			"find the try event evt_dev_1 is about"},
		{"finding the payment", refunded, testsupport.Fault{Op: testsupport.Query, Table: "payments"},
			"find the payment event evt_dev_1 is about"},
		{"finding the payment by its charge", ofCharge, testsupport.Fault{Op: testsupport.Query, Table: "payments"},
			"find the payment event evt_dev_1 is about"},
		{"keeping it", refunded, testsupport.Fault{Op: testsupport.Create, Table: "payment_events"},
			"keep payment event evt_dev_1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			svc := receiving(w, tt.ev)
			testsupport.Fail(t, w.db, tt.fault)
			err := svc.Receive(t.Context(), devpay.Name, nil, strings.NewReader("{}"))
			if _, ok := apierr.As(err); ok || !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), tt.says) {
				t.Errorf("Receive = %v", err)
			}
		})
	}
}

// failingReader is a body that breaks as it is read.
type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }
