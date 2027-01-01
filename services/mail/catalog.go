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

package mail

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/billcycle/billcycle/utils"
)

// An email's template holds its own words, as whoever edits it writes them.
// What changes with what the email is about, beyond a value, is a sentence
// BillCycle words, which a template writes as a variable: the late fee still
// to come ({{late_fee.next}}), the ways an invoice can be paid
// ({{invoice.paying}}), the line at the foot that says why the email came
// ({{email.why}}). Those sentences are in a catalog of the language the
// email is written in, words/<language>.json, beside the send window's
// message, as the documents' words are beside the documents. A language
// with no catalog is written in English, and so is a sentence its catalog
// has not got yet.

// catalog is one language's sentences, their keys flattened to
// "invoice.run_subject", and the language, whose grammar chooses among the
// forms of one that counts something (count).
type catalog struct {
	locale utils.Locale
	words  map[string]string
}

// loadCatalogs reads every catalog in files (the embedded files, but for a
// test), by language.
func loadCatalogs(files fs.FS) (map[string]catalog, error) {
	// Glob fails only on a malformed pattern, which this is not.
	names, _ := fs.Glob(files, "words/*.json")
	out := make(map[string]catalog, len(names))
	for _, f := range names {
		b, err := fs.ReadFile(files, f)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", f, err)
		}
		var tree map[string]any
		if err := json.Unmarshal(b, &tree); err != nil {
			return nil, fmt.Errorf("read %s: %w", f, err)
		}
		lang := strings.TrimSuffix(path.Base(f), ".json")
		c := catalog{locale: utils.Locale(lang), words: map[string]string{}}
		c.flatten("", tree)
		out[lang] = c
	}
	english, ok := out["en"]
	if !ok {
		return nil, fmt.Errorf("no catalog of the emails' words in English, which every email falls back to")
	}
	for _, c := range out {
		for key, words := range english.words {
			if _, ok := c.words[key]; !ok {
				c.words[key] = words
			}
		}
	}
	return out, nil
}

// flatten puts tree's sentences in c under their dotted keys.
func (c catalog) flatten(prefix string, tree map[string]any) {
	for k, v := range tree {
		switch v := v.(type) {
		case string:
			c.words[prefix+k] = v
		case map[string]any:
			c.flatten(prefix+k+".", v)
		}
	}
}

// t is the sentence under key with each {name} filled in from args, given as
// name and value in turn. A key no catalog has is said as itself, so that it
// shows rather than vanishes; the catalog's test sees that none is.
func (c catalog) t(key string, args ...string) string {
	s, ok := c.words[key]
	if !ok {
		return key
	}
	return filledIn(s, args)
}

// count is t for a sentence that counts something, in the form the language
// gives n of it, which args name too.
func (c catalog) count(n int, key string, args ...string) string {
	s, ok := c.words[key]
	if !ok {
		return key
	}
	return filledIn(c.locale.Form(int64(n), s), args)
}

// filledIn is sentence with each {name} filled in from args.
func filledIn(sentence string, args []string) string {
	pairs := make([]string, 0, len(args))
	for i := 0; i+1 < len(args); i += 2 {
		pairs = append(pairs, "{"+args[i]+"}", args[i+1])
	}
	// One pass, so that a value holding a {name} of its own, as a
	// customer's name may, is written as it is.
	return strings.NewReplacer(pairs...).Replace(sentence)
}

// commas is items as a plain list of them: "INV-2026-0042, INV-2026-0043".
func (c catalog) commas(items []string) string { return strings.Join(items, c.t("list.comma")) }

// and is items as a list of all of them: "Website care, Hosting and
// Backups". One item alone is itself, and none is nothing.
func (c catalog) and(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return c.commas(items[:len(items)-1]) + c.t("list.and") + items[len(items)-1]
}

// or is items as one choice among them, in the catalog's words: "a card or
// bank account"; "by card, with PayPal or from a bank account". One item
// alone is itself, and none is nothing.
func (c catalog) or(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return c.t("list.or", "first", c.commas(items[:len(items)-1]), "last", items[len(items)-1])
}
