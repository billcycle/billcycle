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
	"embed"
	"encoding/json"
	"math"
	"strings"
	"time"
)

// Worded is a part of a sentence that each language writes in its own way,
// such as an amount or a day, for a sentence that may be told in any: it is
// written when the sentence is, in the language of whoever reads it.
type Worded func(Locale) string

// String is w in English, as the log and the command line write it.
func (w Worded) String() string { return w(English) }

// In is w as l writes it.
func (w Worded) In(l Locale) string { return w(l) }

// Amount is an amount in minor units of currency, as Locale.Money writes it.
func Amount(minor int64, currency string) Worded {
	return func(l Locale) string { return l.Money(minor, currency) }
}

// Count is a whole number, its thousands marked: "12,500".
func Count(n int64) Worded { return func(l Locale) string { return l.Thousandths(n * 1000) } }

// OnDay is a day, kept as 2026-12-07, as Locale.Day writes it, in English in
// format.
func OnDay(format, day string) Worded {
	return func(l Locale) string { return l.Day(format, day) }
}

// OnLongDay is a day as Locale.LongDay writes it: "Tuesday, December 22".
func OnLongDay(day string) Worded { return func(l Locale) string { return l.LongDay(day) } }

// OnFullDay is a day as Locale.FullDay writes it: "November 14, 2026".
func OnFullDay(day string) Worded { return func(l Locale) string { return l.FullDay(day) } }

// OnMonthDay is a day as Locale.MonthDay writes it: "Nov 14".
func OnMonthDay(day string) Worded { return func(l Locale) string { return l.MonthDay(day) } }

// InCountry is the country with code by its name (Locale.Country).
func InCountry(code string) Worded { return func(l Locale) string { return l.Country(code) } }

// Lasting is a length of time as a sentence says it, in whole hours when it
// is one or more, and otherwise in minutes: "an hour", "2 hours", "15
// minutes", "a minute".
func Lasting(d time.Duration) Worded {
	if d >= time.Hour && d%time.Hour == 0 {
		return func(l Locale) string { return l.lasting(int64(d/time.Hour), "hour", "an hour") }
	}
	return func(l Locale) string { return l.lasting(int64(d/time.Minute), "minute", "a minute") }
}

// Taking is how long something took, to the second: "1 minute 12 seconds", or
// "less than a second".
func Taking(d time.Duration) Worded {
	seconds := int64(d.Round(time.Second) / time.Second)
	return func(l Locale) string {
		switch {
		case seconds == 0 && l.style() == nil:
			return "less than a second"
		case seconds == 0:
			return "< " + l.lasting(1, "second", "")
		}
		var parts []string
		if m := seconds / 60; m > 0 {
			parts = append(parts, l.lasting(m, "minute", "1 minute"))
		}
		if s := seconds % 60; s > 0 {
			parts = append(parts, l.lasting(s, "second", "1 second"))
		}
		return strings.Join(parts, " ")
	}
}

// InHours is a number of minutes as a sentence says it in hours, to the
// hundredth of one at most: "19.5 hours", and "1 hour".
func InHours(minutes int) Worded {
	thousandths := int64(math.Round(float64(minutes)/60*100)) * 10
	return func(l Locale) string {
		if s := l.style(); s != nil {
			return strings.Replace(l.formOf(thousandths, s.units["hour"]), "{n}", l.Thousandths(thousandths), 1)
		}
		if thousandths == 1000 {
			return "1 hour"
		}
		return Thousandths(thousandths) + " hours"
	}
}

// lasting is n of unit as l counts them, and in English a single one as one.
func (l Locale) lasting(n int64, unit, one string) string {
	s := l.style()
	switch {
	case s != nil:
		return strings.Replace(l.Form(n, s.units[unit]), "{n}", l.Thousandths(n*1000), 1)
	case n == 1:
		return one
	}
	return Thousandths(n*1000) + " " + unit + "s"
}

// Form is the form that l's grammar has for n of something, where text gives
// more than one with " | " between them, from the one for the fewest: the
// form for one, for few and for many in Polish ("{n} strona | {n} strony |
// {n} stron"), and the form for one and for any other number in most
// languages. Text of a phrase that is only ever said of more than one leaves
// the form for one out, and text with one more form than the language has
// begins with what is said of none. Text with one form is said of any number.
//
// The pages choose by the same rules (frontend/src/i18n/plurals.ts).
func (l Locale) Form(n int64, text string) string { return l.formOf(n*1000, text) }

// formOf is Form for a number in thousandths, which may have a part to it:
// Polish says "1,5 godziny" as it says two, and French "1,5 heure" as one.
func (l Locale) formOf(thousandths int64, text string) string {
	forms := strings.Split(text, " | ")
	n, whole := thousandths/1000, thousandths%1000 == 0
	at, kinds := 1, 2
	switch l.Language() {
	case "ja", "ko", "zh-CN":
		// They have one form, but one of something may still have words of
		// its own: "none | one | any".
		at, kinds = 0, 1
		if n == 1 && whole && len(forms) == 3 {
			return forms[1]
		}
	case "fr", "pt-BR":
		if n < 2 {
			at = 0
		}
	case "pl":
		kinds = 3
		switch {
		case n == 1 && whole:
			at = 0
		case whole && (n%10 < 2 || n%10 > 4 || n%100/10 == 1):
			at = 2
		}
	default:
		if n == 1 && whole {
			at = 0
		}
	}
	if thousandths == 0 && len(forms) > kinds {
		return forms[0]
	}
	// Counted from the last form, so that one left out is the form for one.
	return forms[max(len(forms)-kinds+at, 0)]
}

// The countries by their names in every language but English, one file each,
// as browsers have them (frontend/scripts/locales.mjs).
//
//go:embed countries/*.json
var countryFiles embed.FS

// countriesIn are those names, by language and code.
var countriesIn = func() map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, language := range languages[1:] {
		// A language whose file is not there, or does not read, names no
		// country, and each goes by its name in English; a test sees that
		// every one is there.
		b, _ := countryFiles.ReadFile("countries/" + language + ".json")
		var names map[string]string
		_ = json.Unmarshal(b, &names)
		out[language] = names
	}
	return out
}()

// Country is the country with code by its name in l, or in English when l has
// none for it.
func (l Locale) Country(code string) string {
	if name, ok := countriesIn[l.Language()][code]; ok {
		return name
	}
	return CountryName(code)
}
