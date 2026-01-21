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
	"strings"
	"testing"
)

// setup runs `billcycle setup`, answering its questions with the lines given.
func setup(t *testing.T, answers ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	in := strings.NewReader(strings.Join(answers, "\n") + "\n")
	code = runSetup(t.Context(), nil, in, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestTheSetupCommand(t *testing.T) {
	cliEnv(t)

	// A username refused is asked again, alone, and so is a time zone
	// nobody has; the billing email offered is the Admin's own, and the
	// currency the one every install starts with.
	code, out, errOut := setup(t,
		"Sam Ortiz", "sam ortiz", "sam@harborpine.example",
		"SOrtiz",
		"Harbor & Pine Dental", "", "Mars/Olympus", "",
		"America/New_York",
	)
	if code != 0 {
		t.Fatalf("setup: %d %q %q", code, out, errOut)
	}
	for _, says := range []string{
		"Username, to sign in with: ",
		"A username is up to 64 letters",
		"Billing email [sam@harborpine.example]: ",
		"must be one by its name, such as America/New_York.",
		"Currency every customer is billed in [USD]: ",
		"Sam Ortiz (sortiz) is the first Admin.",
		"Sign in with it at https://billing.example.com/admin/sign-in as sortiz",
	} {
		if !strings.Contains(out, says) {
			t.Errorf("the questions do not say %q:\n%s", says, out)
		}
	}
	if n := strings.Count(out, "Username, to sign in with: "); n != 2 {
		t.Errorf("the username was asked %d times", n)
	}
	if !shownTemporary.MatchString(out) {
		t.Fatalf("no temporary password shown:\n%s", out)
	}

	// The business is saved as the server would save it.
	cfg, gdb, closeDB, err := openDatabase(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	store, err := openSettings(t.Context(), cfg, gdb)
	if err != nil {
		t.Fatal(err)
	}
	g := store.Current().General
	closeDB()
	if g.BusinessName != "Harbor & Pine Dental" || g.BillingEmail != "sam@harborpine.example" ||
		g.TimeZone != "America/New_York" || g.Currency != "USD" {
		t.Fatalf("the business: %+v", g)
	}

	// The Admin is there, with a temporary password to sign in with.
	if code, out, _ := admins(t); code != 0 || !strings.Contains(out, "has a temporary password to sign in with") {
		t.Fatalf("the Admins: %d %q", code, out)
	}
	// Once there is an account, setup is done.
	if code, _, errOut := setup(t, "Lee Chen"); code != 1 || !strings.Contains(errOut, "set up already") {
		t.Fatalf("a second setup: %d %q", code, errOut)
	}
}

// Questions left unanswered change nothing.
func TestTheSetupCommandStoppedPartWay(t *testing.T) {
	cliEnv(t)
	for _, answers := range [][]string{
		{"Sam Ortiz", "sortiz"},
		{"Sam Ortiz", "sortiz", "sam@harborpine.example", "Harbor & Pine Dental"},
	} {
		code, _, errOut := setup(t, answers...)
		if code != 1 || !strings.Contains(errOut, "nothing was changed") {
			t.Fatalf("%q: %d %q", answers, code, errOut)
		}
	}
	if code, out, _ := admins(t); code != 0 || !strings.Contains(out, "There is no Admin yet") {
		t.Fatalf("after stopping: %d %q", code, out)
	}
}

func TestTheSetupCommandTakesNoArguments(t *testing.T) {
	cliEnv(t)
	var out, errOut bytes.Buffer
	if code := runSetup(t.Context(), []string{"--name", "Sam Ortiz"}, strings.NewReader(""), &out, &errOut); code != 2 ||
		!strings.Contains(errOut.String(), "usage: billcycle setup") {
		t.Fatalf("with arguments: %d %q", code, errOut.String())
	}
	if code, handled := handleArgs([]string{"setup", "now"}); !handled || code != 2 {
		t.Fatalf("handleArgs = %d, %v", code, handled)
	}
}
