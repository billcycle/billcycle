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
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/staff"
	"github.com/billcycle/billcycle/testsupport"
)

// setup runs `billcycle setup`, answering its questions with the lines given.
func setup(t *testing.T, answers ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	in := strings.NewReader(strings.Join(answers, "\n") + "\n")
	code = runSetup(t.Context(), nil, in, &out, &errOut)
	return code, out.String(), errOut.String()
}

// savedBusiness is the business as the server would go by it, read from the
// database the commands are pointed at.
func savedBusiness(t *testing.T) settings.General {
	t.Helper()
	cfg, gdb, closeDB, err := openDatabase(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer closeDB()
	store, err := openSettings(t.Context(), cfg, gdb)
	if err != nil {
		t.Fatal(err)
	}
	return store.Current().General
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
	if g := savedBusiness(t); g.BusinessName != "Harbor & Pine Dental" || g.BillingEmail != "sam@harborpine.example" ||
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

// Questions left unanswered, the first time or when asked again, change
// nothing.
func TestTheSetupCommandStoppedPartWay(t *testing.T) {
	cliEnv(t)
	for _, answers := range [][]string{
		{"Sam Ortiz", "sortiz"},
		{"Sam Ortiz", "sortiz", "sam@harborpine.example", "Harbor & Pine Dental"},
		// A username refused, and not given again.
		{"Sam Ortiz", "sam ortiz", "sam@harborpine.example"},
		// A currency refused, and not given again.
		{"Sam Ortiz", "sortiz", "sam@harborpine.example", "Harbor & Pine Dental", "", "America/New_York", "zzz"},
	} {
		code, _, errOut := setup(t, answers...)
		if code != 1 || !strings.Contains(errOut, "nothing was changed") {
			t.Fatalf("%q: %d %q", answers, code, errOut)
		}
	}
	if code, out, _ := admins(t); code != 0 || !strings.Contains(out, "There is no Admin yet") {
		t.Fatalf("after stopping: %d %q", code, out)
	}
	if g := savedBusiness(t); g.BusinessName != "" {
		t.Fatalf("after stopping, the business is %+v", g)
	}
}

// The command stops on what it cannot use before it asks anything, and says
// what that was: a configuration that does not validate, and settings it
// cannot read.
func TestTheSetupCommandRefusesWhatItCannotUse(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(t *testing.T)
		says    string
	}{
		{"a configuration that does not validate", func(t *testing.T) { t.Setenv("APP_ENV", "staging") }, "APP_ENV"},
		{"settings it cannot read", func(t *testing.T) {
			prepared(t, madeBy("CREATE TABLE settings (setting_key VARCHAR(100) PRIMARY KEY, setting_value TEXT)"))
		}, "read the settings"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cliEnv(t)
			tt.prepare(t)
			code, out, errOut := setup(t, "Sam Ortiz", "sortiz", "sam@harborpine.example")
			if code != 1 || out != "" || !strings.Contains(errOut, tt.says) {
				t.Fatalf("setup: %d %q %q, want 1 saying %q, having asked nothing", code, out, errOut, tt.says)
			}
		})
	}
}

// A currency is taken in either case, and one BillCycle does not bill in is
// asked for again, alone.
func TestTheSetupCommandAsksAgainForACurrency(t *testing.T) {
	cliEnv(t)
	code, out, errOut := setup(t,
		"Sam Ortiz", "sortiz", "sam@harborpine.example",
		"Harbor & Pine Dental", "", "America/New_York", "zzz",
		"eur",
	)
	if code != 0 {
		t.Fatalf("setup: %d %q %q", code, out, errOut)
	}
	if !strings.Contains(out, "The currency must be one of: ") {
		t.Errorf("the refusal is not said:\n%s", out)
	}
	if n, m := strings.Count(out, "Currency every customer is billed in"), strings.Count(out, "Business name"); n != 2 || m != 1 {
		t.Errorf("the currency was asked %d times and the business name %d, want 2 and 1:\n%s", n, m, out)
	}
	if g := savedBusiness(t); g.Currency != "EUR" {
		t.Fatalf("the currency saved is %q, want EUR", g.Currency)
	}
}

// meanwhile is input that, when the command first reads it, has something
// happen first: what somebody else did while the questions were asked.
type meanwhile struct {
	io.Reader
	first func()
	once  sync.Once
}

func (m *meanwhile) Read(p []byte) (int, error) {
	m.once.Do(m.first)
	return m.Reader.Read(p)
}

// An account made while the questions are answered, by somebody on the setup
// page or running billcycle admins add, is not joined by a second first
// Admin: the command says BillCycle is set up, and leaves the business alone.
func TestTheSetupCommandWhenSetUpMeanwhile(t *testing.T) {
	cliEnv(t)
	answers := []string{"Sam Ortiz", "sortiz", "sam@harborpine.example", "Harbor & Pine Dental", "", "America/New_York", ""}
	in := &meanwhile{
		Reader: strings.NewReader(strings.Join(answers, "\n") + "\n"),
		first: func() {
			if code, _, errOut := admins(t, "add", "lchen", "--name", "Lee Chen", "--email", "lee@harborpine.example"); code != 0 {
				t.Errorf("adding Lee Chen meanwhile: %d %q", code, errOut)
			}
		},
	}
	var out, errOut bytes.Buffer
	code := runSetup(t.Context(), nil, in, &out, &errOut)
	if code != 1 || !strings.Contains(errOut.String(), "billcycle: BillCycle has been set up already. Sign in to go on.") ||
		strings.Contains(out.String(), "is the first Admin") || shownTemporary.MatchString(out.String()) {
		t.Fatalf("setup: %d %q %q", code, out.String(), errOut.String())
	}

	if code, list, _ := admins(t); code != 0 || !strings.Contains(list, "lchen") || strings.Contains(list, "sortiz") {
		t.Fatalf("the Admins: %d %q, want Lee Chen alone", code, list)
	}
	if g := savedBusiness(t); g.BusinessName != "" {
		t.Fatalf("the business is %+v, want it left alone", g)
	}
}

// The Admin made, a business that cannot be saved is said to be, after their
// temporary password, which is shown all the same: this is the one time it
// can be.
func TestSetUpSaysWhenTheBusinessIsNotSaved(t *testing.T) {
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	people := staff.New(gdb, staff.Options{}, quiet())
	store, err := openSettings(t.Context(), config.Config{}, gdb)
	if err != nil {
		t.Fatal(err)
	}
	// The first row written to the settings is setup's claim, which the
	// Admin is made under; the second is the business's.
	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Create, Table: "settings", After: 1})

	var out, errOut bytes.Buffer
	cfg := config.Config{App: config.AppConfig{PublicURL: "https://billing.example.com"}}
	code := setUp(t.Context(), cfg, people, store,
		staff.NewMember{Name: "Sam Ortiz", Username: "sortiz", Email: "sam@harborpine.example"},
		map[string]string{
			"business_name": "Harbor & Pine Dental", "billing_email": "billing@harborpine.example",
			"time_zone": "America/New_York", "currency": "USD",
		}, &out, &errOut)
	if code != 1 {
		t.Fatalf("setUp = %d, want 1", code)
	}
	if !strings.Contains(out.String(), "Sam Ortiz (sortiz) is the first Admin.") || !shownTemporary.MatchString(out.String()) ||
		!strings.Contains(out.String(), "Sign in with it at https://billing.example.com/admin/sign-in as sortiz") {
		t.Fatalf("the Admin is not told how to sign in:\n%s", out.String())
	}
	if says := errOut.String(); !strings.Contains(says, "billcycle: the business was not saved: ") ||
		!strings.Contains(says, testsupport.ErrInjected.Error()+". Name it under Settings › General.") {
		t.Fatalf("the failure says %q", says)
	}

	if required, err := people.SetupRequired(t.Context()); err != nil || required {
		t.Fatalf("SetupRequired = %v, %v, want the Admin made", required, err)
	}
	if g := store.Current().General; g.BusinessName != "" || g.TimeZone != "UTC" {
		t.Fatalf("the business is %+v, want it as it was", g)
	}
}

// A key the settings' secrets cannot be sealed with stops the command before
// it reads them. Validate refuses a short one first; this is the refusal of
// any key the sealing itself will not take.
func TestOpenSettingsRefusesAKeyItCannotSealWith(t *testing.T) {
	gdb := testsupport.OpenDB(t)
	cfg := config.Config{}
	cfg.App.SecretKey = []byte("harbor-pine")
	store, err := openSettings(t.Context(), cfg, gdb)
	if err == nil || store != nil || !strings.Contains(err.Error(), "the secret key must be at least") {
		t.Fatalf("openSettings with an 11-byte key = %v, %v", store, err)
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
