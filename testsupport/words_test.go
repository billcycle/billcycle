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
	"maps"
	"slices"
	"testing"

	"github.com/billcycle/billcycle/testsupport"
)

// The keys of a words file are read by their whole paths, however the
// formatter laid each one out: words on the key's line or the next, a key in
// quotes, a group within a group, and comments, which hold no keys.
func TestWordKeys(t *testing.T) {
	src := []byte(`// SPDX-License-Identifier: Apache-2.0
// The words. A comment can say anything: { and } and key: words.

export const en = {
  app: {
    tagline: "Billing from quote to paid.",
  },
  // A group of groups.
  activity: {
    title: "Activity",
    long:
      "Words too long for the line their key is on: with a colon, a { and a }.",
    entries: {
      staff: {
        signed_in: "signed in",
      },
      "customers": {
        added: "added {customer}",
      },
    },
    after: "After",
  },
};
`)
	want := []string{
		"activity.after",
		"activity.entries.customers.added",
		"activity.entries.staff.signed_in",
		"activity.long",
		"activity.title",
		"app.tagline",
	}
	if got := slices.Sorted(maps.Keys(testsupport.WordKeys(src))); !slices.Equal(got, want) {
		t.Fatalf("WordKeys = %v, want %v", got, want)
	}
}

// A file that closes more than it opens loses none of the keys before it.
func TestWordKeysOfAFileCutShort(t *testing.T) {
	got := testsupport.WordKeys([]byte("title: \"Activity\",\n},\n}\nafter: \"After\",\n"))
	if !got["title"] || !got["after"] || len(got) != 2 {
		t.Fatalf("WordKeys = %v", got)
	}
}

// The words of each key are read with it: a string on the key's line or the
// next, its escapes undone, and nothing for words that are no one string.
func TestWords(t *testing.T) {
	src := []byte(`export const en = {
  // A comment: "not words".
  csv: {
    name: "Customer",
    quoted: "Say \"hello\"",
    long:
      "Words too long for the line their key is on: {day}.",
    joined: "Part " + "two",
    group: {
      inner: 'single',
    },
  },
};
`)
	want := map[string]string{
		"csv.name": "Customer", "csv.quoted": `Say "hello"`, "csv.long": "Words too long for the line their key is on: {day}.",
		"csv.joined": "", "csv.group.inner": "",
	}
	if got := testsupport.Words(src); !maps.Equal(got, want) {
		t.Fatalf("Words = %v, want %v", got, want)
	}
}
