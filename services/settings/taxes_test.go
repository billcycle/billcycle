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
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
)

// How tax is charged and worked out is one of the ways offered, in any
// case; anything else is refused, said in words by what it is called.
func TestHowTaxIsCharged(t *testing.T) {
	tests := []struct {
		name    string
		change  func(*Taxes)
		setting string // "" when it passes
	}{
		{"as first start leaves it", func(*Taxes) {}, ""},
		{"by location", func(x *Taxes) { x.By = " Location " }, ""},
		{"including tax, rounded on each line", func(x *Taxes) { x.Prices, x.Rounding = "INCLUDING_TAX", "line" }, ""},
		{"counted when it is issued", func(x *Taxes) { x.Counts = " Issued" }, ""},
		{"counted when it is sent", func(x *Taxes) { x.Counts = "sent" }, "tax_counts"},
		{"by nothing", func(x *Taxes) { x.By = "" }, "tax_by"},
		{"by the customer's say", func(x *Taxes) { x.By = "customer" }, "tax_by"},
		{"prices with tax in some", func(x *Taxes) { x.Prices = "mixed" }, "tax_prices"},
		{"rounded on each page", func(x *Taxes) { x.Rounding = "page" }, "tax_rounding"},
		{"EU VAT", func(x *Taxes) { x.EUVAT, x.EUNumber = true, " de 123.456.789 " }, ""},
		{"EU VAT from outside it", func(x *Taxes) { x.EUVAT, x.EUNumber = true, "EU372000041" }, ""},
		{"a VAT number alone", func(x *Taxes) { x.EUNumber = "EL123456789" }, ""},
		{"EU VAT with no number", func(x *Taxes) { x.EUVAT = true }, "tax_eu_number"},
		{"a number of a country outside it", func(x *Taxes) { x.EUNumber = "GB123456789" }, "tax_eu_number"},
		{"a number with no letters", func(x *Taxes) { x.EUNumber = "123456789" }, "tax_eu_number"},
		{"EU customers' rate, theirs or ours", func(x *Taxes) { x.EUConsumers = "Our_Rate" }, ""},
		{"EU customers' rate, anybody's", func(x *Taxes) { x.EUConsumers = "any" }, "tax_eu_consumers"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := defaults()
			tt.change(&v.Taxes)
			v = tidy(v)
			err := check(SectionTaxes, v)
			if tt.setting == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			e, ok := apierr.As(err)
			if !ok || e.Code != apierr.CodeValidation || e.Details["setting"] != tt.setting || !strings.HasPrefix(e.Message, "The ") {
				t.Fatalf("check = %v, want %s refused in words", err, tt.setting)
			}
		})
	}
}

// A first start charges one rate everywhere, with prices before tax and the
// tax rounded once, each rate shown and a certificate number asked for, an
// invoice headed as any other and its tax counted once it is paid; a coded
// value is kept in lower case, as it is offered.
func TestTheTaxesAsFirstStartLeavesThem(t *testing.T) {
	x := defaults().Taxes
	if x.By != "one_rate" || x.ByLocation() || x.Prices != "before_tax" || x.Rounding != "total" || !x.ShowRates || !x.AskCertificate ||
		x.Heading || x.Counts != "paid" {
		t.Errorf("first start = %+v", x)
	}
	s := newService(t, openDB(t), Options{})
	saved, err := s.Save(t.Context(), edit(SectionTaxes, map[string]any{"tax_by": " Location ", "tax_rounding": "LINE"}))
	if err != nil {
		t.Fatal(err)
	}
	if got := saved.Values.Taxes; !got.ByLocation() || got.By != "location" || got.Rounding != "line" ||
		strings.Join(saved.Changed, ",") != "tax_by,tax_rounding" {
		t.Errorf("saved = %+v, changed %v", got, saved.Changed)
	}
}

// Whose VAT a customer in the European Union pays: their own country's, or
// the business's when Settings says so, which its VAT number tells; and none
// by location is charged with one rate everywhere.
func TestWhoseVAT(t *testing.T) {
	x := Taxes{By: "location", EUVAT: true, EUNumber: "DE123456789", EUConsumers: "their_rate"}
	if x.EUHome() != "DE" || x.EUCountryFor("FR") != "FR" || !x.ChargesEUVAT() {
		t.Errorf("at their rate: home %q, %q for France", x.EUHome(), x.EUCountryFor("FR"))
	}
	x.EUConsumers = EUOurRate
	if x.EUCountryFor("FR") != "DE" {
		t.Errorf("at our rate, %q for France", x.EUCountryFor("FR"))
	}
	x.EUNumber = "EU372000041"
	if x.EUHome() != "" || x.EUCountryFor("FR") != "FR" {
		t.Errorf("from outside: home %q, %q for France", x.EUHome(), x.EUCountryFor("FR"))
	}
	if x.By = "one_rate"; x.ChargesEUVAT() {
		t.Error("EU VAT is charged beside one rate everywhere")
	}
	if !defaults().Taxes.EUReverse {
		t.Error("the reverse charge is off unless it is turned on")
	}
}
