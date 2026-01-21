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

package staff

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/staff/password"
)

// sam is the first Admin as the setup page asks for them.
var sam = NewMember{Name: "Sam Ortiz", Username: "SOrtiz", Email: "sam@harborpine.example"}

// The setup page makes the first Admin for thirty minutes from the server's
// start, and only while there is no account at all.
func TestTheSetupWindow(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	if want := c.now().Add(SetupWindow); !s.SetupOpenUntil().Equal(want) {
		t.Fatalf("open until %v, want %v", s.SetupOpenUntil(), want)
	}
	if required, err := s.SetupRequired(t.Context()); err != nil || !required {
		t.Fatalf("with nobody: %v, %v", required, err)
	}
	addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleViewer, leePassword)
	if required, err := s.SetupRequired(t.Context()); err != nil || required {
		t.Fatalf("with an account: %v, %v", required, err)
	}
}

func TestTheFirstAdmin(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)

	// Every answer is checked as adding somebody to the team checks it, and
	// the password as choosing one does. Nothing is made of a refusal.
	refused := []struct {
		name  string
		in    NewMember
		plain string
		field string
		rule  string
	}{
		{"no name", NewMember{Username: "sortiz", Email: "sam@harborpine.example"}, samPassword, "name", ""},
		{"a username with a space", NewMember{Name: "Sam Ortiz", Username: "sam ortiz", Email: "sam@harborpine.example"}, samPassword, "username", ""},
		{"no email", NewMember{Name: "Sam Ortiz", Username: "sortiz"}, samPassword, "email", ""},
		{"a short password", sam, "harbor-26", "password", password.RuleLength},
		{"a common password", sam, "qwertyuiop12", "password", password.RuleCommon},
	}
	for _, tt := range refused {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.FirstAdmin(t.Context(), tt.in, tt.plain)
			if codeOf(err) != apierr.CodeValidation || detail(err, "field") != tt.field {
				t.Fatalf("err = %v, want the field %s refused", err, tt.field)
			}
			if tt.rule != "" && detail(err, "rule") != tt.rule {
				t.Fatalf("rule = %v, want %s", detail(err, "rule"), tt.rule)
			}
		})
	}
	if required, _ := s.SetupRequired(t.Context()); !required {
		t.Fatal("a refused setup made an account")
	}

	// The role is the setup's to give, whatever is sent.
	in := sam
	in.Role = models.RoleViewer
	got, err := s.FirstAdmin(t.Context(), in, samPassword)
	if err != nil || got.Role != models.RoleAdmin || got.Username != "sortiz" || got.MustChoosePassword() {
		t.Fatalf("FirstAdmin = %+v, %v", got, err)
	}
	if signed := signIn(t, s, "sortiz", samPassword, laptop); signed.Staff.ID != got.ID || signed.Staff.MustChoosePassword() {
		t.Fatalf("signed in as %+v", signed.Staff)
	}
	// The trail says they made themselves, on the setup page.
	trail := actions(t, gdb)
	if len(trail) < 1 || trail[0].Action != ActionAdded || trail[0].ActorKind != models.ActorStaff ||
		trail[0].ActorID == nil || *trail[0].ActorID != got.ID || details(t, trail[0])["via"] != viaSetup {
		t.Fatalf("trail %+v", trail)
	}
	// The claim is gone with the transaction that held it.
	var claims int64
	if err := gdb.Model(&models.Setting{}).Where("name = ?", setupClaim).Count(&claims).Error; err != nil || claims != 0 {
		t.Fatalf("claims left: %d, %v", claims, err)
	}

	// Once there is an account, setup makes no other.
	_, err = s.FirstAdmin(t.Context(), NewMember{Name: "Lee Chen", Username: "lchen", Email: "lee@harborpine.example"}, leePassword)
	if codeOf(err) != apierr.CodeNotFound {
		t.Fatalf("a second first Admin: %v", err)
	}
}

// The window closes thirty minutes after the start, whatever is sent.
func TestTheSetupWindowCloses(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	c.advance(SetupWindow - time.Second)
	if _, err := s.CheckSetupPassword(samPassword); err != nil {
		t.Fatalf("a second before it closes: %v", err)
	}
	c.advance(time.Second)
	if _, err := s.FirstAdmin(t.Context(), sam, samPassword); codeOf(err) != apierr.CodeSetupClosed {
		t.Fatalf("FirstAdmin once closed: %v", err)
	}
	if _, err := s.CheckSetupPassword(samPassword); codeOf(err) != apierr.CodeSetupClosed {
		t.Fatalf("CheckSetupPassword once closed: %v", err)
	}
	// Starting again opens it again: a new service, as a new start builds.
	if _, err := newService(gdb, c).FirstAdmin(t.Context(), sam, samPassword); err != nil {
		t.Fatalf("after starting again: %v", err)
	}
}

// Requests sent at once make one Admin between them, and the others are told
// BillCycle is set up.
func TestOneFirstAdmin(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	people := []NewMember{
		sam,
		{Name: "Lee Chen", Username: "lchen", Email: "lee@harborpine.example"},
		{Name: "Pat Moss", Username: "pmoss", Email: "pat@harborpine.example"},
		{Name: "Kim Park", Username: "kpark", Email: "kim@harborpine.example"},
	}
	errs := make([]error, len(people))
	var wg sync.WaitGroup
	for i, p := range people {
		wg.Go(func() { _, errs[i] = s.FirstAdmin(t.Context(), p, samPassword) })
	}
	wg.Wait()
	made := 0
	for i, err := range errs {
		switch {
		case err == nil:
			made++
		case codeOf(err) != apierr.CodeNotFound:
			t.Errorf("%s: %v", people[i].Username, err)
		}
	}
	var n int64
	if err := gdb.Model(&models.Staff{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if made != 1 || n != 1 {
		t.Fatalf("%d said made, %d accounts: %v", made, n, errs)
	}
}

func TestCheckSetupPassword(t *testing.T) {
	s := newService(openDB(t), newClock())
	tests := []struct {
		name, plain string
		common      bool
	}{
		{"too short to look up", "qwerty", false},
		{"a common one, in any case", "QwertyUIOP12", true},
		{"one of their own", samPassword, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if common, err := s.CheckSetupPassword(tt.plain); err != nil || common != tt.common {
				t.Fatalf("CheckSetupPassword(%q) = %v, %v", tt.plain, common, err)
			}
		})
	}
}

// billcycle setup makes the first Admin with a temporary password, whenever
// it is run, and only while there is no account.
func TestTheFirstAdminFromTheServer(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	c.advance(2 * SetupWindow)

	got, err := s.FirstAdminFromServer(t.Context(), NewMember{Name: sam.Name, Username: sam.Username, Email: sam.Email, Role: models.RoleViewer})
	if err != nil || got.Staff.Role != models.RoleAdmin || got.Temporary == "" || got.Staff.TemporarySetBy != "" {
		t.Fatalf("FirstAdminFromServer = %+v, %v", got, err)
	}
	if in := signIn(t, s, "sortiz", got.Temporary, laptop); !in.Staff.MustChoosePassword() {
		t.Fatal("the first Admin need not choose a password")
	}
	trail := actions(t, gdb)
	if len(trail) < 1 || trail[0].Action != ActionAdded || trail[0].ActorKind != models.ActorSystem ||
		details(t, trail[0])["via"] != viaCommandLine {
		t.Fatalf("trail %+v", trail)
	}
	_, err = s.FirstAdminFromServer(t.Context(), NewMember{Name: "Lee Chen", Username: "lchen", Email: "lee@harborpine.example"})
	if codeOf(err) != apierr.CodeNotFound {
		t.Fatalf("a second first Admin: %v", err)
	}
}

func TestCheckNewMember(t *testing.T) {
	tests := []struct {
		name  string
		in    NewMember
		field string
	}{
		{"all there", NewMember{Name: "Sam Ortiz", Username: "sortiz", Email: "sam@harborpine.example", Role: models.RoleAdmin}, ""},
		{"no name", NewMember{Username: "sortiz", Email: "sam@harborpine.example", Role: models.RoleAdmin}, "name"},
		{"a username too odd", NewMember{Name: "Sam Ortiz", Username: "-sam", Email: "sam@harborpine.example", Role: models.RoleAdmin}, "username"},
		{"an email that is not one", NewMember{Name: "Sam Ortiz", Username: "sortiz", Email: "sam", Role: models.RoleAdmin}, "email"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckNewMember(tt.in)
			var e *apierr.Error
			switch {
			case tt.field == "" && err != nil:
				t.Fatalf("err = %v", err)
			case tt.field != "" && (!errors.As(err, &e) || e.Details["field"] != tt.field):
				t.Fatalf("err = %v, want the field %s", err, tt.field)
			}
		})
	}
}
