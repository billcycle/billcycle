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
	"strings"
)

// countries are the ISO 3166-1 two-letter codes. An address keeps its
// country as one of them, so that a tax rate set for a country finds the
// customers there, however the country was typed.
var countries = strings.Fields(`
	AD AE AF AG AI AL AM AO AQ AR AS AT AU AW AX AZ BA BB BD BE BF BG BH BI BJ BL BM BN BO BQ BR BS BT BV BW
	BY BZ CA CC CD CF CG CH CI CK CL CM CN CO CR CU CV CW CX CY CZ DE DJ DK DM DO DZ EC EE EG EH ER ES ET FI
	FJ FK FM FO FR GA GB GD GE GF GG GH GI GL GM GN GP GQ GR GS GT GU GW GY HK HM HN HR HT HU ID IE IL IM IN
	IO IQ IR IS IT JE JM JO JP KE KG KH KI KM KN KP KR KW KY KZ LA LB LC LI LK LR LS LT LU LV LY MA MC MD ME
	MF MG MH MK ML MM MN MO MP MQ MR MS MT MU MV MW MX MY MZ NA NC NE NF NG NI NL NO NP NR NU NZ OM PA PE PF
	PG PH PK PL PM PN PR PS PT PW PY QA RE RO RS RU RW SA SB SC SD SE SG SH SI SJ SK SL SM SN SO SR SS ST SV
	SX SY SZ TC TD TF TG TH TJ TK TL TM TN TO TR TT TV TW TZ UA UG UM US UY UZ VA VC VE VG VI VN VU WF WS YE
	YT ZA ZM ZW
`)

// Countries is every country an address can be in, by its code.
func Countries() []string { return slices.Clone(countries) }

// IsCountry reports whether code is a country's two-letter code, in capitals.
func IsCountry(code string) bool { return slices.Contains(countries, code) }

// usRegions are the states, the district and the territories of the United
// States, by name and postal code: what a US address's state may be typed
// as, and is kept as.
var usRegions = map[string]string{
	"alabama": "AL", "alaska": "AK", "arizona": "AZ", "arkansas": "AR", "california": "CA", "colorado": "CO",
	"connecticut": "CT", "delaware": "DE", "district of columbia": "DC", "florida": "FL", "georgia": "GA",
	"hawaii": "HI", "idaho": "ID", "illinois": "IL", "indiana": "IN", "iowa": "IA", "kansas": "KS",
	"kentucky": "KY", "louisiana": "LA", "maine": "ME", "maryland": "MD", "massachusetts": "MA",
	"michigan": "MI", "minnesota": "MN", "mississippi": "MS", "missouri": "MO", "montana": "MT",
	"nebraska": "NE", "nevada": "NV", "new hampshire": "NH", "new jersey": "NJ", "new mexico": "NM",
	"new york": "NY", "north carolina": "NC", "north dakota": "ND", "ohio": "OH", "oklahoma": "OK",
	"oregon": "OR", "pennsylvania": "PA", "rhode island": "RI", "south carolina": "SC", "south dakota": "SD",
	"tennessee": "TN", "texas": "TX", "utah": "UT", "vermont": "VT", "virginia": "VA", "washington": "WA",
	"west virginia": "WV", "wisconsin": "WI", "wyoming": "WY", "american samoa": "AS", "guam": "GU",
	"northern mariana islands": "MP", "puerto rico": "PR", "u.s. virgin islands": "VI",
	"us virgin islands": "VI", "virgin islands": "VI",
}

// USRegions is every US state, district and territory by its postal code,
// in the order of the codes.
func USRegions() []string {
	var codes []string
	for _, code := range usRegions {
		if !slices.Contains(codes, code) {
			codes = append(codes, code)
		}
	}
	slices.Sort(codes)
	return codes
}

// Region is an address's state or province as it is kept: for the United
// States, the postal code of a state named or abbreviated in any case
// ("vermont", "Vt" and "VT" are all VT); anywhere else, or for a US state
// nobody knows, what was typed, without the spaces round it.
func Region(country, typed string) string {
	typed = strings.Join(strings.Fields(typed), " ")
	if country != "US" {
		return typed
	}
	lower := strings.ToLower(strings.TrimSuffix(typed, "."))
	if code, ok := usRegions[lower]; ok {
		return code
	}
	upper := strings.ToUpper(lower)
	for _, code := range usRegions {
		if code == upper {
			return code
		}
	}
	return typed
}
