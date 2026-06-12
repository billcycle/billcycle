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

package payments

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"slices"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/services/settings"
)

// Online is a payment provider as paying online needs it: which it is,
// whether it takes payments now, and what the customer's browser opens its
// card field with; asking it for a payment, finishing one the customer
// approved, and reading one back; keeping a customer's cards and bank
// accounts with a customer of its own, finishing the saving of one the
// customer approved, and reading a saved card back; giving the money of one
// back, and reading what a refund or a dispute names; and checking and
// reading the events it sends, and listing those it made, for the catch-up;
// and the address of an event's page in its dashboard, for Payment events
// (provider.Switch).
type Online interface {
	Name() string
	Ready() bool
	PublishableKey() string
	Pay(ctx context.Context, req provider.Request) (provider.Result, error)
	Complete(ctx context.Context, id string) (provider.Result, error)
	SaveCustomer(ctx context.Context, c provider.Customer) (string, error)
	SaveMethod(ctx context.Context, req provider.SetupRequest) (provider.Setup, error)
	CompleteSetup(ctx context.Context, id string) (provider.Setup, error)
	Card(ctx context.Context, paymentMethodID string) (provider.Card, error)
	RemoveMethod(ctx context.Context, paymentMethodID string) error
	Payment(ctx context.Context, id string) (provider.Result, error)
	Refund(ctx context.Context, req provider.RefundRequest) (provider.Refund, error)
	Charge(ctx context.Context, id string) (provider.Charge, error)
	VerifyWebhook(ctx context.Context, header http.Header, body []byte) error
	ParseEvent(body []byte) (provider.Event, error)
	Events(ctx context.Context, since, until time.Time) ([][]byte, error)
	DashboardURL(kind, id string) string
}

// onlineMethods are the ways to pay online, a card first, as every page lists
// them.
var onlineMethods = []string{models.MethodCard, models.MethodBankAccount}

// offers reports whether p, Settings › Payments, offers method online at all.
func offers(p settings.Payments, method string) bool {
	return (method == models.MethodCard && p.OfferCards) || (method == models.MethodBankAccount && p.OfferBankAccounts)
}

// offered reports whether p offers method online for what is owed in
// currency: a bank account pays only what is owed in models.BankCurrency.
func offered(p settings.Payments, method, currency string) bool {
	return offers(p, method) && (method != models.MethodBankAccount || currency == models.BankCurrency)
}

// offeredMethods are the ways p offers online for what is owed in currency,
// in the order of onlineMethods.
func offeredMethods(p settings.Payments, currency string) []string {
	var out []string
	for _, m := range onlineMethods {
		if offered(p, m, currency) {
			out = append(out, m)
		}
	}
	return out
}

// Paying is how an invoice in currency sent now can be paid online, as its
// note on paying says (invoices.Paying): at the portal's address, by the ways
// offered for it whose provider takes payments now, a card with the fee
// Settings › Payments sets. It is nil while none of them can be paid, or the
// portal has no address to name.
func (s *Service) Paying(currency string) *models.SentPaying {
	if s.site == "" {
		return nil
	}
	pay := s.settings.Current().Payments
	var methods []string
	for _, m := range offeredMethods(pay, currency) {
		if ready(s.through(m)) {
			methods = append(methods, m)
		}
	}
	if len(methods) == 0 {
		return nil
	}
	rate, fixed := FeeTerms(pay)
	return &models.SentPaying{Site: s.site, Methods: methods, FeeRate: rate, FeeFixed: fixed}
}

// ToPay is what a customer can pay online, as the portal's Pay page starts:
// their open invoices and what they come to, the ways they may pay, the fee a
// card costs them, the least they may pay of it, and the provider that takes
// the money.
type ToPay struct {
	// Invoices are those due, the soonest due first, which is the order a
	// payment fills them in, but for any a bank payment still clearing
	// brings all it owes; Owed is what they come to, in Currency, the
	// customer's.
	Invoices []Owing
	Owed     int64
	Currency string
	// Methods are the ways Settings › Payments offers online for what is
	// owed in Currency (offered), models.MethodCard and then
	// models.MethodBankAccount; none when it offers neither.
	Methods []string
	// FeePercent and FeeFixed are what a payment by card costs the customer
	// more (CardFee), both 0 while the fee is off, and FeeWording what they
	// read beside it, "" for BillCycle's own words. A bank account costs
	// nothing more.
	FeePercent float64
	FeeFixed   int64
	FeeWording string
	// Least is the smallest part of what is owed the customer may pay, in
	// minor units; 0 while part payments are off, when they pay all of it.
	Least int64
	// Provider names who takes the money by card and bank account, and Ready
	// says whether it takes it now: until it does, neither can be paid
	// online. PublishableKey is what the browser opens the provider's card
	// field with, "" for the development stand-in, whose card field is
	// BillCycle's own.
	Provider       string
	Ready          bool
	PublishableKey string
	// Saved are the customer's saved cards and bank accounts that can pay
	// now, the newest first: those of a way Methods offers. They are never
	// offered for an invoice's link (ToPayInvoice), which anybody it was
	// forwarded to opens.
	Saved []models.PaymentMethod
}

// Owing is an open invoice as paying online lists it: its number, what it is
// for and when it is due, and what can still be paid of it, which leaves out
// what a bank payment still clearing brings it.
type Owing struct {
	Number, Title, DueOn string
	Owed                 int64
}

// CardFee is what a payment of amount by card costs the customer more, as
// Settings › Payments sets it: its percent of the amount, to the nearest
// minor unit, a half going up, and its fixed part; nothing while the fee is
// off. The percent has two decimal places at most (Settings' check), so it is
// worked out in whole hundredths, and a fee is never a fraction of a cent
// off from what the customer was told.
func CardFee(p settings.Payments, amount int64) int64 {
	if !p.CardFee || amount <= 0 {
		return 0
	}
	hundredths := int64(math.Round(p.CardFeePercent * 100))
	return (amount*hundredths+5_000)/10_000 + int64(p.CardFeeFixed)
}

// FeeTerms are the terms of the card fee Settings › Payments sets, as a try
// at paying online and the payment it becomes keep them: the percent, in
// thousandths of one, and the fixed part, in minor units; both 0 while the
// fee is off.
func FeeTerms(p settings.Payments) (rate int, fixed int64) {
	if !p.CardFee {
		return 0, 0
	}
	return int(math.Round(p.CardFeePercent * 1000)), int64(p.CardFeeFixed)
}

// FeeFor is what a payment of amount made with method costs the customer more,
// as Settings › Payments sets it: a card's fee (CardFee), and nothing for any
// other way to pay. Every try at paying online, the customer's and autopay's,
// is given its fee here, so that a way with a fee of its own adds it in one
// place.
func FeeFor(p settings.Payments, method string, amount int64) int64 {
	if method != models.MethodCard {
		return 0
	}
	return CardFee(p, amount)
}

// FeeTermsFor are the terms of the fee a payment made with method costs, as a
// try at paying online and the payment it becomes keep them (FeeTerms): a
// card's, and none for any other way to pay.
func FeeTermsFor(p settings.Payments, method string) (rate int, fixed int64) {
	if method != models.MethodCard {
		return 0, 0
	}
	return FeeTerms(p)
}

// ToPay is what customer c can pay online (ToPay), and the saved cards and
// bank accounts they can pay it with. It is read whether or not a provider
// takes payments now, for the page to say which.
func (s *Service) ToPay(ctx context.Context, c models.Customer) (*ToPay, error) {
	out := s.offer(s.currencyOf(c))
	saved, err := s.Methods(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	for _, m := range saved {
		if slices.Contains(out.Methods, m.Kind) {
			out.Saved = append(out.Saved, m)
		}
	}
	var open []models.Invoice
	if err := s.db.WithContext(ctx).Where("customer_id = ? AND status = ?", c.ID, models.InvoiceDue).
		Order("due_on").Order("id").Find(&open).Error; err != nil {
		return nil, fmt.Errorf("find the customer's open invoices: %w", err)
	}
	for _, inv := range open {
		if inv.Payable() > 0 {
			out.add(inv)
		}
	}
	return out, nil
}

// currencyOf is the currency customer c is billed in: their own, or the
// business's for one not billed yet.
func (s *Service) currencyOf(c models.Customer) string {
	if c.Currency != "" {
		return c.Currency
	}
	return s.settings.Current().General.Currency
}

// offer is what paying online in currency offers as Settings › Payments and
// the provider stand now, with nothing yet to pay.
func (s *Service) offer(currency string) *ToPay {
	pay := s.settings.Current().Payments
	out := &ToPay{
		Currency: currency, Invoices: []Owing{}, Methods: offeredMethods(pay, currency),
		Saved: []models.PaymentMethod{},
	}
	if out.Methods == nil {
		out.Methods = []string{}
	}
	if pay.CardFee {
		out.FeePercent, out.FeeFixed, out.FeeWording = pay.CardFeePercent, int64(pay.CardFeeFixed), pay.CardFeeWording
	}
	if pay.PartPayments {
		// A part of no least may be any amount, which is one minor unit at
		// the least: 0 says part payments are off.
		out.Least = max(1, int64(pay.PartPaymentLeast))
	}
	if p := s.cards; p != nil {
		out.Provider, out.Ready, out.PublishableKey = p.Name(), p.Ready(), p.PublishableKey()
	}
	return out
}

// add lists inv among what is to pay, with what can still be paid of it:
// what it owes less what a bank payment still clearing brings it.
func (t *ToPay) add(inv models.Invoice) {
	t.Invoices = append(t.Invoices, Owing{Number: numberOf(inv), Title: inv.Title, DueOn: inv.DueOn, Owed: inv.Payable()})
	t.Owed += inv.Payable()
}
