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
	"testing"
)

func TestFoldName(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"case", "Harbor & Pine", "harbor & pine"},
		{"spaces", "  Harbor   &\tPine ", "harbor & pine"},
		// é typed as one character, and as e followed by the accent.
		{"an accent typed either way", "Café Ortíz", "café ortíz"},
		{"empty", "   ", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FoldName(tt.in); got != tt.want {
				t.Fatalf("FoldName(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestSlug(t *testing.T) {
	long := strings.Repeat("abcdefghi ", 10)
	tests := []struct {
		name, in, want string
	}{
		{"words", "Harbor & Pine Dental", "harbor-pine-dental"},
		{"accents", "Café Ortíz", "cafe-ortiz"},
		{"a SKU", "WEB-CARE", "web-care"},
		{"digits", "Workstation 7020", "workstation-7020"},
		{"nothing at either end", "  --Website care!--  ", "website-care"},
		{"no letter or digit", "&&& ***", "thing"},
		// Cut to MaxSlug, and never left ending in a hyphen.
		{"long", long, strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(long), " ", "-")[:MaxSlug], "-")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Slug(tt.in, "thing")
			if got != tt.want || len(got) > MaxSlug || strings.HasSuffix(got, "-") {
				t.Fatalf("Slug(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestFirstName(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"two names", "Dana Whitlock", "Dana"},
		{"a title", "Dr. Nora Fields", "Nora"},
		{"a title alone", "Dr.", "Dr."},
		{"one name", "Hannah", "Hannah"},
		{"spaces", "  Sam   Ortiz ", "Sam"},
		{"none", "  ", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FirstName(tt.in); got != tt.want {
				t.Fatalf("FirstName(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
