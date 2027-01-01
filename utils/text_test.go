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
	"testing"
	"unicode/utf8"
)

func TestTruncate(t *testing.T) {
	tests := []struct {
		name string
		s    string
		n    int
		want string
	}{
		{name: "short enough", s: "Sam Ortiz", n: 20, want: "Sam Ortiz"},
		{name: "exactly", s: "Sam Ortiz", n: 9, want: "Sam Ortiz"},
		{name: "cut", s: "Sam Ortiz", n: 3, want: "Sam"},
		{name: "never inside a character", s: "José", n: 4, want: "Jos"},
		{name: "after a whole character", s: "José", n: 5, want: "José"},
		{name: "inside a four-byte character", s: "a🙂", n: 3, want: "a"},
		{name: "nothing", s: "é", n: 1, want: ""},
		{name: "empty", s: "", n: 0, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Truncate(tt.s, tt.n)
			if got != tt.want || !utf8.ValidString(got) || len(got) > tt.n {
				t.Fatalf("Truncate(%q, %d) = %q, want %q", tt.s, tt.n, got, tt.want)
			}
		})
	}
}

func TestSentences(t *testing.T) {
	for _, tc := range []struct {
		name string
		said []string
		want string
	}{
		{"a space between them", []string{"Paid.", "Thank you!", "Really?"}, "Paid. Thank you! Really?"},
		{"none after a wide full stop", []string{"支払済みです。", "ありがとう！", "Really?"}, "支払済みです。ありがとう！Really?"},
		{"none for what is not said", []string{"", "Paid.", "", "Thank you."}, "Paid. Thank you."},
		{"nothing", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Sentences(tc.said...); got != tc.want {
				t.Errorf("= %q, want %q", got, tc.want)
			}
		})
	}
}
