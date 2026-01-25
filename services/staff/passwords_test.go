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
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/staff/password"
	"github.com/billcycle/billcycle/testsupport"
)

func TestChoosingAPasswordInPlaceOfATemporaryOne(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	setTemporary(t, gdb, c, lee, "maple-orbit-73-lantern")
	in := signIn(t, s, "lchen", "maple-orbit-73-lantern", laptop)
	p := &in.Principal

	refusals := []struct {
		name, plain, rule string
	}{
		{"too short", "harbor26", password.RuleLength},
		{"common", "qwertyuiop12", password.RuleCommon},
		{"the temporary one", "maple-orbit-73-lantern", password.RuleTemporary},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.ChoosePassword(t.Context(), p, tt.plain)
			if codeOf(err) != apierr.CodeValidation || detail(err, "rule") != tt.rule || detail(err, "field") != "password" {
				t.Fatalf("ChoosePassword(%q) = %v, want the %s rule", tt.plain, err, tt.rule)
			}
		})
	}

	c.advance(2 * time.Minute)
	got, err := s.ChoosePassword(t.Context(), p, "quiet-harbor-maple-88")
	if err != nil {
		t.Fatal(err)
	}
	a := reload(t, gdb, lee.ID)
	if a.MustChoosePassword() || got.Staff.MustChoosePassword() || a.TemporarySetBy != "" || a.TemporarySetAt != nil ||
		a.TemporaryExpiresAt != nil || a.TemporaryUsedAt != nil || a.PasswordChangedAt == nil || !a.PasswordChangedAt.Equal(c.now()) {
		t.Fatalf("account after choosing %+v", a)
	}
	if !got.Session.RecentAuthAt.Equal(c.now()) {
		t.Fatalf("the password just typed is not recent: %s", got.Session.RecentAuthAt)
	}
	trail := actions(t, gdb)
	if last := trail[len(trail)-1]; last.Action != ActionPasswordChosen || *last.ActorID != lee.ID {
		t.Fatalf("trail ends %+v", last)
	}
	if _, err := s.SignIn(t.Context(), "lchen", "maple-orbit-73-lantern", phone); codeOf(err) != apierr.CodeInvalidCredentials {
		t.Fatalf("the temporary password afterwards = %v", err)
	}
	signIn(t, s, "lchen", "quiet-harbor-maple-88", phone)

	if _, err := s.ChoosePassword(t.Context(), got, "another-good-one-99"); codeOf(err) != apierr.CodeConflict {
		t.Fatalf("choosing again = %v", err)
	}
}

// An Admin who sets another temporary password while the first page is open
// ends that session: it cannot go on to choose the password.
func TestCheckFirstPassword(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	setTemporary(t, gdb, c, lee, "maple-orbit-73-lantern")
	in := signIn(t, s, "lchen", "maple-orbit-73-lantern", laptop)

	tests := []struct {
		name, plain string
		want        FirstPasswordCheck
	}{
		{"its own", "quiet-harbor-maple-88", FirstPasswordCheck{}},
		{"the temporary one", "maple-orbit-73-lantern", FirstPasswordCheck{Temporary: true}},
		{"common, in any case", "QwertyUIOP12", FirstPasswordCheck{Common: true}},
		{"too short to be either", "qwerty", FirstPasswordCheck{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.CheckFirstPassword(t.Context(), &in.Principal, tt.plain)
			if err != nil || got != tt.want {
				t.Fatalf("CheckFirstPassword(%q) = %+v, %v, want %+v", tt.plain, got, err, tt.want)
			}
		})
	}

	// Somebody with a password of their own changes it on their profile.
	addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	own := signIn(t, s, "sortiz", samPassword, laptop)
	if _, err := s.CheckFirstPassword(t.Context(), &own.Principal, "quiet-harbor-maple-88"); codeOf(err) != apierr.CodeConflict {
		t.Fatalf("with a password of their own = %v", err)
	}
}

func TestChoosingAfterAnotherTemporaryPassword(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	setTemporary(t, gdb, c, lee, "maple-orbit-73-lantern")
	in := signIn(t, s, "lchen", "maple-orbit-73-lantern", laptop)
	setTemporary(t, gdb, c, lee, "comet-river-42-anchor")

	if _, err := s.ChoosePassword(t.Context(), &in.Principal, "quiet-harbor-maple-88"); codeOf(err) != apierr.CodeUnauthorized {
		t.Fatalf("ChoosePassword = %v", err)
	}
	if a := reload(t, gdb, lee.ID); a.PasswordHash != "" {
		t.Fatal("a password was chosen")
	}
}

func TestChangePassword(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	onPhone := signIn(t, s, "lchen", leePassword, phone)
	in := signIn(t, s, "lchen", leePassword, laptop)
	p := &in.Principal

	refusals := []struct {
		name, current, next, field string
		code                       apierr.Code
	}{
		{"a wrong current password", "wrong-but-long-enough", "quiet-harbor-maple-88", "current_password", apierr.CodeValidation},
		{"no current password", "", "quiet-harbor-maple-88", "current_password", apierr.CodeValidation},
		{"a new one too short", leePassword, "harbor26", "new_password", apierr.CodeValidation},
		{"a common new one", leePassword, "qwertyuiop12", "new_password", apierr.CodeValidation},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.ChangePassword(t.Context(), p, tt.current, tt.next, laptop)
			if codeOf(err) != tt.code || detail(err, "field") != tt.field {
				t.Fatalf("ChangePassword = %v, want %s on %s", err, tt.code, tt.field)
			}
		})
	}

	c.advance(time.Minute)
	ended, err := s.ChangePassword(t.Context(), p, leePassword, "quiet-harbor-maple-88", laptop)
	if err != nil || len(ended) != 1 || ended[0].ID != onPhone.Session.ID || ended[0].UserAgent != phone.UserAgent {
		t.Fatalf("ChangePassword = %+v, %v", ended, err)
	}
	if rows := sessionsOf(t, gdb, lee.ID); len(rows) != 1 || rows[0].ID != in.Session.ID || !rows[0].RecentAuthAt.Equal(c.now()) {
		t.Fatalf("sessions after the change %+v", rows)
	}
	if a := reload(t, gdb, lee.ID); a.PasswordChangedAt == nil || !a.PasswordChangedAt.Equal(c.now()) {
		t.Fatalf("changed at %v", a.PasswordChangedAt)
	}
	trail := actions(t, gdb)
	if last := trail[len(trail)-1]; last.Action != ActionPasswordChanged || details(t, last)["signed_out"] != float64(1) {
		t.Fatalf("trail ends %+v", last)
	}
	if _, err := s.SignIn(t.Context(), "lchen", leePassword, phone); codeOf(err) != apierr.CodeInvalidCredentials {
		t.Fatalf("the old password = %v", err)
	}
	signIn(t, s, "lchen", "quiet-harbor-maple-88", phone)
}

// A session opened with a temporary password chooses one; it has none to
// change.
func TestChangingATemporaryPassword(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	setTemporary(t, gdb, c, lee, "maple-orbit-73-lantern")
	in := signIn(t, s, "lchen", "maple-orbit-73-lantern", laptop)
	_, err := s.ChangePassword(t.Context(), &in.Principal, "maple-orbit-73-lantern", "quiet-harbor-maple-88", laptop)
	if codeOf(err) != apierr.CodePasswordChangeRequired {
		t.Fatalf("ChangePassword = %v", err)
	}
}

// Two changes at once from one session: one wins, and the other is refused
// rather than undo it, whether it finds the password it checked gone or
// checks the old one after the change.
func TestTwoPasswordChangesAtOnce(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)

	next := []string{"quiet-harbor-maple-88", "another-good-one-99"}
	errs := make([]error, len(next))
	var changes sync.WaitGroup
	for i := range next {
		changes.Go(func() {
			_, errs[i] = s.ChangePassword(t.Context(), &in.Principal, leePassword, next[i], laptop)
		})
	}
	changes.Wait()
	won := -1
	for i, err := range errs {
		switch {
		case err == nil && won < 0:
			won = i
		case codeOf(err) == apierr.CodeConflict || codeOf(err) == apierr.CodeValidation:
		default:
			t.Fatalf("change %d = %v", i, err)
		}
	}
	if won < 0 {
		t.Fatalf("neither change was made: %v", errs)
	}
	if err := password.Verify(next[won], reload(t, gdb, lee.ID).PasswordHash); err != nil {
		t.Fatalf("the password is not the change that won: %v", err)
	}
}

// A first password given up part way, while it waits for its turn to be
// checked against the temporary password or, checked, to be hashed, is a
// fault, and changes nothing.
func TestAFirstPasswordGivenUpPartWay(t *testing.T) {
	tests := []struct {
		name string
		// turns is how many turns to hash it has before it is given up.
		turns int
	}{
		{"waiting to be checked against the temporary one", 0},
		{"waiting to be hashed", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			setTemporary(t, gdb, c, lee, "maple-orbit-73-lantern")
			in := signIn(t, s, "lchen", "maple-orbit-73-lantern", laptop)
			c.advance(time.Minute)
			before := footprint(t, gdb, lee.ID)

			err := givenUpAfterHashing(t, s, tt.turns, func(ctx context.Context) error {
				_, err := s.ChoosePassword(ctx, &in.Principal, "quiet-harbor-maple-88")
				return err
			})
			if !errors.Is(err, context.Canceled) || codeOf(err) != "" {
				t.Fatalf("ChoosePassword = %v, want it given up", err)
			}
			unchanged(t, gdb, lee.ID, before)
		})
	}
}

// Checking a first password as it is typed waits its turn to hash like
// anything else, and a page gone meanwhile is a fault, not an answer.
func TestCheckingAFirstPasswordGivenUp(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	setTemporary(t, gdb, c, lee, "maple-orbit-73-lantern")
	in := signIn(t, s, "lchen", "maple-orbit-73-lantern", laptop)
	err := givenUpAfterHashing(t, s, 0, func(ctx context.Context) error {
		got, err := s.CheckFirstPassword(ctx, &in.Principal, "quiet-harbor-maple-88")
		if got != (FirstPasswordCheck{}) {
			return fmt.Errorf("found %+v", got)
		}
		return err
	})
	if !errors.Is(err, context.Canceled) || codeOf(err) != "" {
		t.Fatalf("CheckFirstPassword = %v, want it given up", err)
	}
}

// A first password that cannot be saved, at whichever step, leaves the
// account as it was: still to choose its password, and signed in where it
// was.
func TestAFirstPasswordThatCannotBeSaved(t *testing.T) {
	steps := []struct {
		name string
		// said is what the error says was being done, for the test to know
		// the step it meant is the one that failed.
		said  string
		fault testsupport.Fault
	}{
		{"reading the account", "read the account", testsupport.Fault{Op: testsupport.Query, Table: "staff"}},
		{"saving the password", "save the password", testsupport.Fault{Op: testsupport.Update, Table: "staff"}},
		{"finding the other sessions", "read the sessions", testsupport.Fault{Op: testsupport.Query, Table: "staff_sessions"}},
		{"ending them", "end the sessions", testsupport.Fault{Op: testsupport.Delete, Table: "staff_sessions"}},
		{"noting the password was typed", "note the password", testsupport.Fault{Op: testsupport.Update, Table: "staff_sessions"}},
		{"recording it", "record " + ActionPasswordChosen, testsupport.Fault{Op: testsupport.Create, Table: "activity"}},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			signIn(t, s, "lchen", leePassword, phone)
			setTemporary(t, gdb, c, lee, "maple-orbit-73-lantern")
			in := signIn(t, s, "lchen", "maple-orbit-73-lantern", laptop)
			// A minute on, so that anything written now would differ.
			c.advance(time.Minute)
			before := footprint(t, gdb, lee.ID)

			err := whileFailing(t, gdb, tt.fault, func() error {
				_, err := s.ChoosePassword(t.Context(), &in.Principal, "quiet-harbor-maple-88")
				return err
			})
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("ChoosePassword = %v, want the failure to %s", err, tt.said)
			}
			unchanged(t, gdb, lee.ID, before)
		})
	}
}

// A change given up once the current password has been checked, while the
// new one waits its turn to be hashed, is a fault, and changes nothing.
func TestAPasswordChangeGivenUpPartWay(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	signIn(t, s, "lchen", leePassword, phone)
	in := signIn(t, s, "lchen", leePassword, laptop)
	c.advance(time.Minute)
	before := footprint(t, gdb, lee.ID)

	err := givenUpAfterHashing(t, s, 1, func(ctx context.Context) error {
		_, err := s.ChangePassword(ctx, &in.Principal, leePassword, "quiet-harbor-maple-88", laptop)
		return err
	})
	if !errors.Is(err, context.Canceled) || codeOf(err) != "" {
		t.Fatalf("ChangePassword = %v, want it given up", err)
	}
	unchanged(t, gdb, lee.ID, before)
}

// A change that cannot be saved, at whichever step, leaves the password it
// would have replaced, and the person signed in everywhere they were.
func TestAPasswordChangeThatCannotBeSaved(t *testing.T) {
	steps := []struct {
		name, said string
		fault      testsupport.Fault
	}{
		// The current password is checked against a first reading of the
		// account; the change reads it again, locked.
		{"reading the account to change it", "read the account", testsupport.Fault{Op: testsupport.Query, Table: "staff", After: 1}},
		{"saving the password", "save the password", testsupport.Fault{Op: testsupport.Update, Table: "staff"}},
		{"finding the other sessions", "read the sessions", testsupport.Fault{Op: testsupport.Query, Table: "staff_sessions"}},
		{"ending them", "end the sessions", testsupport.Fault{Op: testsupport.Delete, Table: "staff_sessions"}},
		{"noting the password was typed", "note the password", testsupport.Fault{Op: testsupport.Update, Table: "staff_sessions"}},
		{"recording it", "record " + ActionPasswordChanged, testsupport.Fault{Op: testsupport.Create, Table: "activity"}},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			signIn(t, s, "lchen", leePassword, phone)
			in := signIn(t, s, "lchen", leePassword, laptop)
			c.advance(time.Minute)
			before := footprint(t, gdb, lee.ID)

			err := whileFailing(t, gdb, tt.fault, func() error {
				_, err := s.ChangePassword(t.Context(), &in.Principal, leePassword, "quiet-harbor-maple-88", laptop)
				return err
			})
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("ChangePassword = %v, want the failure to %s", err, tt.said)
			}
			unchanged(t, gdb, lee.ID, before)
			signIn(t, s, "lchen", leePassword, phone)
		})
	}
}

// A change that finds the password it checked replaced meanwhile, by another
// change, is refused rather than undo that one.
func TestAPasswordReplacedWhileTheChangeIsChecked(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)
	other, err := password.Hash("another-good-one-99")
	if err != nil {
		t.Fatal(err)
	}
	// The other change lands once this one has checked the current password
	// against its first reading of the account, before it reads it again to
	// change it.
	onRead(t, gdb, "staff", 2, false, func(*gorm.DB) {
		if err := gdb.Model(&models.Staff{}).Where("id = ?", lee.ID).Update("password_hash", other).Error; err != nil {
			t.Errorf("the other change: %v", err)
		}
	})
	if _, err := s.ChangePassword(t.Context(), &in.Principal, leePassword, "quiet-harbor-maple-88", laptop); codeOf(err) != apierr.CodeConflict {
		t.Fatalf("ChangePassword = %v, want it refused", err)
	}
	if a := reload(t, gdb, lee.ID); a.PasswordHash != other {
		t.Fatal("the other change was undone")
	}
}

// From a network that has sent too many wrong passwords lately, a password
// typed to confirm a change is refused unchecked, as a sign-in is, and
// counts against nobody.
func TestConfirmingFromANetworkTryingMany(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)
	for range failuresPerAddress {
		s.countFrom(laptop)
	}
	if _, err := s.ConfirmPassword(t.Context(), &in.Principal, leePassword, laptop); codeOf(err) != apierr.CodeRateLimited {
		t.Fatalf("ConfirmPassword = %v, want it refused", err)
	}
	if a := reload(t, gdb, lee.ID); a.FailedSignIns != 0 {
		t.Fatalf("%d wrong passwords counted", a.FailedSignIns)
	}
	if _, err := s.ConfirmPassword(t.Context(), &in.Principal, leePassword, phone); err != nil {
		t.Fatalf("from another network: %v", err)
	}
}

// A stored hash that cannot be read, met while confirming a password, is a
// fault to fix rather than a wrong password, and counts towards no lock.
func TestConfirmingAgainstAStoredHashThatCannotBeRead(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)
	if err := gdb.Model(lee).Update("password_hash", "$2a$10$notargon").Error; err != nil {
		t.Fatal(err)
	}
	_, err := s.ConfirmPassword(t.Context(), &in.Principal, leePassword, laptop)
	if !errors.Is(err, password.ErrInvalidHash) || codeOf(err) != "" {
		t.Fatalf("ConfirmPassword = %v, want the hash refused as a fault", err)
	}
	if a := reload(t, gdb, lee.ID); a.FailedSignIns != 0 {
		t.Fatalf("%d wrong passwords counted", a.FailedSignIns)
	}
}
