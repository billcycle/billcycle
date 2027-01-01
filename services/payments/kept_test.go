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
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// fee is a provider's fee of n minor units, as a result says it.
func fee(n int64) *int64 { return &n }

// keptIs fails t unless payment p keeps what the provider kept as want says,
// in currency: none at all for nil.
func keptIs(t *testing.T, p models.Payment, want *int64, currency string) {
	t.Helper()
	switch {
	case want == nil && p.ProviderFee != nil:
		t.Errorf("%s keeps %d %s of the provider's, want none", p.Number, *p.ProviderFee, p.ProviderFeeCurrency)
	case want != nil && (p.ProviderFee == nil || *p.ProviderFee != *want):
		t.Errorf("%s keeps %v of the provider's, want %d", p.Number, p.ProviderFee, *want)
	case p.ProviderFeeCurrency != currency:
		t.Errorf("%s keeps the provider's fee in %q, want %q", p.Number, p.ProviderFeeCurrency, currency)
	}
}

// What the provider kept of a payment is kept with it as the provider says
// it as the payment lands, in the currency it kept it in, which is never
// converted: the payment's, another, or the payment's when the provider
// names none. A provider that says nothing of it leaves the payment with
// none, as the development stand-in for cards does, and one that kept
// nothing says so.
func TestWhatTheProviderKept(t *testing.T) {
	tests := []struct {
		name     string
		fee      *int64
		currency string
		want     *int64
		in       string
	}{
		{"in the payment's currency", fee(2868), "usd", fee(2868), "USD"},
		{"in another currency", fee(2650), "eur", fee(2650), "EUR"},
		{"said without its currency", fee(2868), "", fee(2868), "USD"},
		{"nothing kept", fee(0), "usd", fee(0), "USD"},
		{"not said", nil, "", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			prov := stand()
			by := audit.Contact(harbor)
			_, err := paying(t, w, prov).PayOnline(t.Context(), by, harbor, both(cardApproves, 0))
			_, waiting := w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction)
			back := prov
			back.read = &provider.Result{
				ID: waiting.ProviderPayment, Status: provider.Succeeded, Amount: waiting.Gross(), Currency: "usd",
				Reference: waiting.Reference, ProviderFee: tt.fee, ProviderFeeCurrency: tt.currency,
			}
			out, err := paying(t, w, back).Returned(t.Context(), by, harbor, waiting.Reference)
			if err != nil || out.Payment == nil {
				t.Fatalf("Returned = %+v, %v", out, err)
			}
			keptIs(t, out.Payment.Payment, tt.want, tt.in)
			keptIs(t, w.payment(t, out.Payment.Payment.ID), tt.want, tt.in)
		})
	}
}

// What the provider says it kept of a payment made already, in an event that
// came after the money moved, is kept then; a later word of another fee
// changes nothing, as the provider's fee is what it was when the money moved.
func TestWhatTheProviderKeptSaidLater(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	prov := stand()
	out, err := paying(t, w, prov).PayOnline(t.Context(), audit.Contact(harbor), harbor, both(cardPays, 0))
	if err != nil || out.Payment == nil {
		t.Fatalf("PayOnline = %+v, %v", out, err)
	}
	p := out.Payment.Payment
	keptIs(t, p, nil, "")

	said := provider.Result{
		ID: p.ProviderPayment, Status: provider.Succeeded, Amount: p.Gross(), Currency: "usd",
		Reference: out.Try.Reference, ProviderFee: fee(2868), ProviderFeeCurrency: "usd",
	}
	back := prov
	back.read = &said
	w.clock = w.clock.Add(time.Hour)
	tell(t, w, back, provider.Event{
		ID: "evt_fee", Type: "payment_intent.succeeded", Kind: provider.EventPayment, PaymentID: p.ProviderPayment,
	})
	apply(t, paying(t, w, back), 1)
	got := w.payment(t, p.ID)
	keptIs(t, got, fee(2868), "USD")
	if !got.UpdatedAt.Equal(w.clock) || got.Status != models.PaymentSucceeded || got.Fee != p.Fee {
		t.Errorf("the payment is %+v", got)
	}

	other := said
	other.ProviderFee, other.ProviderFeeCurrency = fee(9999), "cad"
	back.read = &other
	tell(t, w, back, provider.Event{
		ID: "evt_fee_again", Type: "payment_intent.succeeded", Kind: provider.EventPayment, PaymentID: p.ProviderPayment,
	})
	apply(t, paying(t, w, back), 1)
	keptIs(t, w.payment(t, p.ID), fee(2868), "USD")
}

// eventCalled is the event kept with the provider's ID id.
func (w *world) eventCalled(t *testing.T, id string) models.PaymentEvent {
	t.Helper()
	var e models.PaymentEvent
	if err := w.db.Where("event_id = ?", id).Take(&e).Error; err != nil {
		t.Fatalf("no event %s kept: %v", id, err)
	}
	return e
}

// Stripe attaches a card payment's fee a few seconds after the charge, once
// the payment has been answered, and says so by changing the charge. A
// payment held without its fee is read back for it then, and keeps it; one
// held with its fee is left alone, without asking the provider; one whose
// try has yet to land lands with it; and a charge of a payment BillCycle
// never asked for, or of no payment at all, is ignored.
func TestAChargeChangedSaysWhatTheProviderKept(t *testing.T) {
	changed := func(id, payment string) provider.Event {
		return provider.Event{
			ID: id, Type: "charge.updated", Kind: provider.EventChargeChanged, ChargeID: "ch_" + id, PaymentID: payment,
		}
	}
	t.Run("held", func(t *testing.T) {
		w := newWorld(t)
		harbor, _, _ := harborOwes(t, w)
		prov := stand()
		out, err := paying(t, w, prov).PayOnline(t.Context(), audit.Contact(harbor), harbor, both(cardPays, 0))
		if err != nil || out.Payment == nil {
			t.Fatalf("PayOnline = %+v, %v", out, err)
		}
		p := out.Payment.Payment
		back := prov
		reads := 0
		back.reading = func() { reads++ }
		back.read = &provider.Result{
			ID: p.ProviderPayment, Status: provider.Succeeded, Amount: p.Gross(), Currency: "usd",
			Reference: out.Try.Reference, ProviderFee: fee(2868), ProviderFeeCurrency: "usd",
		}
		w.clock = w.clock.Add(3 * time.Second)
		tell(t, w, back, changed("evt_fee", p.ProviderPayment))
		apply(t, paying(t, w, back), 1)
		got := w.payment(t, p.ID)
		keptIs(t, got, fee(2868), "USD")
		if e := w.eventCalled(t, "evt_fee"); reads != 1 || e.Status != models.EventProcessed || e.PaymentID == nil ||
			*e.PaymentID != p.ID || !got.UpdatedAt.Equal(w.clock) || got.Status != models.PaymentSucceeded {
			t.Errorf("after %d reads the event is %+v, the payment %+v", reads, e, got)
		}

		// Changed again, for whatever reason: the fee is known already.
		tell(t, w, back, changed("evt_again", p.ProviderPayment))
		apply(t, paying(t, w, back), 1)
		if e := w.eventCalled(t, "evt_again"); reads != 1 || e.Status != models.EventProcessed {
			t.Errorf("after %d reads the event is %+v", reads, e)
		}
		keptIs(t, w.payment(t, p.ID), fee(2868), "USD")
	})

	t.Run("landing", func(t *testing.T) {
		w := newWorld(t)
		harbor, _, _ := harborOwes(t, w)
		prov := stand()
		_, err := paying(t, w, prov).PayOnline(t.Context(), audit.Contact(harbor), harbor, both(cardApproves, 0))
		_, waiting := w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction)
		back := prov
		back.read = &provider.Result{
			ID: waiting.ProviderPayment, Status: provider.Succeeded, Amount: waiting.Gross(), Currency: "usd",
			Reference: waiting.Reference, ProviderFee: fee(2868), ProviderFeeCurrency: "usd",
		}
		tell(t, w, back, changed("evt_fee", waiting.ProviderPayment))
		apply(t, paying(t, w, back), 1)
		made := w.made(t)
		if len(made) != 1 || made[0].Status != models.PaymentSucceeded {
			t.Fatalf("made %+v", made)
		}
		keptIs(t, made[0], fee(2868), "USD")
		if e := w.eventCalled(t, "evt_fee"); e.Status != models.EventProcessed {
			t.Errorf("the event is %+v", e)
		}
	})

	t.Run("not BillCycle's", func(t *testing.T) {
		w := newWorld(t)
		prov := stand()
		reads := 0
		prov.reading = func() { reads++ }
		prov.read = &provider.Result{ID: "pi_elsewhere", Status: provider.Succeeded, Amount: 5000, Currency: "usd"}
		tell(t, w, prov, changed("evt_elsewhere", "pi_elsewhere"))
		tell(t, w, prov, changed("evt_no_payment", ""))
		apply(t, paying(t, w, prov), 2)
		for _, id := range []string{"evt_elsewhere", "evt_no_payment"} {
			if e := w.eventCalled(t, id); e.Status != models.EventIgnored || e.PaymentID != nil {
				t.Errorf("%s is %+v", id, e)
			}
		}
		if reads != 1 || len(w.made(t)) != 0 {
			t.Errorf("read %d times, making %+v", reads, w.made(t))
		}
	})

	// A payment read back while the provider is out of reach is tried again
	// later, as any event is.
	t.Run("out of reach", func(t *testing.T) {
		w := newWorld(t)
		harbor, _, _ := harborOwes(t, w)
		prov := stand()
		_, err := paying(t, w, prov).PayOnline(t.Context(), audit.Contact(harbor), harbor, both(cardApproves, 0))
		_, waiting := w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction)
		down := prov
		down.readErr = fmt.Errorf("dial tcp: %w", provider.ErrUnavailable)
		tell(t, w, down, changed("evt_fee", waiting.ProviderPayment))
		apply(t, paying(t, w, down), 1)
		if e := w.eventCalled(t, "evt_fee"); e.Status != models.EventPending ||
			e.LastError != "The payment provider could not be reached." || len(w.made(t)) != 0 {
			t.Errorf("the event is %s: %q", e.Status, e.LastError)
		}
	})

	// Whether the payment's fee is known is asked of the database, and the
	// event is tried again when it does not answer.
	t.Run("failing", func(t *testing.T) {
		w := newWorld(t)
		harbor, _, _ := harborOwes(t, w)
		prov := stand()
		_, err := paying(t, w, prov).PayOnline(t.Context(), audit.Contact(harbor), harbor, both(cardApproves, 0))
		_, waiting := w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction)
		tell(t, w, prov, changed("evt_fee", waiting.ProviderPayment))
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "payments"})
		apply(t, paying(t, w, prov), 1)
		if e := w.eventCalled(t, "evt_fee"); e.Status != models.EventPending ||
			!strings.Contains(e.LastError, "find the payment of charge ch_evt_fee") {
			t.Errorf("the event is %s: %q", e.Status, e.LastError)
		}
	})
}

// A bank payment the provider works its fee out for only once the bank has
// answered keeps none while it clears, and keeps it as it clears.
func TestWhatTheProviderKeptOfABankPayment(t *testing.T) {
	w := newWorld(t)
	harbor, sooner, _ := harborOwes(t, w)
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	_, res := w.started(t, prov, box, svc, harbor, 233730, sooner)
	made := w.made(t)
	if len(made) != 1 || made[0].Status != models.PaymentPending {
		t.Fatalf("made %+v", made)
	}
	keptIs(t, made[0], nil, "")

	cleared := res
	cleared.Status, cleared.ProviderFee, cleared.ProviderFeeCurrency = provider.Succeeded, fee(500), "usd"
	back := prov
	back.read = &cleared
	tell(t, w, back, provider.Event{
		ID: "evt_cleared", Type: "payment_intent.succeeded", Kind: provider.EventPayment, PaymentID: res.ID,
	})
	apply(t, paying(t, w, back), 1)
	got := w.payment(t, made[0].ID)
	if got.Status != models.PaymentSucceeded || got.ClearedOn == "" {
		t.Errorf("the payment is %+v, want it cleared", got)
	}
	keptIs(t, got, fee(500), "USD")
}

// Keeping what the provider kept of a payment made already fails as the
// database does, and leaves the payment as it was: the event that said it
// is tried again.
func TestKeepingWhatTheProviderKeptFails(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	prov := stand()
	out, err := paying(t, w, prov).PayOnline(t.Context(), audit.Contact(harbor), harbor, both(cardPays, 0))
	if err != nil || out.Payment == nil {
		t.Fatalf("PayOnline = %+v, %v", out, err)
	}
	p := out.Payment.Payment
	back := prov
	back.read = &provider.Result{
		ID: p.ProviderPayment, Status: provider.Succeeded, Amount: p.Gross(), Currency: "usd",
		Reference: out.Try.Reference, ProviderFee: fee(2868), ProviderFeeCurrency: "usd",
	}
	tell(t, w, back, provider.Event{
		ID: "evt_fee", Type: "payment_intent.succeeded", Kind: provider.EventPayment, PaymentID: p.ProviderPayment,
	})
	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Update, Table: "payments"})
	apply(t, paying(t, w, back), 1)
	e := w.eventOf(t, "payment_intent.succeeded")
	if e.Status != models.EventPending || !strings.Contains(e.LastError, "keep what the provider kept") {
		t.Errorf("the event is %s: %q", e.Status, e.LastError)
	}
	keptIs(t, w.payment(t, p.ID), nil, "")
}

// inProduction is a payment service over w taking cards through a provider
// named stripe and PayPal through one named paypal, as a server in
// production does.
func inProduction(w *world) *payments.Service {
	cards, pal := stand(), stand()
	cards.name, pal.name = "stripe", "paypal"
	return payments.New(w.db, w.rules, w.counts, w.receipts, payments.Options{
		Cards: cards, PayPal: pal, Now: func() time.Time { return w.clock },
	}, testsupport.Logger())
}

// feesWorld is a world whose payment service is inProduction's, with this
// year's payments online to add up: by card and with PayPal, in dollars and
// in euros, one part refunded since, a bank payment cleared and one still
// clearing, one through a provider the server no longer has, last year's,
// one that failed, and a check; and a card payment imported from another
// BillCycle, through no provider here, with the fee on top it carried and
// what its provider kept of it.
func feesWorld(t *testing.T) *payments.Service {
	t.Helper()
	w := newWorld(t)
	svc := inProduction(w)
	dollars := w.customer(t, "Blue Heron Inn", "USD")
	euros := w.customer(t, "Harbor Euro", "EUR")
	paid := func(c models.Customer, number string, amount int64, set map[string]any) {
		t.Helper()
		inv := w.invoice(t, c, number, amount, "2026-12-31")
		f := w.record(t, check(c, inv, amount))
		// Recorded by hand, then made what paying online would have made
		// of it, which is all the figures read.
		if err := w.db.Model(&models.Payment{}).Where("id = ?", f.Payment.ID).Updates(set).Error; err != nil {
			t.Fatal(err)
		}
	}
	card := func(provider string, fee, kept int64, currency string) map[string]any {
		return map[string]any{
			"method": models.MethodCard, "reference": "", "provider": provider, "fee": fee,
			"provider_fee": kept, "provider_fee_currency": currency,
		}
	}
	with := func(set map[string]any, more map[string]any) map[string]any {
		for k, v := range more {
			set[k] = v
		}
		return set
	}
	paid(dollars, "INV-2026-0401", 95000, card("stripe", 2850, 2868, "USD"))
	paid(dollars, "INV-2026-0402", 26000, with(card("paypal", 910, 988, "USD"), map[string]any{
		"method": models.MethodPayPal,
	}))
	// Stripe pays a business in the United States out in dollars, and
	// says its fee of a payment in euros in them.
	paid(euros, "INV-2026-0403", 20000, with(card("stripe", 600, 650, "USD"), map[string]any{
		"status": models.PaymentPartRefunded, "received_on": "2026-11-02",
	}))
	paid(dollars, "INV-2026-0404", 65000, with(card("stripe", 0, 500, "USD"), map[string]any{
		"method": models.MethodBankAccount, "received_on": "2026-12-01", "cleared_on": "2026-12-05",
	}))
	paid(dollars, "INV-2026-0405", 40000, map[string]any{
		"method": models.MethodBankAccount, "reference": "", "provider": "stripe", "status": models.PaymentPending,
		"received_on": "2026-12-07",
	})
	paid(dollars, "INV-2026-0406", 1000, with(card("dev_paypal", 35, 49, "USD"), map[string]any{
		"method": models.MethodPayPal,
	}))
	// What a provider kept of nothing names no currency.
	paid(euros, "INV-2026-0407", 5000, card("stripe", 0, 0, "EUR"))
	paid(dollars, "INV-2025-0408", 10000, with(card("stripe", 300, 320, "USD"), map[string]any{
		"received_on": "2025-12-30",
	}))
	paid(dollars, "INV-2026-0409", 10000, with(card("stripe", 300, 320, "USD"), map[string]any{
		"status": models.PaymentFailed,
	}))
	paid(dollars, "INV-2026-0410", 7500, map[string]any{})
	paid(dollars, "INV-2026-0411", 30000, card("", 900, 1170, "USD"))
	return svc
}

// The figures add up this year's processing fees by the method each was paid
// with, card then PayPal, in each currency the payments were in, and what
// each provider kept, in the currency it kept it in: the server's own
// providers first, there even at nothing, then any other, by name. A payment
// part refunded since counts, as the provider kept its fee; a bank payment
// counts once it has cleared; one still clearing, last year's, one that
// failed and one imported, which came through no provider here, do not. A
// customer's are theirs alone, in their own currency first.
func TestFeesAndWhatTheProvidersKept(t *testing.T) {
	svc := feesWorld(t)
	usd := func(n int64) payments.Sum { return payments.Sum{Currency: "USD", Amount: n} }
	eur := func(n int64) payments.Sum { return payments.Sum{Currency: "EUR", Amount: n} }
	tests := []struct {
		customer string
		fees     []payments.Sum
		feesBy   []payments.MethodSums
		kept     []payments.Sum
		keptBy   []payments.ProviderSums
	}{
		{"",
			[]payments.Sum{usd(2850 + 910 + 35), eur(600)},
			[]payments.MethodSums{
				{Method: models.MethodCard, Sums: []payments.Sum{usd(2850), eur(600)}},
				{Method: models.MethodPayPal, Sums: []payments.Sum{usd(910 + 35)}},
			},
			[]payments.Sum{usd(2868 + 988 + 650 + 500 + 49)},
			[]payments.ProviderSums{
				{Provider: "stripe", Sums: []payments.Sum{usd(2868 + 650 + 500)}},
				{Provider: "paypal", Sums: []payments.Sum{usd(988)}},
				{Provider: "dev_paypal", Sums: []payments.Sum{usd(49)}},
			}},
		{"harbor-euro",
			[]payments.Sum{eur(600)},
			[]payments.MethodSums{
				{Method: models.MethodCard, Sums: []payments.Sum{eur(600)}},
				{Method: models.MethodPayPal, Sums: []payments.Sum{eur(0)}},
			},
			[]payments.Sum{eur(0), usd(650)},
			[]payments.ProviderSums{
				{Provider: "stripe", Sums: []payments.Sum{eur(0), usd(650)}},
				{Provider: "paypal", Sums: []payments.Sum{eur(0)}},
			}},
	}
	for _, tt := range tests {
		t.Run("of "+tt.customer, func(t *testing.T) {
			got, err := svc.Figures(t.Context(), tt.customer)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Fees, tt.fees) || !slices.EqualFunc(got.FeesBy, tt.feesBy, sameMethodSums) {
				t.Errorf("fees %v, by method %v; want %v, %v", got.Fees, got.FeesBy, tt.fees, tt.feesBy)
			}
			if !slices.Equal(got.Kept, tt.kept) || !slices.EqualFunc(got.KeptBy, tt.keptBy, sameProviderSums) {
				t.Errorf("kept %v, by provider %v; want %v, %v", got.Kept, got.KeptBy, tt.kept, tt.keptBy)
			}
		})
	}

	// With nothing paid, nothing was collected or kept, in the business's
	// currency, by each method and each of the server's providers.
	got, err := inProduction(newWorld(t)).Figures(t.Context(), "")
	if err != nil || !slices.Equal(got.Fees, []payments.Sum{usd(0)}) || !slices.Equal(got.Kept, []payments.Sum{usd(0)}) ||
		!slices.EqualFunc(got.FeesBy, []payments.MethodSums{
			{Method: models.MethodCard, Sums: []payments.Sum{usd(0)}},
			{Method: models.MethodPayPal, Sums: []payments.Sum{usd(0)}},
		}, sameMethodSums) ||
		!slices.EqualFunc(got.KeptBy, []payments.ProviderSums{
			{Provider: "stripe", Sums: []payments.Sum{usd(0)}},
			{Provider: "paypal", Sums: []payments.Sum{usd(0)}},
		}, sameProviderSums) {
		t.Errorf("with nothing paid, figures = %+v, %v", got, err)
	}
}

func sameMethodSums(a, b payments.MethodSums) bool {
	return a.Method == b.Method && slices.Equal(a.Sums, b.Sums)
}

func sameProviderSums(a, b payments.ProviderSums) bool {
	return a.Provider == b.Provider && slices.Equal(a.Sums, b.Sums)
}
