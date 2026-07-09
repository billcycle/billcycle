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

package brand_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/billcycle/billcycle/services/brand"
)

// cases is the table the sums are held to, here and in the page's own
// (frontend/src/utils/__tests__/contrast.spec.ts), so that the two never
// differ on whether a colour passes.
type cases struct {
	Ratios []struct {
		A, B, Text string
		Passes     bool
	}
	Mixes []struct {
		A, B, Mix string
		P         int
	}
	Passing []struct {
		Colour, Ground, Toward, Shade string
		Keeps                         int
	}
	On []struct {
		Colour, On string
	}
	Partners []struct {
		Accent                       string
		Light, OnLight, Dark, OnDark string
	}
	Styles []struct {
		Accent, Style string
	}
	Valid []struct {
		Colour string
		Valid  bool
	}
}

func readCases(t *testing.T) cases {
	t.Helper()
	data, err := os.ReadFile("testdata/contrast.json")
	if err != nil {
		t.Fatal(err)
	}
	var c cases
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// The drawing's own figures among them: #2F5BFF stands 5.1:1 on a light
// page, its lighter shade #6E8BFF 5.6:1 on a dark one, and #20C997 2.1:1 and
// 8.2:1, for which the nearest shade that passes on light pages is #197F64,
// at 4.9:1.
func TestContrast(t *testing.T) {
	c := readCases(t)
	for _, tt := range c.Ratios {
		t.Run("ratio of "+tt.A+" and "+tt.B, func(t *testing.T) {
			r := brand.Ratio(tt.A, tt.B)
			if got := brand.RatioText(r); got != tt.Text || brand.Passes(tt.A, tt.B) != tt.Passes {
				t.Errorf("Ratio = %v (%s), passes %v; want %s, %v", r, got, brand.Passes(tt.A, tt.B), tt.Text, tt.Passes)
			}
			if brand.Ratio(tt.B, tt.A) != r {
				t.Error("the ratio depends on the order the colours are given in")
			}
		})
	}
	for _, tt := range c.Mixes {
		t.Run("mix of "+tt.A+" and "+tt.B, func(t *testing.T) {
			if got := brand.Mix(tt.A, tt.B, tt.P); got != tt.Mix {
				t.Errorf("Mix(%s, %s, %d) = %s, want %s", tt.A, tt.B, tt.P, got, tt.Mix)
			}
		})
	}
	for _, tt := range c.Passing {
		t.Run("passing shade of "+tt.Colour+" on "+tt.Ground, func(t *testing.T) {
			shade, keeps := brand.Passing(tt.Colour, tt.Ground, tt.Toward)
			if shade != tt.Shade || keeps != tt.Keeps {
				t.Errorf("Passing = %s at %d%%, want %s at %d%%", shade, keeps, tt.Shade, tt.Keeps)
			}
		})
	}
	for _, tt := range c.On {
		t.Run("text on "+tt.Colour, func(t *testing.T) {
			if got := brand.OnColour(tt.Colour); got != tt.On {
				t.Errorf("OnColour = %s, want %s", got, tt.On)
			}
		})
	}
	for _, tt := range c.Partners {
		t.Run("partners of "+tt.Accent, func(t *testing.T) {
			want := brand.Accent{Light: tt.Light, OnLight: tt.OnLight, Dark: tt.Dark, OnDark: tt.OnDark}
			if got := brand.Partners(tt.Accent); got != want {
				t.Errorf("Partners = %+v, want %+v", got, want)
			}
		})
	}
	for _, tt := range c.Styles {
		t.Run("the style of "+tt.Accent, func(t *testing.T) {
			if got := brand.Style(brand.Partners(tt.Accent)); got != tt.Style {
				t.Errorf("Style = %s, want %s", got, tt.Style)
			}
		})
	}
	// An accent that is not one, which Partners never gives, is BillCycle's.
	if got, want := brand.Style(brand.Accent{Light: "red"}), brand.Style(brand.Partners(brand.SignalBlue)); got != want {
		t.Errorf("Style of a colour that is not one = %s, want BillCycle's %s", got, want)
	}
	for _, tt := range c.Valid {
		t.Run("is "+tt.Colour+" a colour", func(t *testing.T) {
			if got := brand.Valid(tt.Colour); got != tt.Valid {
				t.Errorf("Valid(%q) = %v", tt.Colour, got)
			}
		})
	}
}
