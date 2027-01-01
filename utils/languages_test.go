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
	"testing"

	"github.com/billcycle/billcycle/utils"
)

func TestLanguagesAreGivenAsACopy(t *testing.T) {
	got := utils.Languages()
	if got[0] != "en" {
		t.Fatalf("Languages()[0] = %q, want English first", got[0])
	}
	got[0] = "xx"
	if utils.Languages()[0] != "en" {
		t.Error("changing what Languages gave changed the list")
	}
}

func TestLanguageOf(t *testing.T) {
	for tag, want := range map[string]string{
		"en": "en", "en-GB": "en", "ES": "es", "es-MX": "es", "es-419": "es", "pt": "pt-BR", "pt_br": "pt-BR", "pt-PT": "pt-BR",
		"zh": "zh-CN", "zh-Hans-SG": "zh-CN", "zh-TW": "", "zh-Hant": "", "zh-Hant-HK": "", " de ": "de", "sv": "", "": "", "*": "",
	} {
		if got := utils.LanguageOf(tag); got != want {
			t.Errorf("LanguageOf(%q) = %q, want %q", tag, got, want)
		}
	}
}

// A language is known by its name in any of those BillCycle writes in, as a
// spreadsheet from anywhere may name one, and by its tag.
func TestLanguageNamed(t *testing.T) {
	for typed, want := range map[string]string{
		"French": "fr", "français": "fr", " Französisch ": "fr", "FRANCÉS": "fr", "フランス語": "fr",
		"Portuguese": "pt-BR", "Português (Brasil)": "pt-BR", "pt": "pt-BR", "中文": "zh-CN", "简体中文": "zh-CN",
		"en-GB": "en", "de_AT": "de", "Swedish": "", "sv": "", "Traditional Chinese": "", "zh-TW": "", "": "",
	} {
		if got := utils.LanguageNamed(typed); got != want {
			t.Errorf("LanguageNamed(%q) = %q, want %q", typed, got, want)
		}
	}
}

func TestAcceptedLocale(t *testing.T) {
	for _, tt := range []struct {
		name, header string
		want         utils.Locale
	}{
		{"nothing asked for", "", "en"},
		{"one language", "de", "de"},
		{"with its country", "es-MX,es;q=0.9,en;q=0.8", "es-MX"},
		{"a country by way of its script", "es-Latn-MX", "es-MX"},
		{"a region that is no country", "es-419,es;q=0.9", "es"},
		{"the first BillCycle writes in", "sv-SE,sv;q=0.9,nl;q=0.8,en;q=0.7", "nl"},
		{"by weight rather than by place", "en;q=0.5, fr-CA;q=0.9", "fr-CA"},
		{"one refused", "fr;q=0, it", "it"},
		{"a weight that is no number", "fr;q=high, it;q=0.1", "it"},
		{"a tag of its own country", "pt-PT", "pt-BR"},
		{"English in a country of its own", "en-GB", "en"},
		{"none it writes in", "sv, fi;q=0.5", "en"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := utils.AcceptedLocale(tt.header); got != tt.want {
				t.Errorf("AcceptedLocale(%q) = %q, want %q", tt.header, got, tt.want)
			}
		})
	}
}

// Where only some of the languages are offered, a reader is answered in the
// first of those they ask for, whatever they ask for before it.
func TestAcceptedAmong(t *testing.T) {
	offered := []string{"en", "fr"}
	for header, want := range map[string]utils.Locale{
		"de-AT,de;q=0.9,fr-BE;q=0.5": "fr-BE", "en-GB,fr;q=0.8": "en", "de, sv;q=0.4": "", "": "",
	} {
		if got, ok := utils.AcceptedAmong(header, offered); got != want || ok != (want != "") {
			t.Errorf("AcceptedAmong(%q) = %q, %v, want %q", header, got, ok, want)
		}
	}
}
