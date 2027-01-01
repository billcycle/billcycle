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
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// The fee is a whole number of cents, never a fraction off from what the
// customer was told: the percent's hundredths, a half going up, then the
// fixed part.
func TestCardFee(t *testing.T) {
	on := func(percent float64, fixed int) settings.Payments {
		return settings.Payments{CardFee: true, CardFeePercent: percent, CardFeeFixed: fixed}
	}
	tests := []struct {
		name   string
		p      settings.Payments
		amount int64
		want   int64
	}{
		{"off, whatever its percent", settings.Payments{CardFeePercent: 3, CardFeeFixed: 30}, 429480, 0},
		{"3% of the drawing's two invoices", on(3, 0), 429480, 12884},
		{"a percent and a fixed part", on(2.9, 30), 10000, 320},
		{"a half goes up", on(3, 0), 50, 2},
		{"less than a half goes down", on(2.5, 0), 10, 0},
		{"a fixed part alone", on(0, 50), 10000, 50},
		{"a percent a float cannot hold exactly", on(2.95, 0), 100000, 2950},
		{"nothing paid costs nothing", on(3, 30), 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := payments.CardFee(tt.p, tt.amount); got != tt.want {
				t.Errorf("CardFee = %d, want %d", got, tt.want)
			}
		})
	}
}

// The fee's terms are kept as tax rates are, the percent in thousandths of
// one, with its fixed part; a fee that is off has none, whatever its percent.
func TestFeeTerms(t *testing.T) {
	tests := []struct {
		name  string
		p     settings.Payments
		rate  int
		fixed int64
	}{
		{"off", settings.Payments{CardFeePercent: 3, CardFeeFixed: 30}, 0, 0},
		{"a percent", settings.Payments{CardFee: true, CardFeePercent: 3}, 3000, 0},
		{"a percent with places and a fixed part", settings.Payments{CardFee: true, CardFeePercent: 2.9, CardFeeFixed: 30}, 2900, 30},
		{"a percent a float cannot hold exactly", settings.Payments{CardFee: true, CardFeePercent: 2.95}, 2950, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if rate, fixed := payments.FeeTerms(tt.p); rate != tt.rate || fixed != tt.fixed {
				t.Errorf("FeeTerms = %d, %d, want %d, %d", rate, fixed, tt.rate, tt.fixed)
			}
		})
	}
}

// A way to pay costs the fee Settings › Payments sets for it, on its terms: a
// card the card fee, a PayPal account PayPal's, and a bank account, or any
// way without a fee of its own, nothing, whatever the others' fees are.
func TestFeeFor(t *testing.T) {
	on := settings.Payments{CardFee: true, CardFeePercent: 2.9, CardFeeFixed: 30}
	both := settings.Payments{
		CardFee: true, CardFeePercent: 2.9, CardFeeFixed: 30, PayPalFee: true, PayPalFeePercent: 3.49, PayPalFeeFixed: 49,
	}
	tests := []struct {
		name   string
		p      settings.Payments
		method string
		fee    int64
		rate   int
		fixed  int64
	}{
		{"a card", on, models.MethodCard, 320, 2900, 30},
		{"a card, the fee off", settings.Payments{CardFeePercent: 2.9, CardFeeFixed: 30}, models.MethodCard, 0, 0, 0},
		{"a bank account", on, models.MethodBankAccount, 0, 0, 0},
		{"a PayPal account, its fee off", on, models.MethodPayPal, 0, 0, 0},
		{"a PayPal account", both, models.MethodPayPal, 398, 3490, 49},
		{"a card, beside PayPal's fee", both, models.MethodCard, 320, 2900, 30},
		{"a bank account, beside both", both, models.MethodBankAccount, 0, 0, 0},
		{"a way paid by hand", on, models.MethodCheck, 0, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := payments.FeeFor(tt.p, tt.method, 10000); got != tt.fee {
				t.Errorf("FeeFor = %d, want %d", got, tt.fee)
			}
			if rate, fixed := payments.FeeTermsFor(tt.p, tt.method); rate != tt.rate || fixed != tt.fixed {
				t.Errorf("FeeTermsFor = %d, %d, want %d, %d", rate, fixed, tt.rate, tt.fixed)
			}
		})
	}
}

// online is a payment provider as paying online sees it: the development
// stand-in, which takes and declines cards as Stripe's test cards are taken
// and declined, under the name and readiness a test gives it, and failing
// where a test says.
type online struct {
	*devpay.Provider
	name, key string
	ready     bool
	// payErr and readErr are what asking for a payment and reading one back
	// fail with, where a test says; answer and read are what they answer in
	// place of the stand-in.
	payErr, readErr error
	answer, read    *provider.Result
	// reading is done as a payment is read back, before it is answered: what
	// happens meanwhile.
	reading func()
	// asked, when a test gives one, keeps what the provider was asked to
	// pay.
	asked *[]provider.Request
	// cancelErr is what giving a payment up fails with, where a test says,
	// and canceling is done as one is, before it is answered.
	cancelErr error
	canceling func()
	// refundErr is what asking for a refund fails with, where a test says,
	// and refund what it answers in place of the stand-in; backs, when a
	// test gives one, keeps what the provider was asked to give back.
	// refunding is done as a refund is asked for, before it is answered:
	// what happens meanwhile.
	refundErr error
	refund    *provider.Refund
	backs     *[]provider.RefundRequest
	refunding func()
	// verify and parse check and read an event in place of the stand-in,
	// where a test says: an event the stand-in would never sign.
	verify func(header http.Header, body []byte) error
	parse  func(body []byte) (provider.Event, error)
	// events lists the provider's events in place of the stand-in, where a
	// test says.
	events func(since, until time.Time) ([][]byte, error)
	// dashboard is where the provider's dashboard shows what kind and id
	// name, which the stand-in has none of, where a test says.
	dashboard func(kind, id string) string
	// saveErr, setupErr and removeErr are what saving a card or a bank
	// account, reading one being saved back, and taking a saved one off its
	// customer fail with, where a test says, and saved what saving one
	// answers in place of the stand-in; setups, when a test gives one, keeps
	// what the provider was asked to save.
	saveErr, setupErr, removeErr error
	saved                        *provider.Setup
	setups                       *[]provider.SetupRequest
	// customerErr is what saving the customer c fails with, where a test
	// says: nil goes on to the stand-in.
	customerErr func(c provider.Customer) error
	// cardErr is what reading a saved card back fails with, where a test
	// says. cardRead is done as a saved card is read back, and removing as a
	// saved method is taken off its customer, before either is: what happens
	// meanwhile.
	cardErr            error
	cardRead, removing func()
	// chargeAs is what a charge read back answers, from what the stand-in
	// says of it, where a test says: a dispute the stand-in never makes.
	// chargeReading is done as a charge is read back, before it is
	// answered: what happens meanwhile.
	chargeAs      func(provider.Charge) provider.Charge
	chargeReading func()
}

func (o online) Name() string           { return o.name }
func (o online) Ready() bool            { return o.ready }
func (o online) PublishableKey() string { return o.key }

func (o online) Pay(ctx context.Context, req provider.Request) (provider.Result, error) {
	if o.asked != nil {
		*o.asked = append(*o.asked, req)
	}
	switch {
	case o.payErr != nil:
		return provider.Result{}, o.payErr
	case o.answer != nil:
		return *o.answer, nil
	}
	return o.Provider.Pay(ctx, req)
}

func (o online) Payment(ctx context.Context, id string) (provider.Result, error) {
	if o.reading != nil {
		o.reading()
	}
	switch {
	case o.readErr != nil:
		return provider.Result{}, o.readErr
	case o.read != nil:
		return *o.read, nil
	}
	return o.Provider.Payment(ctx, id)
}

// Complete reads the payment back, as Stripe's adapter does, through what a
// test says of reading one.
func (o online) Complete(ctx context.Context, id string) (provider.Result, error) {
	return o.Payment(ctx, id)
}

func (o online) CancelPayment(ctx context.Context, id string) error {
	if o.canceling != nil {
		o.canceling()
	}
	if o.cancelErr != nil {
		return o.cancelErr
	}
	return o.Provider.CancelPayment(ctx, id)
}

func (o online) Refund(ctx context.Context, req provider.RefundRequest) (provider.Refund, error) {
	if o.backs != nil {
		*o.backs = append(*o.backs, req)
	}
	if o.refunding != nil {
		o.refunding()
	}
	switch {
	case o.refundErr != nil:
		return provider.Refund{}, o.refundErr
	case o.refund != nil:
		return *o.refund, nil
	}
	return o.Provider.Refund(ctx, req)
}

func (o online) VerifyWebhook(ctx context.Context, header http.Header, body []byte) error {
	if o.verify != nil {
		return o.verify(header, body)
	}
	return o.Provider.VerifyWebhook(ctx, header, body)
}

func (o online) ParseEvent(body []byte) (provider.Event, error) {
	if o.parse != nil {
		return o.parse(body)
	}
	return o.Provider.ParseEvent(body)
}

func (o online) Events(ctx context.Context, since, until time.Time) ([][]byte, error) {
	if o.events != nil {
		return o.events(since, until)
	}
	return o.Provider.Events(ctx, since, until)
}

func (o online) DashboardURL(kind, id string) string {
	if o.dashboard != nil {
		return o.dashboard(kind, id)
	}
	return o.Provider.DashboardURL(kind, id)
}

func (o online) SaveCustomer(ctx context.Context, c provider.Customer) (string, error) {
	if o.customerErr != nil {
		if err := o.customerErr(c); err != nil {
			return "", err
		}
	}
	return o.Provider.SaveCustomer(ctx, c)
}

func (o online) SaveMethod(ctx context.Context, req provider.SetupRequest) (provider.Setup, error) {
	if o.setups != nil {
		*o.setups = append(*o.setups, req)
	}
	switch {
	case o.saveErr != nil:
		return provider.Setup{}, o.saveErr
	case o.saved != nil:
		return *o.saved, nil
	}
	return o.Provider.SaveMethod(ctx, req)
}

func (o online) Setup(ctx context.Context, id string) (provider.Setup, error) {
	if o.setupErr != nil {
		return provider.Setup{}, o.setupErr
	}
	return o.Provider.Setup(ctx, id)
}

// CompleteSetup reads the saving back, as Stripe's adapter does, through what
// a test says of reading one.
func (o online) CompleteSetup(ctx context.Context, id string) (provider.Setup, error) {
	return o.Setup(ctx, id)
}

func (o online) RemoveMethod(ctx context.Context, id string) error {
	if o.removing != nil {
		o.removing()
	}
	if o.removeErr != nil {
		return o.removeErr
	}
	return o.Provider.RemoveMethod(ctx, id)
}

func (o online) Card(ctx context.Context, id string) (provider.Card, error) {
	if o.cardRead != nil {
		o.cardRead()
	}
	if o.cardErr != nil {
		return provider.Card{}, o.cardErr
	}
	return o.Provider.Card(ctx, id)
}

func (o online) Charge(ctx context.Context, id string) (provider.Charge, error) {
	ch, err := o.Provider.Charge(ctx, id)
	if o.chargeReading != nil {
		o.chargeReading()
	}
	if err != nil || o.chargeAs == nil {
		return ch, err
	}
	return o.chargeAs(ch), nil
}

// stand is the development stand-in, ready, on the tests' clock.
func stand() online {
	return online{
		Provider: devpay.New(devpay.Options{Now: func() time.Time { return now }}, testsupport.Logger()),
		name:     devpay.Name, ready: true,
	}
}

// What a customer can pay online is their open invoices, soonest due first,
// what they still owe of each, and how Settings › Payments lets them pay;
// whatever else is theirs, or anybody else's, is not among it.
func TestWhatACustomerCanPayOnline(t *testing.T) {
	w := newWorld(t)
	harbor := w.customer(t, "Harbor Pine Dental", "USD")
	later := w.invoice(t, harbor, "INV-2026-0435", 195750, "2027-01-02")
	sooner := w.invoice(t, harbor, "INV-2026-0406", 233730, "2026-12-18")
	// Part of the sooner invoice is paid; another of theirs is paid in full,
	// and a third is void.
	if err := w.db.Model(&sooner).Update("amount_paid", 10000).Error; err != nil {
		t.Fatal(err)
	}
	paid := w.invoice(t, harbor, "INV-2026-0300", 5000, "2026-11-01")
	void := w.invoice(t, harbor, "INV-2026-0301", 7000, "2026-11-02")
	for inv, status := range map[*models.Invoice]string{&paid: models.InvoicePaid, &void: models.InvoiceVoid} {
		if err := w.db.Model(inv).Update("status", status).Error; err != nil {
			t.Fatal(err)
		}
	}
	other := w.customer(t, "Copperline Logistics", "USD")
	w.invoice(t, other, "INV-2026-0410", 99900, "2026-12-01")

	w.rules.v.Payments = settings.Payments{
		OfferCards: true, OfferBankAccounts: true, CardFee: true, CardFeePercent: 3, CardFeeFixed: 30,
		CardFeeWording: "Cards cost 3% + $0.30 more.", PartPayments: true, PartPaymentLeast: 5000,
	}
	svc := payments.New(w.db, w.rules, nil, payments.Receipts{},
		payments.Options{Cards: online{name: "stripe", key: "pk_test_51Pharbor", ready: true}}, testsupport.Logger())
	got, err := svc.ToPay(t.Context(), harbor, true)
	if err != nil {
		t.Fatal(err)
	}
	both := []string{models.MethodCard, models.MethodBankAccount}
	want := payments.ToPay{
		Invoices: []payments.Owing{
			{Number: *sooner.Number, Title: sooner.Title, DueOn: "2026-12-18", Owed: 233730 - 10000, Methods: both, Parts: true},
			{Number: *later.Number, Title: later.Title, DueOn: "2027-01-02", Owed: 195750, Methods: both, Parts: true},
		},
		Owed: 233730 - 10000 + 195750, Currency: "USD",
		Methods:    both,
		FeePercent: 3, FeeFixed: 30, FeeWording: "Cards cost 3% + $0.30 more.", Least: 5000,
		Provider: "stripe", Ready: true, PublishableKey: "pk_test_51Pharbor", Saved: []models.PaymentMethod{},
	}
	if !reflect.DeepEqual(*got, want) {
		t.Errorf("ToPay =\n%+v, want\n%+v", *got, want)
	}

	t.Run("nothing more, and no provider", func(t *testing.T) {
		w.rules.v.Payments = settings.Payments{
			OfferBankAccounts: true, CardFeePercent: 3, CardFeeFixed: 30, CardFeeWording: "Cards cost more.",
			PartPaymentLeast: 5000,
		}
		// A customer not billed yet pays in the business's currency.
		fresh := w.customer(t, "Saltmarsh Notary", "")
		got, err := w.svc.ToPay(t.Context(), fresh, true)
		if err != nil {
			t.Fatal(err)
		}
		want := payments.ToPay{
			Invoices: []payments.Owing{}, Currency: "USD", Methods: []string{models.MethodBankAccount},
			Saved: []models.PaymentMethod{},
		}
		if !reflect.DeepEqual(*got, want) {
			t.Errorf("ToPay =\n%+v, want\n%+v", *got, want)
		}
	})

	t.Run("in euros, by card alone", func(t *testing.T) {
		w.rules.v.Payments = settings.Payments{OfferCards: true, OfferBankAccounts: true}
		got, err := w.svc.ToPay(t.Context(), w.customer(t, "Maison Brulée", "EUR"), true)
		if err != nil || got.Currency != "EUR" || !reflect.DeepEqual(got.Methods, []string{models.MethodCard}) {
			t.Errorf("ToPay = %+v, %v; want euros by card", got, err)
		}
		w.rules.v.Payments = settings.Payments{OfferBankAccounts: true}
		if got, err := w.svc.ToPay(t.Context(), w.customer(t, "Maison Dorée", "EUR"), true); err != nil ||
			!reflect.DeepEqual(got.Methods, []string{}) {
			t.Errorf("with bank accounts alone offered, ToPay = %+v, %v; want no way", got, err)
		}
	})

	t.Run("a part of any amount", func(t *testing.T) {
		w.rules.v.Payments = settings.Payments{OfferCards: true, PartPayments: true}
		got, err := w.svc.ToPay(t.Context(), harbor, true)
		if err != nil {
			t.Fatal(err)
		}
		if got.Least != 1 {
			t.Errorf("the least part is %d, want a cent", got.Least)
		}
	})
}

// How an invoice sent now can be paid online, which it keeps with what it
// said: at the portal's address, by the ways offered for its currency, a
// bank account only for US dollars and PayPal for none it refuses, each
// while its provider takes payments, in the order every page lists them, a
// card with its fee's terms and PayPal, while it is among them, with its
// own; nothing while there is no provider, or none takes payments, the
// portal has no address, or no way is offered for it.
func TestHowAnInvoiceCanBePaidOnline(t *testing.T) {
	w := newWorld(t)
	ready := online{name: "stripe", ready: true}
	pal := online{name: "paypal", ready: true}
	offer := settings.Payments{
		OfferCards: true, OfferBankAccounts: true, CardFee: true, CardFeePercent: 2.9, CardFeeFixed: 30,
	}
	all := offer
	all.OfferPayPal, all.PayPalFee, all.PayPalFeePercent, all.PayPalFeeFixed = true, true, 3.49, 49
	banks := settings.Payments{OfferBankAccounts: true}
	for _, c := range []struct {
		name     string
		online   payments.Online
		paypal   payments.Online
		site     string
		pay      settings.Payments
		currency string
		want     *models.SentPaying
	}{
		{"by card, with a fee, or from a bank account", ready, nil, "billing.example", offer, "USD", &models.SentPaying{
			Site:    "billing.example",
			Methods: []string{models.MethodCard, models.MethodBankAccount}, FeeRate: 2900, FeeFixed: 30,
		}},
		{"in euros, by card alone", ready, nil, "billing.example", offer, "EUR", &models.SentPaying{
			Site: "billing.example", Methods: []string{models.MethodCard}, FeeRate: 2900, FeeFixed: 30,
		}},
		{"with no fee", ready, nil, "billing.example", settings.Payments{OfferCards: true, CardFeePercent: 3}, "USD",
			&models.SentPaying{Site: "billing.example", Methods: []string{models.MethodCard}}},
		{"from a bank account alone", ready, nil, "billing.example", banks, "USD",
			&models.SentPaying{Site: "billing.example", Methods: []string{models.MethodBankAccount}}},
		{"by card, with PayPal or from a bank account, each fee its own", ready, pal, "billing.example", all, "USD",
			&models.SentPaying{
				Site:    "billing.example",
				Methods: []string{models.MethodCard, models.MethodPayPal, models.MethodBankAccount},
				FeeRate: 2900, FeeFixed: 30, PayPalFeeRate: 3490, PayPalFeeFixed: 49,
			}},
		{"with PayPal alone, the cards' provider taking no payments", online{name: "stripe"}, pal, "billing.example",
			all, "USD", &models.SentPaying{
				Site: "billing.example", Methods: []string{models.MethodPayPal}, FeeRate: 2900, FeeFixed: 30,
				PayPalFeeRate: 3490, PayPalFeeFixed: 49,
			}},
		{"in forints, which PayPal refuses, by card alone", ready, pal, "billing.example", all, "HUF",
			&models.SentPaying{Site: "billing.example", Methods: []string{models.MethodCard}, FeeRate: 2900, FeeFixed: 30}},
		{"with PayPal taking no payments", ready, online{name: "paypal"}, "billing.example", all, "USD",
			&models.SentPaying{
				Site:    "billing.example",
				Methods: []string{models.MethodCard, models.MethodBankAccount}, FeeRate: 2900, FeeFixed: 30,
			}},
		{"with PayPal adding no fee", nil, pal, "billing.example",
			settings.Payments{OfferPayPal: true, PayPalFeePercent: 3.5}, "EUR",
			&models.SentPaying{Site: "billing.example", Methods: []string{models.MethodPayPal}}},
		{"no provider", nil, nil, "billing.example", offer, "USD", nil},
		{"a provider taking no payments", online{name: "stripe"}, nil, "billing.example", offer, "USD", nil},
		{"no address", ready, pal, "", all, "USD", nil},
		{"in euros, where bank accounts alone are offered", ready, nil, "billing.example", banks, "EUR", nil},
		{"nothing offered", ready, pal, "billing.example", settings.Payments{}, "USD", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			w.rules.v.Payments = c.pay
			svc := payments.New(w.db, w.rules, nil, payments.Receipts{},
				payments.Options{Cards: c.online, PayPal: c.paypal, Site: c.site}, testsupport.Logger())
			if got := svc.Paying(c.currency); !reflect.DeepEqual(got, c.want) {
				t.Errorf("Paying = %+v, want %+v", got, c.want)
			}
		})
	}

	// While Settings › Customer portal does not let customers pay, an
	// invoice names no way to pay online, whatever is offered.
	w.rules.v.Payments, w.rules.v.Portal.Pay = all, false
	svc := payments.New(w.db, w.rules, nil, payments.Receipts{},
		payments.Options{Cards: ready, PayPal: pal, Site: "billing.example"}, testsupport.Logger())
	if got, to := svc.Paying("USD"), svc.PayingOn(models.Invoice{Currency: "USD"}, models.Customer{}); got != nil || to != nil {
		t.Errorf("with paying turned off, Paying = %+v, PayingOn = %+v", got, to)
	}
	w.rules.v.Portal.Pay = true
}

// Customers can pay online while Settings › Customer portal lets them and a
// way offered goes through a provider that takes payments, whatever the
// currency, as the portal's sign-in says before anybody has signed in.
func TestWhetherCustomersCanPay(t *testing.T) {
	w := newWorld(t)
	ready := online{name: "stripe", ready: true}
	pal := online{name: "paypal", ready: true}
	for _, c := range []struct {
		name   string
		online payments.Online
		paypal payments.Online
		pay    settings.Payments
		portal bool
		want   bool
	}{
		{"by card", ready, nil, settings.Payments{OfferCards: true}, true, true},
		{"from a bank account alone, which is for dollars alone", ready, nil,
			settings.Payments{OfferBankAccounts: true}, true, true},
		{"with PayPal alone", online{name: "stripe"}, pal, settings.Payments{OfferCards: true, OfferPayPal: true},
			true, true},
		{"with Pay invoices off", ready, pal, settings.Payments{OfferCards: true, OfferPayPal: true}, false, false},
		{"no provider", nil, nil, settings.Payments{OfferCards: true, OfferPayPal: true}, true, false},
		{"no provider taking payments", online{name: "stripe"}, online{name: "paypal"},
			settings.Payments{OfferCards: true, OfferPayPal: true}, true, false},
		{"PayPal taking payments, but not offered", nil, pal, settings.Payments{OfferCards: true}, true, false},
		{"nothing offered", ready, pal, settings.Payments{}, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			w.rules.v.Payments, w.rules.v.Portal.Pay = c.pay, c.portal
			t.Cleanup(func() { w.rules.v.Portal.Pay = true })
			svc := payments.New(w.db, w.rules, nil, payments.Receipts{},
				payments.Options{Cards: c.online, PayPal: c.paypal, Site: "billing.example"}, testsupport.Logger())
			if got := svc.CanPay(); got != c.want {
				t.Errorf("CanPay = %v, want %v", got, c.want)
			}
		})
	}
}
