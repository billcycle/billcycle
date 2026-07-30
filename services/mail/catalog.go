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
)

// An email's template holds its own words, as whoever edits it writes them.
// What changes with what the email is about, beyond a value, is a sentence
// BillCycle words, which a template writes as a variable: the late fee still
// to come ({{late_fee.next}}), the ways an invoice can be paid
// ({{invoice.paying}}), the line at the foot that says why the email came
// ({{email.why}}). Those sentences are in a catalog of the language the
// email is written in, words/<language>.json, beside the send window's
// message, as the documents' words are beside the documents. A language
// with no catalog is written in English.

// catalog is one language's sentences, their keys flattened to
// "invoice.run_subject".
type catalog map[string]string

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
		c := catalog{}
		c.flatten("", tree)
		out[strings.TrimSuffix(path.Base(f), ".json")] = c
	}
	if out["en"] == nil {
		return nil, fmt.Errorf("no catalog of the emails' words in English, which every email falls back to")
	}
	return out, nil
}

// flatten puts tree's sentences in c under their dotted keys.
func (c catalog) flatten(prefix string, tree map[string]any) {
	for k, v := range tree {
		switch v := v.(type) {
		case string:
			c[prefix+k] = v
		case map[string]any:
			c.flatten(prefix+k+".", v)
		}
	}
}

// t is the sentence under key with each {name} filled in from args, given as
// name and value in turn. A key the catalog lacks is said as itself, so that
// it shows rather than vanishes; the catalog's test sees that none is.
func (c catalog) t(key string, args ...string) string {
	s, ok := c[key]
	if !ok {
		return key
	}
	pairs := make([]string, 0, len(args))
	for i := 0; i+1 < len(args); i += 2 {
		pairs = append(pairs, "{"+args[i]+"}", args[i+1])
	}
	// One pass, so that a value holding a {name} of its own, as a
	// customer's name may, is written as it is.
	return strings.NewReplacer(pairs...).Replace(s)
}

// or is items as one choice among them, in the catalog's words: "a card or
// bank account"; "by card, with PayPal or from a bank account". One item
// alone is itself, and none is nothing.
func (c catalog) or(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return c.t("list.or", "first", strings.Join(items[:len(items)-1], ", "), "last", items[len(items)-1])
}
