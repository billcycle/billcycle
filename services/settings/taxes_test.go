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
		{"by nothing", func(x *Taxes) { x.By = "" }, "tax_by"},
		{"by the customer's say", func(x *Taxes) { x.By = "customer" }, "tax_by"},
		{"prices with tax in some", func(x *Taxes) { x.Prices = "mixed" }, "tax_prices"},
		{"rounded on each page", func(x *Taxes) { x.Rounding = "page" }, "tax_rounding"},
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
// tax rounded once, each rate shown and a certificate number asked for; a
// coded value is kept in lower case, as it is offered.
func TestTheTaxesAsFirstStartLeavesThem(t *testing.T) {
	x := defaults().Taxes
	if x.By != "one_rate" || x.ByLocation() || x.Prices != "before_tax" || x.Rounding != "total" || !x.ShowRates || !x.AskCertificate {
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
