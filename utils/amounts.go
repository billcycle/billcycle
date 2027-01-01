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
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// typedAmount is an amount as a reader of any language types one: digits,
// with a mark between the thousands or none, and up to two places after a
// point or a comma. Three digits after a mark are thousands whichever mark it
// is, because no amount has three places.
var typedAmount = regexp.MustCompile(`^(\d{1,3}(?:[.,'’]\d{3})+|\d+)(?:[.,](\d{1,2}))?$`)

// moreSigns are what people put beside an amount that no language's own way
// of writing one has, as they are typed: in small letters.
var moreSigns = []string{"円", "元", "원", "kr", "kr.", "kč", "ft"}

// AmountTyped reads text as an amount that somebody is looking for, in the
// way of any of the languages, with its currency's sign on either side of it
// or left out: "$1,250", "1.250,00 €", "1 250 zł". It is the amount's whole
// units and its hundredths, and ok is false when text is no amount.
func AmountTyped(text string) (whole, hundredths int64, ok bool) {
	m := typedAmount.FindStringSubmatch(withoutSign(plainly(text)))
	if m == nil {
		return 0, 0, false
	}
	whole, err := strconv.ParseInt(strings.NewReplacer(".", "", ",", "", "'", "", "’", "").Replace(m[1]), 10, 64)
	if err != nil || whole >= math.MaxInt64/100 {
		return 0, 0, false
	}
	if m[2] != "" {
		hundredths, _ = strconv.ParseInt((m[2] + "0")[:2], 10, 64)
	}
	return whole, hundredths, true
}

// plainly is text in small letters with no spaces in it, and with the
// letters, digits and marks that a Japanese or Chinese keyboard types as wide
// as its own characters in their plain form.
func plainly(text string) string {
	return strings.ToLower(strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return -1
		case r >= '！' && r <= '～':
			return r - '！' + '!'
		case r == '￥':
			return '¥'
		case r == '￦':
			return '₩'
		}
		return r
	}, text))
}

// withoutSign is text without the sign or the code of a currency BillCycle
// bills in, at either end of it, as any of the languages writes it. The
// longest that fits is taken, or "US$" would leave the letters US behind.
func withoutSign(text string) string {
	longest := ""
	try := func(sign string) {
		if len(sign) > len(longest) && (strings.HasPrefix(text, sign) || strings.HasSuffix(text, sign)) {
			longest = sign
		}
	}
	for _, sign := range moreSigns {
		try(sign)
	}
	for _, c := range Currencies() {
		try(plainly(c))
		try(plainly(signs[c]))
		for _, s := range styles {
			try(plainly(s.signs[c]))
		}
	}
	return strings.TrimSuffix(strings.TrimPrefix(text, longest), longest)
}
