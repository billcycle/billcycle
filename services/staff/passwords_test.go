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
	"sync"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/staff/password"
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
