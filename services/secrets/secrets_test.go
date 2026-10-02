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

package secrets_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/secrets"
)

func newSecrets(t *testing.T, fill byte) *secrets.Secrets {
	t.Helper()
	s, err := secrets.New(bytes.Repeat([]byte{fill}, secrets.MinKeySize))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// changed is sealed with its first character replaced, as a value altered in
// the database would be. The replacement is always another character: a
// sealed value starts with its random nonce, so a fixed one would match it,
// and change nothing, once in 64 runs.
func changed(sealed string) string {
	c := "A"
	if strings.HasPrefix(sealed, c) {
		c = "B"
	}
	return c + sealed[1:]
}

func TestNewWantsAKeyLongEnough(t *testing.T) {
	tests := []struct {
		name string
		size int
		ok   bool
	}{
		{"none", 0, false},
		{"one byte short", secrets.MinKeySize - 1, false},
		{"just long enough", secrets.MinKeySize, true},
		{"longer", 64, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := secrets.New(make([]byte, tt.size))
			if (err == nil) != tt.ok {
				t.Fatalf("New(%d bytes) error = %v", tt.size, err)
			}
		})
	}
}

func TestSettingsAreSealedForTheirOwnRow(t *testing.T) {
	s := newSecrets(t, 1)
	sealed, err := s.SealSetting("hunter2-but-longer", "mail.smtp_password")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sealed, "hunter2") {
		t.Fatal("the sealed value shows what it seals")
	}
	again, _ := s.SealSetting("hunter2-but-longer", "mail.smtp_password")
	if again == sealed {
		t.Fatal("the same value sealed twice looks the same: the nonce is not fresh")
	}
	got, err := s.OpenSetting(sealed, "mail.smtp_password")
	if err != nil || got != "hunter2-but-longer" {
		t.Fatalf("OpenSetting = %q, %v", got, err)
	}

	tests := []struct {
		name   string
		open   func() (string, error)
		reason string
	}{
		{"on another setting's row", func() (string, error) { return s.OpenSetting(sealed, "payments.stripe_secret_key") },
			"a value moved to another row opened there"},
		{"with another key", func() (string, error) { return newSecrets(t, 2).OpenSetting(sealed, "mail.smtp_password") },
			"another key opened it"},
		{"changed", func() (string, error) { return s.OpenSetting(changed(sealed), "mail.smtp_password") },
			"a changed value opened"},
		{"not base64", func() (string, error) { return s.OpenSetting("not sealed!", "mail.smtp_password") },
			"text that was never sealed opened"},
		{"too short", func() (string, error) { return s.OpenSetting("AAAA", "mail.smtp_password") },
			"a stub opened"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tt.open(); err == nil {
				t.Fatal(tt.reason)
			}
		})
	}
}

func TestParamsAreSealedApartFromSettings(t *testing.T) {
	s := newSecrets(t, 1)
	sealed, err := s.SealParams([]byte(`{"link":"https://example.com/admin/reset#t"}`))
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.OpenParams(sealed)
	if err != nil || string(got) != `{"link":"https://example.com/admin/reset#t"}` {
		t.Fatalf("OpenParams = %q, %v", got, err)
	}
	// Each purpose has a key of its own.
	setting, _ := s.SealSetting("value", "mail.smtp_password")
	if _, err := s.OpenParams(setting); err == nil {
		t.Fatal("a sealed setting opened as an email's parameters")
	}
}

// A written email opens as it was sealed, and never as an email's params,
// nor they as it, though one key seals both.
func TestAWrittenEmailIsSealedApartFromParams(t *testing.T) {
	s := newSecrets(t, 1)
	sealed, err := s.SealWritten([]byte("<p>Sign in</p>"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.OpenWritten(sealed); err != nil || string(got) != "<p>Sign in</p>" {
		t.Fatalf("OpenWritten = %q, %v", got, err)
	}
	if _, err := s.OpenParams(sealed); err == nil {
		t.Fatal("a written email opened as an email's params")
	}
	params, _ := s.SealParams([]byte("{}"))
	if _, err := s.OpenWritten(params); err == nil {
		t.Fatal("an email's params opened as a written email")
	}
}

// A link's signature is the same each time for what it names, so a link can
// be written again; it differs for anything else named, and under another
// SECRET_KEY, so neither a changed link nor a copied database opens anything.
func TestLinksAreSignedForWhatTheyOpen(t *testing.T) {
	s := newSecrets(t, 1)
	first, again := s.SignLink("invoice:42"), s.SignLink("invoice:42")
	if len(first) != 32 || !bytes.Equal(first, again) {
		t.Fatalf("SignLink = %x then %x, want the same 32 bytes each time", first, again)
	}
	for _, other := range []string{"invoice:43", "estimate:42", ""} {
		if bytes.Equal(s.SignLink(other), first) {
			t.Errorf("SignLink(%q) is the signature of invoice:42", other)
		}
	}
	if bytes.Equal(newSecrets(t, 2).SignLink("invoice:42"), first) {
		t.Error("another SECRET_KEY signs a link the same way")
	}
}

// A support code is kept as a hash that only the key makes, that differs by
// customer and by code, and that never holds the digits.
func TestSupportCodesAreHashedForTheirCustomer(t *testing.T) {
	s := newSecrets(t, 1)
	h := s.HashCode(7, "481207")
	if len(h) != 64 || strings.Contains(h, "481207") {
		t.Fatalf("HashCode = %q, want 64 hex digits without the code", h)
	}
	for _, tt := range []struct {
		name string
		got  string
		same bool
	}{
		{"the same code again", s.HashCode(7, "481207"), true},
		{"another code", s.HashCode(7, "481208"), false},
		{"another customer", s.HashCode(8, "481207"), false},
		{"another key", newSecrets(t, 2).HashCode(7, "481207"), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if (tt.got == h) != tt.same {
				t.Fatalf("HashCode = %q against %q, want the same: %v", tt.got, h, tt.same)
			}
		})
	}
}

// A two-step key opens only for the account it was sealed for, and a set-up
// only for its account in its session: neither opens as the other, nor
// under another SECRET_KEY, nor changed.
func TestTwoStepKeysAreSealedForTheirAccount(t *testing.T) {
	s := newSecrets(t, 1)
	key := []byte("12345678901234567890")
	sealed, err := s.SealTwoStep(key, 7)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.OpenTwoStep(sealed, 7); err != nil || !bytes.Equal(got, key) {
		t.Fatalf("OpenTwoStep = %q, %v", got, err)
	}
	setUp, err := s.SealSetUp([]byte(`{"codes":[]}`), 7, 3)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.OpenSetUp(setUp, 7, 3); err != nil || string(got) != `{"codes":[]}` {
		t.Fatalf("OpenSetUp = %q, %v", got, err)
	}

	tests := []struct {
		name   string
		open   func() ([]byte, error)
		reason string
	}{
		{"on another account's row", func() ([]byte, error) { return s.OpenTwoStep(sealed, 8) },
			"a key moved to another account opened there"},
		{"with another key", func() ([]byte, error) { return newSecrets(t, 2).OpenTwoStep(sealed, 7) },
			"another SECRET_KEY opened it"},
		{"changed", func() ([]byte, error) { return s.OpenTwoStep(changed(sealed), 7) }, "a changed key opened"},
		{"a set-up as a key", func() ([]byte, error) { return s.OpenTwoStep(setUp, 7) },
			"a set-up opened as an account's key"},
		{"a key as a set-up", func() ([]byte, error) { return s.OpenSetUp(sealed, 7, 3) },
			"an account's key opened as a set-up"},
		{"a set-up in another session", func() ([]byte, error) { return s.OpenSetUp(setUp, 7, 4) },
			"a set-up opened in another session"},
		{"a set-up for another account", func() ([]byte, error) { return s.OpenSetUp(setUp, 8, 3) },
			"a set-up opened for another account"},
		{"a setting as a key", func() ([]byte, error) {
			setting, _ := s.SealSetting("value", "two-step:7")
			return s.OpenTwoStep(setting, 7)
		}, "a sealed setting opened as a key"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tt.open(); err == nil {
				t.Fatal(tt.reason)
			}
		})
	}
}

// A backup code is kept as a hash that only its key makes, that differs by
// account and by code, never matches a support code's, and never holds the
// code.
func TestBackupCodesAreHashedForTheirAccount(t *testing.T) {
	s := newSecrets(t, 1)
	h := s.HashBackupCode(7, "7kq2-m9xd")
	if len(h) != 64 || strings.Contains(h, "7kq2") {
		t.Fatalf("HashBackupCode = %q, want 64 hex digits without the code", h)
	}
	for _, tt := range []struct {
		name string
		got  string
		same bool
	}{
		{"the same code again", s.HashBackupCode(7, "7kq2-m9xd"), true},
		{"another code", s.HashBackupCode(7, "7kq2-m9xe"), false},
		{"another account", s.HashBackupCode(8, "7kq2-m9xd"), false},
		{"another key", newSecrets(t, 2).HashBackupCode(7, "7kq2-m9xd"), false},
		{"as a support code", s.HashCode(7, "7kq2-m9xd"), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if (tt.got == h) != tt.same {
				t.Fatalf("HashBackupCode = %q against %q, want the same: %v", tt.got, h, tt.same)
			}
		})
	}
}
