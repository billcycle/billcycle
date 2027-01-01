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
	"unicode"
)

// codeFirst are the countries that write the postcode before the town, on the
// same line: "20457 Hamburg". The others write it after the town and its
// state or region, as "Portland, ME 04101" has it.
var codeFirst = strings.Fields(`
	AD AL AM AR AT AX AZ BA BE BG BL BY CH CL CV CY CZ DE DK DO DZ EC EE EH ES ET FI FO FR GE GF GL GP GR GT GW
	HR HT HU IS IT KG KW LA LI LR LT LU MA MC MD ME MF MG MK MQ MX MY MZ NC NE NL NO PL PM PT PY RE RO RS SE SI
	SK SM SN SV TJ TM TN TR UY UZ VA WF YT ZM
`)

// AddressLines is an address as its country writes one, a line at a time,
// but for the country's own name, which goes under it in the language of
// whatever it is printed on. Japan, China, Taiwan and Korea start from the
// region and end with the street when an address there is written in their own
// letters; in Latin letters it is written as abroad.
//
// The pages write an address by the same rules
// (frontend/src/utils/addresses.ts).
func AddressLines(street, more, city, region, postcode, country string) []string {
	var lines []string
	switch {
	case slices.Contains([]string{"JP", "CN", "TW", "KR"}, country) && inOwnLetters(region+city+street):
		between := ""
		if country == "KR" {
			between = " "
		}
		lines = []string{joined(between, region, city, street), more, postcode}
		if country == "JP" && postcode != "" {
			lines = []string{"〒" + strings.TrimPrefix(postcode, "〒"), lines[0], more}
		}
	case country == "BR":
		lines = []string{street, more, joined(", ", joined(" - ", city, region), postcode)}
	case slices.Contains(codeFirst, country):
		town := joined(" ", postcode, city)
		if (country == "ES" || country == "IT") && town != "" && region != "" {
			lines = []string{street, more, town + " (" + region + ")"}
		} else {
			lines = []string{street, more, joined(", ", town, region)}
		}
	default:
		lines = []string{street, more, joined(" ", joined(", ", city, region), postcode)}
	}
	return slices.DeleteFunc(lines, func(l string) bool { return l == "" })
}

// Town is where an address is by its town and its state or region alone, as
// its country writes the two together: "Portland, ME", "Bologna (BO)",
// "東京都千代田区". It is "" when neither is known.
func Town(city, region, country string) string {
	return strings.Join(AddressLines("", "", city, region, "", country), "")
}

// inOwnLetters reports whether text has a letter Japanese, Chinese or Korean
// is written in.
func inOwnLetters(text string) bool {
	return strings.ContainsFunc(text, func(r rune) bool {
		return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
	})
}

// joined is the parts that are not empty, with between between them.
func joined(between string, parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(p string) bool { return p == "" }), between)
}
