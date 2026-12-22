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

package utils_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/billcycle/billcycle/utils"
)

// A part of a sentence is written as each language writes it, and in English
// where nobody's language is known, as the log says it.
func TestPartsOfASentence(t *testing.T) {
	for _, tt := range []struct {
		name string
		part utils.Worded
		want map[utils.Locale]string
	}{
		{"an amount", utils.Amount(123450, "USD"),
			map[utils.Locale]string{"en": "$1,234.50", "de": "1.234,50\u00a0$", "ja": "$1,234.50"}},
		{"a whole number", utils.Count(12500),
			map[utils.Locale]string{"en": "12,500", "de": "12.500", "pl": "12\u00a0500"}},
		{"a day", utils.OnDay("month_day_year", "2026-12-07"),
			map[utils.Locale]string{"en": "Dec 7, 2026", "ja": "2026年12月7日"}},
		{"a long day", utils.OnLongDay("2026-12-22"),
			map[utils.Locale]string{"en": "Tuesday, December 22", "de": "Dienstag, 22. Dezember"}},
		{"a full day", utils.OnFullDay("2026-11-14"),
			map[utils.Locale]string{"en": "November 14, 2026", "fr": "14 novembre 2026"}},
		{"a day of the month", utils.OnMonthDay("2026-11-14"),
			map[utils.Locale]string{"en": "Nov 14", "es": "14 nov"}},
		{"a country", utils.InCountry("DE"),
			map[utils.Locale]string{"en": "Germany", "de": "Deutschland", "pl": "Niemcy", "zh-CN": "德国"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for l, want := range tt.want {
				if got := tt.part.In(l); got != want {
					t.Errorf("in %s = %q, want %q", l, got, want)
				}
			}
			if got := fmt.Sprint(tt.part); got != tt.want["en"] {
				t.Errorf("alone = %q, want the English %q", got, tt.want["en"])
			}
		})
	}
}

func TestLengthsOfTime(t *testing.T) {
	for _, tt := range []struct {
		name string
		in   utils.Worded
		want map[utils.Locale]string
	}{
		{"an hour", utils.Lasting(time.Hour), map[utils.Locale]string{"en": "an hour", "de": "1 Stunde", "ja": "1 時間"}},
		{"hours", utils.Lasting(24 * time.Hour), map[utils.Locale]string{"en": "24 hours", "pl": "24 godziny"}},
		{"a minute", utils.Lasting(time.Minute), map[utils.Locale]string{"en": "a minute", "fr": "1 minute"}},
		{"minutes", utils.Lasting(15 * time.Minute), map[utils.Locale]string{"en": "15 minutes", "pl": "15 minut"}},
		{"more than an hour in minutes", utils.Lasting(90 * time.Minute),
			map[utils.Locale]string{"en": "90 minutes", "de": "90 Minuten"}},
		{"no time", utils.Taking(0), map[utils.Locale]string{"en": "less than a second", "de": "< 1 Sekunde"}},
		{"under half a second", utils.Taking(400 * time.Millisecond), map[utils.Locale]string{"en": "less than a second"}},
		{"a second", utils.Taking(time.Second), map[utils.Locale]string{"en": "1 second", "de": "1 Sekunde"}},
		{"seconds", utils.Taking(20400 * time.Millisecond), map[utils.Locale]string{"en": "20 seconds", "pl": "20 sekund"}},
		{"a minute's work", utils.Taking(time.Minute), map[utils.Locale]string{"en": "1 minute"}},
		{"a minute and more", utils.Taking(72 * time.Second),
			map[utils.Locale]string{"en": "1 minute 12 seconds", "de": "1 Minute 12 Sekunden"}},
		{"minutes and more", utils.Taking(125 * time.Second),
			map[utils.Locale]string{"en": "2 minutes 5 seconds", "pl": "2 minuty 5 sekund"}},
		{"one hour", utils.InHours(60), map[utils.Locale]string{"en": "1 hour", "de": "1 Stunde"}},
		{"parts of an hour", utils.InHours(1170), map[utils.Locale]string{
			"en": "19.5 hours", "de": "19,5 Stunden", "pl": "19,5 godziny", "ja": "19.5 時間"}},
		{"an hour and a half", utils.InHours(90), map[utils.Locale]string{"en": "1.5 hours", "fr": "1,5\u00a0heure"}},
		{"a third of an hour", utils.InHours(20), map[utils.Locale]string{"en": "0.33 hours"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for l, want := range tt.want {
				if got := tt.in.In(l); got != want {
					t.Errorf("in %s = %q, want %q", l, got, want)
				}
			}
		})
	}
}

// The form of a word is the one the language's grammar has for the number,
// as the pages choose it (frontend/src/i18n/__tests__/plurals.spec.ts).
func TestForm(t *testing.T) {
	const (
		one    = "always"
		two    = "one | other"
		three  = "one | few | many"
		none   = "none | one | other"
		four   = "none | one | few | many"
		single = "none | one | any"
	)
	for _, tt := range []struct {
		l    utils.Locale
		text string
		want map[int64]string
	}{
		{"en", one, map[int64]string{0: "always", 1: "always", 7: "always"}},
		{"en", two, map[int64]string{0: "other", 1: "one", 2: "other", 21: "other"}},
		{"en", none, map[int64]string{0: "none", 1: "one", 2: "other"}},
		{"de-AT", two, map[int64]string{0: "other", 1: "one", 101: "other"}},
		{"fr", two, map[int64]string{0: "one", 1: "one", 2: "other"}},
		{"pt-BR", two, map[int64]string{0: "one", 1: "one", 2: "other"}},
		{"fr", none, map[int64]string{0: "none", 1: "one", 2: "other"}},
		{"pl", three, map[int64]string{0: "many", 1: "one", 2: "few", 4: "few", 5: "many", 12: "many", 14: "many",
			21: "many", 22: "few", 112: "many", 122: "few"}},
		{"pl", four, map[int64]string{0: "none", 1: "one", 3: "few", 11: "many"}},
		// Said only of more than one, which leaves the form for one out.
		{"pl", "few | many", map[int64]string{2: "few", 5: "many"}},
		{"ja", one, map[int64]string{0: "always", 1: "always", 2: "always"}},
		{"ko", "none | any", map[int64]string{0: "none", 1: "any", 2: "any"}},
		{"zh-CN", single, map[int64]string{0: "none", 1: "one", 2: "any"}},
	} {
		for n, want := range tt.want {
			if got := tt.l.Form(n, tt.text); got != want {
				t.Errorf("%s: %d of %q = %q, want %q", tt.l, n, tt.text, got, want)
			}
		}
	}
}

// Every language names every country, none by its code.
func TestCountriesInEveryLanguage(t *testing.T) {
	for _, l := range utils.Languages() {
		for _, code := range utils.Countries() {
			if got := utils.Locale(l).Country(code); got == "" || got == code {
				t.Errorf("%s in %s = %q", code, l, got)
			}
		}
	}
	if got := utils.Locale("de").Country("XX"); got != "XX" {
		t.Errorf("a country nobody knows = %q, want its code", got)
	}
}

func TestMonthName(t *testing.T) {
	on := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	for l, want := range map[utils.Locale]string{"en": "December", "fr": "décembre", "ja": "12月", "ko": "12월"} {
		if got := l.MonthName(on); got != want {
			t.Errorf("in %s = %q, want %q", l, got, want)
		}
	}
}
