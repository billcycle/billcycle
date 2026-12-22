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

package testsupport_test

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/billcycle/billcycle/testsupport"
)

// The keys of a words file are read by their whole paths, however the
// formatter laid each one out: words on the key's line or the next, a key in
// quotes, a group within a group, and comments, which hold no keys. The words
// of each are read with it, their escapes undone, and nothing for words that
// are no one string.
func TestWords(t *testing.T) {
	src := []byte(`// SPDX-License-Identifier: Apache-2.0
// The words. A comment can say anything: { and } and key: words.

export const site = {
  app: {
    tagline: "Billing from quote to paid.",
  },
  // A group of groups: "not words".
  activity: {
    title: "Activity",
    long:
      "Words too long for the line their key is on: with a colon, a { and a }.",
    quoted: "Say \"hello\"",
    joined: "Part " + "two",
    entries: {
      staff: {
        signed_in: "signed in",
      },
      "customers": {
        added: 'single',
      },
    },
    after: "After",
  },
};
`)
	want := map[string]string{
		"app.tagline": "Billing from quote to paid.", "activity.title": "Activity",
		"activity.long":   "Words too long for the line their key is on: with a colon, a { and a }.",
		"activity.quoted": `Say "hello"`, "activity.joined": "", "activity.entries.staff.signed_in": "signed in",
		"activity.entries.customers.added": "", "activity.after": "After",
	}
	if got := testsupport.Words(src); !maps.Equal(got, want) {
		t.Fatalf("Words = %v, want %v", got, want)
	}
}

// A file that closes more than it opens loses none of the keys before it.
func TestWordsOfAFileCutShort(t *testing.T) {
	got := testsupport.Words([]byte("title: \"Activity\",\n},\n}\nafter: \"After\",\n"))
	if want := map[string]string{"title": "Activity", "after": "After"}; !maps.Equal(got, want) {
		t.Fatalf("Words = %v, want %v", got, want)
	}
}

// told keeps what a helper says of a test, failures and lines of its log
// alike, in place of the test itself.
type told struct {
	testing.TB
	failed, logged []string
}

func (s *told) Helper() {}

func (s *told) Errorf(format string, args ...any) {
	s.failed = append(s.failed, fmt.Sprintf(format, args...))
}

func (s *told) Logf(format string, args ...any) {
	s.logged = append(s.logged, fmt.Sprintf(format, args...))
}

// A language's words are held to the English: each key one that English has,
// none of them empty, and with the values the English has, in any order and
// as often as the sentence needs them. Words it has not got yet are listed,
// and fail nothing.
func TestTranslated(t *testing.T) {
	english := map[string]string{
		"of":      "{number} of {total}, {number} left",
		"greet":   "Hello {{customer.name}},",
		"lost":    "Due {day}",
		"nothing": "Paid",
		"space":   " ",
		"later":   "To come",
	}
	for _, tc := range []struct {
		name   string
		theirs map[string]string
		failed []string
	}{
		{"as the English", map[string]string{"of": "{total}, davon {number}", "greet": "{{customer.name}},", "space": "", "lost": "Bis {day}", "nothing": "Bezahlt"}, nil},
		{"with keys of its own", map[string]string{"old": "Alt"}, []string{`de has words for "old", which English has not`}},
		{"with nothing said", map[string]string{"nothing": " "}, []string{`de says nothing for "nothing"`}},
		{"with other values", map[string]string{"lost": "Fällig", "greet": "{{customer.contact}},"}, []string{
			`de has the values [{{customer.contact}}] in "greet", and English [{{customer.name}}]`,
			`de has the values [] in "lost", and English [{day}]`,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := &told{TB: t}
			testsupport.Translated(got, "de", english, tc.theirs)
			if !slices.Equal(got.failed, tc.failed) {
				t.Errorf("failed with %q, want %q", got.failed, tc.failed)
			}
			var missing []string
			for _, key := range slices.Sorted(maps.Keys(english)) {
				if _, ok := tc.theirs[key]; !ok {
					missing = append(missing, fmt.Sprintf("not in de yet: %s, %q", key, english[key]))
				}
			}
			if !slices.Equal(got.logged, missing) {
				t.Errorf("listed %q, want %q", got.logged, missing)
			}
		})
	}
}
