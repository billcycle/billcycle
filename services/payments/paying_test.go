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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// The development stand-in's test cards, as Stripe's are numbered: one that
// pays, one declined, one without the money, and one whose bank wants the
// payment approved first.
const (
	cardPays         = "4242424242424242"
	cardDeclined     = "4000000000000002"
	cardInsufficient = "4000000000009995"
	cardApproves     = "4000002500003155"
)

// card is the confirmation token the stand-in's card field makes for the
// card numbered number, good until the end of 2030.
func card(number string) string { return devpay.Token(number, 12, 2030) }

// harborOwes is Harbor Pine Dental, owing the drawing's two invoices:
// INV-2026-0406, $2,337.30 due December 18, and INV-2026-0435, $1,957.50
// due January 2.
func harborOwes(t *testing.T, w *world) (models.Customer, models.Invoice, models.Invoice) {
	t.Helper()
	harbor := w.customer(t, "Harbor Pine Dental", "USD")
	sooner := w.invoice(t, harbor, "INV-2026-0406", 233730, "2026-12-18")
	later := w.invoice(t, harbor, "INV-2026-0435", 195750, "2027-01-02")
	return harbor, sooner, later
}

// both is paying both of Harbor's invoices by the card number, all of them
// or amount of them.
func both(number string, amount int64) payments.OnlineChoice {
	return payments.OnlineChoice{
		Choice: payments.Choice{Invoices: []string{"INV-2026-0406", "INV-2026-0435"}, Amount: amount, Method: models.MethodCard},
		Token:  card(number),
	}
}

// one is paying all of the invoice numbered invoice by the card number.
func one(invoice, number string) payments.OnlineChoice {
	return payments.OnlineChoice{
		Choice: payments.Choice{Invoices: []string{invoice}, Method: models.MethodCard}, Token: card(number),
	}
}

// trailOf is the trail's entries of action, the first first.
func (w *world) trailOf(t *testing.T, action string) []models.Activity {
	t.Helper()
	var out []models.Activity
	if err := w.db.Where("action = ?", action).Order("id").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// declinedWith is err as a payment the provider did not take, and the try it
// names.
func (w *world) declinedWith(t *testing.T, err error, status int, code apierr.Code) (*apierr.Error, models.PaymentTry) {
	t.Helper()
	e, ok := apierr.As(err)
	if !ok || e.Status != status || e.Code != code {
		t.Fatalf("got %v, want a %d %s", err, status, code)
	}
	ref, _ := e.Details["reference"].(string)
	try, _ := w.tryOf(t, ref)
	return e, try
}

// A card that goes through becomes a payment, numbered, of what the try was
// for and its fee, worked out by the server: the invoices it pays are paid
// soonest due first, the trail says who paid it and where from, the portal or
// an invoice's emailed link, as the try keeps it, and the receipt goes to
// every address the customer's invoices go to, naming the card.
func TestPayingOnline(t *testing.T) {
	tests := []struct {
		name    string
		amount  int64
		through string
		paid    map[string]int64
		status  map[string]string
	}{
		{"all of both", 0, models.TryThroughPortal,
			map[string]int64{"INV-2026-0406": 233730, "INV-2026-0435": 195750},
			map[string]string{"INV-2026-0406": models.InvoicePaid, "INV-2026-0435": models.InvoicePaid}},
		{"a part, the sooner due first", 250000, models.TryThroughLink,
			map[string]int64{"INV-2026-0406": 233730, "INV-2026-0435": 16270},
			map[string]string{"INV-2026-0406": models.InvoicePaid, "INV-2026-0435": models.InvoiceDue}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, sooner, later := harborOwes(t, w)
			prov := stand()
			svc := paying(t, w, prov)
			by := audit.Contact(harbor)
			choice := both(cardPays, tt.amount)
			choice.Through = tt.through
			out, err := svc.PayOnline(t.Context(), by, harbor, choice)
			if err != nil {
				t.Fatal(err)
			}
			amount := tt.amount
			if amount == 0 {
				amount = 233730 + 195750
			}
			fee := payments.CardFee(w.rules.v.Payments, amount)
			p := out.Payment.Payment
			want := models.Payment{
				ID: p.ID, Number: "PAY-2026-0001", CustomerID: harbor.ID, Status: models.PaymentSucceeded,
				Method: models.MethodCard, Amount: amount, Fee: fee, Currency: "USD", ReceivedOn: "2026-12-08",
				Provider: devpay.Name, ProviderPayment: p.ProviderPayment, CardBrand: "visa", Last4: "4242",
				FeeRate: 3000, FeeFixed: 30, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
				ProviderCharge: p.ProviderCharge,
			}
			if !reflect.DeepEqual(p, want) || !strings.HasPrefix(p.ProviderPayment, "pi_dev_") ||
				!strings.HasPrefix(p.ProviderCharge, "ch_dev_") || !p.CreatedAt.Equal(now) {
				t.Errorf("payment\n%+v, want\n%+v", p, want)
			}
			// The provider was asked for the payment and its fee, and took it.
			taken, err := prov.Provider.Payment(t.Context(), p.ProviderPayment)
			if err != nil || taken.Status != provider.Succeeded || taken.Amount != amount+fee {
				t.Errorf("the provider has %+v, %v, want %d taken", taken, err, amount+fee)
			}
			try, _ := w.tryOf(t, out.Try.Reference)
			if try.Status != models.TrySucceeded || try.PaymentID == nil || *try.PaymentID != p.ID ||
				try.ProviderPayment != p.ProviderPayment || out.Try.Status != models.TrySucceeded ||
				try.Through != tt.through {
				t.Errorf("the try is %+v", try)
			}
			for _, inv := range []models.Invoice{sooner, later} {
				got := w.reread(t, inv)
				if got.AmountPaid != tt.paid[*inv.Number] || got.Status != tt.status[*inv.Number] {
					t.Errorf("%s: paid %d, %s; want %d, %s", *inv.Number, got.AmountPaid, got.Status,
						tt.paid[*inv.Number], tt.status[*inv.Number])
				}
			}
			if len(out.Payment.Paid) == 0 || out.Payment.Paid[0].Invoice.ID != sooner.ID {
				t.Errorf("it paid %+v, the sooner due first", out.Payment.Paid)
			}

			trail := w.trailOf(t, payments.ActionPaidOnline)
			if len(trail) != 1 || trail[0].ActorKind != models.ActorCustomer || trail[0].ActorName != by.Name ||
				trail[0].SubjectKind != models.SubjectPayment || trail[0].SubjectID == nil || *trail[0].SubjectID != p.ID {
				t.Fatalf("the trail has %+v", trail)
			}
			var details map[string]any
			if err := json.Unmarshal([]byte(trail[0].Details), &details); err != nil {
				t.Fatal(err)
			}
			if details["number"] != "PAY-2026-0001" || details["method"] != models.MethodCard || details["card"] != "visa" ||
				details["last4"] != "4242" || details["fee"] != float64(fee) || details["unapplied"] != nil ||
				details["through"] != tt.through {
				t.Errorf("the trail says %v", details)
			}

			sent := w.outbox(t)
			if len(sent) != 1 || sent[0].ToAddress != harbor.Email || sent[0].Template != "receipt" ||
				sent[0].Params["method"] != "Visa ••4242" || sent[0].Params["receipt"] != "RCT-2026-0001" {
				t.Fatalf("emailed %+v", sent)
			}
		})
	}
}

// A card the bank declines is refused, in the bank's words, with its code
// for the page to say it plainly: the try keeps why, and no payment is made,
// no number used and no receipt sent.
func TestDeclinedCards(t *testing.T) {
	tests := []struct {
		name, number, code, says string
	}{
		{"declined", cardDeclined, "card_declined", "Your card was declined. Nothing was charged."},
		{"without the money", cardInsufficient, "insufficient_funds", "Your card has insufficient funds. Nothing was charged."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			svc := paying(t, w, stand())
			before := w.snapshot(t)
			_, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, both(tt.number, 0))
			e, try := w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentFailed)
			if e.Message != tt.says || e.Details["code"] != tt.code {
				t.Errorf("refused %q, %v", e.Message, e.Details)
			}
			if try.Status != models.TryFailed || try.FailureCode != tt.code || try.PaymentID != nil ||
				!strings.HasPrefix(try.ProviderPayment, "pi_dev_") {
				t.Errorf("the try is %+v", try)
			}
			after := w.snapshot(t)
			if after.payments != before.payments || after.shares != before.shares || after.counts != before.counts ||
				after.invoices != before.invoices || after.emails != before.emails || after.activity != before.activity {
				t.Error("a declined card changed more than its try")
			}
		})
	}
}

// A card whose bank wants the payment approved waits for it: the page is
// given what to open the bank's approval with, and asks again once the
// customer has answered. Approved, it becomes a payment; refused, it is
// declined. Asked again after that, the same answer is given, without the
// provider.
func TestApprovingAPayment(t *testing.T) {
	approval := func(t *testing.T, w *world, svc *payments.Service, c models.Customer) (secret, ref string) {
		t.Helper()
		_, err := svc.PayOnline(t.Context(), audit.Contact(c), c, both(cardApproves, 0))
		e, try := w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction)
		secret, _ = e.Details["client_secret"].(string)
		if !strings.Contains(secret, "_secret_") || try.Status != models.TryRequiresAction ||
			!strings.HasPrefix(try.ProviderPayment, "pi_dev_") {
			t.Fatalf("waiting with %v, the try %+v", e.Details, try)
		}
		return secret, try.Reference
	}
	// asked is a service whose provider fails if it is asked anything.
	asked := func(w *world) *payments.Service {
		return paying(t, w, online{name: devpay.Name, ready: true, payErr: errors.New("asked to pay"),
			readErr: errors.New("asked to read")})
	}

	t.Run("approved", func(t *testing.T) {
		w := newWorld(t)
		harbor, _, _ := harborOwes(t, w)
		prov := stand()
		svc := paying(t, w, prov)
		by := audit.Contact(harbor)
		secret, ref := approval(t, w, svc, harbor)

		// Back before answering, it is still waiting.
		_, err := svc.Returned(t.Context(), by, harbor, ref)
		w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction)

		if err := prov.Authenticate(t.Context(), secret, true); err != nil {
			t.Fatal(err)
		}
		out, err := svc.Returned(t.Context(), by, harbor, " "+ref+" ")
		if err != nil {
			t.Fatal(err)
		}
		if p := out.Payment.Payment; p.Number != "PAY-2026-0001" || p.Last4 != "3155" || out.Try.Status != models.TrySucceeded {
			t.Errorf("approved, it became %+v", p)
		}
		again, err := asked(w).Returned(t.Context(), by, harbor, ref)
		if err != nil || again.Payment.Payment.Number != "PAY-2026-0001" || len(w.trailOf(t, payments.ActionPaidOnline)) != 1 ||
			len(w.outbox(t)) != 1 {
			t.Errorf("asked again: %+v, %v", again, err)
		}
	})

	t.Run("refused", func(t *testing.T) {
		w := newWorld(t)
		harbor, _, _ := harborOwes(t, w)
		prov := stand()
		svc := paying(t, w, prov)
		by := audit.Contact(harbor)
		secret, ref := approval(t, w, svc, harbor)
		if err := prov.Authenticate(t.Context(), secret, false); err != nil {
			t.Fatal(err)
		}
		for _, s := range []*payments.Service{svc, asked(w)} {
			_, err := s.Returned(t.Context(), by, harbor, ref)
			e, try := w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentFailed)
			if e.Details["code"] != "payment_intent_authentication_failure" || try.Status != models.TryFailed {
				t.Errorf("refused, it is %v, the try %+v", e.Details, try)
			}
		}
		var made int64
		if err := w.db.Model(&models.Payment{}).Count(&made).Error; err != nil || made != 0 {
			t.Errorf("%d payments, %v", made, err)
		}
	})
}

// A try the provider is still working on waits, with no payment yet, and
// becomes one when the page asks again and it has gone through. The payment
// is what the server asked for, even where the provider says it took
// another amount, which is logged.
func TestAPaymentStillProcessing(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	by := audit.Contact(harbor)
	svc := paying(t, w, online{name: devpay.Name, ready: true, answer: &provider.Result{ID: "pi_dev_slow", Status: provider.Processing}})
	out, err := svc.PayOnline(t.Context(), by, harbor, both(cardPays, 0))
	if err != nil || out.Payment != nil || out.Try.Status != models.TryProcessing || out.Try.ProviderPayment != "pi_dev_slow" {
		t.Fatalf("processing: %+v, %v", out, err)
	}
	try, _ := w.tryOf(t, out.Try.Reference)
	if try.Status != models.TryProcessing || try.Settled() {
		t.Fatalf("the try is %+v", try)
	}
	through := paying(t, w, online{name: devpay.Name, ready: true, read: &provider.Result{
		ID: "pi_dev_slow", Status: provider.Succeeded, Amount: 1, Currency: "usd", Reference: try.Reference,
		Card: &provider.Card{Brand: "mastercard", Last4: "4444"},
	}})
	done, err := through.Returned(t.Context(), by, harbor, try.Reference)
	if err != nil {
		t.Fatal(err)
	}
	if p := done.Payment.Payment; p.Amount != 233730+195750 || p.Fee != try.Fee || p.CardBrand != "mastercard" ||
		p.ProviderPayment != "pi_dev_slow" {
		t.Errorf("through, it became %+v", p)
	}
}

// Money for an invoice paid some other way while the customer's bank
// approved the payment goes to the invoices still owing; what none of them
// takes stays on the payment as the customer's account credit, said on the
// trail, logged, and in the receipt. With none of them owing, the payment is
// made all the same, as the money was taken, and its receipt names no
// invoice: all of it is kept as account credit.
func TestPayingWhatWasPaidMeanwhile(t *testing.T) {
	tests := []struct {
		name      string
		meanwhile []string
		unapplied int64
		paidLater int64
		invoice   any
	}{
		{"the sooner paid by check", []string{"INV-2026-0406"}, 233730, 195750, "INV-2026-0435 · Work for INV-2026-0435"},
		{"both paid by check", []string{"INV-2026-0406", "INV-2026-0435"}, 233730 + 195750, 195750, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, sooner, later := harborOwes(t, w)
			prov := stand()
			svc := paying(t, w, prov)
			by := audit.Contact(harbor)
			_, err := svc.PayOnline(t.Context(), by, harbor, both(cardApproves, 0))
			e, try := w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction)
			for _, inv := range []models.Invoice{sooner, later} {
				if slices.Contains(tt.meanwhile, *inv.Number) {
					w.record(t, check(harbor, inv, inv.Total))
				}
			}
			if err := prov.Authenticate(t.Context(), e.Details["client_secret"].(string), true); err != nil {
				t.Fatal(err)
			}
			out, err := svc.Returned(t.Context(), by, harbor, try.Reference)
			if err != nil {
				t.Fatal(err)
			}
			p := out.Payment.Payment
			var applied int64
			for _, x := range out.Payment.Paid {
				applied += x.Amount
			}
			if p.Amount != 233730+195750 || p.Amount-applied != tt.unapplied {
				t.Errorf("paid %d, applied %d, want %d unapplied", p.Amount, applied, tt.unapplied)
			}
			if got := w.reread(t, later); got.AmountPaid != tt.paidLater || got.Status != models.InvoicePaid {
				t.Errorf("the later is paid %d, %s", got.AmountPaid, got.Status)
			}
			var details map[string]any
			if err := json.Unmarshal([]byte(w.trailOf(t, payments.ActionPaidOnline)[0].Details), &details); err != nil ||
				details["unapplied"] != float64(tt.unapplied) {
				t.Errorf("the trail says %v, %v", details, err)
			}
			receipts := 0
			for _, m := range w.outbox(t) {
				if m.Params["receipt"] != p.Receipt() {
					continue
				}
				receipts++
				if m.Params["invoice"] != tt.invoice || m.Params["credit"] != utils.Money(tt.unapplied, "USD") {
					t.Errorf("the receipt says %v", m.Params)
				}
			}
			if receipts != 1 {
				t.Errorf("%d receipts emailed for the payment online, want 1", receipts)
			}
		})
	}
}

// What cannot be paid is refused before anything is asked of the provider;
// a provider out of reach, or failing, leaves the try started, as whether it
// took the money is not known; a card it cannot use as given fails the try;
// and an answer that is no state of a payment is BillCycle's own failure,
// keeping nothing of it.
func TestWhatPayingOnlineRefuses(t *testing.T) {
	tests := []struct {
		name   string
		prov   online
		in     payments.OnlineChoice
		status int
		code   apierr.Code
		field  string
		try    string
	}{
		{"no card", stand(), payments.OnlineChoice{Choice: both(cardPays, 0).Choice}, http.StatusUnprocessableEntity,
			apierr.CodeValidation, "token", ""},
		{"a choice Start refuses", stand(), payments.OnlineChoice{
			Choice: payments.Choice{Invoices: []string{"INV-2026-0406"}, Method: models.MethodCheck}, Token: card(cardPays),
		}, http.StatusUnprocessableEntity, apierr.CodeValidation, "method", ""},
		{"the provider out of reach", online{name: devpay.Name, ready: true, payErr: fmt.Errorf("pay: %w", provider.ErrUnavailable)},
			both(cardPays, 0), http.StatusServiceUnavailable, apierr.CodeUnavailable, "", models.TryStarted},
		{"card details the provider cannot use", stand(),
			payments.OnlineChoice{Choice: both(cardPays, 0).Choice, Token: "ctok_dev_1234"},
			http.StatusUnprocessableEntity, apierr.CodeCardDetails, "", models.TryFailed},
		{"the provider failing", online{name: devpay.Name, ready: true, payErr: errors.New("stripe said no")},
			both(cardPays, 0), 0, "", "", models.TryFailed},
		{"an answer that is no state", online{name: devpay.Name, ready: true,
			answer: &provider.Result{ID: "pi_dev_odd", Status: "mislaid"}},
			both(cardPays, 0), 0, "", "", models.TryStarted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			_, err := paying(t, w, tt.prov).PayOnline(t.Context(), audit.Contact(harbor), harbor, tt.in)
			e, ok := apierr.As(err)
			switch {
			case err == nil:
				t.Fatal("paid")
			case tt.status == 0 && ok:
				t.Errorf("got %v, the client's fault", err)
			case tt.status != 0 && (!ok || e.Status != tt.status || e.Code != tt.code):
				t.Errorf("got %v, want a %d %s", err, tt.status, tt.code)
			case tt.field != "" && e.Details["field"] != tt.field:
				t.Errorf("refused %v, want %q refused", e.Details, tt.field)
			}
			var tries []models.PaymentTry
			if err := w.db.Find(&tries).Error; err != nil {
				t.Fatal(err)
			}
			switch {
			case tt.try == "" && len(tries) != 0:
				t.Errorf("%d tries written down, want none", len(tries))
			case tt.try != "" && (len(tries) != 1 || tries[0].Status != tt.try || tries[0].ProviderPayment != ""):
				t.Errorf("tries %+v, want one %s", tries, tt.try)
			}
			var made int64
			if err := w.db.Model(&models.Payment{}).Count(&made).Error; err != nil || made != 0 {
				t.Errorf("%d payments, %v", made, err)
			}
		})
	}
}

// Asking again is for the customer's own tries, which the provider has
// answered, while it can be reached and has the payment; a payment the
// provider says is another try's is BillCycle's own failure.
func TestWhatReturningRefuses(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	other := w.customer(t, "Copperline Logistics", "USD")
	by := audit.Contact(harbor)
	svc := paying(t, w, stand())
	_, err := svc.PayOnline(t.Context(), by, harbor, one("INV-2026-0406", cardApproves))
	_, waiting := w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction)
	_, err = paying(t, w, online{name: devpay.Name, ready: true, payErr: provider.ErrUnavailable}).
		PayOnline(t.Context(), by, harbor, one("INV-2026-0435", cardPays))
	if !errors.Is(err, provider.ErrUnavailable) {
		t.Fatal(err)
	}
	var unanswered models.PaymentTry
	if err := w.db.Where("status = ?", models.TryStarted).Take(&unanswered).Error; err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		svc    *payments.Service
		c      models.Customer
		ref    string
		status int
	}{
		{"nobody's", svc, harbor, "no-such-try", http.StatusNotFound},
		{"somebody else's", svc, other, waiting.Reference, http.StatusNotFound},
		{"one the provider never answered", svc, harbor, unanswered.Reference, http.StatusConflict},
		{"with no provider", payments.New(w.db, w.rules, w.counts, w.receipts, payments.Options{}, testsupport.Logger()),
			harbor, waiting.Reference, http.StatusServiceUnavailable},
		{"the provider out of reach", paying(t, w, online{name: devpay.Name, ready: true, readErr: provider.ErrUnavailable}),
			harbor, waiting.Reference, http.StatusServiceUnavailable},
		{"the provider has no such payment",
			paying(t, w, online{name: devpay.Name, ready: true, readErr: fmt.Errorf("read: %w", provider.ErrNotFound)}),
			harbor, waiting.Reference, http.StatusConflict},
		{"the provider's payment is another try's", paying(t, w, online{name: devpay.Name, ready: true,
			read: &provider.Result{ID: waiting.ProviderPayment, Status: provider.Succeeded, Reference: "another"}}),
			harbor, waiting.Reference, 0},
		{"the provider failing", paying(t, w, online{name: devpay.Name, ready: true, readErr: errors.New("stripe said no")}),
			harbor, waiting.Reference, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.svc.Returned(t.Context(), by, tt.c, tt.ref)
			e, ok := apierr.As(err)
			switch {
			case err == nil:
				t.Fatal("it answered")
			case tt.status == 0 && ok:
				t.Errorf("got %v, the client's fault", err)
			case tt.status != 0 && (!ok || e.Status != tt.status):
				t.Errorf("got %v, want a %d", err, tt.status)
			}
			if try, _ := w.tryOf(t, waiting.Reference); try.Status != models.TryRequiresAction {
				t.Errorf("the waiting try is %s", try.Status)
			}
		})
	}
}

// Each statement paying online sends, failed in turn, is an error that says
// what was being done, never the client's fault, and lands nothing: the try
// is left as it was before the provider's answer, to be landed again, and
// no payment, number, trail or email is made.
func TestEveryStatementPayingOnlineSendsThatFails(t *testing.T) {
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	choice := one("INV-2026-0358", cardPays)
	// pay pays the invoice each world starts with, by a card that goes
	// through; returned asks again about the try waiting for its approval,
	// at another invoice, which each world makes before the statement fails.
	pay := func(w *world, _ string) error {
		c := w.named(t, "copperline-logistics")
		_, err := paying(t, w, stand()).PayOnline(t.Context(), audit.Contact(c), c, choice)
		return err
	}
	returned := func(w *world, ref string) error {
		c := w.named(t, "copperline-logistics")
		_, err := paying(t, w, online{name: devpay.Name, ready: true, read: &provider.Result{
			ID: "pi_dev_waited", Status: provider.Succeeded, Amount: 146500 + 4425, Currency: "USD",
		}}).Returned(t.Context(), audit.Contact(c), c, ref)
		return err
	}
	declined := func(w *world, _ string) error {
		c := w.named(t, "copperline-logistics")
		in := choice
		in.Token = card(cardDeclined)
		_, err := paying(t, w, stand()).PayOnline(t.Context(), audit.Contact(c), c, in)
		return err
	}
	unusable := func(w *world, _ string) error {
		c := w.named(t, "copperline-logistics")
		in := choice
		in.Token = "ctok_dev_1234"
		_, err := paying(t, w, stand()).PayOnline(t.Context(), audit.Contact(c), c, in)
		return err
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    func(*world, string) error
		says  string
	}{
		{"the invoice chosen", q("invoices", 0), pay, "find the invoices chosen"},
		{"locking it", q("invoices", 1), pay, "lock the invoices chosen"},
		{"others on their way", q("payment_tries", 0), pay, "find the payments on their way"},
		{"the try", q("payment_tries", 1), pay, "find try"},
		{"the customer", q("customers", 1), pay, "find the customer of try"},
		{"what the try was for", q("payment_try_invoices", 0), pay, "read what try"},
		{"the invoices", q("invoices", 2), pay, "find the invoices try"},
		{"the number", q("counters", 0), pay, "read the payment count"},
		{"the payment", testsupport.Fault{Op: testsupport.Create, Table: "payments"}, pay, "record the payment"},
		{"what it paid", testsupport.Fault{Op: testsupport.Create, Table: "payment_allocations"}, pay,
			"record what the payment paid"},
		{"the invoice", testsupport.Fault{Op: testsupport.Update, Table: "invoices"}, pay, "mark INV-2026-0358 paid"},
		{"the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, pay, "record payments.paid_online"},
		{"the receipt's link", testsupport.Fault{Op: testsupport.Create, Table: "document_links"}, pay,
			"make a link to receipt"},
		{"the receipt's email", testsupport.Fault{Op: testsupport.Create, Table: "emails"}, pay, "queue the receipt email"},
		{"what came of the try", testsupport.Fault{Op: testsupport.Update, Table: "payment_tries"}, pay,
			"keep what came of try"},
		{"reading back the payment", q("payments", 0), pay, "read back the payment"},
		{"a decline", testsupport.Fault{Op: testsupport.Update, Table: "payment_tries"}, declined, "keep what came of try"},
		{"card details it cannot use", testsupport.Fault{Op: testsupport.Update, Table: "payment_tries"}, unusable,
			"keep why try"},
		{"asking again: the try", q("payment_tries", 0), returned, "find the try"},
		{"asking again: landing it", q("payment_tries", 1), returned, "find try"},
		{"asking again: what it became", q("payments", 0), returned, "read back the payment"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Copperline Logistics", "USD")
			w.invoice(t, c, "INV-2026-0358", 146500, "2026-11-14")
			inv := w.invoice(t, c, "INV-2026-0359", 147500, "2026-11-14")
			w.record(t, emailed(check(c, inv, 1000)))
			svc := paying(t, w, stand())
			_, err := svc.PayOnline(t.Context(), audit.Contact(c), c, one("INV-2026-0359", cardApproves))
			_, waiting := w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction)
			before := w.snapshot(t)

			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(w, waiting.Reference)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			after := w.snapshot(t)
			if after.payments != before.payments || after.shares != before.shares || after.counts != before.counts ||
				after.activity != before.activity || after.emails != before.emails || after.links != before.links ||
				after.invoices != before.invoices {
				t.Error("a failed statement left something changed")
			}
			var settled []models.PaymentTry
			if err := w.db.Where("status NOT IN ?", []string{models.TryStarted, models.TryRequiresAction}).
				Find(&settled).Error; err != nil || len(settled) != 0 {
				t.Errorf("tries landed: %+v, %v", settled, err)
			}
		})
	}
}

// A failure or a call-off the provider gives no words for is said in
// BillCycle's own, and nothing was charged.
func TestAnswersWithoutWords(t *testing.T) {
	tests := []struct {
		status provider.Status
		try    string
		says   string
	}{
		{provider.Failed, models.TryFailed, "Your card was declined. Nothing was charged."},
		{provider.Canceled, models.TryCanceled, "The payment was called off. Nothing was charged."},
	}
	for _, tt := range tests {
		t.Run(string(tt.status), func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			svc := paying(t, w, online{name: devpay.Name, ready: true, answer: &provider.Result{ID: "pi_dev_mute", Status: tt.status}})
			_, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, both(cardPays, 0))
			e, try := w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentFailed)
			if e.Message != tt.says || try.Status != tt.try || try.ProviderPayment != "pi_dev_mute" {
				t.Errorf("refused %q, the try %+v", e.Message, try)
			}
		})
	}
}

// A try landed by another while its answer was read, the provider's event
// beside the customer's return, is landed once: the second finds it settled
// and answers what it became, a payment or a decline.
func TestLandingATryLandedMeanwhile(t *testing.T) {
	tests := []struct {
		name    string
		approve bool
	}{
		{"it went through", true},
		{"it was declined", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			prov := stand()
			svc := paying(t, w, prov)
			by := audit.Contact(harbor)
			_, err := svc.PayOnline(t.Context(), by, harbor, both(cardApproves, 0))
			e, try := w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction)
			if err := prov.Authenticate(t.Context(), e.Details["client_secret"].(string), tt.approve); err != nil {
				t.Fatal(err)
			}
			late := prov
			late.reading = func() {
				if _, err := svc.Returned(t.Context(), by, harbor, try.Reference); err == nil != tt.approve {
					t.Errorf("landed first: %v", err)
				}
			}
			out, err := paying(t, w, late).Returned(t.Context(), by, harbor, try.Reference)
			if tt.approve && (err != nil || out.Payment.Payment.Number != "PAY-2026-0001") {
				t.Errorf("landed second: %+v, %v", out, err)
			}
			if !tt.approve {
				w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentFailed)
			}
			var made int64
			if err := w.db.Model(&models.Payment{}).Count(&made).Error; err != nil || made != map[bool]int64{true: 1}[tt.approve] {
				t.Errorf("%d payments, %v", made, err)
			}
		})
	}
}

// What a settled try became that cannot be read is an error that says so,
// never the client's fault.
func TestReadingWhatATryBecameFails(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"the payment", testsupport.Fault{Op: testsupport.Query, Table: "payments"}, "find the payment try"},
		{"its customer", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, "find the payment's customer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			by := audit.Contact(harbor)
			svc := paying(t, w, stand())
			out, err := svc.PayOnline(t.Context(), by, harbor, both(cardPays, 0))
			if err != nil {
				t.Fatal(err)
			}
			testsupport.Fail(t, w.db, tt.fault)
			_, err = svc.Returned(t.Context(), by, harbor, out.Try.Reference)
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
			}
			if _, ok := apierr.As(err); ok {
				t.Errorf("the failure %v reads as the client's fault", err)
			}
		})
	}
}

// The provider is asked for what the try was for, under its reference, and
// told what to show staff it was for and where a bank's own approval page
// sends the customer back to: the page they paid on, an invoice's link's, or
// else the server's Pay page, told which payment to ask after; or nowhere
// when the server has no Pay page and the payment was made there, and the
// provider then opens every approval over the page.
func TestWhatTheProviderIsAsked(t *testing.T) {
	const link = "https://billing.example/i/0406-7Hq2"
	tests := []struct {
		name     string
		page     bool
		from     string
		invoices []string
		says     string
	}{
		{"both invoices, back to the Pay page", true, "", []string{"INV-2026-0406", "INV-2026-0435"},
			"Invoices INV-2026-0406, INV-2026-0435"},
		{"one invoice, with no Pay page", false, "", []string{"INV-2026-0435"}, "Invoice INV-2026-0435"},
		{"one invoice by its link, back to the link", true, link, []string{"INV-2026-0435"}, "Invoice INV-2026-0435"},
		{"by its link with no Pay page", false, link, []string{"INV-2026-0435"}, "Invoice INV-2026-0435"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			var asked []provider.Request
			prov := stand()
			prov.asked = &asked
			svc := paying(t, w, prov)
			if !tt.page {
				svc = payments.New(w.db, w.rules, w.counts, w.receipts, payments.Options{Cards: prov},
					testsupport.Logger())
			}
			in := both(cardPays, 0)
			in.Invoices, in.ReturnTo = tt.invoices, tt.from
			out, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, in)
			if err != nil {
				t.Fatal(err)
			}
			back := ""
			switch {
			case tt.from != "":
				back = tt.from + "?paying=" + out.Try.Reference
			case tt.page:
				back = payPage + "?paying=" + out.Try.Reference
			}
			want := provider.Request{
				Reference: out.Try.Reference, Amount: out.Try.Gross(), Currency: "USD", Description: tt.says,
				Method: provider.MethodCard, ConfirmationToken: card(cardPays), ReturnURL: back,
			}
			if len(asked) != 1 || !reflect.DeepEqual(asked[0], want) {
				t.Fatalf("asked %+v, want %+v", asked, want)
			}
		})
	}
}

// The page after paying shows a payment the customer made online: what it
// paid, the sooner due first, and the emails its receipt went in. One staff
// recorded, another customer's and a number nobody has are not found alike.
func TestThePageAfterPaying(t *testing.T) {
	w := newWorld(t)
	harbor, sooner, later := harborOwes(t, w)
	svc := paying(t, w, stand())
	out, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, both(cardPays, 0))
	if err != nil {
		t.Fatal(err)
	}
	number := out.Payment.Payment.Number
	f, err := svc.PortalPayment(t.Context(), harbor, " "+number+" ")
	if err != nil {
		t.Fatal(err)
	}
	if f.Payment.ID != out.Payment.Payment.ID || len(f.Paid) != 2 || f.Paid[0].Invoice.ID != sooner.ID ||
		f.Paid[1].Invoice.ID != later.ID || len(f.Emails) != 1 || f.Emails[0].ToAddress != harbor.Email {
		t.Fatalf("found %+v", f)
	}

	kestrel := w.customer(t, "Kestrel Law", "USD")
	w.invoice(t, kestrel, "INV-2026-0500", 10000, "2026-12-20")
	theirs, err := svc.PayOnline(t.Context(), audit.Contact(kestrel), kestrel, payments.OnlineChoice{
		Choice: payments.Choice{Invoices: []string{"INV-2026-0500"}, Method: models.MethodCard}, Token: card(cardPays),
	})
	if err != nil {
		t.Fatal(err)
	}
	byHand := w.record(t, check(harbor, w.invoice(t, harbor, "INV-2026-0450", 5000, "2027-01-10"), 5000))
	for _, n := range []string{theirs.Payment.Payment.Number, byHand.Payment.Number, "PAY-1999-0001"} {
		t.Run(n, func(t *testing.T) {
			_, err := svc.PortalPayment(t.Context(), harbor, n)
			if e, ok := apierr.As(err); !ok || e.Status != http.StatusNotFound || e.Message != "There is no payment "+n+"." {
				t.Errorf("got %v, want not found", err)
			}
		})
	}
}

// Whose account paid, where the provider names one, is kept on the try as
// soon as the provider says, and on the payment it becomes, with what moved
// the money; and on the event that told of it, which lists it. A card's
// payment keeps its charge, and names no account.
func TestWhoseAccountPaid(t *testing.T) {
	const payer, charge = "office@harborpine.example", "CAP-7KX40912TB3385519"
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	prov := stand()
	sent := catching(prov)
	by := audit.Contact(harbor)
	_, err := paying(t, w, prov).PayOnline(t.Context(), by, harbor, both(cardApproves, 0))
	e, waiting := w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction)
	if err := prov.Provider.Authenticate(t.Context(), e.Details["client_secret"].(string), true); err != nil {
		t.Fatal(err)
	}

	// Approved, the provider names the account and the capture.
	back := prov
	back.read = &provider.Result{
		ID: waiting.ProviderPayment, Status: provider.Succeeded, Amount: waiting.Gross(), Currency: "USD",
		Reference: waiting.Reference, PayerEmail: payer, ChargeID: charge,
	}
	svc := paying(t, w, back)
	out, err := svc.Returned(t.Context(), by, harbor, waiting.Reference)
	if err != nil || out.Payment == nil {
		t.Fatalf("Returned = %+v, %v", out, err)
	}
	try, _ := w.tryOf(t, waiting.Reference)
	if p := out.Payment.Payment; p.PayerEmail != payer || p.ProviderCharge != charge || try.PayerEmail != payer {
		t.Errorf("paid %+v by try %+v, want both from %s, the payment by %s", p, try, payer, charge)
	}
	for _, ev := range sent.of(t, prov, "payment_intent.succeeded") {
		if err := svc.Receive(t.Context(), devpay.Name, ev.header, bytes.NewReader(ev.body)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.ApplyEvents(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := w.events(t); len(got) != 1 || got[0].PayerEmail != payer {
		t.Errorf("events %+v, want the approved payment's, naming %s", got, payer)
	}

	w.invoice(t, harbor, "INV-2026-0440", 9900, "2027-01-20")
	card := payByCard(t, paying(t, w, prov), harbor, "INV-2026-0440")
	if !strings.HasPrefix(card.ProviderCharge, "ch_") || card.PayerEmail != "" {
		t.Errorf("paid by card %+v, want its charge and no account", card)
	}
}
