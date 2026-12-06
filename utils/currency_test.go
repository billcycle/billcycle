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
	"regexp"
	"testing"

	"github.com/billcycle/billcycle/utils"
)

func TestCurrencies(t *testing.T) {
	all := utils.Currencies()
	if len(all) == 0 || all[0] != "USD" {
		t.Fatalf("Currencies() = %v, want US dollars first", all)
	}
	code := regexp.MustCompile(`^[A-Z]{3}$`)
	seen := map[string]bool{}
	for _, c := range all {
		if !code.MatchString(c) || seen[c] || !utils.IsCurrency(c) {
			t.Fatalf("%q is not a currency code of its own", c)
		}
		seen[c] = true
	}
	// The caller's copy is its own.
	all[0] = "XXX"
	if utils.Currencies()[0] != "USD" {
		t.Fatal("a change to the copy reached the list")
	}
}

func TestIsCurrency(t *testing.T) {
	tests := []struct {
		code string
		want bool
	}{
		{"USD", true},
		{"JPY", true},
		{"usd", false}, // as ISO writes it, or not at all
		{"XXX", false},
		{"INR", false}, // PayPal does not take it
		{"", false},
	}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			if got := utils.IsCurrency(tt.code); got != tt.want {
				t.Fatalf("IsCurrency(%q) = %v, want %v", tt.code, got, tt.want)
			}
		})
	}
}

func TestNormalizeCurrency(t *testing.T) {
	if got := utils.NormalizeCurrency(" cad "); got != "CAD" {
		t.Fatalf("NormalizeCurrency = %q", got)
	}
}

func TestCurrencyPlaces(t *testing.T) {
	tests := []struct {
		code string
		want int
	}{
		{"USD", 2},
		{"EUR", 2},
		{"HUF", 2}, // two, though its cash has none, and some browsers say so of it all
		{"JPY", 0},
	}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			if got := utils.CurrencyPlaces(tt.code); got != tt.want {
				t.Fatalf("CurrencyPlaces(%q) = %d, want %d", tt.code, got, tt.want)
			}
		})
	}
}
