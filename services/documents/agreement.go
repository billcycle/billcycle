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
	"strings"

	"github.com/billcycle/billcycle/models"
)

// AgreementTerms are what the words a customer agrees to for autopay name:
// whom they let charge, what, when, and the card fee each card payment adds.
type AgreementTerms struct {
	// Business is the business's name, which the customer lets charge them.
	Business string
	// Method is the saved card or bank account it charges, by what of it is
	// shown, or nil for one being saved, which is named by its Kind: a card,
	// a bank account, or either ("") while the customer has not chosen.
	Method *models.PaymentMethod
	Kind   string
	// ChargeOn is the day each invoice is charged, one of the models'
	// ChargeOn days.
	ChargeOn string
	// FeeRate and FeeFixed are the card fee's terms, a percent in
	// thousandths of one and an amount in minor units of Currency; both 0
	// when there is none. Banks says whether a bank account can pay too, as
	// the words then say it has none.
	FeeRate  int
	FeeFixed int64
	Currency string
	Banks    bool
}

// Agreement is what a customer agrees to when they turn autopay on, in lang
// (English when there is no catalog for it), as the portal shows it and the
// agreement keeps it: "You let Fjord Works charge Visa ••4242 for each of your
// subscription invoices on the day it is issued. You can turn this off at any
// time in the portal.", then, for what can be a card, the card fee, each a
// paragraph of its own, separated by a blank line.
func (s *Service) Agreement(lang string, t AgreementTerms) string {
	w, ok := s.words[lang]
	if !ok {
		w = s.words[fallback]
	}
	kind, method := t.Kind, ""
	if t.Method != nil {
		kind = t.Method.Kind
		method = w.paidWith(models.Payment{
			Method: t.Method.Kind, CardBrand: t.Method.CardBrand, BankName: t.Method.BankName,
			Last4: t.Method.Last4,
		})
	}
	switch {
	case method != "":
	case kind == models.MethodCard || kind == models.MethodBankAccount:
		method = w.t("agreement." + kind)
	default:
		method = w.t("agreement.either")
	}
	said := []string{w.t("agreement.words", "business", t.Business, "method", method,
		"when", w.t("agreement."+t.ChargeOn))}
	if kind != models.MethodBankAccount && (t.FeeRate > 0 || t.FeeFixed > 0) {
		d := &doc{w: w, currency: t.Currency}
		key := "agreement.fee"
		if t.Banks {
			key = "agreement.feeBank"
		}
		said = append(said, w.t(key, "fee", d.feeTerms(t.FeeRate, t.FeeFixed)))
	}
	return strings.Join(said, "\n\n")
}

// QuoteTerms are BillCycle's own terms on quotes, in lang (English when
// there is no catalog for it): what a customer agrees to as they approve a
// quote while Settings › Invoices & quotes has no words of the business's.
func (s *Service) QuoteTerms(lang string) string {
	w, ok := s.words[lang]
	if !ok {
		w = s.words[fallback]
	}
	return w.t("quote.terms")
}
