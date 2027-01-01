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
	"slices"
	"strconv"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/payments/provider"
)

// waived is customer c as they stand once staff have waived their
// processing fees in Edit customer.
func (w *world) waived(t *testing.T, c models.Customer) models.Customer {
	t.Helper()
	if err := w.db.Model(&models.Customer{}).Where("id = ?", c.ID).Update("fees_off", true).Error; err != nil {
		t.Fatal(err)
	}
	return w.customerNow(t, c)
}

// A customer whose processing fees are waived is offered paying by card and
// with PayPal at no fee wherever paying is offered them: the Pay page, an
// invoice's link, saving a way to pay, staff charging a saved one, and an
// invoice sent to them now; none of the business's words for a fee goes
// with it. Everybody else pays the fees as Settings › Payments sets them.
func TestAWaivedCustomerIsOfferedNoFee(t *testing.T) {
	p := savingPal(t)
	p.rules.v.Payments.CardFeeWording, p.rules.v.Payments.PayPalFeeWording = "Cards cost more.", "PayPal costs more."
	lumen := p.customer(t, "Lumen Studio", "USD")
	harbor := p.waived(t, p.harbor)
	inv := p.reread(t, p.invoice(t, harbor, "INV-2026-0440", 9900, "2027-01-20"))
	to, err := p.svc.ToPay(t.Context(), harbor, true)
	if err != nil {
		t.Fatal(err)
	}
	saving, err := p.svc.Saving(t.Context(), harbor)
	if err != nil {
		t.Fatal(err)
	}
	kept, err := p.svc.Kept(t.Context(), harbor.Slug)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		where string
		offer *payments.ToPay
	}{
		{"the Pay page", to},
		{"an invoice's link", p.svc.ToPayInvoice(inv, harbor)},
		{"saving a way to pay", saving.Offer},
		{"staff charging a saved one", kept.Offer},
	} {
		t.Run(tt.where, func(t *testing.T) {
			o := tt.offer
			if !o.FeesOff || o.FeePercent != 0 || o.FeeFixed != 0 || o.FeeWording != "" || o.PayPalFeePercent != 0 ||
				o.PayPalFeeFixed != 0 || o.PayPalFeeWording != "" ||
				!slices.Equal(o.Methods, []string{models.MethodCard, models.MethodPayPal, models.MethodBankAccount}) {
				t.Errorf("offered %+v", o)
			}
		})
	}
	if got := p.svc.PayingOn(models.Invoice{Currency: "USD"}, harbor); got == nil || got.FeeRate != 0 || got.FeeFixed != 0 ||
		got.PayPalFeeRate != 0 || got.PayPalFeeFixed != 0 || !slices.Contains(got.Methods, models.MethodPayPal) {
		t.Errorf("an invoice sent to them now says %+v", got)
	}

	to, err = p.svc.ToPay(t.Context(), lumen, true)
	if err != nil || to.FeesOff || to.FeePercent != 3 || to.FeeFixed != 30 || to.FeeWording != "Cards cost more." ||
		to.PayPalFeePercent != 3.5 || to.PayPalFeeWording != "PayPal costs more." {
		t.Errorf("everybody else is offered %+v, %v", to, err)
	}
	for who, got := range map[string]*models.SentPaying{
		"anybody": p.svc.Paying("USD"), "Lumen": p.svc.PayingOn(models.Invoice{Currency: "USD"}, lumen),
	} {
		if got == nil || got.FeeRate != 3000 || got.FeeFixed != 30 || got.PayPalFeeRate != 3500 {
			t.Errorf("an invoice sent to %s now says %+v", who, got)
		}
	}
}

// A customer whose processing fees are waived pays what they owe and no
// more, by card and with PayPal: the try and the payment carry no fee, and
// PayPal is asked for what the invoice owes. Staff charging a card of
// theirs charge no fee either.
func TestAWaivedCustomerPaysNoFee(t *testing.T) {
	p := withPayPal(t)
	p.harbor = p.waived(t, p.harbor)

	byCard := payByCard(t, p.svc, p.harbor, "INV-2026-0406")
	if byCard.Amount != 233730 || byCard.Fee != 0 || byCard.FeeRate != 0 || byCard.FeeFixed != 0 {
		t.Errorf("paid by card %+v", byCard)
	}

	try, _ := p.pays(t, "INV-2026-0435")
	if try.Amount != 195750 || try.Fee != 0 || try.FeeRate != 0 || try.FeeFixed != 0 {
		t.Errorf("the try is %+v", try)
	}
	if o, err := p.pal.Order(t.Context(), try.ProviderPayment); err != nil || o.Amount != 195750 {
		t.Errorf("PayPal was asked for %+v, %v", o, err)
	}
	p.answers(t, try, devpaypal.AnswerApprove, "office@harborpine.example")
	out, err := p.svc.Returned(t.Context(), audit.Contact(p.harbor), p.harbor, try.Reference)
	if err != nil || out.Payment == nil {
		t.Fatalf("Returned = %+v, %v", out, err)
	}
	pay := out.Payment.Payment
	if pay.Method != models.MethodPayPal || pay.Amount != 195750 || pay.Fee != 0 || pay.FeeRate != 0 {
		t.Errorf("paid with PayPal %+v", pay)
	}
	// Its receipt, and the email it goes with, say nothing of a fee.
	for _, m := range p.mailsOf(t, mail.TemplateReceipt) {
		if m.Params["fees_off"] != true {
			t.Errorf("the receipt's email says %v", m.Params)
		}
	}
	if _, err := p.svc.Receipt(t.Context(), pay.Number); err != nil {
		t.Fatal(err)
	}
	if drawn := p.paper.drawn; len(drawn) == 0 || !drawn[len(drawn)-1].FeesOff {
		t.Errorf("the receipt was drawn as %+v", drawn)
	}

	visa := p.save(t, p.svc, p.harbor, models.MethodCard, card(cardPays))
	p.invoice(t, p.harbor, "INV-2026-0440", 9900, "2027-01-20")
	charged, err := p.svc.Charge(t.Context(), sam, "INV-2026-0440", agreed(visa.ID))
	if err != nil || charged.Payment == nil {
		t.Fatalf("charge: %+v, %v", charged, err)
	}
	if pay := charged.Payment.Payment; pay.Amount != 9900 || pay.Fee != 0 || pay.FeeRate != 0 {
		t.Errorf("staff charged %+v", pay)
	}
}

// What a customer whose processing fees are waived agrees to for autopay
// names no fee, for a card, a PayPal account, or one not chosen yet, and
// agreeing to it saves a PayPal account for autopay to charge.
func TestAWaivedCustomerAgreesToNoFee(t *testing.T) {
	p := savingPal(t)
	p.harbor = p.waived(t, p.harbor)
	a := autopayOf(t, p.svc, p.harbor)
	for _, tt := range []struct{ kind, on, what, when string }{
		{models.MethodCard, models.ChargeOnIssued, "this card", "on the day it is issued"},
		{models.MethodPayPal, models.ChargeOnIssued, "this PayPal account", "on the day it is issued"},
		{"either", models.ChargeOnDue, "this card or PayPal account", "on its due date"},
	} {
		if got, want := a.Words[tt.kind][tt.on], agreeTo(tt.what, tt.when, ""); got != want {
			t.Errorf("for %s, the words are %q, want %q", tt.kind, got, want)
		}
	}
	if a.Offer.FeePercent != 0 || a.Offer.PayPalFeePercent != 0 {
		t.Errorf("autopay offers %+v", a.Offer)
	}
	sub := p.subscribe(t, p.harbor, "Managed IT", models.SubscriptionActive)
	if _, _, err := p.savesForAutopay(t, agreeTo("this PayPal account", "on the day it is issued", ""), sub.ID); err != nil {
		t.Errorf("agreeing to the words with no fee: %v", err)
	}
}

// Autopay charges a customer whose processing fees are waived what an
// invoice owes and no more, from a card as from a PayPal account: the
// email before the charge names no fee, nor does the invoice's autopay as
// staff see it, and the provider is asked for what the invoice owes.
func TestAutopayChargesAWaivedCustomerNoFee(t *testing.T) {
	t.Run("a card", func(t *testing.T) {
		w := newWorld(t)
		var asked []provider.Request
		prov := stand()
		prov.asked = &asked
		svc, harbor, visa, inv := w.autopaid(t, prov, models.MethodCard, card(cardPays))
		harbor = w.waived(t, harbor)
		id := strconv.FormatUint(visa.ID, 10)
		if got, want := autopayOf(t, svc, harbor).Words[id][models.ChargeOnIssued],
			agreeTo("Visa ••4242", "on the day it is issued", ""); got != want {
			t.Errorf("the words for the card are %q, want %q", got, want)
		}
		autopaysNoFee(t, w, svc, inv)
		if len(asked) != 1 || asked[0].Amount != 125000 {
			t.Errorf("the provider was asked %+v", asked)
		}
	})
	t.Run("a PayPal account", func(t *testing.T) {
		p := savingPal(t)
		_, inv := p.autopaidByPayPal(t, stay)
		p.harbor = p.waived(t, p.harbor)
		autopaysNoFee(t, p.world, p.svc, inv)
		if o, err := p.pal.Order(t.Context(), p.made(t)[0].ProviderPayment); err != nil || o.Amount != 125000 {
			t.Errorf("PayPal was asked for %+v, %v", o, err)
		}
	})
}

// autopaysNoFee is autopay emailing before it charges inv, $1,250.00 waiting
// for autopay on December 8 to a customer whose fees are waived, and then
// charging it, failing the test unless no fee is named or charged.
func autopaysNoFee(t *testing.T, w *world, svc *payments.Service, inv models.Invoice) {
	t.Helper()
	if got, err := svc.ChargeAutopay(t.Context(), "2026-12-05", true); err != nil ||
		got != (payments.AutopayPass{Told: 1}) {
		t.Fatalf("the day's emails: %+v, %v", got, err)
	}
	told := w.mailsOf(t, mail.TemplateAutopayBefore)
	if len(told) != 1 || told[0].Params["amount"] != "$1,250.00" || told[0].Params["invoice_amount"] != "$1,250.00" ||
		told[0].Params["fee"] != "" || told[0].Params["fee_terms"] != "" {
		t.Errorf("emailed %+v", told)
	}
	if a, err := svc.InvoiceAutopay(t.Context(), *inv.Number); err != nil || a.Fee != 0 || a.Amount != 125000 {
		t.Errorf("staff see autopay at %+v, %v", a, err)
	}
	pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1, Charged: 1})
	made := w.made(t)
	if len(made) != 1 || !made[0].Autopay || made[0].Amount != 125000 || made[0].Fee != 0 || made[0].FeeRate != 0 {
		t.Errorf("made %+v", made)
	}
	if tries := w.autopayTries(t); len(tries) != 1 || tries[0].Fee != 0 || tries[0].FeeRate != 0 ||
		tries[0].FeeFixed != 0 {
		t.Errorf("tried %+v", tries)
	}
}
