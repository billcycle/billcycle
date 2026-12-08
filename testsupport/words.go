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

package testsupport

import (
	"bufio"
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The lines of a words file that Words reads: a key that opens a group of
// words, a key with its words after it on the same line or the next, and the
// end of a group. The frontend's formatter keeps each key on a line of its
// own, so a line is enough to tell them apart.
var (
	wordGroup = regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_]*|"[^"]+"):\s*\{\s*$`)
	wordKey   = regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_]*|"[^"]+"):(\s|$)`)
	wordsEnd  = regexp.MustCompile(`^\s*\}[,;]?\s*$`)
)

// InterfaceWords is every key of the interface's words in English with its
// words, as Words reads them: those of the customers' pages and those of
// admin's (frontend/src/content/locales/en). It lets a test of the server
// check that each name the server gives the interface to put into words, such
// as an action or a setting, has words there, so that a name added on one
// side is not left without them on the other. It is for the tests of a
// package two folders down, as every service is.
func InterfaceWords(t testing.TB) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, part := range []string{"site.ts", "admin.ts"} {
		src, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", "content", "locales", "en", part)) //nolint:gosec // one of the two named above
		if err != nil {
			t.Fatal(err)
		}
		maps.Copy(out, Words(src))
	}
	return out
}

// Translated holds what lang says under each key of a catalog to what English
// says under it: that English has the key too, and that the two have the same
// values in them, each {name} and each {{variable}}. Words lang has not got
// yet are said in English meanwhile, which is no failure: the test's log
// lists them for whoever translates (go test -v).
func Translated(t testing.TB, lang string, english, theirs map[string]string) {
	t.Helper()
	for _, key := range slices.Sorted(maps.Keys(theirs)) {
		said, ok := english[key]
		switch got, want := valuesIn(theirs[key]), valuesIn(said); {
		case !ok:
			t.Errorf("%s has words for %q, which English has not", lang, key)
		case strings.TrimSpace(theirs[key]) == "" && strings.TrimSpace(said) != "":
			t.Errorf("%s says nothing for %q", lang, key)
		case !slices.Equal(got, want):
			t.Errorf("%s has the values %v in %q, and English %v", lang, got, key, want)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(english)) {
		if _, ok := theirs[key]; !ok {
			t.Logf("not in %s yet: %s, %q", lang, key, english[key])
		}
	}
}

// valuesIn are the values that fill words in, each once, in the alphabet's
// order: "{name}" and "{{invoice.number}}".
func valuesIn(words string) []string {
	return slices.Compact(slices.Sorted(slices.Values(valueIn.FindAllString(words, -1))))
}

var valueIn = regexp.MustCompile(`\{\{[^}]+\}\}|\{\w+\}`)

// Words is every key in src, the interface's words in English read as text,
// by its whole dotted path ("activity.entries.staff.signed_in"), with its
// words: the words of a key written as one string in double quotes, on the
// key's line or the next, as the formatter lays them out, and "" for any
// other, as words joined from parts. It lets a test of the server check that
// words the server writes itself, such as the heads of the columns of a CSV
// file it makes, are those the interface writes for the same columns.
func Words(src []byte) map[string]string {
	out := map[string]string{}
	var path []string
	// next is a key whose words are on the line after it.
	next := ""
	sc := bufio.NewScanner(bytes.NewReader(src))
	for sc.Scan() {
		line := sc.Text()
		if next != "" {
			out[next], next = literal(line), ""
			continue
		}
		switch {
		case strings.HasPrefix(strings.TrimSpace(line), "//"):
		case wordGroup.MatchString(line):
			path = append(path, unquote(wordGroup.FindStringSubmatch(line)[1]))
		case strings.HasSuffix(strings.TrimSpace(line), "{"):
			path = append(path, "")
		case wordsEnd.MatchString(line):
			if len(path) > 0 {
				path = path[:len(path)-1]
			}
		case wordKey.MatchString(line):
			m := wordKey.FindStringSubmatch(line)
			key := join(path, unquote(m[1]))
			rest := strings.TrimSpace(line[len(m[0]):])
			if rest == "" {
				next = key
			}
			out[key] = literal(rest)
		}
	}
	return out
}

// literal is the words of a line that is one string in double quotes,
// with the comma after it, as a words file writes a key's words; "" for
// any other.
func literal(line string) string {
	line = strings.TrimSuffix(strings.TrimSpace(line), ",")
	if len(line) < 2 || line[0] != '"' || line[len(line)-1] != '"' {
		return ""
	}
	words, err := strconv.Unquote(line)
	if err != nil {
		return ""
	}
	return words
}

func unquote(key string) string { return strings.Trim(key, `"`) }

// join is key's whole path within the groups it is in.
func join(path []string, key string) string {
	parts := make([]string, 0, len(path)+1)
	for _, p := range path {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(append(parts, key), ".")
}
