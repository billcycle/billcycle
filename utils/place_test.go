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
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/billcycle/billcycle/utils"
)

func TestRegion(t *testing.T) {
	tests := []struct {
		name, country, typed, want string
	}{
		{"a US state by its code", "US", "VT", "VT"},
		{"a US state by its code in lower case, with a full stop", "US", " vt. ", "VT"},
		{"a US state by name", "US", "vermont", "VT"},
		{"a US state of two words, spaced oddly", "US", "New   Hampshire", "NH"},
		{"a territory", "US", "Puerto Rico", "PR"},
		{"a US state nobody knows, kept as typed", "US", "Cascadia", "Cascadia"},
		{"a province, kept as typed", "CA", " Quebec ", "Quebec"},
		{"nothing", "US", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := utils.Region(tt.country, tt.typed); got != tt.want {
				t.Errorf("Region(%q, %q) = %q, want %q", tt.country, tt.typed, got, tt.want)
			}
		})
	}
}

func TestCountries(t *testing.T) {
	all := utils.Countries()
	if len(all) != 249 || !slices.IsSorted(all) {
		t.Errorf("%d countries, sorted %v; want the 249 codes, in order", len(all), slices.IsSorted(all))
	}
	for _, tt := range []struct {
		code string
		want bool
	}{{"US", true}, {"CA", true}, {"us", false}, {"XX", false}, {"", false}} {
		if got := utils.IsCountry(tt.code); got != tt.want {
			t.Errorf("IsCountry(%q) = %v, want %v", tt.code, got, tt.want)
		}
	}
	all[0] = "changed"
	if utils.Countries()[0] != "AD" {
		t.Error("changing the list given changed the countries")
	}
}

func TestUSRegions(t *testing.T) {
	codes := utils.USRegions()
	if len(codes) != 56 || !slices.IsSorted(codes) || !slices.Contains(codes, "VT") || !slices.Contains(codes, "DC") {
		t.Errorf("US regions = %q, want the 50 states, the district and 5 territories, in order", codes)
	}
}

// The interface lists the same states as the server keeps, which is what
// Settings › Taxes offers to add and names each by (content/places.ts): a
// state missing there could never be listed, and one the server does not
// keep would be refused when it was.
func TestTheInterfaceKnowsEveryUSRegion(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "frontend", "src", "content", "places.ts"))
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, m := range regexp.MustCompile(`"([A-Z]{2})"`).FindAllSubmatch(src, -1) {
		listed = append(listed, string(m[1]))
	}
	if want := utils.USRegions(); !slices.Equal(listed, want) {
		t.Errorf("places.ts lists %q, want %q in that order", listed, want)
	}
}

func TestCountryCode(t *testing.T) {
	for _, tt := range []struct {
		typed, want string
	}{
		{"US", "US"}, {" gb ", "GB"}, {"United States", "US"}, {"USA", "US"}, {"U.S.A.", "US"},
		{"united states of america", "US"}, {"UK", "GB"}, {"Great Britain", "GB"}, {"United Kingdom", "GB"},
		{"Côte d'Ivoire", "CI"}, {"Cote d'Ivoire", "CI"}, {"St. Kitts & Nevis", "KN"}, {"Saint Kitts and Nevis", "KN"},
		{"The Bahamas", "BS"}, {"Türkiye", "TR"}, {"Turkey", "TR"}, {"DR Congo", "CD"}, {"Congo", "CG"},
		{"Czech Republic", "CZ"}, {"canada", "CA"}, {"Narnia", ""}, {"", ""}, {"XX", ""},
	} {
		got, ok := utils.CountryCode(tt.typed)
		if got != tt.want || ok != (tt.want != "") {
			t.Errorf("CountryCode(%q) = %q, %v; want %q", tt.typed, got, ok, tt.want)
		}
	}
}
