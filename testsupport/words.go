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
	"regexp"
	"strconv"
	"strings"
)

// The lines of a words file that WordKeys reads: a key that opens a group of
// words, a key with its words after it on the same line or the next, and the
// end of a group. The frontend's formatter keeps each key on a line of its
// own, so a line is enough to tell them apart.
var (
	wordGroup = regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_]*|"[^"]+"):\s*\{\s*$`)
	wordKey   = regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_]*|"[^"]+"):(\s|$)`)
	wordsEnd  = regexp.MustCompile(`^\s*\}[,;]?\s*$`)
)

// WordKeys is every key in src, the interface's words in a language
// (frontend/src/content/locales/en.ts) read as text, by its whole dotted
// path: "activity.entries.staff.signed_in". It lets a test of the server
// check that each name the server gives the interface to put into words,
// such as an action or a setting, has words there, so that a name added on
// one side is not left without them on the other.
func WordKeys(src []byte) map[string]bool {
	keys := map[string]bool{}
	// The groups the line is in, by their keys; "" for the braces that hold
	// the words themselves, which add nothing to a path.
	var path []string
	sc := bufio.NewScanner(bytes.NewReader(src))
	for sc.Scan() {
		line := sc.Text()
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
			keys[join(path, unquote(wordKey.FindStringSubmatch(line)[1]))] = true
		}
	}
	return keys
}

// Words is every key in src, as WordKeys reads them, with its words: the
// words of a key written as one string in double quotes, on the key's line
// or the next, as the formatter lays them out, and "" for any other, as
// words joined from parts. It lets a test of the server check that words the
// server writes itself, such as the heads of the columns of a CSV file it
// makes, are those the interface writes for the same columns.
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
