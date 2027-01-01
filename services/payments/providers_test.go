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
	"errors"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// The names the second provider and one the server no longer has go by.
const (
	paypalName = "paypal"
	goneName   = "gone"
)

// sides is a world whose payments go through two providers side by side, as
// a server with Stripe and PayPal has them: cards through one stand-in, and
// PayPal accounts through another under PayPal's name, which takes a card in
// the place of an account. Each knows only what went through it, and keeps
// what it was asked, and sends its events to an outbox of its own.
//
// Harbor paid INV-2026-0435 through PayPal's, by a service it was the only
// provider of (PAY-2026-0001), and INV-2026-0406 by card through the service
// with both (PAY-2026-0002).
type sides struct {
	svc                     *payments.Service
	cards, paypal           online
	cardsSent, paypalSent   *outbox
	cardsAsked, paypalAsked []provider.Request
	cardsBacks, paypalBacks []provider.RefundRequest
	// cardsRead and paypalRead count the payments each read back, and
	// cardsRemoved and paypalRemoved the saved methods each took off.
	cardsRead, paypalRead       int
	cardsRemoved, paypalRemoved int
	harbor                      models.Customer
	sooner, later               models.Invoice
	byPayPal, byCard            models.Payment
}

func sideBySide(t *testing.T, w *world) *sides {
	t.Helper()
	s := &sides{cards: stand(), paypal: stand()}
	s.paypal.name = paypalName
	s.cards.asked, s.paypal.asked = &s.cardsAsked, &s.paypalAsked
	s.cards.backs, s.paypal.backs = &s.cardsBacks, &s.paypalBacks
	s.cards.reading, s.paypal.reading = func() { s.cardsRead++ }, func() { s.paypalRead++ }
	s.cards.removing, s.paypal.removing = func() { s.cardsRemoved++ }, func() { s.paypalRemoved++ }
	// The card provider's pages go by the payment, as Stripe's do, and
	// PayPal's by the capture that moved its money.
	s.cards.dashboard = func(kind, id string) string {
		if kind == provider.LinkCharge {
			return ""
		}
		return "https://cards.example/" + kind + "/" + id
	}
	s.paypal.dashboard = func(kind, id string) string { return "https://paypal.example/" + kind + "/" + id }
	s.cardsSent, s.paypalSent = catching(s.cards), catching(s.paypal)
	s.harbor, s.sooner, s.later = harborOwes(t, w)
	s.byPayPal = payByCard(t, paying(t, w, s.paypal), s.harbor, "INV-2026-0435")
	s.svc = payments.New(w.db, w.rules, w.counts, w.receipts, payments.Options{
		Cards: s.cards, PayPal: s.paypal, PayPage: payPage, MethodsPage: methodsPage,
		Now: func() time.Time { return w.clock },
	}, testsupport.Logger())
	s.byCard = payByCard(t, s.svc, s.harbor, "INV-2026-0406")
	return s
}

// payByCard has customer c pay the invoice numbered number by card through
// svc, and answers the payment it became.
func payByCard(t *testing.T, svc *payments.Service, c models.Customer, number string) models.Payment {
	t.Helper()
	out, err := svc.PayOnline(t.Context(), audit.Contact(c), c, payments.OnlineChoice{
		Choice: payments.Choice{Invoices: []string{number}, Method: models.MethodCard}, Token: card(cardPays),
	})
	if err != nil || out.Payment == nil {
		t.Fatalf("PayOnline = %+v, %v", out, err)
	}
	return out.Payment.Payment
}

// gonePaid is a payment Harbor made through a provider the server no longer
// takes payments through, of an invoice of its own, with the event that
// provider sent of it taken in by the service it went through then.
func gonePaid(t *testing.T, w *world, harbor models.Customer) models.Payment {
	t.Helper()
	w.invoice(t, harbor, "INV-2026-0440", 9900, "2027-01-20")
	gone := stand()
	gone.name = goneName
	sent := catching(gone)
	svc := paying(t, w, gone)
	p := payByCard(t, svc, harbor, "INV-2026-0440")
	for _, ev := range sent.of(t, gone, "payment_intent.succeeded") {
		if err := svc.Receive(t.Context(), goneName, ev.header, bytes.NewReader(ev.body)); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

// A payment goes through the provider of its way to pay, and keeps its name,
// as its try does: a card through the card provider, which alone is asked.
// One the customer's bank wanted approved is finished by the provider it went
// through once they are back, whichever that is. A PayPal account is no way
// to pay while Settings › Payments offers none.
func TestPayingThroughTheProviderOfItsWay(t *testing.T) {
	w := newWorld(t)
	s := sideBySide(t, w)
	var try models.PaymentTry
	if err := w.db.Where("payment_id = ?", s.byCard.ID).Take(&try).Error; err != nil {
		t.Fatal(err)
	}
	if s.byCard.Provider != devpay.Name || try.Provider != devpay.Name || s.byPayPal.Provider != paypalName ||
		len(s.cardsAsked) != 1 || s.cardsAsked[0].Reference != try.Reference || len(s.paypalAsked) != 1 {
		t.Errorf("paid by card %+v through %+v, and through PayPal's %+v; the card provider was asked %+v, PayPal's %+v",
			s.byCard, try, s.byPayPal, s.cardsAsked, s.paypalAsked)
	}

	w.invoice(t, s.harbor, "INV-2026-0440", 9900, "2027-01-20")
	by := audit.Contact(s.harbor)
	_, err := paying(t, w, s.paypal).PayOnline(t.Context(), by, s.harbor, payments.OnlineChoice{
		Choice: payments.Choice{Invoices: []string{"INV-2026-0440"}, Method: models.MethodCard},
		Token:  card(cardApproves),
	})
	e, waiting := w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction)
	if err := s.paypal.Provider.Authenticate(t.Context(), e.Details["client_secret"].(string), true); err != nil {
		t.Fatal(err)
	}
	s.cardsRead, s.paypalRead = 0, 0
	out, err := s.svc.Returned(t.Context(), by, s.harbor, waiting.Reference)
	if err != nil || out.Payment == nil || out.Payment.Payment.Provider != paypalName || s.paypalRead != 1 ||
		s.cardsRead != 0 {
		t.Errorf("Returned = %+v, %v, PayPal's read %d, the card provider's %d", out, err, s.paypalRead, s.cardsRead)
	}

	_, err = s.svc.Start(t.Context(), s.harbor, payments.Choice{
		Invoices: []string{"INV-2026-0440"}, Method: models.MethodPayPal,
	})
	if _, field := refusal(t, err); field != "method" {
		t.Errorf("paying with a PayPal account: %v, want a refusal of the method", err)
	}
}

// A payment goes back through the provider it came through, and its page
// links to that provider's dashboard. One of a provider the server no longer
// takes payments through is refunded there, and a credit note's credit goes
// back through one of those it still has.
func TestRefundingThroughEachPaymentsOwnProvider(t *testing.T) {
	w := newWorld(t)
	s := sideBySide(t, w)
	gone := gonePaid(t, w, s.harbor)

	for _, tt := range []struct {
		p         models.Payment
		dashboard string
	}{
		{s.byPayPal, "https://paypal.example/charge/" + s.byPayPal.ProviderCharge},
		{s.byCard, "https://cards.example/payment/" + s.byCard.ProviderPayment},
		{gone, ""},
	} {
		f, err := s.svc.Get(t.Context(), tt.p.Number)
		if err != nil {
			t.Fatal(err)
		}
		if f.DashboardURL != tt.dashboard {
			t.Errorf("%s links to %q, want %q", tt.p.Number, f.DashboardURL, tt.dashboard)
		}
	}

	back, err := s.svc.NoteBackFor(t.Context(), w.db, s.harbor.ID, "USD", nil)
	if err != nil || back == nil || back.Payment.ID != s.byCard.ID {
		t.Errorf("a credit note's credit goes back through %+v, %v; want %s", back, err, s.byCard.Number)
	}
	back, err = s.svc.NoteBackFor(t.Context(), w.db, s.harbor.ID, "USD", &s.later.ID)
	if err != nil || back == nil || back.Payment.ID != s.byPayPal.ID {
		t.Errorf("INV-2026-0435's credit goes back through %+v, %v; want %s", back, err, s.byPayPal.Number)
	}

	for _, p := range []models.Payment{s.byPayPal, s.byCard} {
		if _, err := s.svc.Refund(t.Context(), sam, p.Number, payments.RefundInput{
			Amount: p.Amount, Reason: models.RefundCustomerAsked,
		}); err != nil {
			t.Fatalf("refunding %s: %v", p.Number, err)
		}
	}
	wantPayPal := []provider.RefundRequest{{
		Reference: "PAY-2026-0001:0", PaymentID: s.byPayPal.ProviderPayment, ChargeID: s.byPayPal.ProviderCharge,
		Amount: s.byPayPal.Amount, Currency: s.byPayPal.Currency,
	}}
	wantCards := []provider.RefundRequest{{
		Reference: "PAY-2026-0002:0", PaymentID: s.byCard.ProviderPayment, ChargeID: s.byCard.ProviderCharge,
		Amount: s.byCard.Amount, Currency: s.byCard.Currency,
	}}
	if !reflect.DeepEqual(s.paypalBacks, wantPayPal) || !reflect.DeepEqual(s.cardsBacks, wantCards) {
		t.Errorf("PayPal's was asked %+v, the card provider %+v; want %+v and %+v",
			s.paypalBacks, s.cardsBacks, wantPayPal, wantCards)
	}
	if got := givenBack(t, s.paypal, s.byPayPal); got != s.byPayPal.Amount {
		t.Errorf("PayPal's gave back %d, want %d", got, s.byPayPal.Amount)
	}

	_, err = s.svc.Refund(t.Context(), sam, gone.Number, payments.RefundInput{
		Amount: gone.Amount, Reason: models.RefundCustomerAsked,
	})
	if e, _ := refusal(t, err); e.Code != apierr.CodeConflict {
		t.Errorf("refunding %s, of a provider the server no longer has: %v, want a conflict", gone.Number, err)
	}
}

// Each provider's events are taken in under its own name, their signatures
// checked by it alone, and read back from it when they are applied, each
// linking to its own dashboard. An event under a name the server takes no
// payments through is refused, and one kept from a provider it no longer
// has cannot be read back.
func TestEachProvidersEvents(t *testing.T) {
	w := newWorld(t)
	s := sideBySide(t, w)
	gonePaid(t, w, s.harbor)
	paypals := s.paypalSent.of(t, s.paypal, "payment_intent.succeeded")
	cards := s.cardsSent.of(t, s.cards, "payment_intent.succeeded")
	if len(paypals) != 1 || len(cards) != 1 {
		t.Fatalf("PayPal's sent %d, the card provider %d, want one each", len(paypals), len(cards))
	}
	for _, tt := range []struct {
		name string
		ev   sent
		code apierr.Code
	}{
		{devpay.Name, paypals[0], apierr.CodeInvalidSignature},
		{paypalName, cards[0], apierr.CodeInvalidSignature},
		{goneName, cards[0], apierr.CodeNotFound},
		{"elsewhere", paypals[0], apierr.CodeNotFound},
	} {
		err := s.svc.Receive(t.Context(), tt.name, tt.ev.header, bytes.NewReader(tt.ev.body))
		if e, _ := refusal(t, err); e.Code != tt.code {
			t.Errorf("Receive under %q = %v, want %s", tt.name, err, tt.code)
		}
	}
	for name, ev := range map[string]sent{paypalName: paypals[0], devpay.Name: cards[0]} {
		if err := s.svc.Receive(t.Context(), name, ev.header, bytes.NewReader(ev.body)); err != nil {
			t.Fatalf("Receive under %q = %v", name, err)
		}
	}

	s.cardsRead, s.paypalRead = 0, 0
	apply(t, s.svc, 3)
	if s.cardsRead != 1 || s.paypalRead != 1 {
		t.Errorf("the card provider read back %d, PayPal's %d; want one each", s.cardsRead, s.paypalRead)
	}
	for _, e := range w.events(t) {
		status, says, dashboard := models.EventProcessed, "", ""
		switch e.Provider {
		case goneName:
			status, says = models.EventPending, notOurs
		case paypalName:
			dashboard = "https://paypal.example/event/" + e.EventID
		default:
			dashboard = "https://cards.example/event/" + e.EventID
		}
		if e.Status != status || e.LastError != says {
			t.Errorf("%s's event is %s, saying %q; want %s, saying %q", e.Provider, e.Status, e.LastError, status, says)
		}
		found, err := s.svc.Event(t.Context(), e.EventID)
		if err != nil {
			t.Fatal(err)
		}
		if found.DashboardURL != dashboard {
			t.Errorf("%s's event links to %q, want %q", e.Provider, found.DashboardURL, dashboard)
		}
	}
}

// Saved cards and accounts are listed whichever provider this server has
// keeps them, and each is taken off at its own; one kept by a provider the
// server no longer has is not listed, and cannot be removed from here.
func TestEachProvidersSavedMethods(t *testing.T) {
	w := newWorld(t)
	s := sideBySide(t, w)
	save := func(svc *payments.Service) models.PaymentMethod {
		t.Helper()
		c := w.customerNow(t, s.harbor)
		m, err := svc.SaveMethod(t.Context(), audit.Contact(c), c, payments.MethodChoice{
			Method: models.MethodCard, Token: card(cardPays),
		})
		if err != nil {
			t.Fatal(err)
		}
		return *m
	}
	gone := stand()
	gone.name = goneName
	elsewhere := save(paying(t, w, gone))
	atPayPal := save(paying(t, w, s.paypal))
	byCard := save(s.svc)
	if atPayPal.Provider != paypalName || byCard.Provider != devpay.Name || elsewhere.Provider != goneName {
		t.Fatalf("saved %+v, %+v and %+v", atPayPal, byCard, elsewhere)
	}

	listed, err := s.svc.Methods(t.Context(), s.harbor.ID)
	if err != nil || len(listed) != 2 || listed[0].ID != byCard.ID || listed[1].ID != atPayPal.ID {
		t.Errorf("Methods = %+v, %v; want the card provider's, then PayPal's", listed, err)
	}
	if _, err := s.svc.Method(t.Context(), s.harbor.ID, elsewhere.ID); err == nil {
		t.Error("a method of a provider the server no longer has was found")
	}
	if err := s.svc.RemoveMethod(t.Context(), sam, s.harbor, atPayPal.ID); err != nil ||
		s.paypalRemoved != 1 || s.cardsRemoved != 0 {
		t.Errorf("RemoveMethod = %v; PayPal's took off %d, the card provider's %d", err, s.paypalRemoved, s.cardsRemoved)
	}
	if err := s.svc.RemoveMethod(t.Context(), sam, s.harbor, byCard.ID); err != nil ||
		s.paypalRemoved != 1 || s.cardsRemoved != 1 {
		t.Errorf("RemoveMethod = %v; PayPal's took off %d, the card provider's %d", err, s.paypalRemoved, s.cardsRemoved)
	}
	err = s.svc.RemoveMethod(t.Context(), sam, s.harbor, elsewhere.ID)
	if e, _ := refusal(t, err); e.Code != apierr.CodeNotFound {
		t.Errorf("removing a method of a provider the server no longer has: %v, want not found", err)
	}
}

// The catch-up asks each provider for the events it made, from where its own
// last run ended, and keeps each one's under its name, its runs under a job
// of its own. One provider out of reach does not keep the other from its
// turn, and its trouble is its own.
func TestCatchingUpOnEachProvider(t *testing.T) {
	w := newWorld(t)
	s := sideBySide(t, w)
	w.clock = now.Add(10 * time.Minute)
	asked := map[string]time.Time{}
	for _, o := range []*online{&s.cards, &s.paypal} {
		stand, name := o.Provider, o.name
		o.events = func(since, until time.Time) ([][]byte, error) {
			asked[name] = since
			return stand.Events(t.Context(), since, until)
		}
	}
	l := newLooks()
	l.kept = map[string]models.JobRun{jobs.CatchUpPayPal: {LastRunAt: now.Add(-time.Hour)}}
	svc := payments.New(w.db, w.rules, w.counts, w.receipts, payments.Options{
		Cards: s.cards, PayPal: s.paypal, Now: func() time.Time { return w.clock }, Runs: l,
	}, testsupport.Logger())
	if n, err := svc.CatchUp(t.Context()); err != nil || n != 2 {
		t.Fatalf("CatchUp = %d, %v; want one of each provider's", n, err)
	}
	if want := map[string]time.Time{
		devpay.Name: w.clock.Add(-2 * time.Hour), paypalName: now.Add(-75 * time.Minute),
	}; !reflect.DeepEqual(asked, want) {
		t.Errorf("asked from %v, want %v", asked, want)
	}
	for _, e := range w.events(t) {
		of := map[string]string{devpay.Name: s.byCard.ProviderPayment, paypalName: s.byPayPal.ProviderPayment}
		if !e.CaughtUp || e.ProviderPayment != of[e.Provider] {
			t.Errorf("caught up %s's event about %s, want one about %s", e.Provider, e.ProviderPayment, of[e.Provider])
		}
	}

	s.cards.events = nil
	s.paypal.events = func(time.Time, time.Time) ([][]byte, error) { return nil, provider.ErrUnavailable }
	l = newLooks()
	svc = payments.New(w.db, w.rules, w.counts, w.receipts, payments.Options{
		Cards: s.cards, PayPal: s.paypal, Now: func() time.Time { return w.clock }, Runs: l,
	}, testsupport.Logger())
	if n, err := svc.CatchUp(t.Context()); n != 0 || !errors.Is(err, provider.ErrUnavailable) {
		t.Errorf("CatchUp with PayPal's out of reach = %d, %v", n, err)
	}
	run(t, svc.RunCatchUp)
	l.next(t, "catch_up: counted 0")
	l.next(t, "catch_up_paypal: failed: could not ask the payment provider for its events: "+
		provider.ErrUnavailable.Error())
}

// The providers are named the card provider's first, as Settings › Server
// lists them, each with the job its catch-up keeps its runs under, and
// whether its keys are saved, which the side nav's Payments dot asks. A
// server with one names it alone, and one with none names none.
func TestTheProvidersNames(t *testing.T) {
	w := newWorld(t)
	paypal := stand()
	paypal.name = paypalName
	keyless := paypal
	keyless.ready = false
	with := func(o payments.Options) *payments.Service {
		return payments.New(w.db, w.rules, w.counts, w.receipts, o, testsupport.Logger())
	}
	for _, tt := range []struct {
		name  string
		svc   *payments.Service
		names []string
		jobs  map[string]string // the catch-up's job by provider
		ready []string          // those of its names with their keys
	}{
		{"side by side", with(payments.Options{Cards: stand(), PayPal: paypal}), []string{devpay.Name, paypalName},
			map[string]string{devpay.Name: jobs.CatchUp, paypalName: jobs.CatchUpPayPal, goneName: ""},
			[]string{devpay.Name, paypalName}},
		{"PayPal without its keys", with(payments.Options{Cards: stand(), PayPal: keyless}),
			[]string{devpay.Name, paypalName},
			map[string]string{devpay.Name: jobs.CatchUp, paypalName: jobs.CatchUpPayPal}, []string{devpay.Name}},
		{"cards alone", with(payments.Options{Cards: stand()}), []string{devpay.Name},
			map[string]string{devpay.Name: jobs.CatchUp, paypalName: ""}, []string{devpay.Name}},
		{"PayPal alone", with(payments.Options{PayPal: paypal}), []string{paypalName},
			map[string]string{devpay.Name: "", paypalName: jobs.CatchUpPayPal}, []string{paypalName}},
		{"none", with(payments.Options{}), []string{}, map[string]string{devpay.Name: "", paypalName: ""}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.svc.ProviderNames(); !reflect.DeepEqual(got, tt.names) {
				t.Errorf("ProviderNames = %#v, want %#v", got, tt.names)
			}
			for name, want := range tt.jobs {
				if got := tt.svc.CatchUpJob(name); got != want {
					t.Errorf("CatchUpJob(%q) = %q, want %q", name, got, want)
				}
				// A provider the server has none of is not ready either.
				if got, want := tt.svc.ProviderReady(name), slices.Contains(tt.ready, name); got != want {
					t.Errorf("ProviderReady(%q) = %t, want %t", name, got, want)
				}
			}
		})
	}
}
