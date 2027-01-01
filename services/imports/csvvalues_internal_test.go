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
	"strings"
	"testing"
)

func TestReadDay(t *testing.T) {
	for _, tt := range []struct {
		typed, format string
		want          string
		twoWays       bool
		err           string
	}{
		{"2026-12-07", "month_day_year", "2026-12-07", false, ""},
		{" 2026/12/7 ", "day_month_year", "2026-12-07", false, ""},
		{"2026-12-07T14:30:00Z", "iso", "2026-12-07", false, ""},
		{"2026-12-07 14:30", "numeric", "2026-12-07", false, ""},
		{"12/07/2026", "month_day_year", "2026-12-07", true, ""},
		{"12/07/2026", "numeric", "2026-12-07", true, ""},
		{"12/07/2026", "iso", "2026-12-07", true, ""},
		{"12/07/2026", "day_month_year", "2026-07-12", true, ""},
		{"12.7.2026", "day_month_year", "2026-07-12", true, ""},
		{"07-07-2026", "month_day_year", "2026-07-07", false, ""},
		{"12/25/2026", "month_day_year", "2026-12-25", false, ""},
		{"25/12/2026", "day_month_year", "2026-12-25", false, ""},
		{"Dec 7, 2026", "day_month_year", "2026-12-07", false, ""},
		{"7 December 2026", "month_day_year", "2026-12-07", false, ""},
		{"07-Dec-2026", "month_day_year", "2026-12-07", false, ""},
		{"December 7th, 2026", "month_day_year", "2026-12-07", false, ""},
		{"Sept 30 2026", "month_day_year", "2026-09-30", false, ""},
		{"13/25/2026", "month_day_year", "", false, "which is not a date with the month first"},
		{"25/12/2026", "month_day_year", "", false, "which is not a date with the month first"},
		{"12/25/2026", "day_month_year", "", false, "which is not a date with the day first"},
		{"12/07/26", "month_day_year", "", false, "which does not give the year in full"},
		{"2026-02-30", "iso", "", false, "which is not a date: write it as 2026-12-07"},
		{"Feb 30, 2026", "iso", "", false, "which is not a date"},
		{"December 2026", "iso", "", false, "which is not a date"},
		{"Dec Dec 2026", "iso", "", false, "which is not a date"},
		{"7 7 2026", "iso", "", false, "which is not a date"},
		{"yesterday", "iso", "", false, "which is not a date"},
	} {
		got, twoWays, err := readDay(tt.typed, tt.format)
		if tt.err != "" {
			if err == nil || !strings.HasPrefix(err.Error(), tt.err) {
				t.Errorf("readDay(%q, %s) = %q, %v; want %q", tt.typed, tt.format, got, err, tt.err)
			}
			continue
		}
		if err != nil || got != tt.want || twoWays != tt.twoWays {
			t.Errorf("readDay(%q, %s) = %q, %v, %v; want %q, %v", tt.typed, tt.format, got, twoWays, err, tt.want,
				tt.twoWays)
		}
	}
}

func TestReadMoney(t *testing.T) {
	for _, tt := range []struct {
		typed, currency string
		want            int64
		err             string
	}{
		{"1234.56", "USD", 123456, ""},
		{"$1,234.56", "USD", 123456, ""},
		{"1.234,56 €", "EUR", 123456, ""},
		{"USD 1 234,5", "USD", 123450, ""},
		{"1,234", "USD", 123400, ""},
		{"1.234", "USD", 123400, ""},
		{"1'234.50", "CHF", 123450, ""},
		{"1,23,456.00", "INR", 12345600, ""},
		{".5", "USD", 50, ""},
		{"12", "USD", 1200, ""},
		{"-12.00", "USD", -1200, ""},
		{"($12.00)", "USD", -1200, ""},
		{"12.00-", "USD", -1200, ""},
		{"−4,50", "EUR", -450, ""},
		{"1,000", "JPY", 1000, ""},
		{"1000.00", "JPY", 1000, ""},
		{"0", "USD", 0, ""},
		{"1000.50", "JPY", 0, "which has more decimal places than JPY has"},
		{"0.125", "USD", 0, "which has more decimal places than USD has"},
		{"", "USD", 0, "which is not an amount"},
		{"twelve", "USD", 0, "which is not an amount"},
		{"1e5", "USD", 0, "which is not an amount"},
		{"12.", "USD", 0, "which is not an amount"},
		{"1-2", "USD", 0, "which is not an amount"},
		{"1.2.3,4.5", "USD", 0, "which is not an amount"},
		{"1.234.56", "USD", 0, "which is not an amount"},
		{"1234,567.00", "USD", 0, "which is not an amount"},
		{"1,2345.00", "USD", 0, "which is not an amount"},
		{",123.00", "USD", 0, "which is not an amount"},
		{"10000000001", "USD", 0, "which is more than BillCycle takes"},
		{"99999999999999999999", "USD", 0, "which is more than BillCycle takes"},
	} {
		got, err := readMoney(tt.typed, tt.currency)
		if tt.err != "" {
			if err == nil || err.Error() != tt.err {
				t.Errorf("readMoney(%q) = %d, %v; want %q", tt.typed, got, err, tt.err)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("readMoney(%q, %s) = %d, %v; want %d", tt.typed, tt.currency, got, err, tt.want)
		}
	}
}

func TestReadTerms(t *testing.T) {
	for _, tt := range []struct {
		typed string
		want  int
		ok    bool
	}{
		{"Net 30", 30, true}, {"net30", 30, true}, {"30 days", 30, true}, {"1 day", 1, true}, {" 45 ", 45, true},
		{"Due on receipt", 0, true}, {"UPON RECEIPT", 0, true}, {"0", 0, true}, {"Net", 0, false},
		{"30 Tage netto", 30, true}, {"Net 45 jours", 45, true}, {"15 días", 15, true}, {"60 giorni", 60, true},
		{"14 dagen", 14, true}, {"7 dni", 7, true}, {"30日以内", 30, true}, {"30 天内", 30, true}, {"30일 이내", 30, true},
		{"Sofort fällig", 0, true}, {"À réception", 0, true}, {"受領時払い", 0, true},
		{"30 business days", 0, false}, {"1000", 0, false},
	} {
		got, err := readTerms(tt.typed)
		if got != tt.want || (err == nil) != tt.ok {
			t.Errorf("readTerms(%q) = %d, %v", tt.typed, got, err)
		}
	}
}

func TestReadYesNo(t *testing.T) {
	for _, tt := range []struct {
		typed string
		want  bool
		ok    bool
	}{
		{"yes", true, true}, {"Y", true, true}, {"TRUE", true, true}, {"1", true, true}, {"x", true, true},
		{"no", false, true}, {"n", false, true}, {"False", false, true}, {"0", false, true}, {" ", false, true},
		{"Ja", true, true}, {"SÍ", true, true}, {"oui", true, true}, {"tak", true, true}, {"はい", true, true},
		{"Nein", false, true}, {"não", false, true}, {"FAŁSZ", false, true}, {"否", false, true},
		{"maybe", false, false},
	} {
		got, err := readYesNo(tt.typed)
		if got != tt.want || (err == nil) != tt.ok {
			t.Errorf("readYesNo(%q) = %v, %v", tt.typed, got, err)
		}
	}
}

func TestReadCountry(t *testing.T) {
	for typed, want := range map[string]string{"United States of America": "US", "Deutschland": "DE", "日本": "JP"} {
		if got, err := readCountry(typed); got != want || err != nil {
			t.Errorf("readCountry(%q) = %q, %v; want %q", typed, got, err, want)
		}
	}
	if _, err := readCountry("Atlantis"); err == nil || !strings.HasPrefix(err.Error(), "which is not a country") {
		t.Errorf("got %v", err)
	}
}

func TestReadQuantity(t *testing.T) {
	for _, c := range []struct {
		typed string
		want  int64
		err   string
	}{
		{"1", 1000, ""},
		{" 2.5 ", 2500, ""},
		{"2,5", 2500, ""},
		{"0.125", 125, ""},
		{"1,250", 1_250_000, ""},
		{"1 000 000", 1_000_000_000, ""},
		{"007", 7000, ""},
		{"0", 0, "which is not above 0 and a million at most"},
		{"1000001", 0, "which is not above 0 and a million at most"},
		{"123456789012345678", 0, "which is not above 0 and a million at most"},
		{"0.1255", 0, "which has more than three decimal places"},
		{"-1", 0, "which is not a quantity"},
		{"two", 0, "which is not a quantity"},
		{"", 0, "which is not a quantity"},
	} {
		t.Run(c.typed, func(t *testing.T) {
			got, err := readQuantity(c.typed)
			if got != c.want || (err == nil) != (c.err == "") || (err != nil && err.Error() != c.err) {
				t.Errorf("readQuantity(%q) = %d, %v, want %d, %q", c.typed, got, err, c.want, c.err)
			}
		})
	}
}
