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
	"slices"
	"testing"
)

// A VAT number is of a country when it starts with the country's letters and
// has the shape that country's have, however it was typed.
func TestVATCountry(t *testing.T) {
	// One of each country's, and the other shapes a few have.
	of := map[string][]string{
		"AT": {"ATU12345678"}, "BE": {"BE0123456789", "be 1234.567.890"}, "BG": {"BG123456789", "BG1234567890"},
		"CY": {"CY12345678L"}, "CZ": {"CZ12345678", "CZ1234567890"}, "DE": {"DE123456789", "de 123 456 789"},
		"DK": {"DK12345678"}, "EE": {"EE123456789"}, "ES": {"ESB12345678", "ES12345678Z", "ESX1234567R"},
		"FI": {"FI12345678"}, "FR": {"FR12345678901", "FRXX123456789"}, "GR": {"EL123456789", "GR123456789"},
		"HR": {"HR12345678901"}, "HU": {"HU12345678"}, "IE": {"IE1234567T", "IE1234567FA", "IE1A23456T", "IE1+23456T"},
		"IT": {"IT12345678901"}, "LT": {"LT123456789", "LT123456789012"}, "LU": {"LU12345678"},
		"LV": {"LV12345678901"}, "MT": {"MT12345678"}, "NL": {"NL123456789B01"}, "PL": {"PL123-456-78-90"},
		"PT": {"PT123456789"}, "RO": {"RO12", "RO1234567890"}, "SE": {"SE123456789001"}, "SI": {"SI12345678"},
		"SK": {"SK1234567890"},
	}
	for _, country := range EUCountries() {
		if len(of[country]) == 0 {
			t.Errorf("%s has no number here", country)
		}
		for _, typed := range of[country] {
			if got := VATCountry(VATNumber(typed)); got != country || !IsEUVATNumber(VATNumber(typed)) {
				t.Errorf("%q is of %q, want %s", typed, got, country)
			}
		}
	}
	for _, typed := range []string{
		"", "D", "DE", "123456789", "DE12345678", "DE1234567890", "DEA23456789", "AT12345678", "BE2234567890",
		"ES123456789", "FRIO123456789", "LT1234567890", "NL123456789A01", "RO1", "GB123456789", "CHE123456789", "ÄÖ123456789",
	} {
		if number := VATNumber(typed); VATCountry(number) != "" || IsEUVATNumber(number) {
			t.Errorf("%q is taken for a VAT number of %q", typed, VATCountry(number))
		}
	}
}

// The number a business outside the Union charges VAT under is one, though of
// no country.
func TestTheNumberOfABusinessOutsideTheUnion(t *testing.T) {
	number := VATNumber("eu 372 000041")
	if number != "EU372000041" || VATCountry(number) != "" || !IsEUVATNumber(number) {
		t.Errorf("%s: of %q, charged under %v", number, VATCountry(number), IsEUVATNumber(number))
	}
}

func TestTheCountriesOfTheUnion(t *testing.T) {
	all := EUCountries()
	if len(all) != 27 || !slices.IsSorted(all) {
		t.Errorf("%d countries: %v", len(all), all)
	}
	for _, c := range all {
		if !IsCountry(c) || !InEU(c) {
			t.Errorf("%s is no country, or not in the Union", c)
		}
	}
	if InEU("GB") || InEU("NO") || InEU("EL") || InEU("") {
		t.Error("a country outside the Union is in it")
	}
}
