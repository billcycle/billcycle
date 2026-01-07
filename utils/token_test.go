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

package utils_test

import (
	"regexp"
	"testing"

	"github.com/billcycle/billcycle/utils"
)

func TestNewToken(t *testing.T) {
	// 32 bytes are 43 characters of unpadded base64url, nothing a URL or a
	// cookie would have to escape.
	form := regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	seen := map[string]bool{}
	for range 100 {
		tok := utils.NewToken()
		if !form.MatchString(tok) {
			t.Fatalf("token %q", tok)
		}
		if seen[tok] {
			t.Fatalf("token %q came twice", tok)
		}
		seen[tok] = true
	}
}

func TestHashToken(t *testing.T) {
	tests := []struct {
		token string
		want  string
	}{
		// The SHA-256 test vectors of FIPS 180-2.
		{"abc", "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"},
		{"", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
	}
	for _, tt := range tests {
		t.Run(tt.token, func(t *testing.T) {
			if got := utils.HashToken(tt.token); got != tt.want {
				t.Fatalf("HashToken(%q) = %s, want %s", tt.token, got, tt.want)
			}
		})
	}
}
