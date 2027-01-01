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

package portal

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/password"
	"github.com/billcycle/billcycle/testsupport"
)

// trailOf is every activity entry, the first first.
func trailOf(t *testing.T, gdb *gorm.DB) []models.Activity {
	t.Helper()
	var rows []models.Activity
	if err := gdb.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

// byDana checks that an entry is Dana Whitlock's, about Harbor & Pine Dental.
func byDana(t *testing.T, e models.Activity, action string, customer uint64) {
	t.Helper()
	if e.Action != action || e.ActorKind != models.ActorCustomer || e.ActorName != "Dana Whitlock" ||
		e.ActorID == nil || *e.ActorID != customer || e.CustomerID == nil || *e.CustomerID != customer {
		t.Fatalf("entry %+v, want %s by Dana Whitlock about customer %d", e, action, customer)
	}
}

// A password being typed is looked up on the common list once it is long
// enough to be chosen, and not while it is too short or past what can be.
func TestCheckPassword(t *testing.T) {
	s := newService(openDB(t), newClock(), nil)
	for _, tt := range []struct {
		name, plain string
		common      bool
	}{
		{"too short to look up", "qwertyuiop", false},
		{"common", "qwertyuiop12", true},
		{"not common", danaPassword, false},
		{"too long to look up", strings.Repeat("q", password.MaxLength+1), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := s.CheckPassword(tt.plain); got.Common != tt.common {
				t.Errorf("CheckPassword = %+v, want common %v", got, tt.common)
			}
		})
	}
}

// A password chosen signs the contact in beside the link, lifts the lock
// wrong ones put on the one before, and is recorded as theirs: it is the
// person's. It signs nobody out. Choosing again puts a new one in its
// place.
func TestSettingAPassword(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	in := askAndSignIn(t, s, box, "office@harborpine.example", laptop)
	askAndSignIn(t, s, box, "office@harborpine.example", phone)
	if err := gdb.Model(&models.Person{}).Where("id = ?", in.Person.ID).Updates(map[string]any{
		"failed_sign_ins": 5, "failed_at": c.now(), "locked_until": c.now().Add(15 * time.Minute),
	}).Error; err != nil {
		t.Fatal(err)
	}

	c.advance(time.Minute)
	set := c.now()
	if err := s.SetPassword(t.Context(), &in.Principal, danaPassword); err != nil {
		t.Fatal(err)
	}
	got := personAt(t, gdb, hp.Email)
	if got.PasswordHash == "" || got.PasswordAt == nil || !got.PasswordAt.Equal(set) || !got.UpdatedAt.Equal(set) ||
		got.FailedSignIns != 0 || got.FailedAt != nil || got.LockedUntil != nil {
		t.Fatalf("after: %s", footprint(t, gdb, hp.ID))
	}
	trail := trailOf(t, gdb)
	if len(trail) != 1 {
		t.Fatalf("trail %+v", trail)
	}
	byDana(t, trail[0], ActionPasswordSet, hp.ID)
	if n := len(sessionsOf(t, gdb, hp.ID)); n != 2 {
		t.Fatalf("%d sessions, want both still signed in", n)
	}
	if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, false, laptop); err != nil {
		t.Fatalf("signing in with it: %v", err)
	}

	c.advance(time.Hour)
	if err := s.SetPassword(t.Context(), &in.Principal, "maple-and-granite-front-desk"); err != nil {
		t.Fatal(err)
	}
	if got := personAt(t, gdb, hp.Email); !got.PasswordAt.Equal(c.now()) {
		t.Fatalf("chosen again at %v", got.PasswordAt)
	}
	if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, false, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
		t.Fatalf("the one before = %v", err)
	}
	if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", "maple-and-granite-front-desk", false, laptop); err != nil {
		t.Fatalf("the new one: %v", err)
	}
}

// A password that breaks a rule is refused, naming the rule for the page to
// mark, and changes nothing.
func TestAPasswordThatBreaksARule(t *testing.T) {
	for _, tt := range []struct {
		name, plain, rule string
	}{
		{"too short", "front-desk", password.RuleLength},
		{"common", "qwertyuiop12", password.RuleCommon},
		{"only spaces", strings.Repeat(" ", 14), password.RuleBlank},
		{"too long", strings.Repeat("q", password.MaxLength+1), password.RuleTooLong},
		{"the email address", "office@harborpine.example", password.RuleEmail},
		{"the email address written otherwise", " Office@HarborPine.example ", password.RuleEmail},
	} {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c, box := openDB(t), newClock(), &postbox{}
			s := newService(gdb, c, box)
			hp := harbor(t, gdb, c)
			in := askAndSignIn(t, s, box, "office@harborpine.example", laptop)
			before := footprint(t, gdb, hp.ID)
			err := s.SetPassword(t.Context(), &in.Principal, tt.plain)
			if codeOf(err) != apierr.CodeValidation || detail(err, "field") != "password" || detail(err, "rule") != tt.rule {
				t.Fatalf("SetPassword = %v (%v), want the rule %s refused", err, detail(err, "rule"), tt.rule)
			}
			unchanged(t, gdb, hp.ID, before)
			if n := len(trailOf(t, gdb)); n != 0 {
				t.Fatalf("%d entries", n)
			}
		})
	}
}

// A password given up while it waits for its turn to be hashed is not set.
func TestAPasswordGivenUpWhileItWaits(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	in := askAndSignIn(t, s, box, "office@harborpine.example", laptop)
	before := footprint(t, gdb, hp.ID)
	allTurnsTaken(s)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.SetPassword(ctx, &in.Principal, danaPassword); !errors.Is(err, context.Canceled) || codeOf(err) != "" {
		t.Fatalf("SetPassword = %v, want it given up", err)
	}
	unchanged(t, gdb, hp.ID, before)
}

// Taking the password away leaves emailed links alone, lifts its lock, and is
// recorded. With none to take, nothing changes and nothing is recorded.
func TestRemovingThePassword(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	in := askAndSignIn(t, s, box, "office@harborpine.example", laptop)
	choosePassword(t, gdb, c, hp, danaPassword)
	if err := gdb.Model(&models.Person{}).Where("id = ?", in.Person.ID).Updates(map[string]any{
		"failed_sign_ins": 2, "failed_at": c.now(),
	}).Error; err != nil {
		t.Fatal(err)
	}

	c.advance(time.Minute)
	if err := s.RemovePassword(t.Context(), &in.Principal); err != nil {
		t.Fatal(err)
	}
	got := personAt(t, gdb, hp.Email)
	if got.PasswordHash != "" || got.PasswordAt != nil || got.FailedSignIns != 0 || got.FailedAt != nil ||
		!got.UpdatedAt.Equal(c.now()) {
		t.Fatalf("after: %s", footprint(t, gdb, hp.ID))
	}
	trail := trailOf(t, gdb)
	if len(trail) != 1 {
		t.Fatalf("trail %+v", trail)
	}
	byDana(t, trail[0], ActionPasswordRemoved, hp.ID)
	if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, false, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
		t.Fatalf("signing in with it after = %v", err)
	}
	askAndSignIn(t, s, box, "office@harborpine.example", phone)

	before := footprint(t, gdb, hp.ID)
	if err := s.RemovePassword(t.Context(), &in.Principal); err != nil {
		t.Fatal(err)
	}
	unchanged(t, gdb, hp.ID, before)
	if n := len(trailOf(t, gdb)); n != 1 {
		t.Fatalf("%d entries after taking none away", n)
	}
}

// A password that cannot be saved, or whose entry cannot be recorded, is
// not set or taken away: the change and its entry stand or fall together.
func TestPasswordsWhenTheDatabaseFails(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		// chosen is whether the contact has a password to start with.
		chosen bool
		call   func(s *Service, p *Principal) error
		said   string
	}{
		{"saving it", testsupport.Fault{Op: testsupport.Update, Table: "people"}, false,
			func(s *Service, p *Principal) error { return s.SetPassword(t.Context(), p, danaPassword) }, "save the password"},
		{"recording it", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, false,
			func(s *Service, p *Principal) error { return s.SetPassword(t.Context(), p, danaPassword) }, "record " + ActionPasswordSet},
		{"taking it away", testsupport.Fault{Op: testsupport.Update, Table: "people"}, true,
			func(s *Service, p *Principal) error { return s.RemovePassword(t.Context(), p) }, "remove the password"},
		{"recording its going", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, true,
			func(s *Service, p *Principal) error { return s.RemovePassword(t.Context(), p) }, "record " + ActionPasswordRemoved},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c, box := openDB(t), newClock(), &postbox{}
			s := newService(gdb, c, box)
			hp := harbor(t, gdb, c)
			in := askAndSignIn(t, s, box, "office@harborpine.example", laptop)
			if tt.chosen {
				choosePassword(t, gdb, c, hp, danaPassword)
			}
			before := footprint(t, gdb, hp.ID)
			err := whileFailing(t, gdb, tt.fault, func() error { return tt.call(s, &in.Principal) })
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("= %v, want the failure to %s", err, tt.said)
			}
			unchanged(t, gdb, hp.ID, before)
			if n := len(trailOf(t, gdb)); n != 0 {
				t.Fatalf("%d entries", n)
			}
		})
	}
}
