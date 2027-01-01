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
	"strconv"
	"strings"
)

// languages are those BillCycle writes in, by the tags browsers know them by:
// English, which every other falls back to, and then the rest as a list
// offers them, by their own names (Deutsch, Español, …) and those not written
// in the Latin alphabet last. One belongs here once its words are in every
// catalog: the pages' (frontend/src/content/locales), the documents', the
// emails' and the refusals'.
var languages = []string{"en", "de", "es", "fr", "it", "nl", "pl", "pt-BR", "ko", "ja", "zh-CN"}

// Languages are the languages BillCycle writes in, English first.
func Languages() []string { return slices.Clone(languages) }

// LanguageOf is the language BillCycle writes in for a reader of tag, a
// language tag in any case and with any country ("es-MX", "PT_br"), or "" for
// one it has no words in. A reader of Portuguese anywhere is written to as in
// Brazil. Chinese is written in simplified characters, so it answers only the
// tags of those who read them.
func LanguageOf(tag string) string {
	tag = strings.ReplaceAll(strings.TrimSpace(tag), "_", "-")
	for _, l := range languages {
		if strings.EqualFold(l, tag) {
			return l
		}
	}
	first, rest, _ := strings.Cut(strings.ToLower(tag), "-")
	if first == "zh" {
		for _, part := range strings.Split(rest, "-") {
			if slices.Contains([]string{"hant", "tw", "hk", "mo"}, part) {
				return ""
			}
		}
	}
	for _, l := range languages {
		if own, _, _ := strings.Cut(l, "-"); own == first {
			return l
		}
	}
	return ""
}

// LanguageNamed is the language BillCycle writes in that typed names, as a
// spreadsheet or another program may write one: by its name in any of those
// languages, in any case ("French", "Français", "Französisch"), or by a tag as
// LanguageOf reads one; and "" for any other.
func LanguageNamed(typed string) string {
	if l, ok := languageNames[strings.ToLower(strings.TrimSpace(typed))]; ok {
		return l
	}
	return LanguageOf(typed)
}

// AcceptedLocale is what a request that asks for header, its Accept-Language,
// is answered in: the reader's first choice among the languages BillCycle
// writes in, in the country they read it in where they say, and English when
// they ask for none of them.
func AcceptedLocale(header string) Locale {
	if l, ok := AcceptedAmong(header, languages); ok {
		return l
	}
	return English
}

// AcceptedAmong is the first choice of a reader whose browser asks for
// header, its Accept-Language, among the languages offered, in the country
// they read it in where they say, and whether they ask for any of them.
func AcceptedAmong(header string, offered []string) (Locale, bool) {
	type choice struct {
		tag    string
		weight float64
	}
	var choices []choice
	for _, part := range strings.Split(header, ",") {
		tag, q, weighed := strings.Cut(part, ";")
		c := choice{tag: strings.TrimSpace(tag), weight: 1}
		if weighed {
			w, err := strconv.ParseFloat(strings.TrimPrefix(strings.ReplaceAll(q, " ", ""), "q="), 64)
			if err != nil {
				continue
			}
			c.weight = w
		}
		if c.tag != "" && c.weight > 0 {
			choices = append(choices, c)
		}
	}
	slices.SortStableFunc(choices, func(a, b choice) int {
		switch {
		case a.weight > b.weight:
			return -1
		case a.weight < b.weight:
			return 1
		}
		return 0
	})
	for _, c := range choices {
		if l := LanguageOf(c.tag); slices.Contains(offered, l) {
			return LocaleOf(l, countryIn(c.tag)), true
		}
	}
	return "", false
}

// countryIn is the country a language tag names, "MX" in es-MX and in
// es-Latn-MX, or "" for a tag that names none BillCycle knows.
func countryIn(tag string) string {
	for _, part := range strings.Split(tag, "-")[1:] {
		if part = strings.ToUpper(part); IsCountry(part) {
			return part
		}
	}
	return ""
}
