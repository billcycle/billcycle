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
	"sync"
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

// caRegions are the provinces and the territories of Canada, by name in
// English and in French, and postal code: what a Canadian address's province
// may be typed as, and is kept as. PQ and NF are the codes Quebec and
// Newfoundland had before, which some addresses still have.
var caRegions = map[string]string{
	"alberta": "AB", "british columbia": "BC", "colombie-britannique": "BC", "manitoba": "MB",
	"new brunswick": "NB", "nouveau-brunswick": "NB", "newfoundland and labrador": "NL", "newfoundland": "NL",
	"terre-neuve-et-labrador": "NL", "nf": "NL", "northwest territories": "NT",
	"territoires du nord-ouest": "NT", //nolint:misspell // It is French.
	"nova scotia":               "NS", "nouvelle-écosse": "NS", "nunavut": "NU", "ontario": "ON", "prince edward island": "PE",
	"île-du-prince-édouard": "PE", "pei": "PE", "quebec": "QC", "québec": "QC", "pq": "QC", "saskatchewan": "SK",
	"yukon": "YT",
}

// regions are the countries whose states or provinces an address keeps by
// their postal codes, each with what they may be typed as. Tax is charged by
// state in the United States and by province in Canada, so what is typed has
// to say which.
var regions = map[string]map[string]string{"US": usRegions, "CA": caRegions}

// Regions is every state or province of country by its postal code, in the
// order of the codes, or nothing for a country whose addresses keep theirs
// as typed.
func Regions(country string) []string {
	var codes []string
	for _, code := range regions[country] {
		if !slices.Contains(codes, code) {
			codes = append(codes, code)
		}
	}
	slices.Sort(codes)
	return codes
}

// Region is an address's state or province as it is kept: for the United
// States and Canada, the postal code of one named or abbreviated in any case
// ("vermont", "Vt" and "VT" are all VT); anywhere else, or for one nobody
// knows, what was typed, without the spaces round it.
func Region(country, typed string) string {
	typed = strings.Join(strings.Fields(typed), " ")
	known, ok := regions[country]
	if !ok {
		return typed
	}
	name := FoldName(strings.TrimSuffix(typed, "."))
	if code, ok := known[name]; ok {
		return code
	}
	if code := strings.ToUpper(name); slices.Contains(Regions(country), code) {
		return code
	}
	return typed
}

// countryNames are the countries by their codes and their English names,
// with the other names each is often written as, one country to a line:
// what a country may be typed as where it is read from text, as a CSV
// file's column.
const countryNames = `
AD Andorra
AE United Arab Emirates|UAE
AF Afghanistan
AG Antigua and Barbuda
AI Anguilla
AL Albania
AM Armenia
AO Angola
AQ Antarctica
AR Argentina
AS American Samoa
AT Austria
AU Australia
AW Aruba
AX Åland Islands
AZ Azerbaijan
BA Bosnia and Herzegovina|Bosnia
BB Barbados
BD Bangladesh
BE Belgium
BF Burkina Faso
BG Bulgaria
BH Bahrain
BI Burundi
BJ Benin
BL Saint Barthélemy|St Barts
BM Bermuda
BN Brunei|Brunei Darussalam
BO Bolivia
BQ Caribbean Netherlands|Bonaire, Sint Eustatius and Saba|Bonaire
BR Brazil
BS Bahamas
BT Bhutan
BV Bouvet Island
BW Botswana
BY Belarus
BZ Belize
CA Canada
CC Cocos (Keeling) Islands|Cocos Islands
CD Democratic Republic of the Congo|DR Congo|DRC|Congo (DRC)|Congo - Kinshasa
CF Central African Republic
CG Republic of the Congo|Congo|Congo - Brazzaville
CH Switzerland
CI Côte d'Ivoire|Ivory Coast
CK Cook Islands
CL Chile
CM Cameroon
CN China
CO Colombia
CR Costa Rica
CU Cuba
CV Cape Verde|Cabo Verde
CW Curaçao
CX Christmas Island
CY Cyprus
CZ Czechia|Czech Republic
DE Germany|Deutschland
DJ Djibouti
DK Denmark
DM Dominica
DO Dominican Republic
DZ Algeria
EC Ecuador
EE Estonia
EG Egypt
EH Western Sahara
ER Eritrea
ES Spain
ET Ethiopia
FI Finland
FJ Fiji
FK Falkland Islands
FM Micronesia
FO Faroe Islands
FR France
GA Gabon
GB United Kingdom|UK|Great Britain|Britain|England|Scotland|Wales|Northern Ireland
GD Grenada
GE Georgia
GF French Guiana
GG Guernsey
GH Ghana
GI Gibraltar
GL Greenland
GM Gambia
GN Guinea
GP Guadeloupe
GQ Equatorial Guinea
GR Greece
GS South Georgia and the South Sandwich Islands
GT Guatemala
GU Guam
GW Guinea-Bissau
GY Guyana
HK Hong Kong
HM Heard and McDonald Islands|Heard Island and McDonald Islands
HN Honduras
HR Croatia
HT Haiti
HU Hungary
ID Indonesia
IE Ireland
IL Israel
IM Isle of Man
IN India
IO British Indian Ocean Territory
IQ Iraq
IR Iran
IS Iceland
IT Italy
JE Jersey
JM Jamaica
JO Jordan
JP Japan
KE Kenya
KG Kyrgyzstan
KH Cambodia
KI Kiribati
KM Comoros
KN Saint Kitts and Nevis
KP North Korea
KR South Korea|Korea|Republic of Korea
KW Kuwait
KY Cayman Islands
KZ Kazakhstan
LA Laos
LB Lebanon
LC Saint Lucia
LI Liechtenstein
LK Sri Lanka
LR Liberia
LS Lesotho
LT Lithuania
LU Luxembourg
LV Latvia
LY Libya
MA Morocco
MC Monaco
MD Moldova
ME Montenegro
MF Saint Martin
MG Madagascar
MH Marshall Islands
MK North Macedonia|Macedonia
ML Mali
MM Myanmar|Burma
MN Mongolia
MO Macao|Macau
MP Northern Mariana Islands
MQ Martinique
MR Mauritania
MS Montserrat
MT Malta
MU Mauritius
MV Maldives
MW Malawi
MX Mexico
MY Malaysia
MZ Mozambique
NA Namibia
NC New Caledonia
NE Niger
NF Norfolk Island
NG Nigeria
NI Nicaragua
NL Netherlands|Holland
NO Norway
NP Nepal
NR Nauru
NU Niue
NZ New Zealand
OM Oman
PA Panama
PE Peru
PF French Polynesia
PG Papua New Guinea
PH Philippines
PK Pakistan
PL Poland
PM Saint Pierre and Miquelon
PN Pitcairn Islands|Pitcairn
PR Puerto Rico
PS Palestine|Palestinian Territories
PT Portugal
PW Palau
PY Paraguay
QA Qatar
RE Réunion
RO Romania
RS Serbia
RU Russia|Russian Federation
RW Rwanda
SA Saudi Arabia
SB Solomon Islands
SC Seychelles
SD Sudan
SE Sweden
SG Singapore
SH Saint Helena
SI Slovenia
SJ Svalbard and Jan Mayen
SK Slovakia
SL Sierra Leone
SM San Marino
SN Senegal
SO Somalia
SR Suriname
SS South Sudan
ST São Tomé and Príncipe
SV El Salvador
SX Sint Maarten
SY Syria
SZ Eswatini|Swaziland
TC Turks and Caicos Islands
TD Chad
TF French Southern Territories
TG Togo
TH Thailand
TJ Tajikistan
TK Tokelau
TL Timor-Leste|East Timor
TM Turkmenistan
TN Tunisia
TO Tonga
TR Türkiye|Turkey
TT Trinidad and Tobago
TV Tuvalu
TW Taiwan
TZ Tanzania
UA Ukraine
UG Uganda
UM U.S. Outlying Islands|United States Minor Outlying Islands
US United States|USA|United States of America|America
UY Uruguay
UZ Uzbekistan
VA Vatican City|Holy See
VC Saint Vincent and the Grenadines
VE Venezuela
VG British Virgin Islands
VI U.S. Virgin Islands|US Virgin Islands
VN Vietnam|Viet Nam
VU Vanuatu
WF Wallis and Futuna
WS Samoa
YE Yemen
YT Mayotte
ZA South Africa
ZM Zambia
ZW Zimbabwe
`

// countryByName is each country's code by countryKey of its names.
var countryByName = func() map[string]string {
	out := map[string]string{}
	for line := range strings.Lines(strings.TrimSpace(countryNames)) {
		code, names, _ := strings.Cut(strings.TrimSpace(line), " ")
		for name := range strings.SplitSeq(names, "|") {
			out[countryKey(name)] = code
		}
	}
	return out
}()

// CountryName is the country with code by its name in English, for what is
// said of it where no catalog of words is at hand, or the code when nobody
// knows it.
func CountryName(code string) string {
	for line := range strings.Lines(strings.TrimSpace(countryNames)) {
		if c, names, _ := strings.Cut(strings.TrimSpace(line), " "); c == code {
			name, _, _ := strings.Cut(names, "|")
			return name
		}
	}
	return code
}

// countryKey is a country's name as names are told apart: its letters and
// digits without accents, in lower case (Slug), without "the", "and" or
// "of", "&" being "and", and with "saint" as "st"; so that "St. Kitts &
// Nevis" and "Saint Kitts and Nevis" are one name, and "U.S.A." is "usa".
func countryKey(name string) string {
	var out strings.Builder
	for word := range strings.SplitSeq(Slug(name, ""), "-") {
		switch word {
		case "the", "and", "of":
		case "saint":
			out.WriteString("st")
		default:
			out.WriteString(word)
		}
	}
	return out.String()
}

// CountryCode is the code of the country typed: by its two-letter code in
// any case, by its English name or another it is often written as
// (countryNames), in any case and with or without accents, or by its name in
// another language BillCycle writes in ("Deutschland", "日本"); and whether
// there is one.
func CountryCode(typed string) (string, bool) {
	typed = strings.TrimSpace(typed)
	if code := strings.ToUpper(typed); IsCountry(code) {
		return code, true
	}
	if code, ok := countryByName[countryKey(typed)]; ok && typed != "" {
		return code, true
	}
	code := countryAbroad()[strings.ToLower(typed)]
	return code, code != ""
}

// countryAbroad is each country's code by its names in every language but
// English, in lower case and as spreadsheets often write them, without
// accents. A name two countries go by in two languages is none's. It is made
// when a name first asks for it, as few ever do.
var countryAbroad = sync.OnceValue(func() map[string]string {
	out := map[string]string{}
	for _, names := range countriesIn {
		for code, name := range names {
			name = strings.ToLower(name)
			for _, key := range []string{name, strings.ReplaceAll(Slug(name, name), "-", " ")} {
				if had, ok := out[key]; ok && had != code {
					code = ""
				}
				out[key] = code
			}
		}
	}
	return out
})
