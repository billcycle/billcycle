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

package documents

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

func TestLoadWords(t *testing.T) {
	en := &fstest.MapFile{Data: []byte(`{"sheet": {"total": "Total", "pages": 2, "list": ["x"]}, "top": "Top"}`)}
	got, err := loadWords(fstest.MapFS{"words/en.json": en, "words/fr.json": {Data: []byte(`{"sheet": {"total": "Total TTC"}}`)}})
	if err != nil {
		t.Fatal(err)
	}
	// Keys are flattened, what is not a word is left out, and a word a
	// language has not got yet is English's.
	want := map[string]map[string]string{
		"en": {"sheet.total": "Total", "top": "Top"}, "fr": {"sheet.total": "Total TTC", "top": "Top"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("loadWords = %v, want %v", got, want)
	}
	for name, files := range map[string]fstest.MapFS{
		"words/de.json":     {"words/en.json": en, "words/de.json": {Data: []byte(`{"sheet": `)}},
		"no catalog for en": {"words/fr.json": en},
		// A folder that looks like a catalog cannot be read as one.
		"words/es.json": {"words/en.json": en, "words/es.json/x": {Data: []byte(`{}`)}},
	} {
		if _, err := loadWords(files); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("loadWords = %v, want it to say %s", err, name)
		}
	}
}

// Every language BillCycle writes in has a catalog of its own for documents,
// which says what English's says. Its countries are named elsewhere
// (utils.Locale.Country), and what the names of states and of cards are in
// English they are in every language.
func TestEveryLanguagesWords(t *testing.T) {
	read := func(lang string) map[string]string {
		b, err := wordFiles.ReadFile("words/" + lang + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var tree map[string]any
		if err := json.Unmarshal(b, &tree); err != nil {
			t.Fatal(err)
		}
		said := map[string]string{}
		flatten(said, "", tree)
		maps.DeleteFunc(said, func(key, _ string) bool {
			group, _, _ := strings.Cut(key, ".")
			return slices.Contains([]string{"countries", "usStates", "cards"}, group)
		})
		return said
	}
	for _, lang := range utils.Languages()[1:] {
		t.Run(lang, func(t *testing.T) { testsupport.Translated(t, lang, read(fallback), read(lang)) })
	}
}

func TestWords(t *testing.T) {
	w := service(t).wordsIn(utils.English)
	for _, c := range []struct{ got, want string }{
		{w.t("sheet.total"), "Total"},
		{w.t("sheet.taxId", "id", "83-1234567"), "Tax ID 83-1234567"},
		{w.t("sheet.foot", "seller", "Larkspur Studio", "document", "Invoice INV-0001", "page", "1", "pages", "2"), "Larkspur Studio · Invoice INV-0001 · Page 1 of 2"},
		// A name with no value is left as it is, and a key the catalog
		// lacks says itself.
		{w.t("sheet.taxId", "id"), "Tax ID {id}"},
		{w.t("sheet.nope"), "sheet.nope"},
		{w.terms(0), "Due on receipt"},
		{w.terms(30), "Net 30"},
		{w.state("VT"), "Vermont"},
		{w.state("ZZ"), "ZZ"},
		{w.country("CA"), "Canada"},
		{w.country("QQ"), "QQ"},
		{w.tax(models.InvoiceTax{Kind: "state", Region: "VT", Rate: 6000}), "Vermont sales tax 6%"},
		{w.tax(models.InvoiceTax{Kind: "local", Region: "VT", Town: "Burlington", Rate: 1000}), "Burlington local tax 1%"},
		{w.tax(models.InvoiceTax{Kind: "named", Name: "Hospitality levy", Rate: 2500}), "Hospitality levy 2.5%"},
		// A check by its number, once; the other ways by their names, or
		// what staff wrote for some other way.
		{w.method(models.MethodCheck, "3134"), "Check 3134"},
		{w.method(models.MethodCheck, "check 3134"), "check 3134"},
		{w.method(models.MethodCheck, ""), "Check"},
		{w.method(models.MethodTransfer, "Wire 20991"), "Bank transfer"},
		{w.method(models.MethodCash, ""), "Cash"},
		{w.method(models.MethodOther, "Money order 55"), "Money order 55"},
		{w.method(models.MethodOther, ""), "Other"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

// What a payment was paid with is said in the customer's language, as the
// receipt the email carries says it, and in English for a language with no
// catalog: a card by its network and last four digits, a bank account by
// its bank, and a payment recorded by hand as it came.
func TestMethod(t *testing.T) {
	s := service(t)
	tests := []struct {
		name string
		p    models.Payment
		want string
	}{
		{"a check", models.Payment{Method: models.MethodCheck, Reference: "3134"}, "Check 3134"},
		{"a card", models.Payment{Method: models.MethodCard, CardBrand: "visa", Last4: "4242"}, "Visa ••4242"},
		{"a card of another network", models.Payment{Method: models.MethodCard, CardBrand: "amex", Last4: "8431"},
			"American Express ••8431"},
		{"a card of a network with no name", models.Payment{Method: models.MethodCard, CardBrand: "eftpos_au", Last4: "0001"},
			"Card ••0001"},
		{"a card whose digits were not said", models.Payment{Method: models.MethodCard, CardBrand: "mastercard"}, "Mastercard"},
		{"a bank account", models.Payment{Method: models.MethodBankAccount, BankName: "Ledyard Bank", Last4: "3307"},
			"Ledyard Bank ••3307"},
		{"a bank account whose bank was not said", models.Payment{Method: models.MethodBankAccount, Last4: "6789"},
			"Bank account ••6789"},
	}
	for _, tt := range tests {
		for _, lang := range []string{"en", "xx"} {
			t.Run(tt.name+" in "+lang, func(t *testing.T) {
				if got := s.Method(lang, tt.p); got != tt.want {
					t.Errorf("got %q, want %q", got, tt.want)
				}
			})
		}
	}
}

// A country is named as a document writes the address it is in, in
// English for a language with no catalog, and a code the catalog does not
// know, or none, is left as it is.
func TestCountry(t *testing.T) {
	s := service(t)
	tests := []struct{ code, want string }{
		{"US", "United States"},
		{"AG", "Antigua & Barbuda"},
		{"QQ", "QQ"},
		{"", ""},
	}
	for _, tt := range tests {
		for _, lang := range []string{"en", "xx"} {
			t.Run(tt.code+" in "+lang, func(t *testing.T) {
				if got := s.Country(lang, tt.code); got != tt.want {
					t.Errorf("got %q, want %q", got, tt.want)
				}
			})
		}
	}
}

// A tax's name is what the sheet prints before its rate.
func TestTaxName(t *testing.T) {
	s := service(t)
	tests := []struct {
		name string
		tax  models.InvoiceTax
		want string
	}{
		{"a state's", models.InvoiceTax{Kind: "state", Region: "VT", Rate: 6000}, "Vermont sales tax"},
		{"a town's", models.InvoiceTax{Kind: "local", Region: "VT", Town: "Burlington", Rate: 1000},
			"Burlington local tax"},
		{"a rate of the business's own", models.InvoiceTax{Kind: "rate", Name: "GST", Rate: 5000}, "GST"},
	}
	for _, tt := range tests {
		for _, lang := range []string{"en", "xx"} {
			t.Run(tt.name+" in "+lang, func(t *testing.T) {
				if got := s.TaxName(lang, tt.tax); got != tt.want {
					t.Errorf("got %q, want %q", got, tt.want)
				}
			})
		}
	}
}

func TestNumbersWritten(t *testing.T) {
	w := service(t).wordsIn(utils.English)
	for n, want := range map[int64]string{
		0: "0", 5: "0.005", 1000: "1", 2500: "2.5", 1250000: "1,250", 1234567890: "1,234,567.89",
		100000000: "100,000", -1500: "-1.5",
	} {
		if got := w.quantity(n); got != want {
			t.Errorf("quantity(%d) = %q, want %q", n, got, want)
		}
	}
	for n, want := range map[int]string{6000: "6%", 5500: "5.5%", 9975: "9.975%"} {
		if got := w.percent(n); got != want {
			t.Errorf("percent(%d) = %q, want %q", n, got, want)
		}
	}
}
