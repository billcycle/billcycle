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
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/utils"
)

// Every way the table has is held to what a browser writes of the same
// amounts and days (testdata/locales.json, which frontend/scripts/locales.mjs
// writes beside the table).
func TestALocaleWritesAsABrowserDoes(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("testdata/locales.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[utils.Locale]struct {
		Money []struct {
			Minor    int64
			Currency string
			Says     string
		}
		Numbers, Percents []struct {
			N    int64
			Says string
		}
		Days []struct {
			Day, Short, Medium, Long, Weekday, Month string
		}
		Times []struct{ At, Says, With string }
	}
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	if len(want) < 50 {
		t.Fatalf("%d locales to hold the table to, want every one it has", len(want))
	}
	for l, w := range want {
		t.Run(string(l), func(t *testing.T) {
			t.Parallel()
			is := func(what, got, want string) {
				t.Helper()
				if got != want {
					t.Errorf("%s is %q, want %q", what, got, want)
				}
			}
			for _, m := range w.Money {
				// A browser leaves out the space after a currency's code when a
				// minus follows it, where the server keeps it.
				got := strings.Replace(l.Money(m.Minor, m.Currency), "\u00a0\u2212", "\u2212", 1)
				is(m.Currency, got, strings.Replace(m.Says, "\u00a0\u2212", "\u2212", 1))
			}
			for _, n := range w.Numbers {
				is("a number", l.Thousandths(n.N), n.Says)
			}
			for _, p := range w.Percents {
				is("a percentage", l.Percent(int(p.N)), p.Says)
			}
			for _, d := range w.Days {
				on, err := time.Parse(time.DateOnly, d.Day)
				if err != nil {
					t.Fatal(err)
				}
				is("MonthDay", l.MonthDay(d.Day), d.Short)
				is("Day", l.Day("iso", d.Day), d.Medium)
				is("ShortDay", l.ShortDay(d.Day), d.Medium)
				is("FullDay", l.FullDay(d.Day), d.Long)
				is("LongDay", l.LongDay(d.Day), d.Weekday)
				is("Month", l.Month(on), d.Month)
			}
			for _, c := range w.Times {
				at, err := time.Parse("2006-01-02 15:04", "2026-12-09 "+c.At)
				if err != nil {
					t.Fatal(err)
				}
				is("Time", l.Time(at), c.Says)
				if c.With != "" {
					is("At", l.At(l.FullDay("2026-12-09"), at), c.With)
				}
			}
		})
	}
}

// English is written by hand, and a day in it as Settings › General says.
func TestEnglishAsALocale(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 9, 14, 5, 0, 0, time.UTC)
	for _, l := range []utils.Locale{utils.English, "xx", ""} {
		for _, c := range []struct{ got, want string }{
			{l.Money(-123450, "CAD"), "\u2212CA$1,234.50"},
			{l.Thousandths(1_250_000), "1,250"},
			{l.Percent(9975), "9.975%"},
			{l.Day("day_month_year", "2026-12-09"), "9 Dec 2026"},
			{l.LongDay("2026-12-09"), "Wednesday, December 9"},
			{l.FullDay("2026-12-09"), "December 9, 2026"},
			{l.MonthDay("2026-12-09"), "Dec 9"},
			{l.ShortDay("2026-12-09"), "Dec 9, 2026"},
			{l.Month(at), "December 2026"},
			{l.Time(at), "2:05 PM"},
			{l.At("December 9, 2026", at), "December 9, 2026 at 2:05 PM"},
		} {
			if c.got != c.want {
				t.Errorf("%q writes %q, want %q", l, c.got, c.want)
			}
		}
	}
}

func TestLocaleOf(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		language, country string
		locale            utils.Locale
		words             string
	}{
		{"", "", "en", "en"},
		{"", "MX", "en", "en"},
		{"en", "GB", "en", "en"},
		{"es", "", "es", "es"},
		{"es", "MX", "es-MX", "es"},
		{"de", "US", "de-US", "de"},
		{"pt-BR", "PT", "pt-BR", "pt-BR"},
		{"zh-CN", "", "zh-CN", "zh-CN"},
		{"xx", "MX", "xx-MX", "xx-MX"},
	} {
		got := utils.LocaleOf(c.language, c.country)
		if got != c.locale || got.Language() != c.words {
			t.Errorf("%q in %q is %q with the words of %q, want %q with %q's", c.language, c.country, got, got.Language(), c.locale, c.words)
		}
	}
	if got := utils.Locale("en-GB").Language(); got != "en" {
		t.Errorf("en-GB has the words of %q, want English's", got)
	}
}

// What the table has no sign for, and what is no day, are said as they are.
func TestALocaleAndWhatItDoesNotKnow(t *testing.T) {
	t.Parallel()
	for l, want := range map[utils.Locale]string{"de": "1.234,50\u00a0AED", "nl": "AED\u00a01.234,50", "es-MX": "AED\u00a01,234.50"} {
		if got := l.Money(123450, "AED"); got != want {
			t.Errorf("%s writes a currency it has no sign for as %q, want %q", l, got, want)
		}
	}
	if got := utils.Locale("fr").Day("iso", "soon"); got != "soon" {
		t.Errorf("what is no day is %q, want it left as it is", got)
	}
}

// A number somebody typed keeps every digit, with the mark the language puts
// before a part of one, and what is no such number stays as it is.
func TestANumberAsItWasTyped(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		l           utils.Locale
		typed, want string
	}{
		{"de", "-3.50", "-3,50"},
		{"de-CH", "3.5", "3.5"},
		{"fr", "1250.125", "1250,125"},
		{"ja", "12.5", "12.5"},
		{"en", "12.5", "12.5"},
		{"de", "12", "12"},
		{"de", "10.0.0.1", "10.0.0.1"},
		{"de", "", ""},
	} {
		if got := tc.l.Typed(tc.typed); got != tc.want {
			t.Errorf("%s writes %q as %q, want %q", tc.l, tc.typed, got, tc.want)
		}
	}
}
