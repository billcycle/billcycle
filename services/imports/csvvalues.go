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

package imports

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/billcycle/billcycle/utils"
)

// The values of a CSV file are read as a spreadsheet writes them, each
// reader saying what it read, or why it read nothing, as the end of a
// sentence that names the column and what it holds ("Issued on is
// "13/25/2026", which is not a date with the month first, …").

// unreadable is why a value could not be read, as that sentence ends.
func unreadable(format string, args ...any) error { return fmt.Errorf(format, args...) }

// months are the months by their English names, in full and short.
var months = map[string]time.Month{
	"jan": time.January, "january": time.January, "feb": time.February, "february": time.February,
	"mar": time.March, "march": time.March, "apr": time.April, "april": time.April, "may": time.May,
	"jun": time.June, "june": time.June, "jul": time.July, "july": time.July, "aug": time.August,
	"august": time.August, "sep": time.September, "sept": time.September, "september": time.September,
	"oct": time.October, "october": time.October, "nov": time.November, "november": time.November,
	"dec": time.December, "december": time.December,
}

var (
	// isoDay is a day as 2026-12-07, or 2026/12/07, with a time after it
	// or none, as a spreadsheet writes when it was asked for when.
	isoDay = regexp.MustCompile(`^(\d{4})[-/](\d{1,2})[-/](\d{1,2})(?:[T ].*)?$`)
	// numericDay is a day as numbers alone, the year last: 12/07/2026,
	// 12.07.2026 or 12-07-2026, with the year in full or not.
	numericDay = regexp.MustCompile(`^(\d{1,2})[/.\-](\d{1,2})[/.\-](\d{2}|\d{4})$`)
	// dayOfMonth is a day of the month written with its ending or without:
	// 7, 07 or 7th.
	dayOfMonth = regexp.MustCompile(`^(\d{1,2})(?:st|nd|rd|th)?$`)
)

// errNotDay is a value that is no day in any way a day is written.
var errNotDay = unreadable("which is not a date: write it as 2026-12-07, or as Settings › General writes dates")

// readDay is the day typed, kept as 2026-12-07: written so, or with the
// month named, in either order (Dec 7, 2026; 7 December 2026); or in
// numbers alone, read as format, Settings › General's date format, writes
// them: with the day first for day_month_year, and else the month first,
// as 12/07/2026 is December 7. Which way round a day was read is never
// guessed row by row: it is how the business writes dates, and twoWays
// says when the day read could have been read the other way round, which
// the dry run says, with one of them. A day that cannot be one, as
// 13/25/2026, and a year not given in full, are refused.
func readDay(typed, format string) (day string, twoWays bool, err error) {
	t := strings.TrimSpace(typed)
	if m := isoDay.FindStringSubmatch(t); m != nil {
		day, ok := dayOf(m[1], m[2], m[3])
		if !ok {
			return "", false, errNotDay
		}
		return day, false, nil
	}
	dayFirst := format == "day_month_year"
	if m := numericDay.FindStringSubmatch(t); m != nil {
		if len(m[3]) == 2 {
			return "", false, unreadable("which does not give the year in full, as 2026")
		}
		month, ofMonth := m[1], m[2]
		if dayFirst {
			month, ofMonth = ofMonth, month
		}
		day, ok := dayOf(m[3], month, ofMonth)
		if !ok {
			if dayFirst {
				return "", false, unreadable("which is not a date with the day first, as Settings › General's date " +
					"format has it")
			}
			return "", false, unreadable("which is not a date with the month first, as Settings › General's date " +
				"format has it")
		}
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[2])
		return day, a != b && a <= 12 && b <= 12, nil
	}
	return namedDay(t)
}

// namedDay is the day typed, with its month named, its day and its year
// in either order around it, kept as 2026-12-07.
func namedDay(t string) (string, bool, error) {
	parts := strings.FieldsFunc(strings.ToLower(t), func(r rune) bool {
		return unicode.IsSpace(r) || r == ',' || r == '-' || r == '.' || r == '/'
	})
	if len(parts) != 3 {
		return "", false, errNotDay
	}
	var month time.Month
	var day, year string
	for _, p := range parts {
		if m, ok := months[p]; ok && month == 0 {
			month = m
		} else if d := dayOfMonth.FindStringSubmatch(p); d != nil && day == "" {
			day = d[1]
		} else if len(p) == 4 && year == "" && strings.Trim(p, "0123456789") == "" {
			year = p
		} else {
			return "", false, errNotDay
		}
	}
	// Three parts, each taking a place no other took, took all three.
	out, ok := dayOf(year, strconv.Itoa(int(month)), day)
	if !ok {
		return "", false, errNotDay
	}
	return out, false, nil
}

// dayOf is the day of year, month and day, each written in digits, kept as
// 2026-12-07; and whether there is such a day.
func dayOf(year, month, day string) (string, bool) {
	y, _ := strconv.Atoi(year)
	m, _ := strconv.Atoi(month)
	d, _ := strconv.Atoi(day)
	at := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	if at.Year() != y || int(at.Month()) != m || at.Day() != d {
		return "", false
	}
	return at.Format(time.DateOnly), true
}

// The ways an amount can fail to be one.
var (
	errNotAmount = unreadable("which is not an amount")
	errTooMuch   = unreadable("which is more than BillCycle takes")
)

// readMoney is the amount typed, in minor units of currency: as a
// spreadsheet writes money, with its currency's symbol or code on either
// side or none, spaces, and separators between thousands. The last point
// or comma followed by one or two digits is the decimal point, and every
// other one a separator, so 1,234.50 and 1.234,50 are both twelve hundred
// and thirty-four and a half, and 1,234 is twelve hundred and thirty-four;
// one after a lone 0 is the decimal point however many digits follow it,
// as 0.125. Parentheses round it, or a minus before or after it, make it
// below zero, which the caller refuses where it is not allowed. More
// decimal places than the currency has are refused, unless they are
// zeros, as is what is more than any amount BillCycle keeps.
func readMoney(typed, currency string) (int64, error) {
	t := strings.TrimSpace(typed)
	negative := strings.HasPrefix(t, "(") && strings.HasSuffix(t, ")")
	if negative {
		t = t[1 : len(t)-1]
	}
	// The currency, the sign and spaces come off either end.
	edge := func(r rune) bool {
		if r == '-' || r == '−' {
			negative = !negative
			return true
		}
		return unicode.IsLetter(r) || unicode.Is(unicode.Sc, r) || unicode.IsSpace(r)
	}
	t = strings.TrimRightFunc(strings.TrimLeftFunc(t, edge), edge)
	digits := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '\'' || r == '’' {
			return -1
		}
		return r
	}, t)
	whole, fraction, ok := splitNumber(digits)
	if !ok {
		return 0, errNotAmount
	}
	places := utils.CurrencyPlaces(currency)
	if extra := strings.TrimRight(fraction, "0"); len(extra) > places {
		return 0, unreadable("which has more decimal places than %s has", currency)
	}
	fraction = strings.TrimRight(fraction, "0")
	fraction += strings.Repeat("0", places-len(fraction))
	whole = strings.TrimLeft(whole, "0")
	if len(whole)+places > 15 {
		return 0, errTooMuch
	}
	n, _ := strconv.ParseInt("0"+whole+fraction, 10, 64)
	if n > maxAmount {
		return 0, errTooMuch
	}
	if negative {
		n = -n
	}
	return n, nil
}

// splitNumber is digits, a number as a spreadsheet writes it, its spaces
// taken out, as its whole part and its decimal places, each in digits
// alone; and whether it is a number. The last point or comma is its
// decimal point when one or two digits follow it, or when only a 0 comes
// before it; any other separates thousands, as every other one must, all
// alike, between groups of two or three digits (1,23,456 among them).
func splitNumber(digits string) (string, string, bool) {
	if digits == "" || strings.Trim(digits, "0123456789.,") != "" || !unicode.IsDigit(rune(digits[len(digits)-1])) {
		return "", "", false
	}
	whole, fraction, point := digits, "", ""
	if at := strings.LastIndexAny(digits, ".,"); at >= 0 {
		if before := digits[:at]; len(digits)-at-1 <= 2 || before == "0" || before == "" {
			whole, fraction, point = before, digits[at+1:], digits[at:at+1]
		}
	}
	if at := strings.IndexAny(whole, ".,"); at >= 0 {
		sep := whole[at : at+1]
		groups := strings.Split(whole, sep)
		if sep == point || len(groups[0]) == 0 || len(groups[0]) > 3 {
			return "", "", false
		}
		for _, g := range groups[1:] {
			if (len(g) != 2 && len(g) != 3) || strings.ContainsAny(g, ".,") {
				return "", "", false
			}
		}
		whole = strings.Join(groups, "")
	}
	return whole, fraction, true
}

// readQuantity is the quantity typed, in thousandths, as an invoice keeps
// one: digits as a spreadsheet writes them (splitNumber), with three
// decimal places at most, above 0 and a million at most.
func readQuantity(typed string) (int64, error) {
	digits := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, typed)
	whole, fraction, ok := splitNumber(digits)
	if !ok {
		return 0, unreadable("which is not a quantity")
	}
	if fraction = strings.TrimRight(fraction, "0"); len(fraction) > 3 {
		return 0, unreadable("which has more than three decimal places")
	}
	whole = strings.TrimLeft(whole, "0")
	n, _ := strconv.ParseInt("0"+whole+fraction+strings.Repeat("0", 3-len(fraction)), 10, 64)
	if len(whole) > 7 || n == 0 || n > maxQuantity {
		return 0, unreadable("which is not above 0 and a million at most")
	}
	return n, nil
}

var (
	// netTerms are terms in days, as Net 30, 30 days or 30, in each language
	// BillCycle writes in: "30 Tage netto", "net 30 jours", "30日以内".
	netTerms = regexp.MustCompile(`^(?:net(?:to)?\s*)?(\d{1,3})(?:\s*(?:days?|tagen?|d[ií]as?|jours?|giorn[io]|dag(?:en)?|` +
		`dni|dzień|일(?:\s*이내)?|日(?:以内)?|天(?:内)?))?(?:\s*net(?:to)?)?$`)
	// onReceipt are terms of no days, as invoices due on receipt have.
	onReceipt = []string{
		"due on receipt", "on receipt", "upon receipt", "due upon receipt", "receipt", "immediately",
		"sofort fällig", "sofort", "al recibirla", "al recibir", "à réception", "a réception", "alla ricezione",
		"direct te betalen", "bij ontvangst", "płatne od razu", "od razu", "à vista", "수령 즉시", "受領時払い", "收到即付",
	}
)

// readTerms are the days the terms typed give to pay: Net 30, 30 days, 30,
// or Due on receipt, which is 0. How many days terms may give is the
// caller's to say.
func readTerms(typed string) (int, error) {
	t := strings.Join(strings.Fields(strings.ToLower(typed)), " ")
	for _, r := range onReceipt {
		if t == r {
			return 0, nil
		}
	}
	m := netTerms.FindStringSubmatch(t)
	if m == nil {
		return 0, unreadable("which is not payment terms: write Net 30, 30 days, 30, or Due on receipt")
	}
	days, _ := strconv.Atoi(m[1])
	return days, nil
}

// yesNo are the ways a spreadsheet writes yes and no, in each language
// BillCycle writes in, a box ticked as x, and an empty cell as no.
var yesNo = func() map[string]bool {
	out := map[string]bool{"": false}
	for said, words := range map[bool]string{
		true: "yes y true 1 x ja j wahr waar sí si s verdadero oui o vrai sì vero tak t prawda sim verdadeiro 예 네 참 " +
			"はい 真 是",
		false: "no n false 0 nein falsch falso non faux nee onwaar nie fałsz falsz não nao 아니요 아니오 거짓 いいえ 偽 否 假",
	} {
		for word := range strings.FieldsSeq(words) {
			out[word] = said
		}
	}
	return out
}()

// readYesNo is yes or no, as typed.
func readYesNo(typed string) (bool, error) {
	yes, ok := yesNo[strings.ToLower(strings.TrimSpace(typed))]
	if !ok {
		return false, unreadable("which is not yes or no")
	}
	return yes, nil
}

// readCountry is the code of the country typed, by its code or its name in
// any language BillCycle writes in (utils.CountryCode).
func readCountry(typed string) (string, error) {
	code, ok := utils.CountryCode(typed)
	if !ok {
		return "", unreadable("which is not a country BillCycle knows, by its name or its two-letter code")
	}
	return code, nil
}
