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
// whom they let charge, what, when, and the fee each card payment, or each
// PayPal payment, adds.
type AgreementTerms struct {
	// Business is the business's name, which the customer lets charge them.
	Business string
	// Method is the saved card, bank account or PayPal account it charges,
	// by what of it is shown, or nil for one being saved, which is named by
	// its Kind: a card, a bank account, a PayPal account, or any of those
	// autopay may charge ("") while the customer has not chosen.
	Method *models.PaymentMethod
	Kind   string
	// ChargeOn is the day each invoice is charged, one of the models'
	// ChargeOn days.
	ChargeOn string
	// FeeRate and FeeFixed are the card fee's terms, a percent in
	// thousandths of one and an amount in minor units of Currency; both 0
	// when there is none. PayPalRate and PayPalFixed are PayPal's fee's, the
	// same way. Banks says whether a bank account can pay too, as the words
	// then say it has none, and PayPal whether a PayPal account can be saved
	// for autopay now, as the words for one not chosen yet then name it, and
	// its fee.
	FeeRate     int
	FeeFixed    int64
	PayPalRate  int
	PayPalFixed int64
	Currency    string
	Banks       bool
	PayPal      bool
}

// Agreement is what a customer agrees to when they turn autopay on, in lang
// (English when there is no catalog for it), as the portal shows it and the
// agreement keeps it: "You let Fjord Works charge Visa ••4242 for each of your
// subscription invoices on the day it is issued. You can turn this off at any
// time in the portal.", then the fee of what is charged, each a paragraph of
// its own, separated by a blank line: a card's, a PayPal account's, or both
// for one not chosen yet that may be either. A bank account has none.
func (s *Service) Agreement(lang string, t AgreementTerms) string {
	w, ok := s.words[lang]
	if !ok {
		w = s.words[fallback]
	}
	kind, method := t.Kind, ""
	switch {
	case t.Method != nil && t.Method.Kind == models.MethodPayPal:
		// A PayPal account is named by its address, which is all of it
		// shown, as "PayPal" alone would name no account in particular.
		kind, method = models.MethodPayPal, w.t("agreement.paypal")
		if t.Method.PayerEmail != "" {
			method = w.t("agreement.paypalAccount", "email", t.Method.PayerEmail)
		}
	case t.Method != nil:
		kind = t.Method.Kind
		method = w.paidWith(models.Payment{
			Method: t.Method.Kind, CardBrand: t.Method.CardBrand, BankName: t.Method.BankName,
			Last4: t.Method.Last4,
		})
	case kind == models.MethodCard || kind == models.MethodBankAccount || kind == models.MethodPayPal:
		method = w.t("agreement." + kind)
	case t.PayPal && t.Banks:
		method = w.t("agreement.any")
	case t.PayPal:
		method = w.t("agreement.cardOrPayPal")
	default:
		method = w.t("agreement.either")
	}
	said := []string{w.t("agreement.words", "business", t.Business, "method", method,
		"when", w.t("agreement."+t.ChargeOn))}
	d := &doc{w: w, currency: t.Currency}
	card := t.FeeRate > 0 || t.FeeFixed > 0
	pal := t.PayPalRate > 0 || t.PayPalFixed > 0
	cardFee, palFee := d.feeTerms(t.FeeRate, t.FeeFixed), d.feeTerms(t.PayPalRate, t.PayPalFixed)
	bank := ""
	if t.Banks {
		bank = "Bank"
	}
	switch {
	case kind == models.MethodBankAccount:
	case kind == models.MethodPayPal:
		if pal {
			said = append(said, w.t("agreement.feePayPal", "fee", palFee))
		}
	case kind != models.MethodCard && t.PayPal && card && pal:
		said = append(said, w.t("agreement.feeBoth"+bank, "fee", cardFee, "paypal", palFee))
	case kind != models.MethodCard && t.PayPal && pal:
		said = append(said, w.t("agreement.feePayPal", "fee", palFee))
	case card:
		said = append(said, w.t("agreement.fee"+bank, "fee", cardFee))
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
