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

package documents

import (
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// TestAgreement checks the words a customer agrees to for autopay: the
// portal's, naming the method by what of it is shown, or by its kind while it
// is being saved, the day, and the fee of what it can be: a card's, a PayPal
// account's, or both, for one not chosen yet while a PayPal account can be
// saved.
func TestAgreement(t *testing.T) {
	s := service(t)
	visa := &models.PaymentMethod{Kind: models.MethodCard, CardBrand: "visa", Last4: "4242"}
	bank := &models.PaymentMethod{Kind: models.MethodBankAccount, BankName: "Ledyard Bank", Last4: "3307"}
	stay := &models.PaymentMethod{Kind: models.MethodPayPal, PayerEmail: "stay@blueheroninn.example"}
	const off = " You can turn this off at any time in the portal."
	tests := []struct {
		name string
		in   AgreementTerms
		want string
	}{
		{"a saved card, on the day it is issued, with the fee",
			AgreementTerms{Business: "Fjord Works", Method: visa, ChargeOn: models.ChargeOnIssued, FeeRate: 3000,
				Currency: "USD", Banks: true},
			"You let Fjord Works charge Visa ••4242 for each of your subscription invoices on the day it is issued." +
				off + "\n\nA 3% card fee is added to each card payment. A bank account has none."},
		{"a saved card where no bank account can pay",
			AgreementTerms{Business: "Fjord Works", Method: visa, ChargeOn: models.ChargeOnDue, FeeRate: 2900,
				FeeFixed: 30, Currency: "USD"},
			"You let Fjord Works charge Visa ••4242 for each of your subscription invoices on its due date." + off +
				"\n\nA 2.9% + $0.30 card fee is added to each card payment."},
		{"a saved bank account, which has no fee",
			AgreementTerms{Business: "Fjord Works", Method: bank, ChargeOn: models.ChargeOnIssued, FeeRate: 3000,
				Currency: "USD", Banks: true},
			"You let Fjord Works charge Ledyard Bank ••3307 for each of your subscription invoices on the day it is " +
				"issued." + off},
		{"a card being saved, with no fee",
			AgreementTerms{Business: "Fjord Works", Kind: models.MethodCard, ChargeOn: models.ChargeOnIssued,
				Currency: "USD"},
			"You let Fjord Works charge this card for each of your subscription invoices on the day it is issued." + off},
		{"a bank account being saved",
			AgreementTerms{Business: "Fjord Works", Kind: models.MethodBankAccount, ChargeOn: models.ChargeOnDue,
				FeeRate: 3000, Currency: "USD", Banks: true},
			"You let Fjord Works charge this bank account for each of your subscription invoices on its due date." + off},
		{"either, not yet chosen, with a fixed fee alone",
			AgreementTerms{Business: "Fjord Works", ChargeOn: models.ChargeOnIssued, FeeFixed: 50, Currency: "USD",
				Banks: true},
			"You let Fjord Works charge this card or bank account for each of your subscription invoices on the day " +
				"it is issued." + off + "\n\nA $0.50 card fee is added to each card payment. A bank account has none."},
		{"a saved PayPal account, by its address, with PayPal's fee",
			AgreementTerms{Business: "Fjord Works", Method: stay, ChargeOn: models.ChargeOnIssued, FeeRate: 3000,
				PayPalRate: 3500, Currency: "USD", Banks: true, PayPal: true},
			"You let Fjord Works charge the PayPal account stay@blueheroninn.example for each of your subscription " +
				"invoices on the day it is issued." + off +
				"\n\nA 3.5% processing fee is added to each PayPal payment."},
		{"a saved PayPal account with no address, and no fee",
			AgreementTerms{Business: "Fjord Works", Method: &models.PaymentMethod{Kind: models.MethodPayPal},
				ChargeOn: models.ChargeOnDue, FeeRate: 3000, Currency: "USD"},
			"You let Fjord Works charge this PayPal account for each of your subscription invoices on its due date." +
				off},
		{"a PayPal account being saved",
			AgreementTerms{Business: "Fjord Works", Kind: models.MethodPayPal, ChargeOn: models.ChargeOnIssued,
				FeeRate: 3000, PayPalRate: 3500, PayPalFixed: 30, Currency: "USD", PayPal: true},
			"You let Fjord Works charge this PayPal account for each of your subscription invoices on the day it is " +
				"issued." + off + "\n\nA 3.5% + $0.30 processing fee is added to each PayPal payment."},
		{"any of the three, not yet chosen, with both fees",
			AgreementTerms{Business: "Fjord Works", ChargeOn: models.ChargeOnIssued, FeeRate: 3000, PayPalRate: 3500,
				Currency: "USD", Banks: true, PayPal: true},
			"You let Fjord Works charge this card, bank account or PayPal account for each of your subscription " +
				"invoices on the day it is issued." + off + "\n\nA 3% card fee is added to each card payment, and " +
				"3.5% to each PayPal payment. A bank account has none."},
		{"a card or a PayPal account, with both fees",
			AgreementTerms{Business: "Fjord Works", ChargeOn: models.ChargeOnDue, FeeRate: 3000, PayPalRate: 3500,
				Currency: "USD", PayPal: true},
			"You let Fjord Works charge this card or PayPal account for each of your subscription invoices on its " +
				"due date." + off + "\n\nA 3% card fee is added to each card payment, and 3.5% to each PayPal payment."},
		{"either, with PayPal's fee alone",
			AgreementTerms{Business: "Fjord Works", ChargeOn: models.ChargeOnIssued, PayPalRate: 3500, Currency: "USD",
				Banks: true, PayPal: true},
			"You let Fjord Works charge this card, bank account or PayPal account for each of your subscription " +
				"invoices on the day it is issued." + off + "\n\nA 3.5% processing fee is added to each PayPal payment."},
		{"either, with the card's fee alone",
			AgreementTerms{Business: "Fjord Works", ChargeOn: models.ChargeOnIssued, FeeRate: 3000, Currency: "USD",
				PayPal: true},
			"You let Fjord Works charge this card or PayPal account for each of your subscription invoices on the " +
				"day it is issued." + off + "\n\nA 3% card fee is added to each card payment."},
		{"a card being saved while PayPal could be, with the card's fee alone",
			AgreementTerms{Business: "Fjord Works", Kind: models.MethodCard, ChargeOn: models.ChargeOnIssued,
				FeeRate: 3000, PayPalRate: 3500, Currency: "USD", PayPal: true},
			"You let Fjord Works charge this card for each of your subscription invoices on the day it is issued." +
				off + "\n\nA 3% card fee is added to each card payment."},
	}
	for _, tt := range tests {
		for _, l := range []utils.Locale{"en", "sv"} {
			t.Run(tt.name+" in "+string(l), func(t *testing.T) {
				if got := s.Agreement(l, tt.in); got != tt.want {
					t.Errorf("got\n%q\nwant\n%q", got, tt.want)
				}
			})
		}
	}
}

// TestQuoteTerms checks BillCycle's own terms on quotes, which are the
// interface's too (frontend's invoicing.termsWords), in a language with a
// catalog and in one without, which falls back to English.
func TestQuoteTerms(t *testing.T) {
	s := service(t)
	const want = "Approving this quote accepts the work and the prices above. What approving starts is listed with it."
	for _, lang := range []string{"en", "tlh"} {
		t.Run(lang, func(t *testing.T) {
			if got := s.QuoteTerms(lang); got != want {
				t.Errorf("QuoteTerms(%q) = %q, want %q", lang, got, want)
			}
		})
	}
}
