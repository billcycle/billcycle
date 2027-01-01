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

package twostep

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The drawing's backup codes, which the alphabet is taken from.
var drawnCodes = []string{
	"7kq2-m9xd", "p4tn-8hwe", "c3vz-6rja", "x8mf-2ygk", "h5bw-n7qs", "e9dr-4ktv", "u2jc-p6fm", "w7ns-3xah", "r6gy-9cbe",
	"m4fk-t8pz",
}

func TestBackupAlphabet(t *testing.T) {
	if backupAlphabet != "23456789abcdefghjkmnpqrstuvwxyz" || fairBytes != 248 {
		t.Fatalf("alphabet %q, fair below %d", backupAlphabet, fairBytes)
	}
	for _, c := range "01ilo" {
		if strings.ContainsRune(backupAlphabet, c) {
			t.Fatalf("the alphabet has %q, which reads as another", c)
		}
	}
	// Every character the drawing uses is in it.
	for _, code := range drawnCodes {
		if got, ok := ReadBackupCode(code); !ok || got != code {
			t.Fatalf("the drawn %q reads as %q, %v", code, got, ok)
		}
	}
}

// Each character stands for eight byte values exactly, so none is likelier
// than another, and the eight left over are drawn again.
func TestBackupCharFavoursNone(t *testing.T) {
	stands := map[byte]int{}
	again := 0
	for b := 0; b < 256; b++ {
		c, ok := backupChar(byte(b))
		if !ok {
			again++
			if b < 248 {
				t.Fatalf("byte %d is drawn again", b)
			}
			continue
		}
		stands[c]++
	}
	if again != 8 || len(stands) != len(backupAlphabet) {
		t.Fatalf("%d bytes drawn again, %d characters", again, len(stands))
	}
	for c, n := range stands {
		if n != 8 {
			t.Fatalf("%q stands for %d bytes, want 8", c, n)
		}
	}
}

func TestNewBackupCodes(t *testing.T) {
	form := regexp.MustCompile(`^[2-9a-hjkmnp-z]{4}-[2-9a-hjkmnp-z]{4}$`)
	first := NewBackupCodes()
	if len(first) != 10 {
		t.Fatalf("%d codes, want 10", len(first))
	}
	seen := map[string]bool{}
	for _, code := range first {
		if !form.MatchString(code) {
			t.Fatalf("code %q is not in the drawn form", code)
		}
		if seen[code] {
			t.Fatalf("code %q is there twice", code)
		}
		seen[code] = true
		if got, ok := ReadBackupCode(code); !ok || got != code {
			t.Fatalf("code %q reads back as %q, %v", code, got, ok)
		}
	}
	if second := NewBackupCodes(); slices.Equal(first, second) {
		t.Fatal("two sets of codes are the same")
	}
}

func TestReadBackupCode(t *testing.T) {
	tests := []struct {
		name, typed, want string
	}{
		{"as shown", "7kq2-m9xd", "7kq2-m9xd"},
		{"in capitals", "7KQ2-M9XD", "7kq2-m9xd"},
		{"mixed", "7Kq2-m9Xd", "7kq2-m9xd"},
		{"without the dash", "7kq2m9xd", "7kq2-m9xd"},
		{"a space for the dash", "7kq2 m9xd", "7kq2-m9xd"},
		{"spaces around", "  7kq2-m9xd ", "7kq2-m9xd"},
		{"dashes anywhere", "7k-q2-m9-xd", "7kq2-m9xd"},
		{"short", "7kq2-m9x", ""},
		{"long", "7kq2-m9xdp", ""},
		{"nothing", "", ""},
		{"a zero", "7kq2-m9x0", ""},
		{"a one", "7kq2-m9x1", ""},
		{"an o", "7kq2-m9xo", ""},
		{"an l", "7kq2-m9xl", ""},
		{"an i", "7kq2-m9xi", ""},
		{"an underscore", "7kq2_m9xd", ""},
		{"a tab", "7kq2\tm9xd", ""},
		{"a full-width digit", "７kq2-m9xd", ""},
		{"a Kelvin sign for k", "7\u212aq2-m9xd", ""},
		{"a six-digit code", "482 913", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ReadBackupCode(tt.typed)
			if got != tt.want || ok != (tt.want != "") {
				t.Fatalf("ReadBackupCode(%q) = %q, %v; want %q", tt.typed, got, ok, tt.want)
			}
		})
	}
}
