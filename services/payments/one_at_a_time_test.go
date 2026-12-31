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
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// What a payment is refused with while another of the invoice is on its way,
// once it is paid, and when it was called off itself.
const (
	beingPaid  = "INV-2026-0406 is being paid just now. Look again in a minute."
	notOpen    = "INV-2026-0406 is not one of your open invoices."
	calledOff  = "The payment was called off. Nothing was charged."
	notReached = "The payment provider can't be reached just now. Try again in a minute."
)

// waits is err as a payment refused while another of INV-2026-0406 is on its
// way.
func waits(t *testing.T, err error) {
	t.Helper()
	refusedAs(t, err, http.StatusConflict, apierr.CodeConflict, beingPaid)
}

// payOne has harbor pay all of INV-2026-0406 through svc, by the card number.
func payOne(t *testing.T, svc *payments.Service, harbor models.Customer, number string) error {
	t.Helper()
	_, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, one("INV-2026-0406", number))
	return err
}

// leaves has harbor pay INV-2026-0406 through svc by a card whose bank wants
// it approved, and leave it so: the try, and what it is approved with.
func (w *world) leaves(t *testing.T, svc *payments.Service, harbor models.Customer) (models.PaymentTry, string) {
	t.Helper()
	e, try := w.declinedWith(t, payOne(t, svc, harbor, cardApproves), http.StatusPaymentRequired,
		apierr.CodePaymentRequiresAction)
	secret, _ := e.Details["client_secret"].(string)
	return try, secret
}

// madeWay fails the test unless try was called off for another payment, which
// its customer is told when they come back for it through svc.
func (w *world) madeWay(t *testing.T, svc *payments.Service, harbor models.Customer, try models.PaymentTry) {
	t.Helper()
	got, _ := w.tryOf(t, try.Reference)
	if got.Status != models.TryCanceled || got.FailureCode != "replaced" || got.PaymentID != nil {
		t.Errorf("the one left is %+v", got)
	}
	_, err := svc.Returned(t.Context(), audit.Contact(harbor), harbor, try.Reference)
	if e := refusedAs(t, err, http.StatusPaymentRequired, apierr.CodePaymentFailed, calledOff); e.Details["code"] != "replaced" {
		t.Errorf("coming back for it says %v", e.Details)
	}
}

// paidOnce fails the test unless one payment was made, of all that the
// invoice numbered number owed, and answers it.
func (w *world) paidOnce(t *testing.T, number string) models.Payment {
	t.Helper()
	var made []models.Payment
	if err := w.db.Find(&made).Error; err != nil {
		t.Fatal(err)
	}
	inv := w.numbered(t, number)
	if inv.Status != models.InvoicePaid || len(made) != 1 || made[0].Amount != inv.Total {
		t.Fatalf("%s is %s, by the payments %+v", number, inv.Status, made)
	}
	return made[0]
}

// Of the cards sent at once to pay one invoice, from as many pages open on
// it, one is charged: the provider is asked about it alone, and the others
// are refused while it is, on every engine.
func TestPayingAnInvoiceFromManyPagesAtOnce(t *testing.T) {
	const pages = 8
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	let := make(chan struct{})
	prov := &slowly{online: stand(), over: func() { <-let }}
	svc := paying(t, w, prov)
	answers := make(chan error, pages)
	for range pages {
		go func() { answers <- payOne(t, svc, harbor, cardPays) }()
	}
	next := func() error {
		select {
		case err := <-answers:
			return err
		case <-time.After(20 * time.Second):
			close(let)
			t.Fatal("more than one is being asked about")
			return nil
		}
	}
	for range pages - 1 {
		waits(t, next())
	}
	close(let)
	if err := next(); err != nil {
		t.Errorf("the one asked about: %v", err)
	}
	if asked := prov.cards.Load(); asked != 1 {
		t.Errorf("the provider was asked about %d cards", asked)
	}
	w.paidOnce(t, "INV-2026-0406")
}

// A payment the provider never answered for keeps another of its invoice
// waiting for as long as its answer could still come, and no other invoice's;
// then the invoice can be paid again.
func TestPayingAfterAnAnswerWasLost(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	up, down := stand(), stand()
	down.payErr = provider.ErrUnavailable
	svc := paying(t, w, up)
	refusedAs(t, payOne(t, paying(t, w, down), harbor, cardPays), http.StatusServiceUnavailable, apierr.CodeUnavailable,
		notReached)
	w.clock = w.clock.Add(74 * time.Second)
	waits(t, payOne(t, svc, harbor, cardPays))
	if _, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, one("INV-2026-0435", cardPays)); err != nil {
		t.Errorf("another invoice meanwhile: %v", err)
	}
	w.clock = w.clock.Add(time.Second)
	if err := payOne(t, svc, harbor, cardPays); err != nil {
		t.Errorf("once its answer is not coming: %v", err)
	}
}

// A payment the provider refused outright keeps no other waiting, as nothing
// was charged: the customer pays again, or another way, at once.
func TestPayingAfterTheProviderRefused(t *testing.T) {
	for _, tt := range []struct {
		name, code, says string
		err              error
	}{
		{"the request", "refused", "", errors.New("stripe said no")},
		{"the saved card", "not_found", "The saved card or bank account is no longer there.", provider.ErrNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			up, no := stand(), stand()
			no.payErr = tt.err
			svc := paying(t, w, up)
			in := one("INV-2026-0406", cardPays)
			in.Token, in.Saved = "", w.save(t, svc, harbor, models.MethodCard, card(cardPays)).ID
			if _, err := paying(t, w, no).PayOnline(t.Context(), audit.Contact(harbor), harbor, in); err == nil {
				t.Fatal("it went through")
			}
			var try models.PaymentTry
			if err := w.db.Take(&try).Error; err != nil || try.Status != models.TryFailed || try.FailureCode != tt.code ||
				try.FailureMessage != tt.says {
				t.Errorf("the try is %+v, %v", try, err)
			}
			if err := payOne(t, svc, harbor, cardPays); err != nil {
				t.Errorf("paying again at once: %v", err)
			}
			w.paidOnce(t, "INV-2026-0406")
		})
	}
}

// A payment left waiting for its bank's approval makes way for another of the
// invoice, whoever makes it: it is called off at the provider first, where
// approving it then takes nothing, and the customer coming back for it is
// told so.
func TestAnApprovalLeftMakesWay(t *testing.T) {
	for _, tt := range []struct {
		name string
		pay  func(*world, *payments.Service, models.Customer) error
	}{
		{"for the customer", func(_ *world, svc *payments.Service, harbor models.Customer) error {
			return payOne(t, svc, harbor, cardPays)
		}},
		{"for staff", func(w *world, svc *payments.Service, harbor models.Customer) error {
			_, err := svc.Charge(t.Context(), sam, "INV-2026-0406",
				agreed(w.save(t, svc, harbor, models.MethodCard, card(cardPays)).ID))
			return err
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			prov := stand()
			svc := paying(t, w, prov)
			left, secret := w.leaves(t, svc, harbor)
			if err := tt.pay(w, svc, harbor); err != nil {
				t.Fatal(err)
			}
			_ = prov.Authenticate(t.Context(), secret, true)
			if at, err := prov.Payment(t.Context(), left.ProviderPayment); err != nil || at.Status != provider.Canceled {
				t.Errorf("the provider has it %q, %v", at.Status, err)
			}
			w.madeWay(t, svc, harbor, left)
			w.paidOnce(t, "INV-2026-0406")
		})
	}
}

// What is refused for a mistake of its own calls nothing off.
func TestWhatIsRefusedCallsNothingOff(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	svc := paying(t, w, stand())
	left, _ := w.leaves(t, svc, harbor)
	in := one("INV-2026-0406", cardPays)
	in.Amount = 999999999
	if _, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, in); err == nil {
		t.Error("more than is owed was paid")
	}
	if got, _ := w.tryOf(t, left.Reference); got.Status != models.TryRequiresAction {
		t.Errorf("the one left is %+v", got)
	}
}

// One its customer approved after all, and never came back for, is not called
// off but landed, with its receipt, and the other is refused, as nothing is
// owed any more.
func TestAnApprovalGivenMeanwhile(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	prov := stand()
	svc := paying(t, w, prov)
	left, secret := w.leaves(t, svc, harbor)
	if err := prov.Authenticate(t.Context(), secret, true); err != nil {
		t.Fatal(err)
	}
	if e, field := refusal(t, payOne(t, svc, harbor, cardPays)); field != "invoices" || e.Message != notOpen {
		t.Errorf("refused for %q: %v", field, e)
	}
	if p := w.paidOnce(t, "INV-2026-0406"); p.Last4 != "3155" || p.ProviderPayment != left.ProviderPayment {
		t.Errorf("paid by %+v", p)
	}
	if trail := w.trailOf(t, payments.ActionPaidOnline); len(trail) != 1 || trail[0].ActorKind != models.ActorCustomer {
		t.Errorf("the trail says %+v", trail)
	}
}

// What the provider says of one that can't be called off decides what comes of
// the other: whatever no longer waits, or is not there, makes way; while the
// provider is still working on it, or can't be reached, the other is refused,
// and nothing is written down.
func TestWhatCannotBeCalledOff(t *testing.T) {
	no := errors.New("it can't be cancelled")
	at := func(s provider.Status) *provider.Result { return &provider.Result{ID: "pi_dev_left", Status: s} }
	tests := []struct {
		name   string
		cancel error
		read   *provider.Result
		err    error
		// left is what becomes of the one left, and says what the other is
		// refused with, "" when it pays.
		left, says string
	}{
		{"out of reach", provider.ErrUnavailable, nil, nil, models.TryRequiresAction, notReached},
		{"out of reach when asked after", no, nil, provider.ErrUnavailable, models.TryRequiresAction, notReached},
		{"not there any more", no, nil, provider.ErrNotFound, models.TryCanceled, ""},
		{"waiting all the same", no, at(provider.RequiresAction), nil, models.TryCanceled, ""},
		{"declined meanwhile", no, at(provider.Failed), nil, models.TryFailed, ""},
		{"still being worked on", no, at(provider.Processing), nil, models.TryProcessing,
			"The payment provider is still working on a payment for INV-2026-0406. Look again later."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			prov := stand()
			left, _ := w.leaves(t, paying(t, w, prov), harbor)
			if tt.read != nil {
				tt.read.Reference = left.Reference
			}
			prov.cancelErr, prov.read, prov.readErr = tt.cancel, tt.read, tt.err
			err := payOne(t, paying(t, w, prov), harbor, cardPays)
			if got, _ := w.tryOf(t, left.Reference); got.Status != tt.left {
				t.Errorf("the one left is %+v", got)
			}
			if tt.says == "" {
				if err != nil {
					t.Errorf("refused: %v", err)
				}
				w.paidOnce(t, "INV-2026-0406")
				return
			}
			if e, ok := apierr.As(err); !ok || e.Message != tt.says {
				t.Errorf("got %v, want it refused saying %q", err, tt.says)
			}
			if n := w.tries(t); n != 1 {
				t.Errorf("%d tries written down, want the one left", n)
			}
		})
	}
	t.Run("the provider failing", func(t *testing.T) {
		w := newWorld(t)
		harbor, _, _ := harborOwes(t, w)
		prov := stand()
		w.leaves(t, paying(t, w, prov), harbor)
		prov.cancelErr, prov.readErr = no, errors.New("stripe said no")
		err := payOne(t, paying(t, w, prov), harbor, cardPays)
		if _, ok := apierr.As(err); err == nil || ok {
			t.Errorf("got %v, want a failure of BillCycle's own", err)
		}
	})
}

// One the provider was still working on is asked after before another starts:
// still being worked on, the other is refused; gone through, it is landed;
// and declined, the other pays.
func TestPayingWhileTheProviderWorksOnAnother(t *testing.T) {
	for _, tt := range []struct {
		now  provider.Status
		says string
	}{
		{provider.Processing, "The payment provider is still working on a payment for INV-2026-0406. Look again later."},
		{provider.Succeeded, notOpen},
		{provider.Failed, ""},
	} {
		t.Run(string(tt.now), func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			prov := stand()
			slow := prov
			slow.answer = &provider.Result{ID: "pi_dev_slow", Status: provider.Processing}
			if err := payOne(t, paying(t, w, slow), harbor, cardPays); err != nil {
				t.Fatal(err)
			}
			prov.read = &provider.Result{ID: "pi_dev_slow", Status: tt.now}
			err := payOne(t, paying(t, w, prov), harbor, cardPays)
			if e, _ := apierr.As(err); (err != nil) != (tt.says != "") || err != nil && (e == nil || e.Message != tt.says) {
				t.Errorf("got %v, want %q", err, tt.says)
			}
			if tt.now != provider.Processing {
				w.paidOnce(t, "INV-2026-0406")
			}
		})
	}
}

// A payment gives up making others make way as more keep being started.
func TestPayingWhileOthersKeepStarting(t *testing.T) {
	w := newWorld(t)
	harbor, sooner, _ := harborOwes(t, w)
	prov := stand()
	w.leaves(t, paying(t, w, prov), harbor)
	n := 0
	prov.canceling = func() {
		n++
		another := models.PaymentTry{
			Reference: fmt.Sprintf("another-%d", n), CustomerID: harbor.ID, Status: models.TryRequiresAction,
			Method: models.MethodCard, Amount: 5000, Currency: "USD", Provider: devpay.Name,
			ProviderPayment: fmt.Sprintf("pi_dev_another_%d", n), CreatedAt: w.clock, UpdatedAt: w.clock,
		}
		if err := w.db.Create(&another).Error; err != nil {
			t.Fatal(err)
		}
		if err := w.db.Create(&models.PaymentTryInvoice{TryID: another.ID, InvoiceID: sooner.ID, Amount: 5000}).Error; err != nil {
			t.Fatal(err)
		}
	}
	waits(t, payOne(t, paying(t, w, prov), harbor, cardPays))
	if n != 3 {
		t.Errorf("%d were called off, want 3", n)
	}
}

// palMeanwhile is PayPal doing what a test says as it is asked for a
// payment's money, before it takes it; asking for it fails with never where a
// test says, and its answer is lost with lost.
type palMeanwhile struct {
	payments.Online
	completing  func()
	never, lost error
}

func (m palMeanwhile) Complete(ctx context.Context, id string) (provider.Result, error) {
	if m.completing != nil {
		m.completing()
	}
	if m.never != nil {
		return provider.Result{}, m.never
	}
	res, err := m.Online.Complete(ctx, id)
	if m.lost != nil {
		return provider.Result{}, m.lost
	}
	return res, err
}

// meanwhile is p's service asking PayPal for a payment's money as m says.
func (p *palWorld) meanwhile(t *testing.T, m palMeanwhile) *payments.Service {
	t.Helper()
	m.Online = provider.NewSwitch(devpaypal.Name, p.pal)
	return p.service(t, p.cards, m, payPage)
}

// A payment left on PayPal's page makes way for another, even while PayPal
// takes no payments here any more: approved after all, its money is never
// asked for, by the customer coming back or by the sweep.
func TestPayPalLeftMakesWay(t *testing.T) {
	for _, name := range []string{"PayPal there", "PayPal gone"} {
		t.Run(name, func(t *testing.T) {
			p := withPayPal(t)
			left, _ := p.pays(t, "INV-2026-0406")
			svc := p.svc
			if name == "PayPal gone" {
				svc = p.service(t, p.cards, provider.NewSwitch(devpaypal.Name, nil), payPage)
			}
			if err := payOne(t, svc, p.harbor, cardPays); err != nil {
				t.Fatal(err)
			}
			p.answers(t, left, devpaypal.AnswerApprove, "office@harborpine.example")
			p.madeWay(t, p.svc, p.harbor, left)
			p.clock = p.clock.Add(time.Hour)
			if n, err := p.svc.Sweep(t.Context()); n != 0 || err != nil {
				t.Errorf("Sweep = %d, %v", n, err)
			}
			if at, err := p.pal.Payment(t.Context(), left.ProviderPayment); err != nil || at.Status != provider.RequiresAction {
				t.Errorf("PayPal has it %q, %v", at.Status, err)
			}
			p.paidOnce(t, "INV-2026-0406")
		})
	}
}

// While PayPal is being asked for a payment's money, as the customer comes
// back or the sweep finds them gone, no other payment of the invoice starts.
func TestPayingWhilePayPalIsAsked(t *testing.T) {
	for _, by := range []string{"the customer", "the sweep"} {
		t.Run(by, func(t *testing.T) {
			p := withPayPal(t)
			try, _ := p.pays(t, "INV-2026-0406")
			p.answers(t, try, devpaypal.AnswerApprove, "office@harborpine.example")
			asked := 0
			svc := p.meanwhile(t, palMeanwhile{completing: func() {
				asked++
				waits(t, payOne(t, p.svc, p.harbor, cardPays))
			}})
			if by == "the customer" {
				if _, err := svc.Returned(t.Context(), audit.Contact(p.harbor), p.harbor, try.Reference); err != nil {
					t.Error(err)
				}
			} else {
				p.clock = p.clock.Add(11 * time.Minute)
				if n, err := svc.Sweep(t.Context()); n != 1 || err != nil {
					t.Errorf("Sweep = %d, %v", n, err)
				}
			}
			if paid := p.paidOnce(t, "INV-2026-0406"); asked != 1 || paid.Method != models.MethodPayPal {
				t.Errorf("asked %d times, paid by %+v", asked, paid)
			}
		})
	}
}

// When PayPal's answer to being asked for the money is lost, another payment
// waits, and then PayPal is asked what it did: money it took pays the
// invoice, and the other is refused; money it never took makes way. The
// sweep asks as much, though nobody pays again.
func TestPayingAfterPayPalsAnswerWasLost(t *testing.T) {
	gone := fmt.Errorf("capture: %w", provider.ErrUnavailable)
	for _, tt := range []struct {
		name  string
		pal   palMeanwhile
		sweep bool
		by    string
	}{
		{"the money taken", palMeanwhile{lost: gone}, false, models.MethodPayPal},
		{"the money never taken", palMeanwhile{never: gone}, false, models.MethodCard},
		{"the money taken, and swept", palMeanwhile{lost: gone}, true, models.MethodPayPal},
		{"the money never taken, and swept", palMeanwhile{never: gone}, true, models.MethodPayPal},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := withPayPal(t)
			try, _ := p.pays(t, "INV-2026-0406")
			p.answers(t, try, devpaypal.AnswerApprove, "office@harborpine.example")
			_, err := p.meanwhile(t, tt.pal).Returned(t.Context(), audit.Contact(p.harbor), p.harbor, try.Reference)
			refusedAs(t, err, http.StatusServiceUnavailable, apierr.CodeUnavailable, notReached)
			p.clock = p.clock.Add(74 * time.Second)
			waits(t, payOne(t, p.svc, p.harbor, cardPays))
			if n, err := p.svc.Sweep(t.Context()); n != 0 || err != nil {
				t.Errorf("Sweep too soon = %d, %v", n, err)
			}
			p.clock = p.clock.Add(2 * time.Second)
			if tt.sweep {
				if n, err := p.svc.Sweep(t.Context()); n != 1 || err != nil {
					t.Errorf("Sweep = %d, %v", n, err)
				}
			}
			err = payOne(t, p.svc, p.harbor, cardPays)
			if e, _ := apierr.As(err); (err == nil) != (tt.by == models.MethodCard) || err != nil && (e == nil || e.Message != notOpen) {
				t.Errorf("paying by card then: %v", err)
			}
			if paid := p.paidOnce(t, "INV-2026-0406"); paid.Method != tt.by {
				t.Errorf("paid by %+v", paid)
			}
		})
	}
}

// PayPal is not asked for the money of a payment approved once its invoice was
// paid some other way, by a check say: it is called off, as the customer
// comes back or the sweep finds them gone.
func TestApprovingPayPalForAnInvoicePaidMeanwhile(t *testing.T) {
	for _, by := range []string{"the customer", "the sweep"} {
		t.Run(by, func(t *testing.T) {
			p := withPayPal(t)
			try, _ := p.pays(t, "INV-2026-0406")
			p.answers(t, try, devpaypal.AnswerApprove, "office@harborpine.example")
			p.record(t, check(p.harbor, p.numbered(t, "INV-2026-0406"), 233730))
			if by == "the sweep" {
				p.clock = p.clock.Add(11 * time.Minute)
				if n, err := p.svc.Sweep(t.Context()); n != 1 || err != nil {
					t.Errorf("Sweep = %d, %v", n, err)
				}
			} else {
				_, err := p.svc.Returned(t.Context(), audit.Contact(p.harbor), p.harbor, try.Reference)
				refusedAs(t, err, http.StatusPaymentRequired, apierr.CodePaymentFailed, calledOff)
			}
			p.madeWay(t, p.svc, p.harbor, try)
			if at, err := p.pal.Payment(t.Context(), try.ProviderPayment); err != nil || at.Status != provider.RequiresAction {
				t.Errorf("PayPal has it %q, %v", at.Status, err)
			}
			p.paidOnce(t, "INV-2026-0406")
		})
	}
}

// Autopay leaves an invoice alone while its customer is paying it, or may yet
// approve a payment of it, and charges it when nothing comes of that; one
// they left for longer makes way, and one that went through after all is
// landed, and nothing more is charged.
func TestAutopayAndACustomerPaying(t *testing.T) {
	none, charged := payments.AutopayPass{}, payments.AutopayPass{Tried: 1, Charged: 1}
	day := "2026-12-08"
	pay := func(svc *payments.Service, c models.Customer, number string) error {
		_, err := svc.PayOnline(t.Context(), audit.Contact(c), c, one("INV-2026-0434", number))
		return err
	}

	t.Run("paying", func(t *testing.T) {
		for _, number := range []string{cardPays, cardDeclined} {
			w := newWorld(t)
			prov := stand()
			svc, harbor, _, _ := w.autopaid(t, prov, models.MethodCard, card(cardPays))
			asking := paying(t, w, meanwhile{prov, func() { pass(t, svc, day, none) }})
			err := pay(asking, harbor, number)
			if (err == nil) != (number == cardPays) {
				t.Fatal(err)
			}
			if err != nil {
				pass(t, svc, day, charged)
			}
			pass(t, svc, day, none)
			w.paidOnce(t, "INV-2026-0434")
		}
	})

	// left is a world whose customer left a payment waiting for its bank's
	// approval, and its service, through prov.
	left := func(t *testing.T, prov *online) (*world, *payments.Service, models.Customer, models.PaymentTry, string) {
		t.Helper()
		w := newWorld(t)
		svc, harbor, _, _ := w.autopaid(t, *prov, models.MethodCard, card(cardPays))
		e, try := w.declinedWith(t, pay(svc, harbor, cardApproves), http.StatusPaymentRequired,
			apierr.CodePaymentRequiresAction)
		secret, _ := e.Details["client_secret"].(string)
		return w, svc, harbor, try, secret
	}

	t.Run("left to approve", func(t *testing.T) {
		prov := stand()
		w, svc, harbor, try, _ := left(t, &prov)
		w.clock = w.clock.Add(10*time.Minute - time.Second)
		pass(t, svc, day, none)
		if got, _ := w.tryOf(t, try.Reference); got.Status != models.TryRequiresAction {
			t.Errorf("minutes on, the one left is %+v", got)
		}
		w.clock = w.clock.Add(time.Second)
		pass(t, svc, day, charged)
		w.madeWay(t, svc, harbor, try)
		w.paidOnce(t, "INV-2026-0434")
	})

	t.Run("approved after all", func(t *testing.T) {
		prov := stand()
		w, svc, _, try, secret := left(t, &prov)
		if err := prov.Authenticate(t.Context(), secret, true); err != nil {
			t.Fatal(err)
		}
		w.clock = w.clock.Add(time.Hour)
		pass(t, svc, day, none)
		if p := w.paidOnce(t, "INV-2026-0434"); p.ProviderPayment != try.ProviderPayment || len(w.autopayTries(t)) != 0 {
			t.Errorf("paid by %+v", p)
		}
	})

	t.Run("the provider out of reach", func(t *testing.T) {
		prov := stand()
		w, _, _, _, _ := left(t, &prov)
		down := prov
		down.cancelErr = provider.ErrUnavailable
		w.clock = w.clock.Add(time.Hour)
		pass(t, w.through(down), day, none)
		inv := w.numbered(t, "INV-2026-0434")
		if inv.AutopayHeldUntil == nil || !inv.AutopayHeldUntil.Equal(w.clock.Add(10*time.Minute)) {
			t.Errorf("held until %v, want ten minutes from %v", inv.AutopayHeldUntil, w.clock)
		}
		w.clock = w.clock.Add(10 * time.Minute)
		pass(t, w.through(prov), day, charged)
		w.paidOnce(t, "INV-2026-0434")
	})
}

// A customer waits while autopay is charging their invoice, for the first time
// or again under the reference of a try nobody answered for.
func TestPayingWhileAutopayCharges(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	svc, harbor, _, _ := w.autopaid(t, prov, models.MethodCard, card(cardPays))
	day := "2026-12-08"
	asked := 0
	pays := func() {
		asked++
		_, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, one("INV-2026-0434", cardPays))
		refusedAs(t, err, http.StatusConflict, apierr.CodeConflict, "INV-2026-0434 is being paid just now. Look again in a minute.")
	}
	down := prov
	down.payErr = provider.ErrUnavailable
	if got, err := w.through(meanwhile{down, pays}).ChargeAutopay(t.Context(), day, false); err != nil || got.Charged != 0 {
		t.Fatalf("out of reach: %+v, %v", got, err)
	}
	w.clock = w.clock.Add(11 * time.Minute)
	pass(t, w.through(meanwhile{prov, pays}), day, payments.AutopayPass{Tried: 1, Charged: 1})
	if tries := w.autopayTries(t); asked != 2 || len(tries) != 1 {
		t.Errorf("asked %d times, with the tries %+v", asked, tries)
	}
	w.paidOnce(t, "INV-2026-0434")
}

// Staff trying a declined invoice again are refused while its customer pays
// it, and have a payment the customer left make way at once, as somebody is
// there to ask for it.
func TestTryingNowAndACustomerPaying(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	svc, harbor, m, _ := w.autopaid(t, prov, models.MethodCard, card(cardInsufficient))
	pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1, Declined: 1})
	good := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	if err := w.db.Model(&models.Customer{}).Where("id = ?", harbor.ID).Update("autopay_method_id", good.ID).Error; err != nil ||
		good.ID == m.ID {
		t.Fatal(err)
	}
	asking := paying(t, w, meanwhile{prov, func() {
		_, err := svc.TryNow(t.Context(), sam, "INV-2026-0434")
		refusedAs(t, err, http.StatusConflict, apierr.CodeConflict, "INV-2026-0434 is being paid just now. Look again in a minute.")
	}})
	_, err := asking.PayOnline(t.Context(), audit.Contact(harbor), harbor, one("INV-2026-0434", cardApproves))
	_, left := w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction)
	if out, err := svc.TryNow(t.Context(), sam, "INV-2026-0434"); err != nil || out.Payment == nil {
		t.Fatalf("TryNow = %+v, %v", out, err)
	}
	w.madeWay(t, svc, harbor, left)
	w.paidOnce(t, "INV-2026-0434")
}

// Each statement that makes way for a payment, or readies PayPal to be asked,
// failed in turn, is an error that says what was being done, never the
// client's fault, and starts no payment.
func TestEveryStatementMakingWaySendsThatFails(t *testing.T) {
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	update := testsupport.Fault{Op: testsupport.Update, Table: "payment_tries"}
	card := func(p *palWorld, _ string) error { return payOne(t, p.svc, p.harbor, cardPays) }
	back := func(p *palWorld, ref string) error {
		_, err := p.svc.Returned(t.Context(), audit.Contact(p.harbor), p.harbor, ref)
		return err
	}
	sweep := func(p *palWorld, _ string) error {
		_, err := p.svc.Sweep(t.Context())
		return err
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		// by is the way the payment left waiting, and approved since, was
		// made.
		by string
		do func(p *palWorld, ref string) error
		// says is what the error says, of the try by its ID.
		says string
	}{
		{"calling it off", update, models.MethodPayPal, card, "call off try %d"},
		{"whose it is", q("customers", 0), models.MethodCard, card, "find the customer of try %d"},
		{"landing it", q("payment_tries", 1), models.MethodCard, card, "find try %d"},
		{"asking PayPal: the try", q("payment_tries", 1), models.MethodPayPal, back, "find try %d"},
		{"asking PayPal: what it was for", q("payment_try_invoices", 0), models.MethodPayPal, sweep, "read what try %d was for"},
		{"asking PayPal: that it is", update, models.MethodPayPal, sweep, "keep what came of try %d"},
		{"sweeping: whose it is", q("customers", 0), models.MethodPayPal, sweep, "find the customer of try %d"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := withPayPal(t)
			var left models.PaymentTry
			if tt.by == models.MethodPayPal {
				left, _ = p.pays(t, "INV-2026-0406")
				p.answers(t, left, devpaypal.AnswerApprove, "office@harborpine.example")
			} else {
				var secret string
				left, secret = p.leaves(t, p.svc, p.harbor)
				if err := p.cards.Authenticate(t.Context(), secret, true); err != nil {
					t.Fatal(err)
				}
			}
			p.clock = p.clock.Add(11 * time.Minute)
			testsupport.Fail(t, p.db, tt.fault)
			err := tt.do(p, left.Reference)
			if says := fmt.Sprintf(tt.says, left.ID); !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), says) {
				t.Fatalf("got %v, want the failure, saying %q", err, says)
			}
			if _, ok := apierr.As(err); ok {
				t.Errorf("the failure %v reads as the client's fault", err)
			}
		})
	}

	t.Run("sweeping: calling one off", func(t *testing.T) {
		p := withPayPal(t)
		left, _ := p.pays(t, "INV-2026-0406")
		p.clock = p.clock.Add(4 * time.Hour)
		update.After = 2
		testsupport.Fail(t, p.db, update)
		if err := sweep(p, ""); !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), fmt.Sprintf("call off try %d", left.ID)) {
			t.Errorf("got %v", err)
		}
	})
}
