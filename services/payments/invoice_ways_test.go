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
	"net/http"
	"reflect"
	"slices"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/settings"
)

// Staff choose, on a draft, which of the ways Settings › Payments offers an
// invoice does not take, and whether it is paid all at once. These tests have
// Harbor owe the drawing's two invoices, INV-2026-0406, due first, and
// INV-2026-0435, sent with choices of their own.

// chooses has the invoice numbered number sent with ways turned off, and with
// no part of it paid online unless parts.
func (w *world) chooses(t *testing.T, number string, parts bool, ways ...string) models.Invoice {
	t.Helper()
	inv := w.numbered(t, number)
	inv.TurnOff(ways)
	if err := w.db.Model(&inv).Updates(map[string]any{"ways_off": inv.WaysOff, "parts_off": !parts}).Error; err != nil {
		t.Fatal(err)
	}
	return w.numbered(t, number)
}

// The Pay page is told, of each open invoice, which of the ways offered it
// takes and whether a part of it may be paid; one that takes none of them is
// named apart, and is no part of what can be paid. The page an invoice's link
// opens offers the invoice's own.
func TestTheWaysEachInvoiceTakes(t *testing.T) {
	card, pal, bank := models.MethodCard, models.MethodPayPal, models.MethodBankAccount
	p := withPayPal(t)
	p.rules.v.Payments.PartPayments, p.rules.v.Payments.PartPaymentLeast = true, 5000
	p.chooses(t, "INV-2026-0406", true, card)
	inv := p.chooses(t, "INV-2026-0435", false, models.WayByHand)

	to, err := p.svc.ToPay(t.Context(), p.harbor, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []payments.Owing{
		{Number: "INV-2026-0406", Title: to.Invoices[0].Title, DueOn: "2026-12-18", Owed: 233730, Methods: []string{pal, bank}, Parts: true},
		{Number: "INV-2026-0435", Title: inv.Title, DueOn: inv.DueOn, Owed: inv.Total, Methods: []string{card, pal, bank}},
	}
	if !reflect.DeepEqual(to.Invoices, want) || len(to.NotOnline) != 0 || to.Owed != 233730+inv.Total || to.Least != 5000 {
		t.Errorf("offered %+v,\nwant %+v; not online %v, owed %d, least %d", to.Invoices, want, to.NotOnline, to.Owed, to.Least)
	}
	if got := p.svc.ToPayInvoice(inv, p.harbor); got.Least != 0 || !slices.Equal(got.Methods, []string{card, pal, bank}) {
		t.Errorf("its link offers %v, a part of %d at least", got.Methods, got.Least)
	}
	first := p.numbered(t, "INV-2026-0406")
	if got := p.svc.ToPayInvoice(first, p.harbor); got.Least != 5000 || !slices.Equal(got.Methods, []string{pal, bank}) {
		t.Errorf("the other's link offers %v, a part of %d at least", got.Methods, got.Least)
	}

	// One that is paid by check alone is left out of what is paid online,
	// and its link offers no way, nor has whoever holds it sign in to pay.
	first = p.chooses(t, "INV-2026-0406", true, card, pal, bank)
	if to, err = p.svc.ToPay(t.Context(), p.harbor, false); err != nil {
		t.Fatal(err)
	}
	if len(to.Invoices) != 1 || to.Invoices[0].Number != "INV-2026-0435" || to.Owed != inv.Total ||
		!slices.Equal(to.NotOnline, []string{"INV-2026-0406"}) {
		t.Errorf("offered %+v, owed %d, not online %v", to.Invoices, to.Owed, to.NotOnline)
	}
	p.rules.v.Portal.PayFromLink = false
	if got := p.svc.ToPayInvoice(first, p.harbor); len(got.Usable()) != 0 || got.SignInFirst {
		t.Errorf("its link offers %v, signing in first %v", got.Usable(), got.SignInFirst)
	}
	if got := p.svc.ToPayInvoice(inv, p.harbor); !got.SignInFirst {
		t.Error("the other's link does not say to sign in to pay it")
	}

	// While Settings › Payments offers no way at all, every open invoice is
	// still listed, as what is owed is.
	p.rules.v.Payments.OfferCards, p.rules.v.Payments.OfferPayPal, p.rules.v.Payments.OfferBankAccounts = false, false, false
	if to, err = p.svc.ToPay(t.Context(), p.harbor, false); err != nil || len(to.Invoices) != 2 || len(to.NotOnline) != 0 {
		t.Errorf("with nothing offered, listed %+v, not online %v, %v", to.Invoices, to.NotOnline, err)
	}
}

// What an invoice does not take is refused whatever the page showed, naming
// the invoice: a way it does not take, whoever pays, and a part of invoices
// one of which is paid all at once. Nothing is written down.
func TestAWayAnInvoiceDoesNotTakeIsRefused(t *testing.T) {
	first, both := []string{"INV-2026-0406"}, []string{"INV-2026-0406", "INV-2026-0435"}
	for _, tt := range []struct {
		name  string
		off   string
		parts bool
		in    payments.Choice
		says  string
	}{
		{"by card", models.MethodCard, true, payments.Choice{Invoices: first, Method: models.MethodCard},
			"INV-2026-0406 can't be paid by card. Choose another way to pay it."},
		{"with PayPal, among others", models.MethodPayPal, true, payments.Choice{Invoices: both, Method: models.MethodPayPal},
			"INV-2026-0406 can't be paid with PayPal. Choose another way to pay it."},
		{"from a bank account", models.MethodBankAccount, true,
			payments.Choice{Invoices: first, Method: models.MethodBankAccount},
			"INV-2026-0406 can't be paid from a bank account. Choose another way to pay it."},
		{"a part of one paid all at once", models.WayByHand, false,
			payments.Choice{Invoices: first, Amount: 10000, Method: models.MethodCard}, "Pay all of the $2,337.30 owed."},
		{"a part of several, one of them paid all at once", models.WayByHand, false,
			payments.Choice{Invoices: both, Amount: 10000, Method: models.MethodCard}, "Pay all of the $4,294.80 owed."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := withPayPal(t)
			p.rules.v.Payments.PartPayments = true
			p.chooses(t, "INV-2026-0406", tt.parts, tt.off)
			before := p.tries(t)
			_, err := p.svc.Start(t.Context(), p.harbor, tt.in)
			refusedAs(t, err, http.StatusUnprocessableEntity, apierr.CodeValidation, tt.says)
			if n := p.tries(t); n != before {
				t.Errorf("%d tries written down", n-before)
			}
			// The other invoice, which takes everything, is paid as before.
			if _, err := p.svc.Start(t.Context(), p.harbor, payments.Choice{
				Invoices: []string{"INV-2026-0435"}, Amount: 10000, Method: tt.in.Method,
			}); err != nil {
				t.Errorf("a part of the other: %v", err)
			}
		})
	}
	t.Run("a saved card staff charge", func(t *testing.T) {
		p := withPayPal(t)
		m := p.save(t, p.svc, p.harbor, models.MethodCard, card(cardPays))
		p.chooses(t, "INV-2026-0406", true, models.MethodCard)
		_, err := p.svc.Charge(t.Context(), audit.Actor{Kind: models.ActorStaff, Name: "Marta Reyes"}, "INV-2026-0406", agreed(m.ID))
		refusedAs(t, err, http.StatusUnprocessableEntity, apierr.CodeValidation,
			"INV-2026-0406 can't be paid by card. Choose another way to pay it.")
	})
}

// Autopay charges no invoice that does not take the way its method pays: one
// waiting for its day reads as one to be paid by hand at once, and is
// stopped on the day, with no try made and nobody emailed of a decline.
// Moved to a method it takes before the day, autopay charges it after all.
func TestAutopayLeavesAnInvoiceThatDoesNotTakeItsMethod(t *testing.T) {
	for _, tt := range []struct {
		name, kind, off string
		state           string
		pass            payments.AutopayPass
	}{
		{"by card", models.MethodCard, models.MethodCard, models.AutopayStopped, payments.AutopayPass{}},
		{"from a bank account", models.MethodBankAccount, models.MethodBankAccount, models.AutopayStopped, payments.AutopayPass{}},
		{"with PayPal", models.MethodPayPal, models.MethodPayPal, models.AutopayStopped, payments.AutopayPass{}},
		{"a way that is not its method's", models.MethodCard, models.MethodPayPal, models.AutopayWaiting,
			payments.AutopayPass{Tried: 1, Charged: 1}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := savingPal(t)
			_, inv := p.chargesKind(t, tt.kind)
			got := p.chooses(t, *inv.Number, true, tt.off)
			if err := p.svc.AutopayStands(t.Context(), p.db, &got); err != nil || got.AutopayState != tt.state {
				t.Errorf("waiting for its day, it reads as %q, %v, want %q", got.AutopayState, err, tt.state)
			}
			pass(t, p.svc, "2026-12-08", tt.pass)
			got = p.reread(t, inv)
			if tries := p.autopayTries(t); len(tries) != tt.pass.Tried {
				t.Errorf("%d tries made, want %d", len(tries), tt.pass.Tried)
			}
			if stopped := got.AutopayState == models.AutopayStopped; stopped != (tt.state == models.AutopayStopped) {
				t.Errorf("after its day, autopay is %q with it", got.AutopayState)
			}
		})
	}
}

// What an invoice says of paying online names the ways it takes alone, with
// the fees of those, and nothing of a check once that is turned off; with
// every way online turned off it says nothing of paying online, and so how to
// pay by check, whatever was turned off.
func TestHowAnInvoiceSaysItIsPaid(t *testing.T) {
	card, pal, bank := models.MethodCard, models.MethodPayPal, models.MethodBankAccount
	p := withPayPal(t)
	p.rules.v.Payments.CardFeeFixed, p.rules.v.Payments.PayPalFeeFixed = 30, 49
	for _, tt := range []struct {
		name string
		off  []string
		want *models.SentPaying
	}{
		{"every way", nil, &models.SentPaying{
			Methods: []string{card, pal, bank}, FeeRate: 3000, FeeFixed: 30, PayPalFeeRate: 3500, PayPalFeeFixed: 49,
		}},
		{"no card", []string{card}, &models.SentPaying{
			Methods: []string{pal, bank}, PayPalFeeRate: 3500, PayPalFeeFixed: 49,
		}},
		{"a card alone", []string{models.WayByHand, bank, pal}, &models.SentPaying{
			Methods: []string{card}, FeeRate: 3000, FeeFixed: 30, OnlineOnly: true,
		}},
		{"a bank account or a check", []string{card, pal}, &models.SentPaying{Methods: []string{bank}}},
		{"a check alone", []string{card, pal, bank}, nil},
		{"nothing at all", models.InvoiceWays, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			inv := models.Invoice{Currency: "USD"}
			inv.TurnOff(tt.off)
			if tt.want != nil {
				tt.want.Site = p.svc.Paying("USD").Site
			}
			if got := p.svc.PayingOn(inv, p.harbor); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("says %+v, want %+v", got, tt.want)
			}
		})
	}
	p.rules.v.Payments = settings.Payments{}
	if got := p.svc.PayingOn(models.Invoice{Currency: "USD"}, p.harbor); got != nil {
		t.Errorf("with nothing offered, says %+v", got)
	}
}
