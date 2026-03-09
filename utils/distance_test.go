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

import "testing"

func TestEditDistance(t *testing.T) {
	tests := []struct {
		name string
		a, b string
		want int
	}{
		{"the same", "harbor", "harbor", 0},
		{"nothing to nothing", "", "", 0},
		{"from nothing", "", "pine", 4},
		{"to nothing", "pine", "", 4},
		{"a letter left out", "brightwatr", "brightwater", 1},
		{"a letter too many", "harbour", "harbor", 1},
		{"a letter changed", "hsrbor", "harbor", 1},
		{"two letters swapped", "harbro", "harbor", 1},
		{"swapped at the start", "ahrbor", "harbor", 1},
		{"two slips", "hrabr", "harbor", 2},
		{"nothing alike", "abc", "xyz", 3},
		// Each letter is edited once: "ca" to "abc" is three edits this way,
		// where the unrestricted distance would make it two.
		{"a letter edited once", "ca", "abc", 3},
		{"letters, not bytes", "café", "cafe", 1},
		{"accented letters swapped", "éa", "aé", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := EditDistance(tt.a, tt.b); got != tt.want {
				t.Errorf("EditDistance(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
			}
			if got := EditDistance(tt.b, tt.a); got != tt.want {
				t.Errorf("EditDistance(%q, %q) = %d, want %d either way round", tt.b, tt.a, got, tt.want)
			}
		})
	}
}
