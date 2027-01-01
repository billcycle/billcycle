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

package settings

import (
	"reflect"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
)

// business is Settings › General as first start leaves it for Fjord Works.
func business() General {
	g := defaults().General
	g.BusinessName = "Fjord Works"
	g.LegalName = "Fjord Works LLC"
	g.Address = "200 Main Street, Suite 4\nSpringfield, VT 05156"
	g.BillingEmail = "billing@fjord.example"
	g.Phone = "(802) 555-0142"
	g.Website = "fjord.example"
	g.TimeZone = "America/New_York"
	return g
}

func TestTheDefaultsPass(t *testing.T) {
	for _, section := range Sections {
		if err := check(section, defaults()); err != nil {
			t.Errorf("the defaults of %s do not pass: %v", section, err)
		}
	}
	if err := checkGeneral(business()); err != nil {
		t.Fatalf("Fjord Works's details do not pass: %v", err)
	}
}

func TestGeneralIsTidied(t *testing.T) {
	tests := []struct {
		name   string
		change func(*General)
		want   func(General) bool
	}{
		{"spaces around a name", func(g *General) { g.BusinessName = "  Fjord Works " },
			func(g General) bool { return g.BusinessName == "Fjord Works" }},
		{"an address with stray lines", func(g *General) { g.Address = " 200 Main Street \r\n\r\n Springfield \n" },
			func(g General) bool { return g.Address == "200 Main Street\nSpringfield" }},
		{"a website with its scheme", func(g *General) { g.Website = " HTTPS://fjord.example/ " },
			func(g General) bool { return g.Website == "fjord.example" }},
		{"a website with a path", func(g *General) { g.Website = "http://example.com/billing/" },
			func(g General) bool { return g.Website == "example.com/billing" }},
		{"a currency in small letters", func(g *General) { g.Currency = " cad " },
			func(g General) bool { return g.Currency == "CAD" }},
		{"words in capitals", func(g *General) { g.DateFormat, g.WeekStart, g.Language = "ISO", " Sunday", "EN" },
			func(g General) bool { return g.DateFormat == "iso" && g.WeekStart == "sunday" && g.Language == "en" }},
		{"a language that names its country", func(g *General) { g.Language = " PT-br " },
			func(g General) bool { return g.Language == "pt-BR" }},
		{"a language it has no words in, left for the check to refuse", func(g *General) { g.Language = " SV " },
			func(g General) bool { return g.Language == "SV" }},
		// The languages offered are kept in the order BillCycle lists them,
		// each once, with a new customer's always among them.
		{"languages offered", func(g *General) { g.Language, g.LanguagesOffered = "fr", "zh-cn, en,EN,,de" },
			func(g General) bool { return g.LanguagesOffered == "en,de,fr,zh-CN" }},
		{"no language offered", func(g *General) { g.LanguagesOffered = "" },
			func(g General) bool { return g.LanguagesOffered == "en" }},
		// What is offered is kept as given, each once, with the starting
		// currency first while customers choose.
		{"currencies offered", func(g *General) {
			g.CustomersChoose, g.Currency, g.CurrenciesOffered = true, "CAD", "usd, eur,USD,,cad"
		}, func(g General) bool { return g.CurrenciesOffered == "CAD,USD,EUR" }},
		{"currencies kept while customers do not choose", func(g *General) { g.CurrenciesOffered = "eur, gbp" },
			func(g General) bool { return g.CurrenciesOffered == "EUR,GBP" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := Values{General: business(), Server: defaults().Server}
			tt.change(&v.General)
			if got := tidy(v).General; !tt.want(got) {
				t.Fatalf("tidied to %+v", got)
			}
		})
	}
}

func TestGeneralIsChecked(t *testing.T) {
	tests := []struct {
		name    string
		change  func(*General)
		setting string // "" when it passes
	}{
		{"as first start leaves it", func(*General) {}, ""},
		{"nothing said yet", func(g *General) { *g = defaults().General }, ""},
		{"a name on two lines", func(g *General) { g.BusinessName = "Fjord\nWorks" }, "business_name"},
		{"a name too long", func(g *General) { g.BusinessName = strings.Repeat("x", maxLine+1) }, "business_name"},
		{"a long name in letters beyond ASCII", func(g *General) { g.BusinessName = strings.Repeat("é", maxLine) }, ""},
		{"an address too long", func(g *General) { g.Address = strings.Repeat("x", maxAddress+1) }, "address"},
		{"a billing email that is not one", func(g *General) { g.BillingEmail = "billing" }, "billing_email"},
		{"a billing email with a name", func(g *General) { g.BillingEmail = "Billing <billing@example.com>" }, "billing_email"},
		{"a phone number too long", func(g *General) { g.Phone = strings.Repeat("5", maxPhone+1) }, "phone"},
		{"a website with no dot", func(g *General) { g.Website = "localhost" }, "website"},
		{"a website with a space", func(g *General) { g.Website = "fjord works.io" }, "website"},
		{"a website with a query", func(g *General) { g.Website = "example.com/?a=b" }, "website"},
		{"a time zone that is not one", func(g *General) { g.TimeZone = "Mars/Olympus" }, "time_zone"},
		{"the local time zone", func(g *General) { g.TimeZone = "Local" }, "time_zone"},
		{"no time zone", func(g *General) { g.TimeZone = "" }, "time_zone"},
		{"a date format", func(g *General) { g.DateFormat = "day_month_year" }, ""},
		{"a date format that is not one", func(g *General) { g.DateFormat = "yyyy" }, "date_format"},
		{"a week that starts on Wednesday", func(g *General) { g.WeekStart = "wednesday" }, "week_start"},
		{"a currency BillCycle bills in", func(g *General) { g.Currency = "JPY" }, ""},
		{"a currency it does not", func(g *General) { g.Currency = "XXX" }, "currency"},
		{"a language it writes in", func(g *General) { g.Language = "fr" }, ""},
		{"a language it does not write in", func(g *General) { g.Language = "sv" }, "language"},
		{"a language offered it does not write in", func(g *General) { g.LanguagesOffered = "en,sv" }, "languages_offered"},
		{"customers choosing", func(g *General) { g.CustomersChoose, g.CurrenciesOffered = true, "USD,CAD" }, ""},
		{"customers choosing from one", func(g *General) { g.CustomersChoose, g.CurrenciesOffered = true, "USD" },
			"currencies_offered"},
		{"a currency offered that is not one", func(g *General) {
			g.CustomersChoose, g.CurrenciesOffered = true, "USD,XXX"
		}, "currencies_offered"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := business()
			tt.change(&g)
			err := checkGeneral(g)
			if tt.setting == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			e, ok := apierr.As(err)
			if !ok || e.Code != apierr.CodeValidation || e.Details["setting"] != tt.setting {
				t.Fatalf("check = %v, want %s refused", err, tt.setting)
			}
			// It is said in words, by what the setting is called.
			if !strings.HasPrefix(e.Message, "The ") {
				t.Fatalf("said as %q", e.Message)
			}
		})
	}
}

// A setting typed in at first start can be changed, but never emptied again.
func TestRequiredSettingsCannotBeEmptied(t *testing.T) {
	ctx := t.Context()
	gdb := openDB(t)
	s := newService(t, gdb, Options{})

	// Nothing said of the business yet, other settings are saved.
	if _, err := s.Save(ctx, edit(SectionGeneral, map[string]any{"phone": "(802) 555-0142"})); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save(ctx, edit(SectionGeneral, map[string]any{"business_name": "Fjord Works"})); err != nil {
		t.Fatal(err)
	}
	for _, empty := range []string{"", "   "} {
		_, err := s.Save(ctx, edit(SectionGeneral, map[string]any{"business_name": empty, "phone": ""}))
		e := wantCode(t, err, apierr.CodeValidation)
		if e.Details["setting"] != "business_name" || e.Message != "The business name cannot be empty." {
			t.Fatalf("refused with %+v", e)
		}
	}
	if g := s.Current().General; g.BusinessName != "Fjord Works" || g.Phone == "" {
		t.Fatalf("a refused edit was made: %+v", g)
	}
}

func TestView(t *testing.T) {
	ctx := t.Context()
	gdb := openDB(t)
	s := newService(t, gdb, Options{Pins: map[string]string{"server.log_level": "LOG_LEVEL"}})
	if _, err := s.Save(ctx, edit(SectionGeneral, map[string]any{
		"business_name": "Fjord Works", "date_format": "iso", "customers_choose_currency": true,
		"currencies_offered": "usd,cad",
	})); err != nil {
		t.Fatal(err)
	}

	v := s.View()
	var names []string
	got := map[string]SettingView{}
	for _, sv := range v.Sections {
		names = append(names, sv.Name)
		for _, set := range sv.Settings {
			got[sv.Name+"."+set.Name] = set
		}
	}
	if !reflect.DeepEqual(names, Sections) || len(got) != len(fields) {
		t.Fatalf("sections %v with %d settings", names, len(got))
	}

	stamp := &Stamp{At: at, By: "Sam Ortiz"}
	tests := []struct {
		whole string
		want  SettingView
	}{
		{"general.business_name", SettingView{Name: "business_name", Kind: "text", Value: "Fjord Works", Default: "",
			Required: true, Changed: stamp}},
		{"general.legal_name", SettingView{Name: "legal_name", Kind: "text", Value: "", Default: ""}},
		{"general.date_format", SettingView{Name: "date_format", Kind: "text", Value: "iso", Default: "month_day_year",
			Choices: DateFormats, Changed: stamp}},
		{"general.customers_choose_currency", SettingView{Name: "customers_choose_currency", Kind: "boolean",
			Value: true, Default: false, Changed: stamp}},
		{"general.currencies_offered", SettingView{Name: "currencies_offered", Kind: "text", Value: "USD,CAD",
			Default: "", Changed: stamp}},
		{"general.time_zone", SettingView{Name: "time_zone", Kind: "text", Value: "UTC", Default: "UTC",
			Required: true}},
		{"server.log_level", SettingView{Name: "log_level", Kind: "text", Value: "info", Default: "info",
			Choices: LogLevels, Pinned: "LOG_LEVEL"}},
	}
	for _, tt := range tests {
		t.Run(tt.whole, func(t *testing.T) {
			if !reflect.DeepEqual(got[tt.whole], tt.want) {
				t.Fatalf("view = %+v, want %+v", got[tt.whole], tt.want)
			}
		})
	}
	if c := got["general.currency"].Choices; len(c) == 0 || c[0] != "USD" {
		t.Fatalf("the currency offers %v", c)
	}

	// The choices are the view's own.
	got["general.date_format"].Choices[0] = "changed"
	if DateFormats[0] != "month_day_year" {
		t.Fatal("a change to the view reached the choices")
	}
}

// A saved setting that is not what the server goes by is not shown as
// changed: one that cannot be read, or one in a section whose saved values
// do not pass together.
func TestViewStampsOnlyWhatTheServerGoesBy(t *testing.T) {
	gdb := openDB(t)
	for name, value := range map[string]string{
		"general.time_zone":     "Mars/Olympus",
		"general.business_name": "Fjord Works",
		"server.log_level":      "debug",
	} {
		if err := gdb.Create(&models.Setting{Name: name, Value: value, UpdatedAt: at, UpdatedBy: "Sam Ortiz"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	s := newService(t, gdb, Options{})
	for _, sv := range s.View().Sections {
		for _, set := range sv.Settings {
			if (set.Changed != nil) != (sv.Name+"."+set.Name == levelSetting) {
				t.Errorf("%s.%s changed = %+v", sv.Name, set.Name, set.Changed)
			}
		}
	}
	if g := s.Current().General; g.BusinessName != "" || g.TimeZone != "UTC" {
		t.Fatalf("the general settings that do not pass were gone by: %+v", g)
	}
}
