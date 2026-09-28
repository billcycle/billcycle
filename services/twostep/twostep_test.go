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
	"bytes"
	"errors"
	"regexp"
	"testing"
	"time"
)

// rfcSecret is the secret RFC 4226 and RFC 6238 compute their examples
// with: the ASCII of "12345678901234567890".
var rfcSecret = []byte("12345678901234567890")

// RFC 4226 Appendix D: HOTP's six-digit codes for counters 0 to 9.
func TestHOTPMatchesRFC4226(t *testing.T) {
	want := []string{"755224", "287082", "359152", "969429", "338314", "254676", "287922", "162583", "399871", "520489"}
	for counter, code := range want {
		t.Run(code, func(t *testing.T) {
			if got := hotp(rfcSecret, uint64(counter), 6); got != code {
				t.Fatalf("hotp(%d) = %s, want %s", counter, got, code)
			}
		})
	}
}

// RFC 6238 Appendix B, SHA-1: eight digits, at the times the RFC gives.
func TestTOTPMatchesRFC6238(t *testing.T) {
	tests := []struct {
		unix int64
		step int64
		code string
	}{
		{59, 0x1, "94287082"},
		{1111111109, 0x23523EC, "07081804"},
		{1111111111, 0x23523ED, "14050471"},
		{1234567890, 0x273EF07, "89005924"},
		{2000000000, 0x3F940AA, "69279037"},
		{20000000000, 0x27BC86AA, "65353130"},
	}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			at := time.Unix(tt.unix, 0)
			if got := step(at); got != tt.step {
				t.Fatalf("step(%d) = %#x, want %#x", tt.unix, got, tt.step)
			}
			if got := totp(rfcSecret, step(at), 8); got != tt.code {
				t.Fatalf("totp(%d) = %s, want %s", tt.unix, got, tt.code)
			}
			// Six digits are the same number's last six.
			if got := Code(rfcSecret, at); got != tt.code[2:] {
				t.Fatalf("Code(%d) = %s, want %s", tt.unix, got, tt.code[2:])
			}
		})
	}
}

func TestStepNeverGoesBelowZero(t *testing.T) {
	tests := []struct {
		name string
		at   time.Time
		want int64
	}{
		{"the epoch", time.Unix(0, 0), 0},
		{"the end of the first step", time.Unix(29, 999999999), 0},
		{"the second step", time.Unix(30, 0), 1},
		{"a clock before 1970", time.Unix(-31, 0), 0},
		{"Christmas Eve 2026", time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC), 1798113600 / 30},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := step(tt.at); got != tt.want {
				t.Fatalf("step = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestNewSecret(t *testing.T) {
	a, b := NewSecret(), NewSecret()
	if len(a) != 20 || len(b) != 20 {
		t.Fatalf("secrets are %d and %d bytes, want 20", len(a), len(b))
	}
	if bytes.Equal(a, b) {
		t.Fatal("two new secrets are the same")
	}
}

func TestKey(t *testing.T) {
	tests := []struct {
		name   string
		secret []byte
		want   string
	}{
		{"RFC 6238's secret", rfcSecret, "GEZD GNBV GY3T QOJQ GEZD GNBV GY3T QOJQ"},
		{"a group left short", []byte("hello"), "NBSW Y3DP"},
		{"three characters over", []byte("hi!"), "NBUS C"},
		{"nothing", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Key(tt.secret); got != tt.want {
				t.Fatalf("Key = %q, want %q", got, tt.want)
			}
		})
	}
	// A new secret's key is 32 characters in eight groups of four, as drawn.
	if key := Key(NewSecret()); !regexp.MustCompile(`^[A-Z2-7]{4}( [A-Z2-7]{4}){7}$`).MatchString(key) {
		t.Fatalf("a new secret's key is %q", key)
	}
}

func TestCheck(t *testing.T) {
	// 2026-12-24 12:00:10 UTC, ten seconds into its step.
	now := time.Date(2026, 12, 24, 12, 0, 10, 0, time.UTC)
	at := step(now)
	code := func(s int64) string { return totp(rfcSecret, s, 6) }
	// RFC 6238's secret gives steps 61331809 and 61331811 the same code, and
	// 62075368 and 62075369 another; either pair fits in one window.
	twoApart := time.Unix(61331810*30, 0)
	sideBySide := time.Unix(62075369*30, 0)
	if code(61331809) != "768734" || code(61331811) != "768734" || code(62075368) != "235522" ||
		code(62075369) != "235522" {
		t.Fatal("the steps that share a code no longer do: the codes have changed")
	}

	tests := []struct {
		name  string
		typed string
		now   time.Time
		last  int64
		want  int64
		err   error
	}{
		{"the code now", code(at), now, 0, at, nil},
		{"the code now, as the field shows it", code(at)[:3] + " " + code(at)[3:], now, 0, at, nil},
		{"spaces anywhere", " " + code(at)[:1] + " " + code(at)[1:] + "  ", now, 0, at, nil},
		{"the step before", code(at - 1), now, 0, at - 1, nil},
		{"the step after", code(at + 1), now, 0, at + 1, nil},
		{"two steps before", code(at - 2), now, 0, 0, ErrWrongCode},
		{"two steps after", code(at + 2), now, 0, 0, ErrWrongCode},
		{"the step after the last taken", code(at), now, at - 1, at, nil},
		{"the code now, taken already", code(at), now, at, 0, ErrUsedCode},
		{"the step before, taken already", code(at - 1), now, at - 1, 0, ErrUsedCode},
		{"the step before, older than the last taken", code(at - 1), now, at, 0, ErrUsedCode},
		{"the step after, while the code now was taken", code(at + 1), now, at, at + 1, nil},
		{"the code now, after a later step was taken", code(at), now, at + 1, 0, ErrUsedCode},
		{"two steps sharing a code: the later", "768734", twoApart, 0, 61331811, nil},
		{"the later taken, the earlier is used up", "768734", twoApart, 61331811, 0, ErrUsedCode},
		{"the earlier taken, the later still works", "768734", twoApart, 61331809, 61331811, nil},
		{"side by side: the later", "235522", sideBySide, 0, 62075369, nil},
		{"the first step there is", code(0), time.Unix(5, 0), -1, 0, nil},
		{"the first step, as a clock before 1970 has it", code(1), time.Unix(-100, 0), 0, 1, nil},
		{"six other digits", "000000", now, 0, 0, ErrWrongCode},
		{"nothing", "", now, 0, 0, ErrNotACode},
		{"spaces only", "      ", now, 0, 0, ErrNotACode},
		{"five digits", code(at)[:5], now, 0, 0, ErrNotACode},
		{"seven digits", code(at) + "0", now, 0, 0, ErrNotACode},
		{"a letter", code(at)[:5] + "a", now, 0, 0, ErrNotACode},
		{"a dash", code(at)[:3] + "-" + code(at)[3:], now, 0, 0, ErrNotACode},
		{"a tab", code(at)[:3] + "\t" + code(at)[3:], now, 0, 0, ErrNotACode},
		{"full-width digits", "１２３４５６", now, 0, 0, ErrNotACode},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Check(rfcSecret, tt.typed, tt.now, tt.last)
			if got != tt.want || !errors.Is(err, tt.err) {
				t.Fatalf("Check(%q, last %d) = %d, %v; want %d, %v", tt.typed, tt.last, got, err, tt.want, tt.err)
			}
		})
	}
}

// A code changes with the secret and with the step.
func TestCodesDiffer(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	other := []byte("09876543210987654321")
	if Code(rfcSecret, now) == Code(other, now) {
		t.Fatal("two secrets give the same code now")
	}
	if Code(rfcSecret, now) == Code(rfcSecret, now.Add(30*time.Second)) {
		t.Fatal("two steps give the same code")
	}
	if Code(rfcSecret, now) != Code(rfcSecret, now.Add(29*time.Second)) {
		t.Fatal("the code changed within its step")
	}
	if !regexp.MustCompile(`^[0-9]{6}$`).MatchString(Code(NewSecret(), now)) {
		t.Fatal("a code is not six digits")
	}
}
