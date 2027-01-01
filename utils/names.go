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
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// FoldName is a name folded for comparing: in lower case, each accented
// letter written one way (é typed as one character or as e and an accent is
// one é), and its words one space apart. Two names that fold alike are one
// name, whatever each engine's own comparison does with case, which is why
// the services keep the folded name in a column of its own with a unique
// index on it.
func FoldName(name string) string {
	return strings.ToLower(norm.NFC.String(strings.Join(strings.Fields(name), " ")))
}

// FirstName is what an email or a page calls somebody: the first of their
// names, past a title written with a full stop, "Nora" for "Dr. Nora Fields".
func FirstName(name string) string {
	names := strings.Fields(name)
	if len(names) > 1 && strings.HasSuffix(names[0], ".") {
		names = names[1:]
	}
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

// MaxSlug keeps an address short enough to read, and well within a slug
// column with a number after it.
const MaxSlug = 80

// Slug makes the name something called name goes by in admin's addresses:
// its letters and digits in lower case and without accents, with each run of
// anything else between them one hyphen. "Harbor & Pine Dental" is
// harbor-pine-dental, and "Café Ortíz" cafe-ortiz. A name with no such letter
// or digit is fallback, to which the caller adds the next free number.
func Slug(name, fallback string) string {
	// The accents come off the letters (é is e, ñ is n). A chain is made
	// for each name, as one keeps its place and is not for two at once; its
	// parts never fail on text, which a name has been checked to be.
	unaccent := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	folded, _, _ := transform.String(unaccent, name)
	var b strings.Builder
	gap := false
	for _, r := range strings.ToLower(folded) {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			gap = true
			continue
		}
		if gap && b.Len() > 0 {
			b.WriteByte('-')
		}
		gap = false
		b.WriteRune(r)
	}
	slug := b.String()
	if len(slug) > MaxSlug {
		slug = strings.TrimRight(slug[:MaxSlug], "-")
	}
	if slug == "" {
		return fallback
	}
	return slug
}
