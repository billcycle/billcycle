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

func TestIsEmailAddress(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{"an address", "office@harborpine.example", true},
		{"one with a plus", "billing+invoices@harborpine.example", true},
		{"a name and an address", "Dana Reyes <dana@harborpine.example>", false},
		{"no dot in its domain", "dana@localhost", false},
		{"no domain", "dana@", false},
		{"no at", "harborpine.example", false},
		{"spaces around it", " dana@harborpine.example ", false},
		{"empty", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsEmailAddress(tt.in); got != tt.want {
				t.Fatalf("IsEmailAddress(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestFoldEmail(t *testing.T) {
	for in, want := range map[string]string{
		"Office@HarborPine.example": "office@harborpine.example",
		"office@harborpine.example": "office@harborpine.example",
		"":                          "",
	} {
		if got := FoldEmail(in); got != want {
			t.Errorf("FoldEmail(%q) = %q, want %q", in, got, want)
		}
	}
}
