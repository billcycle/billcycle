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

package main

import (
	"bytes"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
)

// cliEnv points the commands at a database of the test's own, from a
// directory with no .env in it.
func cliEnv(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("APP_ENV", "development")
	t.Setenv("DB_DRIVER", "sqlite")
	t.Setenv("DB_NAME", filepath.Join(t.TempDir(), "cli.db"))
	t.Setenv("PUBLIC_URL", "https://billing.example.com")
}

// admins runs `billcycle admins` with args.
func admins(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = runAdmins(t.Context(), args, strings.NewReader(""), &out, &errOut)
	return code, out.String(), errOut.String()
}

var shownTemporary = regexp.MustCompile(`\n {4}([a-z]+-[a-z]+-[0-9]{2}-[a-z]+)\n`)

func TestTheAdminsCommand(t *testing.T) {
	cliEnv(t)

	if code, out, _ := admins(t); code != 0 || !strings.Contains(out, "There is no Admin yet") {
		t.Fatalf("with nobody: %d %q", code, out)
	}

	code, out, errOut := admins(t, "add", "SOrtiz", "--name", "Sam Ortiz", "--email", "sam@harborpine.example")
	if code != 0 || !strings.Contains(out, "Added Sam Ortiz (sortiz) as an Admin.") ||
		!strings.Contains(out, "https://billing.example.com/admin/sign-in as sortiz") || !shownTemporary.MatchString(out) {
		t.Fatalf("add: %d %q %q", code, out, errOut)
	}
	first := shownTemporary.FindStringSubmatch(out)[1]

	if code, out, _ := admins(t); code != 0 || !regexp.MustCompile(`sortiz +Sam Ortiz +has a temporary password to sign in with`).MatchString(out) {
		t.Fatalf("the list: %d %q", code, out)
	}

	code, out, _ = admins(t, "password", "sortiz")
	if code != 0 || !strings.Contains(out, "Sam Ortiz (sortiz) has a temporary password in place of their own.") || !shownTemporary.MatchString(out) {
		t.Fatalf("password: %d %q", code, out)
	}
	if again := shownTemporary.FindStringSubmatch(out)[1]; again == first {
		t.Fatal("the same temporary password twice")
	}

	refusals := []struct {
		name string
		args []string
		code int
		says string
	}{
		{"a username somebody has", []string{"add", "sortiz", "--name", "Sam Ortiz", "--email", "sam@harborpine.example"}, 1, "Somebody has that username already."},
		{"no name", []string{"add", "pmoss", "--email", "pat@harborpine.example"}, 1, "A name is needed."},
		{"nobody by that username", []string{"password", "nobody"}, 1, `Nobody has the username "nobody".`},
		{"add with no username", []string{"add"}, 2, "usage:"},
		{"add with a flag for a username", []string{"add", "--name", "Pat Moss"}, 2, "usage:"},
		{"add with too much", []string{"add", "pmoss", "extra"}, 2, "usage:"},
		{"add with a flag nobody knows", []string{"add", "pmoss", "--role", "viewer"}, 2, "usage:"},
		{"password with no username", []string{"password"}, 2, "usage:"},
		{"something else", []string{"remove", "sortiz"}, 2, "usage:"},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			code, _, errOut := admins(t, tt.args...)
			if code != tt.code || !strings.Contains(errOut, tt.says) {
				t.Fatalf("%v: %d %q, want %d saying %q", tt.args, code, errOut, tt.code, tt.says)
			}
		})
	}
}

// A configuration that does not validate stops the command before it opens
// anything, saying why.
func TestTheAdminsCommandWithABadConfiguration(t *testing.T) {
	cliEnv(t)
	t.Setenv("APP_ENV", "staging")
	for _, args := range [][]string{nil, {"add", "sortiz", "--name", "Sam Ortiz", "--email", "sam@harborpine.example"}, {"password", "sortiz"}} {
		if code, _, errOut := admins(t, args...); code != 1 || !strings.Contains(errOut, "APP_ENV") {
			t.Fatalf("%v: %d %q", args, code, errOut)
		}
	}
}

func TestHandleArgsRunsTheAdminsCommand(t *testing.T) {
	cliEnv(t)
	if code, handled := handleArgs([]string{"admins", "remove"}); !handled || code != 2 {
		t.Fatalf("handleArgs = %d, %v", code, handled)
	}
}

func TestStanding(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	later, earlier := now.Add(time.Hour), now.Add(-time.Hour)
	tests := []struct {
		name string
		a    models.Staff
		want string
	}{
		{"with a password", models.Staff{PasswordHash: "$argon2id$…"}, "can sign in"},
		{"turned off", models.Staff{PasswordHash: "$argon2id$…", Disabled: true}, "turned off"},
		{"locked", models.Staff{PasswordHash: "$argon2id$…", LockedUntil: &later}, "locked until " + later.Local().Format("15:04")},
		{"a temporary password to use", models.Staff{TemporaryHash: "$argon2id$…", TemporaryExpiresAt: &later}, "has a temporary password to sign in with"},
		{"a temporary password used", models.Staff{TemporaryHash: "$argon2id$…", TemporaryExpiresAt: &later, TemporaryUsedAt: &earlier}, "needs a new temporary password"},
		{"a temporary password expired", models.Staff{TemporaryHash: "$argon2id$…", TemporaryExpiresAt: &earlier}, "needs a new temporary password"},
		{"no password at all", models.Staff{}, "has no password"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := standing(&tt.a, now); got != tt.want {
				t.Fatalf("standing = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFailure(t *testing.T) {
	if got := failure(apierr.NotFound("Nobody has the username %q.", "x")); got != `Nobody has the username "x".` {
		t.Fatalf("failure of an API error = %q", got)
	}
	if got := failure(errors.New("the disk is full")); got != "the disk is full" {
		t.Fatalf("failure of another = %q", got)
	}
}
