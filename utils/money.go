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
	"strconv"
	"strings"
)

// signs are each currency's sign as English writes it before an amount,
// with the space that follows a code. They are what a browser in American
// English writes, which is how the pages write money, so that an email or a
// PDF says an amount as the invoice on screen does: "CA$1,038.69", "CHF
// 1,038.69", the space one that never breaks.
var signs = map[string]string{
	"USD": "$", "CAD": "CA$", "EUR": "€", "GBP": "£", "AUD": "A$", "MXN": "MX$", "BRL": "R$",
	"CHF": "CHF ", "CNY": "CN¥", "CZK": "CZK ", "DKK": "DKK ", "HKD": "HK$", "HUF": "HUF ",
	"ILS": "₪", "JPY": "¥", "KRW": "₩", "MYR": "MYR ", "NOK": "NOK ", "NZD": "NZ$", "PHP": "₱", "PLN": "PLN ",
	"SEK": "SEK ", "SGD": "SGD ", "THB": "THB ", "TWD": "NT$",
}

// Money is an amount in minor units of currency as English writes it for
// people to read, in an email, a PDF or a message on screen: "$1,038.69",
// "¥103,869", and "−€12.50" for an amount taken off, with the minus sign
// (U+2212) the pages and the drawings write rather than a hyphen. A currency
// BillCycle does not offer is written with its code. What a program reads,
// such as the API's amounts, is the number, never these words.
func Money(minor int64, currency string) string {
	sign, ok := signs[currency]
	if !ok {
		sign = currency + " "
	}
	minus := ""
	if minor < 0 {
		minus, minor = "\u2212", -minor
	}
	places := CurrencyPlaces(currency)
	whole, part := minor, int64(0)
	if places > 0 {
		unit := int64(1)
		for range places {
			unit *= 10
		}
		whole, part = minor/unit, minor%unit
	}
	out := minus + sign + grouped(whole)
	if places > 0 {
		out += "." + strings.Repeat("0", places-len(strconv.FormatInt(part, 10))) + strconv.FormatInt(part, 10)
	}
	return out
}

// grouped is a whole number with its thousands marked by commas.
func grouped(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
