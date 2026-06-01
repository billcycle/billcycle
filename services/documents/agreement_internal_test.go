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
)

// TestAgreement checks the words a customer agrees to for autopay: the
// portal's, naming the method by what of it is shown, or by its kind while it
// is being saved, the day, and the card fee for what can be a card.
func TestAgreement(t *testing.T) {
	s := service(t)
	visa := &models.PaymentMethod{Kind: models.MethodCard, CardBrand: "visa", Last4: "4242"}
	bank := &models.PaymentMethod{Kind: models.MethodBankAccount, BankName: "Ledyard Bank", Last4: "3307"}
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
	}
	for _, tt := range tests {
		for _, lang := range []string{"en", "xx"} {
			t.Run(tt.name+" in "+lang, func(t *testing.T) {
				if got := s.Agreement(lang, tt.in); got != tt.want {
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
