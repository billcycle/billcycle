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
// approved, giving up one still waiting for that, and reading one back;
// keeping a customer's cards and bank accounts with a customer of its own,
// finishing the saving of one the customer approved, and reading a saved
// card back; giving the money of one back, and reading what a refund or a
// dispute names; checking and reading the events it sends, and listing those
// it made, for the catch-up; and the address of an event's page in its
// dashboard, for Payment events (provider.Switch).
type Online interface {
	Name() string
	Ready() bool
	PublishableKey() string
	Pay(ctx context.Context, req provider.Request) (provider.Result, error)
	Complete(ctx context.Context, id string) (provider.Result, error)
	CancelPayment(ctx context.Context, id string) error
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

// onlineMethods are the ways to pay online, in the order every page lists
// them: a card, PayPal, a bank account.
var onlineMethods = []string{models.MethodCard, models.MethodPayPal, models.MethodBankAccount}

// offers reports whether p, Settings › Payments, offers method online at all.
func offers(p settings.Payments, method string) bool {
	switch method {
	case models.MethodCard:
		return p.OfferCards
	case models.MethodPayPal:
		return p.OfferPayPal
	case models.MethodBankAccount:
		return p.OfferBankAccounts
	}
	return false
}

// offered reports whether p offers method online for what is owed in
// currency.
func offered(p settings.Payments, method, currency string) bool {
	return offers(p, method) && paysIn(method, currency)
}

// paysIn reports whether method can pay what is owed in currency: a bank
// account pays only what is owed in models.BankCurrency, and PayPal none of
// the currencies it refuses (models.PayPalRefuses).
func paysIn(method, currency string) bool {
	switch method {
	case models.MethodBankAccount:
		return currency == models.BankCurrency
	case models.MethodPayPal:
		return !slices.Contains(models.PayPalRefuses, currency)
	}
	return true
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
// offered for it whose provider takes payments now, in onlineMethods' order,
// a card with the fee Settings › Payments sets, and PayPal, while it is among
// them, with its own. It is nil while none of them can be paid, the portal
// has no address to name, or Settings › Customer portal does not let
// customers pay there: an invoice then says only how to pay by check.
func (s *Service) Paying(currency string) *models.SentPaying {
	v := s.settings.Current()
	if !v.Portal.Allows(settings.SwitchPay) {
		return nil
	}
	return s.paying(v.Payments, currency)
}

// PayingOn is how inv, to customer c, sent now can be paid online (Paying),
// by the ways it takes (models.Invoice.Takes), with no fee for a customer
// whose fees are waived (paymentsFor): what the invoice says as it is sent,
// and what its emails say. It says too whether those are the only ways it
// says, as staff turned off paying it by check. Nil while it takes none of
// the ways offered, it then says how to pay by check, whatever is turned off:
// an invoice never leaves its customer no way to pay.
func (s *Service) PayingOn(inv models.Invoice, c models.Customer) *models.SentPaying {
	if !s.settings.Current().Portal.Allows(settings.SwitchPay) {
		return nil
	}
	out := s.paying(s.paymentsFor(c), inv.Currency)
	if out == nil {
		return nil
	}
	out.Methods = slices.DeleteFunc(out.Methods, func(m string) bool { return !inv.Takes(m) })
	if len(out.Methods) == 0 {
		return nil
	}
	// A fee is said beside the way that costs it, and a bank account's none
	// beside that: with the way turned off, there is no fee to say.
	if !slices.Contains(out.Methods, models.MethodCard) {
		out.FeeRate, out.FeeFixed = 0, 0
	}
	if !slices.Contains(out.Methods, models.MethodPayPal) {
		out.PayPalFeeRate, out.PayPalFeeFixed = 0, 0
	}
	out.OnlineOnly = !inv.Takes(models.WayByHand)
	return out
}

// CanPay reports whether customers can pay online now: Settings › Customer
// portal lets them pay, and a way Settings › Payments offers goes through a
// provider that takes payments. The portal's sign-in says so before anybody
// has signed in, so it is nobody's in particular: a way offered for some
// currencies alone counts, as an invoice in one of them can be paid by it.
func (s *Service) CanPay() bool {
	v := s.settings.Current()
	if !v.Portal.Allows(settings.SwitchPay) {
		return false
	}
	for _, m := range onlineMethods {
		if offers(v.Payments, m) && ready(s.through(m)) {
			return true
		}
	}
	return false
}

// paying is Paying with the fees pay sets.
func (s *Service) paying(pay settings.Payments, currency string) *models.SentPaying {
	if s.site == "" {
		return nil
	}
	var methods []string
	for _, m := range offeredMethods(pay, currency) {
		if ready(s.through(m)) {
			methods = append(methods, m)
		}
	}
	if len(methods) == 0 {
		return nil
	}
	out := &models.SentPaying{Site: s.site, Methods: methods}
	out.FeeRate, out.FeeFixed = FeeTerms(pay)
	if slices.Contains(methods, models.MethodPayPal) {
		out.PayPalFeeRate, out.PayPalFeeFixed = FeeTermsFor(pay, models.MethodPayPal)
	}
	return out
}

// ToPay is what a customer can pay online, as the portal's Pay page starts:
// their open invoices and what they come to, the ways they may pay, the fee a
// card costs them, the least they may pay of it, and the provider that takes
// the money.
type ToPay struct {
	// Invoices are those due, the soonest due first, which is the order a
	// payment fills them in, but for any a bank payment still clearing
	// brings all it owes, and any that takes none of Methods (NotOnline);
	// Owed is what they come to, in Currency, the customer's.
	Invoices []Owing
	// NotOnline are the numbers of the invoices something is due on that
	// take none of Methods, as staff turned them off for them
	// (models.Invoice.WaysOff): they are paid by check or bank transfer.
	NotOnline []string
	Owed      int64
	Currency  string
	// Methods are the ways Settings › Payments offers online for what is
	// owed in Currency (offered), in onlineMethods' order: a card and a
	// bank account, whether or not their provider takes payments now
	// (Ready), and PayPal only while PayPal does; none when it offers
	// nothing.
	Methods []string
	// FeePercent and FeeFixed are what a payment by card costs the customer
	// more (CardFee), both 0 while the fee is off, and FeeWording what they
	// read beside it, "" for BillCycle's own words. A bank account costs
	// nothing more. PayPalFeePercent, PayPalFeeFixed and PayPalFeeWording
	// are PayPal's, as Settings › Payments sets them (PayPalFee).
	FeePercent       float64
	FeeFixed         int64
	FeeWording       string
	PayPalFeePercent float64
	PayPalFeeFixed   int64
	PayPalFeeWording string
	// FeesOff says the customer's processing fees are waived, which leaves
	// both fees above at 0 (paymentsFor): a page says nothing of fees to
	// them, not even that a way to pay has none.
	FeesOff bool
	// Least is the smallest part of what is owed the customer may pay, in
	// minor units; 0 while part payments are off, when they pay all of it.
	// An invoice may take no part all the same (Owing.Parts).
	Least int64
	// Provider names who takes the money by card and bank account, and Ready
	// says whether it takes it now: until it does, neither can be paid
	// online. PublishableKey is what the browser opens the provider's card
	// field with, "" for the development stand-in, whose card field is
	// BillCycle's own.
	Provider       string
	Ready          bool
	PublishableKey string
	// Saved are the customer's saved cards, bank accounts and PayPal
	// accounts that can pay now, the newest first: those of a way Methods
	// offers, a PayPal account while PayPal takes payments. They are never
	// offered for an invoice's link (ToPayInvoice), which anybody it was
	// forwarded to opens.
	Saved []models.PaymentMethod
	// AutopayMethod is the ID of the one among Saved that autopay charges,
	// which the Pay page says beside it; 0 while autopay is off or paused,
	// and for an invoice's link, which offers nothing saved.
	AutopayMethod uint64
	// PayPalSaving says the customer can save a PayPal account in Payment
	// methods, for autopay to charge, as the Pay page tells them beside
	// PayPal's button: paying with one saves nothing. Never for an invoice's
	// link.
	PayPalSaving bool
	// SignInFirst says, for an invoice's link alone (ToPayInvoice), that the
	// invoice could be paid online but Settings › Customer portal keeps the
	// link from paying it: whoever holds the link signs in and pays it in
	// the portal, which lets customers pay.
	SignInFirst bool
}

// Usable are the ways in t.Methods that can be paid by now: a card and a bank
// account while their provider takes payments (Ready), and PayPal, which is
// among them only while PayPal does. None is an empty list, never nil.
func (t *ToPay) Usable() []string {
	out := []string{}
	for _, m := range t.Methods {
		if t.Ready || m == models.MethodPayPal {
			out = append(out, m)
		}
	}
	return out
}

// Owing is an open invoice as paying online lists it: its number, what it is
// for and when it is due, and what can still be paid of it, which leaves out
// what a bank payment still clearing brings it. Methods are those of the ways
// offered (ToPay.Methods) it takes, one at least, and Parts whether a part of
// it may be paid. Invoices paid together are paid by a way each of them
// takes, and in part only when each may be (start).
type Owing struct {
	Number, Title, DueOn string
	Owed                 int64
	Methods              []string
	Parts                bool
}

// CardFee is what a payment of amount by card costs the customer more, as
// Settings › Payments sets it: its percent of the amount, to the nearest
// minor unit, a half going up, and its fixed part; nothing while the fee is
// off. The percent has two decimal places at most (Settings' check), so it is
// worked out in whole hundredths, and a fee is never a fraction of a cent
// off from what the customer was told.
func CardFee(p settings.Payments, amount int64) int64 {
	return feeOf(p.CardFee, p.CardFeePercent, p.CardFeeFixed, amount)
}

// PayPalFee is what a payment of amount from a PayPal account costs the
// customer more, as Settings › Payments sets it, worked out as a card's fee
// is (CardFee).
func PayPalFee(p settings.Payments, amount int64) int64 {
	return feeOf(p.PayPalFee, p.PayPalFeePercent, p.PayPalFeeFixed, amount)
}

// feeOf is a fee of percent and fixed on amount while it is on (CardFee).
func feeOf(on bool, percent float64, fixed int, amount int64) int64 {
	if !on || amount <= 0 {
		return 0
	}
	hundredths := int64(math.Round(percent * 100))
	return (amount*hundredths+5_000)/10_000 + int64(fixed)
}

// FeeTerms are the terms of the card fee Settings › Payments sets, as a try
// at paying online and the payment it becomes keep them: the percent, in
// thousandths of one, and the fixed part, in minor units; both 0 while the
// fee is off.
func FeeTerms(p settings.Payments) (rate int, fixed int64) {
	return termsOf(p.CardFee, p.CardFeePercent, p.CardFeeFixed)
}

// termsOf are a fee's terms as FeeTerms keeps them.
func termsOf(on bool, percent float64, fixed int) (int, int64) {
	if !on {
		return 0, 0
	}
	return int(math.Round(percent * 1000)), int64(fixed)
}

// FeeFor is what a payment of amount made with method costs the customer more,
// as Settings › Payments sets it: a card's fee (CardFee), PayPal's
// (PayPalFee), and nothing for any other way to pay. Every try at paying
// online, the customer's and autopay's, is given its fee here, so that a way
// with a fee of its own adds it in one place.
func FeeFor(p settings.Payments, method string, amount int64) int64 {
	switch method {
	case models.MethodCard:
		return CardFee(p, amount)
	case models.MethodPayPal:
		return PayPalFee(p, amount)
	}
	return 0
}

// FeeTermsFor are the terms of the fee a payment made with method costs, as a
// try at paying online and the payment it becomes keep them (FeeTerms): a
// card's, PayPal's, and none for any other way to pay.
func FeeTermsFor(p settings.Payments, method string) (rate int, fixed int64) {
	switch method {
	case models.MethodCard:
		return FeeTerms(p)
	case models.MethodPayPal:
		return termsOf(p.PayPalFee, p.PayPalFeePercent, p.PayPalFeeFixed)
	}
	return 0, 0
}

// paymentsFor is Settings › Payments as customer c pays under them: as they
// stand, with neither processing fee for a customer whose fees are waived
// (models.Customer.FeesOff). Every fee c is charged, shown, told of or agrees
// to is worked out from it, a try's and autopay's, the Pay page's and an
// invoice's, so that the waiver holds in one place, and a customer whose
// fees are waived is offered what everyone is while the fees are off.
func (s *Service) paymentsFor(c models.Customer) settings.Payments {
	p := s.settings.Current().Payments
	if c.FeesOff {
		p.CardFee, p.PayPalFee = false, false
	}
	return p
}

// ToPay is what customer c can pay online (ToPay), and, with withSaved, the
// saved cards, bank accounts and PayPal accounts they can pay it with: those
// are left out for whoever asks without, whose role at the customer does not
// let them pay with one (services/portal/roles.go). It is read whether or
// not a provider takes payments now, for the page to say which.
func (s *Service) ToPay(ctx context.Context, c models.Customer, withSaved bool) (*ToPay, error) {
	out := s.payable(c, s.currencyOf(c))
	out.PayPalSaving = s.canSavePayPal(out.Currency)
	if withSaved {
		saved, err := s.Methods(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		for _, m := range saved {
			if slices.Contains(out.Methods, m.Kind) {
				out.Saved = append(out.Saved, m)
			}
		}
		charged, err := s.AutopayMethodsIn(ctx, s.db, c)
		if err != nil {
			return nil, err
		}
		out.AutopayMethod = charged[c.ID].ID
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

// offer is what paying online in currency by card and bank account offers
// customer c as Settings › Payments and the card provider stand now, with
// nothing yet to pay, and the card fee as c pays it (paymentsFor), with
// whether their fees are waived: what saving a way to pay, autopay and
// staff charging a saved one start from, none of which a PayPal account is
// offered for. A customer paying is offered PayPal besides (payable).
func (s *Service) offer(c models.Customer, currency string) *ToPay {
	pay := s.paymentsFor(c)
	out := &ToPay{
		Currency: currency, Invoices: []Owing{}, Saved: []models.PaymentMethod{},
		Methods: slices.DeleteFunc(offeredMethods(pay, currency), func(m string) bool { return m == models.MethodPayPal }),
		FeesOff: c.FeesOff, Least: pay.Least(),
	}
	if out.Methods == nil {
		out.Methods = []string{}
	}
	if pay.CardFee {
		out.FeePercent, out.FeeFixed, out.FeeWording = pay.CardFeePercent, int64(pay.CardFeeFixed), pay.CardFeeWording
	}
	if p := s.cards; p != nil {
		out.Provider, out.Ready, out.PublishableKey = p.Name(), p.Ready(), p.PublishableKey()
	}
	return out
}

// payable is what customer c paying online in currency is offered (offer),
// with PayPal among the ways, and its fee, while PayPal takes payments now
// and Settings › Payments offers it for currency: what the Pay page and an
// invoice's link start from.
func (s *Service) payable(c models.Customer, currency string) *ToPay {
	out := s.offer(c, currency)
	pay := s.settings.Current().Payments
	if !ready(s.paypal) || !offered(pay, models.MethodPayPal, currency) {
		return out
	}
	return s.withPayPal(c, out)
}

// withPayPal adds PayPal to the ways out offers customer c, in
// onlineMethods' order, with its fee as c pays it (paymentsFor).
func (s *Service) withPayPal(c models.Customer, out *ToPay) *ToPay {
	pay := s.paymentsFor(c)
	methods := make([]string, 0, len(out.Methods)+1)
	for _, m := range onlineMethods {
		if m == models.MethodPayPal || slices.Contains(out.Methods, m) {
			methods = append(methods, m)
		}
	}
	out.Methods = methods
	if pay.PayPalFee {
		out.PayPalFeePercent, out.PayPalFeeFixed = pay.PayPalFeePercent, int64(pay.PayPalFeeFixed)
		out.PayPalFeeWording = pay.PayPalFeeWording
	}
	return out
}

// add lists inv among what is to pay, with what can still be paid of it:
// what it owes less what a bank payment still clearing brings it. One that
// takes none of the ways offered is named apart (NotOnline); while none is
// offered at all, every invoice is listed, as what is owed is still shown.
func (t *ToPay) add(inv models.Invoice) {
	takes := slices.DeleteFunc(slices.Clone(t.Methods), func(m string) bool { return !inv.Takes(m) })
	if len(takes) == 0 && len(t.Methods) > 0 {
		t.NotOnline = append(t.NotOnline, numberOf(inv))
		return
	}
	t.Invoices = append(t.Invoices, Owing{
		Number: numberOf(inv), Title: inv.Title, DueOn: inv.DueOn, Owed: inv.Payable(), Methods: takes,
		Parts: t.Least > 0 && !inv.PartsOff,
	})
	t.Owed += inv.Payable()
}
