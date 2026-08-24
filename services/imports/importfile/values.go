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

package importfile

import (
	"strconv"
	"strings"
	"time"

	"github.com/billcycle/billcycle/utils"
)

// Money is an amount as a file writes it: a decimal string in the
// currency's major units, "1234.50", with a minus sign only where the field
// may be below zero. It is a string, never a JSON number, so that no
// program between BillCycle and the file rounds it through a float.
type Money string

// Qty is a quantity as a file writes it: a decimal string with at most
// three places, "1.5", as BillCycle keeps a quantity in thousandths.
type Qty string

// Pct is a percentage as a file writes it: a decimal string from 0 to 100
// with at most three places, "6.25", as BillCycle keeps a rate in
// thousandths of a percent.
type Pct string

// maxDigits is the most digits an amount may have before its point: more
// than the largest amount BillCycle keeps, and few enough that every one
// fits in minor units.
const maxDigits = 15

// Minor is m in minor units of currency: 1234.50 US dollars is 123450.
// False is an amount not written as one, or with more places than the
// currency's minor unit has (utils.CurrencyPlaces).
func (m Money) Minor(currency string) (int64, bool) {
	return scaled(string(m), utils.CurrencyPlaces(currency), true)
}

// Thousandths is q in thousandths, as BillCycle keeps a quantity, or false
// when it is not a quantity written as one.
func (q Qty) Thousandths() (int64, bool) { return scaled(string(q), 3, false) }

// Thousandths is p in thousandths of a percent, as BillCycle keeps a rate,
// or false when it is not a percentage from 0 to 100 written as one.
func (p Pct) Thousandths() (int, bool) {
	n, ok := scaled(string(p), 3, false)
	if !ok || n > 100_000 {
		return 0, false
	}
	return int(n), true
}

// MoneyOf is minor units of currency as a file writes them: 123450 US
// dollars is "1234.50", and 1234 yen "1234".
func MoneyOf(minor int64, currency string) Money {
	return Money(unscaled(minor, utils.CurrencyPlaces(currency)))
}

// QtyOf is a quantity in thousandths as a file writes it: 1500 is "1.5".
func QtyOf(thousandths int64) Qty { return Qty(trimmed(unscaled(thousandths, 3))) }

// PctOf is a rate in thousandths of a percent as a file writes it: 6250 is
// "6.25".
func PctOf(thousandths int) Pct { return Pct(trimmed(unscaled(int64(thousandths), 3))) }

// scaled is s, a decimal string, times ten to the power places, or false
// when s is not one (decimal), or has more places than that.
func scaled(s string, places int, signed bool) (int64, bool) {
	negative, whole, frac, ok := decimal(s, signed)
	if !ok || len(strings.TrimRight(frac, "0")) > places {
		return 0, false
	}
	frac = strings.TrimRight(frac, "0")
	frac += strings.Repeat("0", places-len(frac))
	// No more than maxDigits and three places ever come to more than an
	// int64 holds.
	n, _ := strconv.ParseInt(whole+frac, 10, 64)
	if negative {
		n = -n
	}
	return n, true
}

// decimal is s, a decimal string, in its parts: whether it is below zero,
// and the digits before and after its point; false when it is not one,
// has more than maxDigits before its point, or has a minus sign where
// signed is false.
func decimal(s string, signed bool) (negative bool, whole, frac string, ok bool) {
	whole, frac, dotted := strings.Cut(s, ".")
	negative = strings.HasPrefix(whole, "-")
	if negative {
		whole = whole[1:]
	}
	switch {
	case negative && !signed:
		return false, "", "", false
	case whole == "" || len(whole) > maxDigits || !digits(whole):
		return false, "", "", false
	case dotted && (frac == "" || !digits(frac)):
		return false, "", "", false
	}
	return negative, whole, frac, true
}

// digits reports whether s is all decimal digits.
func digits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// unscaled is n, a number of units ten to the power places to the whole,
// as a decimal string with every place written: 123450 at 2 is "1234.50".
func unscaled(n int64, places int) string {
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	s := strconv.FormatInt(n, 10)
	if places == 0 {
		return sign + s
	}
	if len(s) <= places {
		s = strings.Repeat("0", places-len(s)+1) + s
	}
	return sign + s[:len(s)-places] + "." + s[len(s)-places:]
}

// trimmed is a decimal string with a point without the zeros its places
// end with, nor its point when none is left: "1.500" is "1.5", and "2.000"
// is "2".
func trimmed(s string) string { return strings.TrimSuffix(strings.TrimRight(s, "0"), ".") }

// IsDay reports whether s is a day as a file writes it: 2026-12-04.
func IsDay(s string) bool {
	d, err := time.Parse(time.DateOnly, s)
	return err == nil && d.Format(time.DateOnly) == s
}

// Instant is s, a moment as a file writes it, in RFC 3339 with its offset,
// "2026-12-04T10:15:00-05:00", or false when it is not one.
func Instant(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, s)
	return t, err == nil
}
