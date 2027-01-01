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

package apierr

import (
	"cmp"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/billcycle/billcycle/utils"
)

// What the server tells people is written in English where it is made, and
// told in the language each of them reads, from that language's catalog,
// words/<language>.json: each sentence as it is written in the code, its
// verbs in it, and beside it the same sentence in that language with the same
// verbs, numbered (%[2]s) where they come in another order. A sentence a
// catalog lacks is told in English.
//
//go:embed words/*.json
var wordFiles embed.FS

// catalogs are the sentences of every language but English, by language.
var catalogs = mustLoad(wordFiles)

// mustLoad reads every catalog in files. They are embedded, so one that does
// not read is a broken build, which every test of this package stops at.
func mustLoad(files fs.FS) map[string]map[string]string {
	// Glob fails only on a malformed pattern, which this is not.
	names, _ := fs.Glob(files, "words/*.json")
	out := make(map[string]map[string]string, len(names))
	for _, name := range names {
		b, err := fs.ReadFile(files, name)
		if err != nil {
			panic(fmt.Sprintf("read %s: %v", name, err))
		}
		var words map[string]string
		if err := json.Unmarshal(b, &words); err != nil {
			panic(fmt.Sprintf("read %s: %v", name, err))
		}
		out[strings.TrimSuffix(path.Base(name), ".json")] = words
	}
	return out
}

// Phrase is a sentence, or a part of one, that has no values in it: the name
// of a setting that a refusal starts with, or a whole refusal kept to be told
// later. A constant given where a Phrase is taken is one of the catalogs'.
type Phrase string

// In is p in l's language, or as it is when that has no words for it.
func (p Phrase) In(l utils.Locale) string {
	if said, ok := catalogs[l.Language()][string(p)]; ok {
		return said
	}
	return string(p)
}

// In is what e says, as a reader of l is told it.
func (e *Error) In(l utils.Locale) string {
	if e.format == "" {
		return Phrase(e.Message).In(l)
	}
	return Say(l, e.format, e.args...)
}

// Told is what e says, for a sentence that quotes it, in whatever language
// that sentence is told.
func (e *Error) Told() utils.Worded { return e.In }

// Sentence is format with args filled in, to be told in whatever language it
// is read in.
func Sentence(format string, args ...any) utils.Worded {
	return func(l utils.Locale) string { return Say(l, format, args...) }
}

// inLanguage is a value each language writes in its own way: a Phrase, or a
// utils.Worded such as an amount.
type inLanguage interface{ In(l utils.Locale) string }

// Say is format with args filled in, as a reader of l is told it, each
// argument that languages write in their own way as l writes it. A sentence
// l's language has no words for is told in English, the arguments with it;
// but a format that is all arguments has no words of its own to lack, and
// text it is filled in with is a sentence made elsewhere (Retold).
func Say(l utils.Locale, format string, args ...any) string {
	said, ok := catalogs[l.Language()][format]
	wordless := !hasWords(format)
	if !ok && !wordless {
		return fmt.Sprintf(format, args...)
	}
	if !ok {
		said = format
	}
	told := make([]any, len(args))
	for i, a := range args {
		switch v := a.(type) {
		case inLanguage:
			a = v.In(l)
		case error:
			a = Retold(l, v.Error())
		case string:
			if wordless {
				a = Retold(l, v)
			}
		}
		told[i] = a
	}
	return fmt.Sprintf(said, told...)
}

// verb is a verb of a format, numbered or not: %s, %[2]d, %%.
var verb = regexp.MustCompile(`%(?:\[(\d+)\])?([sdqvw%])`)

// hasWords reports whether anything of format is said by its own words.
func hasWords(format string) bool {
	return strings.ContainsFunc(verb.ReplaceAllString(format, ""), unicode.IsLetter)
}

// English is format with args filled in, in English, as something kept to be
// read later is written: whoever reads it is told it in their language
// (Retold).
func English(format string, args ...any) string { return fmt.Sprintf(format, args...) }

// Kept is text, something kept as it was told in English, to be told in
// whatever language it is read in (Retold).
func Kept(text string) utils.Worded {
	return func(l utils.Locale) string { return Retold(l, text) }
}

// Retold is text, something kept as it was told in English (a refusal a
// scheduled send ended with, a payment provider's reason), as a reader of l
// is told it: its phrase in l's language, or the sentence it was made from,
// found by its words, with what filled it in retold as well, or left as it
// is written. Text no catalog knows is left as it is.
func Retold(l utils.Locale, text string) string {
	words := catalogs[l.Language()]
	if words == nil || text == "" {
		return text
	}
	if said, ok := words[text]; ok {
		return said
	}
	for _, s := range known() {
		found := s.match(text)
		if found == nil {
			continue
		}
		said, ok := words[s.format]
		if !ok {
			return text
		}
		next := 0
		return verb.ReplaceAllStringFunc(said, func(v string) string {
			m := verb.FindStringSubmatch(v)
			if m[2] == "%" {
				return "%"
			}
			at := next
			if m[1] != "" {
				at = int(m[1][0] - '1')
			}
			next = at + 1
			if at >= len(found) {
				return v
			}
			return Retold(l, found[at])
		})
	}
	// A sentence made part of another one starts with a small letter there.
	if first, size := utf8.DecodeRuneInString(text); unicode.IsLower(first) {
		if whole := string(unicode.ToUpper(first)) + text[size:]; Retold(l, whole) != whole {
			return Retold(l, whole)
		}
	}
	return text
}

// template is a sentence of the catalogs that values fill in, as text made
// from it is known by.
type template struct {
	format string
	// starts and ends are the words before the first value and after the
	// last, which tell most text apart at once, and written what the whole
	// of it reads as.
	starts, ends string
	written      *regexp.Regexp
}

// match is what filled t in to make text, or nil when text was not made from
// it.
func (t template) match(text string) []string {
	if !strings.HasPrefix(text, t.starts) || !strings.HasSuffix(text, t.ends) {
		return nil
	}
	m := t.written.FindStringSubmatch(text)
	if m == nil {
		return nil
	}
	return m[1:]
}

// known are the sentences values fill in, of every catalog, those with the
// most words of their own first, so that text is known by the closest one.
var known = sync.OnceValue(func() []template {
	formats := map[string]bool{}
	for _, words := range catalogs {
		for format := range words {
			if verb.MatchString(format) {
				formats[format] = true
			}
		}
	}
	out := make([]template, 0, len(formats))
	for format := range formats {
		parts := verb.Split(format, -1)
		t := template{format: format, starts: parts[0], ends: parts[len(parts)-1]}
		pattern := regexp.QuoteMeta(parts[0])
		for i, v := range verb.FindAllStringSubmatch(format, -1) {
			switch v[2] {
			case "%":
				pattern += "%"
			case "d":
				pattern += `(-?\d+)`
			case "q":
				pattern += `("(?:[^"\\]|\\.)*")`
			default:
				pattern += `(.+)`
			}
			pattern += regexp.QuoteMeta(parts[i+1])
		}
		t.written = regexp.MustCompile("(?s)^" + pattern + "$")
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b template) int {
		own := func(t template) int { return len(verb.ReplaceAllString(t.format, "")) }
		return cmp.Or(cmp.Compare(own(b), own(a)), strings.Compare(a.format, b.format))
	})
	return out
})
