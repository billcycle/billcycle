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
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strconv"
	"strings"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// Every word a document prints comes from a catalog of the language it is
// written in, words/<language>.json, which holds what the pages' catalog
// (frontend/src/content/locales) says of the same things, so that paper and
// screen say them alike: the sheet's words, where an invoice stands, its
// terms, the names taxes go by, and the names of the US states and of the
// countries, the latter as a browser names them in that language. A
// language with no catalog is written in English.
//
//go:embed words/*.json
var wordFiles embed.FS

// fallback is the language a document is written in when its own has no
// catalog.
const fallback = "en"

// words are what a document says: its language's catalog, its keys flattened
// to "sheet.total", and who it says it to, whose country decides how its
// amounts and days are written where that differs in one language.
type words struct {
	said   map[string]string
	locale utils.Locale
}

// wordsIn are the words of l's language, for whoever reads l; or English's,
// when there is no catalog for it.
func (s *Service) wordsIn(l utils.Locale) words {
	if said, ok := s.words[l.Language()]; ok {
		return words{said: said, locale: l}
	}
	return words{said: s.words[fallback], locale: fallback}
}

// loadWords reads every catalog from files (wordFiles, but for a test), by
// language.
func loadWords(files fs.FS) (map[string]map[string]string, error) {
	// Glob fails only on a malformed pattern, which this is not.
	names, _ := fs.Glob(files, "words/*.json")
	out := make(map[string]map[string]string, len(names))
	for _, f := range names {
		b, err := fs.ReadFile(files, f)
		if err != nil {
			return nil, err
		}
		var tree map[string]any
		if err := json.Unmarshal(b, &tree); err != nil {
			return nil, fmt.Errorf("read %s: %w", f, err)
		}
		said := map[string]string{}
		flatten(said, "", tree)
		out[strings.TrimSuffix(path.Base(f), ".json")] = said
	}
	if out[fallback] == nil {
		return nil, fmt.Errorf("no catalog for %s, which every document falls back to", fallback)
	}
	// Words a catalog has not got yet are said in English, but for the
	// countries, which every language names itself (words.country).
	for _, said := range out {
		for key, words := range out[fallback] {
			if _, ok := said[key]; !ok && !strings.HasPrefix(key, "countries.") {
				said[key] = words
			}
		}
	}
	return out, nil
}

// flatten puts tree's words in said under their dotted keys.
func flatten(said map[string]string, prefix string, tree map[string]any) {
	for k, v := range tree {
		switch v := v.(type) {
		case string:
			said[prefix+k] = v
		case map[string]any:
			flatten(said, prefix+k+".", v)
		}
	}
}

// t is the words under key with each {name} filled in from args, given as
// name and value in turn. A key no catalog has is said as itself, as the
// pages say one, so that it shows rather than vanishes.
func (w words) t(key string, args ...string) string {
	s, ok := w.said[key]
	if !ok {
		return key
	}
	return filledIn(s, args)
}

// count is t for words that count something, in the form the language gives
// n of it (utils.Locale.Form), with n written in them as {n}.
func (w words) count(n int, key string, args ...string) string {
	s, ok := w.said[key]
	if !ok {
		return key
	}
	return filledIn(w.locale.Form(int64(n), s), append([]string{"n", strconv.Itoa(n)}, args...))
}

// filledIn is s with each {name} filled in from args.
func filledIn(s string, args []string) string {
	for i := 0; i+1 < len(args); i += 2 {
		s = strings.ReplaceAll(s, "{"+args[i]+"}", args[i+1])
	}
	return s
}

// commas is items as a plain list of them: "INV-2026-0068, INV-2026-0071".
func (w words) commas(items []string) string { return strings.Join(items, w.t("sheet.comma")) }

// and is items as one list, in the catalog's words: "INV-2026-0068 and
// INV-2026-0071"; one item alone is itself.
func (w words) and(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return w.t("sheet.and", "first", w.commas(items[:len(items)-1]), "last", items[len(items)-1])
}

// or is items as one choice among them, in the catalog's words: "card or
// bank account", "card, PayPal or bank account"; one item alone is itself.
func (w words) or(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return w.t("sheet.or", "first", w.commas(items[:len(items)-1]), "last", items[len(items)-1])
}

// terms are the terms in a word: "Due on receipt", or "Net 30".
func (w words) terms(days int) string {
	if days == 0 {
		return w.t("terms.now")
	}
	return w.t("terms.net", "n", strconv.Itoa(days))
}

// state is a US state, district or territory by its name, or by its code
// when the catalog has none for it.
func (w words) state(code string) string {
	if name, ok := w.said["usStates."+code]; ok {
		return name
	}
	return code
}

// country is a country by its name: the catalog's own, which only English
// has, or the one the language has for it (utils.Locale.Country), or its code
// when neither has one.
func (w words) country(code string) string {
	if name, ok := w.said["countries."+code]; ok {
		return name
	}
	return w.locale.Country(code)
}

// method is how a payment came, as a list names it: a check by its number,
// "Check 3134" (its reference alone when that says Check already); a bank
// transfer or cash by the method's name; and some other way by what staff
// wrote with it, or "Other" when they wrote nothing.
func (w words) method(method, reference string) string {
	name := w.t("methods." + method)
	switch method {
	case models.MethodCheck:
		if reference == "" {
			return name
		}
		if strings.HasPrefix(strings.ToLower(reference), strings.ToLower(name)) {
			return reference
		}
		return name + " " + reference
	case models.MethodOther:
		if reference != "" {
			return reference
		}
	}
	return name
}

// paidWith is what payment p was paid with, as its receipt names it: a card
// by its network and its last four digits, "Visa ••4242"; a bank account by
// its bank's name, or as a bank account, and its last four; and a payment
// recorded by hand as method says it came.
func (w words) paidWith(p models.Payment) string {
	var name string
	switch p.Method {
	case models.MethodCard:
		name = w.brand(p.CardBrand)
	case models.MethodBankAccount:
		name = p.BankName
		if name == "" {
			name = w.t("methods." + models.MethodBankAccount)
		}
	default:
		return w.method(p.Method, p.Reference)
	}
	if p.Last4 == "" {
		return name
	}
	return w.t("paidWith.last4", "name", name, "last4", p.Last4)
}

// brand is a card's network by its name, from the provider's word for it
// ("visa"), or "Card" for one the catalog has no name for.
func (w words) brand(word string) string {
	if name, ok := w.said["cards."+word]; ok {
		return name
	}
	return w.t("methods." + models.MethodCard)
}

// Method is what payment p was paid with, in lang (English when there is no
// catalog for it), as its receipt names it (words.paidWith): what the email
// that carries the receipt says of it too.
func (s *Service) Method(lang string, p models.Payment) string {
	return s.wordsIn(utils.Locale(lang)).paidWith(p)
}

// Country is the country with code by its name, in lang (English when there
// is no catalog for it), as a document writes the address it is in: "United
// States"; the code itself when the catalog has no name for it, and "" for
// none.
func (s *Service) Country(lang, code string) string {
	return s.wordsIn(utils.Locale(lang)).country(code)
}

// TaxName is a tax by its name alone, in lang (English when there is no
// catalog for it), as a document names it before its rate: "Vermont sales
// tax", "Burlington local tax", or the name the business gave a rate of
// its own. An export's import file names each rate it carries by it, as
// the documents it imports print the name they are given.
func (s *Service) TaxName(lang string, x models.InvoiceTax) string {
	return s.wordsIn(utils.Locale(lang)).taxName(x)
}

// tax is a tax by its name and rate, as the sheet prints it under the
// subtotal: "Vermont sales tax 6%", "Burlington local tax 1%", or the name
// the business gave a rate of its own. One the customer accounts for
// themselves has no rate to say: "VAT reverse charge".
func (w words) tax(x models.InvoiceTax) string {
	if x.Kind == "reverse" {
		return w.taxName(x)
	}
	return w.t("taxes.applied", "name", w.taxName(x), "rate", w.percent(x.Rate))
}

// taxName is a tax by its name alone, as tax prints it before its rate.
func (w words) taxName(x models.InvoiceTax) string {
	switch x.Kind {
	case "state":
		return w.t("taxes.state", "state", w.state(x.Region))
	case "local":
		return w.t("taxes.local", "town", x.Town)
	case "reverse":
		return w.t("taxes.reverse", "name", x.Name)
	}
	return x.Name
}

// quantity is a quantity in thousandths as a document prints it, with the
// places it needs and no more, the thousands marked: "1", "2.5", "1,250".
func (w words) quantity(thousandths int64) string { return w.locale.Thousandths(thousandths) }

// percent is a rate in thousandths of a percent as a percentage: "6%",
// "5.5%", "9.975%".
func (w words) percent(thousandths int) string { return w.locale.Percent(thousandths) }
