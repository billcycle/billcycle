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
	"maps"
	"regexp"
	"slices"
	"strings"
)

// vatNumbers are the shapes of the VAT numbers of the European Union's
// countries: what follows the two letters each starts with. Some Irish ones
// of before 2013 have a letter, a + or a * second.
var vatNumbers = map[string]*regexp.Regexp{
	"AT": regexp.MustCompile(`^U\d{8}$`),
	"BE": regexp.MustCompile(`^[01]\d{9}$`),
	"BG": regexp.MustCompile(`^\d{9,10}$`),
	"CY": regexp.MustCompile(`^\d{8}[A-Z]$`),
	"CZ": regexp.MustCompile(`^\d{8,10}$`),
	"DE": regexp.MustCompile(`^\d{9}$`),
	"DK": regexp.MustCompile(`^\d{8}$`),
	"EE": regexp.MustCompile(`^\d{9}$`),
	"ES": regexp.MustCompile(`^([A-Z]\d{7}[\dA-Z]|\d{8}[A-Z])$`),
	"FI": regexp.MustCompile(`^\d{8}$`),
	"FR": regexp.MustCompile(`^[\dA-HJ-NP-Z]{2}\d{9}$`),
	"GR": regexp.MustCompile(`^\d{9}$`),
	"HR": regexp.MustCompile(`^\d{11}$`),
	"HU": regexp.MustCompile(`^\d{8}$`),
	"IE": regexp.MustCompile(`^\d[\dA-Z+*]\d{5}[A-Z]{1,2}$`),
	"IT": regexp.MustCompile(`^\d{11}$`),
	"LT": regexp.MustCompile(`^(\d{9}|\d{12})$`),
	"LU": regexp.MustCompile(`^\d{8}$`),
	"LV": regexp.MustCompile(`^\d{11}$`),
	"MT": regexp.MustCompile(`^\d{8}$`),
	"NL": regexp.MustCompile(`^\d{9}B\d{2}$`),
	"PL": regexp.MustCompile(`^\d{10}$`),
	"PT": regexp.MustCompile(`^\d{9}$`),
	"RO": regexp.MustCompile(`^\d{2,10}$`),
	"SE": regexp.MustCompile(`^\d{12}$`),
	"SI": regexp.MustCompile(`^\d{8}$`),
	"SK": regexp.MustCompile(`^\d{10}$`),
}

// unionNumber is the number a business outside the European Union is given to
// charge VAT in all of its countries, by the one it signed up in: it starts
// with EU, and names no country as the business's own.
var unionNumber = regexp.MustCompile(`^EU\d{9}$`)

// EUCountries are the countries of the European Union, by their codes in
// order.
func EUCountries() []string { return slices.Sorted(maps.Keys(vatNumbers)) }

// InEU reports whether the country with the code given is in the European
// Union.
func InEU(country string) bool { return vatNumbers[country] != nil }

// VATNumber is a VAT number as it is kept and compared, however it was typed:
// in capitals, without the spaces, dots, hyphens and slashes some countries
// write in theirs. "be 0123.456.789" is BE0123456789.
func VATNumber(typed string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(" \t\u00a0.-/", r) {
			return -1
		}
		return r
	}, strings.ToUpper(typed))
}

// VATCountry is the country of the European Union that number, as VATNumber
// has it, is a VAT number of, or "" for none: it starts with the country's
// letters, which for Greece are EL, and what follows has the shape that
// country's have. It does not say that the number was ever given to anybody,
// which only the country knows.
func VATCountry(number string) string {
	if len(number) < 2 {
		return ""
	}
	country, rest := number[:2], number[2:]
	if country == "EL" {
		country = "GR"
	}
	if shape := vatNumbers[country]; shape == nil || !shape.MatchString(rest) {
		return ""
	}
	return country
}

// IsEUVATNumber reports whether a business can charge VAT in the European
// Union under number, as VATNumber has it: a VAT number of one of its
// countries, or the number a business outside it signs up for.
func IsEUVATNumber(number string) bool {
	return VATCountry(number) != "" || unionNumber.MatchString(number)
}
