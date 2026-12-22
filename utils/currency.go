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

package utils

import (
	"slices"
	"strings"
)

// currencies are the ones BillCycle bills in: those that Stripe takes by
// card, and that PayPal takes too, but for a few PayPal does not take from a
// business like this one, or takes only in whole units where BillCycle keeps
// cents (services/payments offers no PayPal for those). Nothing is ever
// converted, so a currency no provider takes would leave a customer with
// nothing to pay with but a bank transfer.
//
// They are ISO 4217 codes, the ones Settings › General's drawing offers
// first, then the rest in alphabetical order, which is the order admin lists
// them in.
var currencies = []string{
	"USD", "CAD", "EUR", "GBP", "AUD", "MXN",
	"BRL", "CHF", "CNY", "CZK", "DKK", "HKD", "HUF", "ILS", "JPY", "KRW", "MYR", "NOK", "NZD", "PHP", "PLN", "SEK",
	"SGD", "THB", "TWD",
}

// Currencies is every currency BillCycle bills in, as ISO codes in admin's
// order. The caller has its own copy.
func Currencies() []string { return slices.Clone(currencies) }

// IsCurrency reports whether code is a currency BillCycle bills in. It wants
// the code as ISO writes it, in capitals.
func IsCurrency(code string) bool { return slices.Contains(currencies, code) }

// NormalizeCurrency is a currency code as ISO writes it, from however it was
// typed: " usd " is USD. It does not say whether it is one (IsCurrency).
func NormalizeCurrency(code string) string { return strings.ToUpper(strings.TrimSpace(code)) }

// CurrencyPlaces is how many places a currency's minor units take after the
// point: 0 for the yen and the won, which have none, and 2 for every other
// currency here.
// An amount travels as a whole number of minor units, so this is what turns
// it into the amount a person reads. The interface has the same rule
// (currencyPlaces in frontend/src/utils/money.ts), as browsers do not agree
// on one.
func CurrencyPlaces(code string) int {
	switch code {
	case "JPY", "KRW":
		return 0
	}
	return 2
}
