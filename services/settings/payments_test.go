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

package settings

import (
	"slices"
	"testing"

	"github.com/billcycle/billcycle/apierr"
)

// A card's fee is a percent to two places and a fixed amount, both small, and
// something when it is on, and so is PayPal's, checked alike and refused by
// its own names; the wording is a note's length; the least part
// payment is never less than nothing; and the methods recorded by hand are
// some of those BillCycle knows, one at least. Anything else is refused, said
// in words by what it is called.
func TestHowCustomersPay(t *testing.T) {
	tests := []struct {
		name    string
		change  func(*Payments)
		setting string // "" when it passes
		says    string
	}{
		{"as first start leaves them", func(*Payments) {}, "", ""},
		{"a fee of 2.9% and 30 cents", func(p *Payments) { p.CardFee, p.CardFeePercent, p.CardFeeFixed = true, 2.9, 30 }, "", ""},
		{"a fixed fee alone", func(p *Payments) { p.CardFee, p.CardFeePercent, p.CardFeeFixed = true, 0, 50 }, "", ""},
		{"no fee, and nothing in it", func(p *Payments) { p.CardFeePercent = 0 }, "", ""},
		{"every method, written anyhow", func(p *Payments) { p.HandMethods = " Cash, other,check ,transfer,cash" }, "", ""},
		{"a PayPal fee of 3.49% and 49 cents", func(p *Payments) {
			p.PayPalFee, p.PayPalFeePercent, p.PayPalFeeFixed = true, 3.49, 49
		}, "", ""},
		{"PayPal offered with no fee", func(p *Payments) { p.CardFee, p.OfferPayPal, p.PayPalFee = true, true, false }, "", ""},
		{"a PayPal fee of nothing", func(p *Payments) { p.PayPalFee, p.PayPalFeePercent = true, 0 }, "paypal_fee_percent",
			"The PayPal fee's percent or the fixed amount must be more than nothing, or the fee turned off."},
		{"a PayPal fee to three places", func(p *Payments) { p.PayPalFeePercent = 3.495 }, "paypal_fee_percent",
			"The PayPal fee's percent must be from 0 to 10, to two decimal places at most."},
		{"a PayPal fee over a tenth", func(p *Payments) { p.PayPalFeePercent = 11 }, "paypal_fee_percent",
			"The PayPal fee's percent must be from 0 to 10, to two decimal places at most."},
		{"a PayPal fixed amount less than none", func(p *Payments) { p.PayPalFeeFixed = -1 }, "paypal_fee_fixed",
			"The PayPal fee's fixed amount must be from 0 to 10000 of the currency's smallest unit."},
		{"a PayPal wording too long", func(p *Payments) { p.PayPalFeeWording = string(make([]rune, maxNote+1)) },
			"paypal_fee_wording", "What the customer reads about the PayPal fee is at most 1000 characters."},
		{"a fee of nothing", func(p *Payments) { p.CardFee, p.CardFeePercent = true, 0 }, "card_fee_percent",
			"The card fee's percent or the fixed amount must be more than nothing, or the fee turned off."},
		{"three places", func(p *Payments) { p.CardFeePercent = 2.955 }, "card_fee_percent",
			"The card fee's percent must be from 0 to 10, to two decimal places at most."},
		{"less than none", func(p *Payments) { p.CardFeePercent = -1 }, "card_fee_percent",
			"The card fee's percent must be from 0 to 10, to two decimal places at most."},
		{"a tenth and more", func(p *Payments) { p.CardFeePercent = 10.5 }, "card_fee_percent",
			"The card fee's percent must be from 0 to 10, to two decimal places at most."},
		{"a fixed amount less than none", func(p *Payments) { p.CardFeeFixed = -1 }, "card_fee_fixed",
			"The card fee's fixed amount must be from 0 to 10000 of the currency's smallest unit."},
		{"a fixed amount of more than $100", func(p *Payments) { p.CardFeeFixed = 10_001 }, "card_fee_fixed",
			"The card fee's fixed amount must be from 0 to 10000 of the currency's smallest unit."},
		{"a wording too long", func(p *Payments) { p.CardFeeWording = string(make([]rune, maxNote+1)) }, "card_fee_wording",
			"What the customer reads about the card fee is at most 1000 characters."},
		{"a least of less than none", func(p *Payments) { p.PartPaymentLeast = -1 }, "part_payment_least",
			"The least part payment must be from 0 to 10000000 of the currency's smallest unit."},
		{"a least of more than any invoice", func(p *Payments) { p.PartPaymentLeast = maxPartLeast + 1 }, "part_payment_least",
			"The least part payment must be from 0 to 10000000 of the currency's smallest unit."},
		{"a method BillCycle has not", func(p *Payments) { p.HandMethods = "check,barter" }, "hand_methods",
			"The methods recorded by hand must be some of: check, transfer, cash, other."},
		{"no method at all", func(p *Payments) { p.HandMethods = " , " }, "hand_methods",
			"The methods recorded by hand must keep one at least, for a payment that came some other way."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := defaults()
			tt.change(&v.Payments)
			v = tidy(v)
			err := check(SectionPayments, v)
			if tt.setting == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			e, ok := apierr.As(err)
			if !ok || e.Code != apierr.CodeValidation || e.Details["setting"] != tt.setting || e.Message != tt.says {
				t.Fatalf("check = %v, want %s refused saying %q", err, tt.setting, tt.says)
			}
		})
	}
}

// The least part a customer may pay is one minor unit while none is set, and
// none at all while part payments are off, whatever is set.
func TestTheLeastPartACustomerMayPay(t *testing.T) {
	for _, tt := range []struct {
		name  string
		on    bool
		least int
		want  int64
	}{
		{"parts off", false, 5000, 0},
		{"a least set", true, 5000, 5000},
		{"no least set", true, 0, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Payments{PartPayments: tt.on, PartPaymentLeast: tt.least}).Least(); got != tt.want {
				t.Errorf("Least() = %d, want %d", got, tt.want)
			}
		})
	}
}

// A first start offers cards and bank accounts with no fee, and PayPal, with
// saved accounts and no fee, once it is connected; it takes each invoice in
// full, and records checks, transfers and others by hand. The
// methods are kept each once, in the order Record a payment offers them,
// whatever order and case they came in.
func TestPaymentsAsFirstStartLeavesThem(t *testing.T) {
	p := defaults().Payments
	if !p.OfferCards || !p.OfferBankAccounts || p.CardFee || p.CardFeePercent != 3 || p.CardFeeFixed != 0 ||
		!p.OfferPayPal || !p.PayPalSaving || p.PayPalFee || p.PayPalFeePercent != 3.5 || p.PayPalFeeFixed != 0 ||
		p.PayPalFeeWording != "" ||
		p.PartPayments || p.PartPaymentLeast != 100 || !slices.Equal(p.Hand(), []string{"check", "transfer", "other"}) {
		t.Errorf("first start = %+v", p)
	}
	s := newService(t, openDB(t), Options{})
	saved, err := s.Save(t.Context(), edit(SectionPayments, map[string]any{
		"hand_methods": "Other, cash,check,cash", "card_fee_wording": "  A fee is added.  \n",
		"paypal_fee_wording": "\tPayPal adds one too. ",
	}))
	if err != nil {
		t.Fatal(err)
	}
	got := saved.Values.Payments
	if !slices.Equal(got.Hand(), []string{"check", "cash", "other"}) || got.CardFeeWording != "A fee is added." ||
		got.PayPalFeeWording != "PayPal adds one too." {
		t.Errorf("saved = %+v", got)
	}
}
