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
	"encoding/base32"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/twostep"
	"github.com/billcycle/billcycle/testsupport"
)

// twoStepOn is Staff sign-in with two-step sign-in on.
func twoStepOn(si *settings.SignIn) { si.TwoStep = true }

// withTwoStep is the service with two-step sign-in on, and Lee Chen, who
// has set it up, and Sam Ortiz, an Admin who has not.
func withTwoStep(t *testing.T) (s *Service, gdb *gorm.DB, c *clock, p *policy, lee, sam *models.Staff, key []byte,
	codes []string,
) {
	t.Helper()
	gdb, c = openDB(t), newClock()
	p = newPolicy(twoStepOn)
	s = newServiceUnder(gdb, c, p, &postbox{})
	lee = addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	sam = addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	key, codes = setUpTwoStep(t, s, gdb, lee)
	return s, gdb, c, p, lee, sam, key, codes
}

// setUpTwoStep gives a a two-step key of its own and ten backup codes, as
// setting it up would, and returns them.
func setUpTwoStep(t *testing.T, s *Service, gdb *gorm.DB, a *models.Staff) ([]byte, []string) {
	t.Helper()
	key, codes := twostep.NewSecret(), twostep.NewBackupCodes()
	sealed, err := s.keys.SealTwoStep(key, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	now := s.now()
	if err := gdb.Model(&models.Staff{}).Where("id = ?", a.ID).Updates(map[string]any{
		"two_step_secret": sealed, "two_step_set_at": now,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.keepBackupCodes(t.Context(), gdb, a.ID, codes, now); err != nil {
		t.Fatal(err)
	}
	return key, codes
}

// wrongCodeFor is six digits that are not key's code at now, nor a step to
// either side.
func wrongCodeFor(key []byte, now time.Time) string {
	right := []string{
		twostep.Code(key, now.Add(-30*time.Second)), twostep.Code(key, now), twostep.Code(key, now.Add(30*time.Second)),
	}
	for n := 0; ; n++ {
		if guess := fmt.Sprintf("%06d", n); !slices.Contains(right, guess) {
			return guess
		}
	}
}

// codesLeft is how many of an account's backup codes still work.
func codesLeft(t *testing.T, gdb *gorm.DB, id uint64) int {
	t.Helper()
	var n int64
	if err := gdb.Model(&models.BackupCode{}).Where("staff_id = ? AND used_at IS NULL", id).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return int(n)
}

// The password lets nobody in while two-step sign-in is on: the session it
// opens waits for the code, the account's lock stays as it was, and nothing
// is noted or recorded until the code from the app is typed. Then the lock
// lifts, the sign-in is noted and recorded, and the code's step is kept, so
// that the code never works again; the next step's does.
func TestTheCodeFollowsThePassword(t *testing.T) {
	s, gdb, c, _, lee, _, key, _ := withTwoStep(t)

	if _, err := s.SignIn(t.Context(), "lchen", "not it", laptop); codeOf(err) != apierr.CodeInvalidCredentials {
		t.Fatalf("a wrong password: %v", err)
	}
	in := signIn(t, s, "lchen", leePassword, laptop)
	if in.Needs() != NeedsCode || !in.Session.NeedsTwoStep || !sessionsOf(t, gdb, lee.ID)[0].NeedsTwoStep {
		t.Fatalf("the password opened a session needing %q", in.Needs())
	}
	if a := reload(t, gdb, lee.ID); a.FailedSignIns != 1 || a.LastSignInAt != nil {
		t.Fatalf("after the password: %d wrong, signed in %v", a.FailedSignIns, a.LastSignInAt)
	}
	if got := actionsNamed(t, gdb); len(got) != 0 {
		t.Fatalf("the password alone recorded %q", got)
	}
	p, err := s.Authenticate(t.Context(), in.Token)
	if err != nil || p.Needs() != NeedsCode {
		t.Fatalf("Authenticate = %+v, %v", p, err)
	}

	// Spaces are the field's own, as the app shows the code.
	code := twostep.Code(key, c.now())
	typed := code[:3] + " " + code[3:]
	out, err := s.TypeCode(t.Context(), p, typed, laptop)
	if err != nil || out.Needs() != "" || out.Session.NeedsTwoStep || out.Staff.FailedSignIns != 0 ||
		out.Staff.LastSignInAt == nil {
		t.Fatalf("TypeCode = %+v, %v", out, err)
	}
	a := reload(t, gdb, lee.ID)
	if a.FailedSignIns != 0 || a.LastSignInAt == nil || !a.LastSignInAt.Equal(c.now()) ||
		a.TwoStepLastStep != c.now().Unix()/30 {
		t.Fatalf("after the code: %d wrong, signed in %v, last step %d", a.FailedSignIns, a.LastSignInAt, a.TwoStepLastStep)
	}
	if sessionsOf(t, gdb, lee.ID)[0].NeedsTwoStep {
		t.Fatal("the session still waits for the code")
	}
	trail := actions(t, gdb)
	if got := actionsNamed(t, gdb); !slices.Equal(got, []string{ActionSignedIn}) {
		t.Fatalf("the trail is %q", got)
	}
	if d := details(t, trail[0]); d["two_step"] != NeedsCode || d["via"] != nil || d["temporary"] != nil {
		t.Fatalf("signed in with %v", d)
	}
	if p, err := s.Authenticate(t.Context(), in.Token); err != nil || p.Needs() != "" {
		t.Fatalf("Authenticate after the code = %+v, %v", p, err)
	}

	// A session let in waits for no code.
	if _, err := s.TypeCode(t.Context(), out, typed, laptop); codeOf(err) != apierr.CodeConflict {
		t.Fatalf("a code for a session let in: %v", err)
	}

	// The same code, in another sign-in in the same 30 seconds, was used,
	// which is said, and counts for nothing; the next step's works.
	again := signIn(t, s, "lchen", leePassword, phone)
	_, err = s.TypeCode(t.Context(), &again.Principal, typed, phone)
	if codeOf(err) != apierr.CodeValidation || detail(err, "used") != true || detail(err, "field") != "code" {
		t.Fatalf("a code used: %v", err)
	}
	if a := reload(t, gdb, lee.ID); a.FailedSignIns != 0 {
		t.Fatalf("a code used counted as wrong: %d", a.FailedSignIns)
	}
	c.advance(30 * time.Second)
	if _, err := s.TypeCode(t.Context(), &again.Principal, twostep.Code(key, c.now()), phone); err != nil {
		t.Fatalf("the next step's code: %v", err)
	}
}

// Text that cannot be a code is said to be so and counts for nothing;
// every wrong code counts towards the account's lock, after the wrong
// passwords before it, and locks it as wrong passwords do. Then not even the
// right code lets the session in, until the lock ends.
func TestWrongCodesLockTheAccount(t *testing.T) {
	s, gdb, c, _, lee, _, key, _ := withTwoStep(t)
	for range failuresToLock - 3 {
		if _, err := s.SignIn(t.Context(), "lchen", "not it", laptop); codeOf(err) != apierr.CodeInvalidCredentials {
			t.Fatalf("a wrong password: %v", err)
		}
	}
	in := signIn(t, s, "lchen", leePassword, laptop)

	for _, slip := range []string{"", "12345", "1234567", "48291a", "482-913"} {
		_, err := s.TypeCode(t.Context(), &in.Principal, slip, laptop)
		if codeOf(err) != apierr.CodeValidation || detail(err, "field") != "code" {
			t.Fatalf("%q: %v", slip, err)
		}
	}
	wrong := wrongCodeFor(key, c.now())
	_, err := s.TypeCode(t.Context(), &in.Principal, wrong, laptop)
	if codeOf(err) != apierr.CodeTwoStepCodeWrong || detail(err, "tries") != failuresToLock ||
		detail(err, "minutes") != int(lockFor/time.Minute) {
		t.Fatalf("a wrong code: %v", err)
	}
	if a := reload(t, gdb, lee.ID); a.FailedSignIns != failuresToLock-2 {
		t.Fatalf("%d wrong in a row, want %d", a.FailedSignIns, failuresToLock-2)
	}
	_, _ = s.TypeCode(t.Context(), &in.Principal, wrong, laptop)
	_, err = s.TypeCode(t.Context(), &in.Principal, wrong, laptop)
	if codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("the wrong code that locks the account: %v", err)
	}
	if got := actionsNamed(t, gdb); !slices.Equal(got, []string{ActionLocked}) {
		t.Fatalf("the trail is %q", got)
	}

	// The session's copy of the account is as it was when it was read; the
	// lock is read afresh.
	in.Staff = reload(t, gdb, lee.ID)
	if _, err := s.TypeCode(t.Context(), &in.Principal, twostep.Code(key, c.now()), laptop); codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("the right code on a locked account: %v", err)
	}
	if _, err := s.UseBackupCode(t.Context(), &in.Principal, "7kq2-m9xd", laptop); codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("a backup code on a locked account: %v", err)
	}
	c.advance(lockFor)
	if _, err := s.TypeCode(t.Context(), &in.Principal, twostep.Code(key, c.now()), laptop); err != nil {
		t.Fatalf("the right code once the lock ended: %v", err)
	}
}

// A lock that came after the session's copy of the account was read, and a
// lock kept in memory while the database would not count, refuse the code
// as the account's own lock does.
func TestACodeIsHeldToEveryLock(t *testing.T) {
	s, gdb, c, _, lee, _, key, _ := withTwoStep(t)
	in := signIn(t, s, "lchen", leePassword, laptop)
	until := c.now().Add(lockFor)
	if err := gdb.Model(&models.Staff{}).Where("id = ?", lee.ID).Update("locked_until", until).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.TypeCode(t.Context(), &in.Principal, twostep.Code(key, c.now()), laptop); codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("the right code, locked meanwhile: %v", err)
	}
	if err := gdb.Model(&models.Staff{}).Where("id = ?", lee.ID).Update("locked_until", nil).Error; err != nil {
		t.Fatal(err)
	}

	for range failuresToLock {
		s.unknown.Fail("lchen", c.now(), s.lock())
	}
	if _, err := s.TypeCode(t.Context(), &in.Principal, twostep.Code(key, c.now()), laptop); codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("the right code, locked in memory: %v", err)
	}
}

// Codes, as passwords do, stop coming from a network that sent too many
// wrong ones.
func TestCodesFromANetworkThatSentTooMany(t *testing.T) {
	s, _, c, _, _, _, key, _ := withTwoStep(t)
	in := signIn(t, s, "lchen", leePassword, laptop)
	for range failuresPerAddress {
		s.countFrom(laptop)
	}
	if _, err := s.TypeCode(t.Context(), &in.Principal, twostep.Code(key, c.now()), laptop); codeOf(err) != apierr.CodeRateLimited {
		t.Fatalf("a code: %v", err)
	}
	if _, err := s.UseBackupCode(t.Context(), &in.Principal, "7kq2-m9xd", laptop); codeOf(err) != apierr.CodeRateLimited {
		t.Fatalf("a backup code: %v", err)
	}
}

// A backup code works once, in place of a code from the app, typed as the
// person likes it, and the sign-in records how many are left. One that is
// not theirs, or was used, counts towards the lock; text that cannot be one
// is said to be so, and counts for nothing.
func TestABackupCodeWorksOnce(t *testing.T) {
	s, gdb, _, _, lee, _, _, codes := withTwoStep(t)
	in := signIn(t, s, "lchen", leePassword, laptop)

	if _, err := s.UseBackupCode(t.Context(), &in.Principal, "not a code", laptop); codeOf(err) != apierr.CodeValidation {
		t.Fatalf("text that is no backup code: %v", err)
	}
	if _, err := s.UseBackupCode(t.Context(), &in.Principal, "7kq2-m9xd", laptop); codeOf(err) != apierr.CodeTwoStepCodeWrong {
		t.Fatalf("somebody else's backup code: %v", err)
	}
	if a := reload(t, gdb, lee.ID); a.FailedSignIns != 1 {
		t.Fatalf("%d wrong, want 1", a.FailedSignIns)
	}

	typed := " " + strings.ToUpper(strings.ReplaceAll(codes[3], "-", "")) + " "
	out, err := s.UseBackupCode(t.Context(), &in.Principal, typed, laptop)
	if err != nil || out.Needs() != "" || out.Staff.FailedSignIns != 0 {
		t.Fatalf("UseBackupCode = %+v, %v", out, err)
	}
	if n := codesLeft(t, gdb, lee.ID); n != 9 {
		t.Fatalf("%d backup codes left, want 9", n)
	}
	trail := actions(t, gdb)
	if d := details(t, trail[len(trail)-1]); trail[len(trail)-1].Action != ActionSignedIn || d["two_step"] != "backup_code" ||
		d["backup_codes_left"] != float64(9) {
		t.Fatalf("signed in with %s %v", trail[len(trail)-1].Action, d)
	}
	two, err := s.TwoStepOf(t.Context(), out)
	if err != nil || two.BackupCodesLeft != 9 || !two.SetUp {
		t.Fatalf("TwoStepOf = %+v, %v", two, err)
	}

	// Used, it is a wrong code.
	again := signIn(t, s, "lchen", leePassword, phone)
	if _, err := s.UseBackupCode(t.Context(), &again.Principal, codes[3], phone); codeOf(err) != apierr.CodeTwoStepCodeWrong {
		t.Fatalf("a backup code used: %v", err)
	}
	if _, err := s.UseBackupCode(t.Context(), out, codes[4], phone); codeOf(err) != apierr.CodeConflict {
		t.Fatalf("a backup code for a session let in: %v", err)
	}
}

// What another request changed between reading the session and letting it
// in is heeded: the step taken meanwhile, a key set up afresh, the session
// ended, or let in already.
func TestWhatChangedMeanwhile(t *testing.T) {
	tests := []struct {
		name   string
		change func(t *testing.T, s *Service, gdb *gorm.DB, in *SignedIn)
		backup bool
		want   apierr.Code
	}{
		{"the step taken meanwhile", func(t *testing.T, s *Service, gdb *gorm.DB, in *SignedIn) {
			step := s.now().Unix()/30 + 1
			if err := gdb.Model(&models.Staff{}).Where("id = ?", in.Staff.ID).Update("two_step_last_step", step).Error; err != nil {
				t.Fatal(err)
			}
		}, false, apierr.CodeValidation},
		{"a key set up afresh", func(t *testing.T, s *Service, gdb *gorm.DB, in *SignedIn) {
			setUpTwoStep(t, s, gdb, &in.Staff)
		}, false, apierr.CodeUnauthorized},
		{"a key set up afresh, for a backup code", func(t *testing.T, s *Service, gdb *gorm.DB, in *SignedIn) {
			setUpTwoStep(t, s, gdb, &in.Staff)
		}, true, apierr.CodeUnauthorized},
		{"the session ended", func(t *testing.T, s *Service, gdb *gorm.DB, in *SignedIn) {
			if err := gdb.Where("id = ?", in.Session.ID).Delete(&models.StaffSession{}).Error; err != nil {
				t.Fatal(err)
			}
		}, false, apierr.CodeUnauthorized},
		{"the session let in already", func(t *testing.T, s *Service, gdb *gorm.DB, in *SignedIn) {
			if err := gdb.Model(&models.StaffSession{}).Where("id = ?", in.Session.ID).Update("needs_two_step", false).Error; err != nil {
				t.Fatal(err)
			}
		}, false, apierr.CodeConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, gdb, c, _, lee, _, key, codes := withTwoStep(t)
			in := signIn(t, s, "lchen", leePassword, laptop)
			tt.change(t, s, gdb, in)
			before := footprint(t, gdb, lee.ID)
			var err error
			if tt.backup {
				_, err = s.UseBackupCode(t.Context(), &in.Principal, codes[0], laptop)
			} else {
				_, err = s.TypeCode(t.Context(), &in.Principal, twostep.Code(key, c.now()), laptop)
			}
			wantCode(t, err, tt.want)
			unchanged(t, gdb, lee.ID, before)
		})
	}
}

// A key that cannot be opened, as when SECRET_KEY has changed, is a fault
// of the server's, which an Admin's reset mends.
func TestAKeyThatCannotBeOpened(t *testing.T) {
	s, gdb, _, _, lee, _, _, _ := withTwoStep(t)
	if err := gdb.Model(&models.Staff{}).Where("id = ?", lee.ID).Update("two_step_secret", "sealed under another key").Error; err != nil {
		t.Fatal(err)
	}
	in := signIn(t, s, "lchen", leePassword, laptop)
	if _, err := s.TypeCode(t.Context(), &in.Principal, "482 913", laptop); err == nil || codeOf(err) != "" {
		t.Fatalf("TypeCode = %v, want a fault", err)
	}
}

// A wrong code the database will not count is counted in memory, as a wrong
// password is, and answered as any wrong code; the lock it puts on the
// account in memory holds as the account's own would.
func TestAWrongCodeTheDatabaseWillNotCount(t *testing.T) {
	s, gdb, c, _, _, _, key, _ := withTwoStep(t)
	in := signIn(t, s, "lchen", leePassword, laptop)
	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Update, Table: "staff"})
	wrong := wrongCodeFor(key, c.now())
	for range failuresToLock - 1 {
		if _, err := s.TypeCode(t.Context(), &in.Principal, wrong, laptop); codeOf(err) != apierr.CodeTwoStepCodeWrong {
			t.Fatalf("a wrong code: %v", err)
		}
	}
	if _, err := s.TypeCode(t.Context(), &in.Principal, wrong, laptop); codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("the wrong code that locks the account: %v", err)
	}
	if _, err := s.TypeCode(t.Context(), &in.Principal, twostep.Code(key, c.now()), laptop); codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("the right code: %v", err)
	}
}

// Somebody who has not set two-step sign-in up sets it up after the
// password, and after choosing their own in place of a temporary one: the
// key, the link the QR code holds, naming the business and the username,
// and ten backup codes. The code the app shows finishes it and lets the
// session in; a wrong one is a slip and counts for nothing. The set-up
// works in its own session only, for an hour.
func TestSettingTwoStepUpAtSignIn(t *testing.T) {
	s, gdb, c, p, _, sam, _, _ := withTwoStep(t)
	p.mu.Lock()
	p.v.General.BusinessName = "Harbor & Pine"
	p.mu.Unlock()
	setTemporary(t, gdb, c, sam, "fern-kettle-41-moss")

	in := signIn(t, s, "sortiz", "fern-kettle-41-moss", laptop)
	if in.Needs() != NeedsSetUp || !in.Staff.MustChoosePassword() {
		t.Fatalf("the password opened a session needing %q", in.Needs())
	}
	if _, err := s.TypeCode(t.Context(), &in.Principal, "482913", laptop); codeOf(err) != apierr.CodeConflict {
		t.Fatalf("a code before it is set up: %v", err)
	}
	if _, err := s.NewBackupCodes(t.Context(), &in.Principal); codeOf(err) != apierr.CodeConflict {
		t.Fatalf("backup codes before it is set up: %v", err)
	}

	begun, err := s.BeginTwoStep(&in.Principal)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(begun.Link, "otpauth://totp/Harbor%20%26%20Pine:sortiz?secret=") ||
		!strings.HasPrefix(begun.QR, "<svg") || len(begun.BackupCodes) != 10 || begun.SetUp == "" ||
		strings.Contains(begun.SetUp, begun.BackupCodes[0]) {
		t.Fatalf("BeginTwoStep = %+v", begun)
	}
	key := keyOf(t, begun)

	// Another session of the account cannot finish it, nor can a set-up
	// tampered with.
	other := signIn(t, s, "sortiz", samPasswordAfter(t, s, gdb, in), phone)
	if _, err := s.FinishTwoStep(t.Context(), &other.Principal, begun.SetUp, twostep.Code(key, c.now())); codeOf(err) != apierr.CodeConflict ||
		detail(err, "field") != "set_up" {
		t.Fatalf("finished in another session: %v", err)
	}
	if _, err := s.FinishTwoStep(t.Context(), &in.Principal, begun.SetUp+"x", twostep.Code(key, c.now())); codeOf(err) != apierr.CodeConflict {
		t.Fatalf("finished with a set-up tampered with: %v", err)
	}

	// Slips and wrong codes count for nothing.
	if _, err := s.FinishTwoStep(t.Context(), &in.Principal, begun.SetUp, "12"); codeOf(err) != apierr.CodeValidation {
		t.Fatalf("a slip: %v", err)
	}
	_, err = s.FinishTwoStep(t.Context(), &in.Principal, begun.SetUp, wrongCodeFor(key, c.now()))
	if codeOf(err) != apierr.CodeValidation || detail(err, "field") != "code" {
		t.Fatalf("a wrong code: %v", err)
	}
	if a := reload(t, gdb, sam.ID); a.FailedSignIns != 0 || a.HasTwoStep() {
		t.Fatalf("after the slips: %d wrong, set up %v", a.FailedSignIns, a.HasTwoStep())
	}

	c.advance(2 * time.Minute)
	out, err := s.FinishTwoStep(t.Context(), &in.Principal, begun.SetUp, twostep.Code(key, c.now()))
	if err != nil || out.Needs() != "" || !out.Staff.HasTwoStep() || out.Staff.LastSignInAt == nil {
		t.Fatalf("FinishTwoStep = %+v, %v", out, err)
	}
	a := reload(t, gdb, sam.ID)
	if !a.HasTwoStep() || a.TwoStepSetAt == nil || !a.TwoStepSetAt.Equal(c.now()) || a.TwoStepLastStep != c.now().Unix()/30 {
		t.Fatalf("set up as %+v", a)
	}
	if n := codesLeft(t, gdb, sam.ID); n != 10 {
		t.Fatalf("%d backup codes, want 10", n)
	}
	trail := actions(t, gdb)
	names := actionsNamed(t, gdb)
	if !slices.Equal(names[len(names)-2:], []string{ActionTwoStepSetUp, ActionSignedIn}) {
		t.Fatalf("the trail is %q", names)
	}
	if d := details(t, trail[len(trail)-2]); d["new_phone"] != nil {
		t.Fatalf("set up with %v", d)
	}
	if d := details(t, trail[len(trail)-1]); d["two_step"] != NeedsSetUp {
		t.Fatalf("signed in with %v", d)
	}

	// The code the set-up was finished with was taken: the next sign-in
	// needs the next one.
	again := signIn(t, s, "sortiz", samPasswordAfter(t, s, gdb, in), laptop)
	if again.Needs() != NeedsCode {
		t.Fatalf("the next sign-in needs %q", again.Needs())
	}
	if _, err := s.TypeCode(t.Context(), &again.Principal, twostep.Code(key, c.now()), laptop); codeOf(err) != apierr.CodeValidation {
		t.Fatalf("the code the set-up took: %v", err)
	}
	if _, err := s.UseBackupCode(t.Context(), &again.Principal, begun.BackupCodes[9], laptop); err != nil {
		t.Fatalf("one of the new backup codes: %v", err)
	}

	// A set-up an hour old has ended.
	late, err := s.BeginTwoStep(&in.Principal)
	if err != nil {
		t.Fatal(err)
	}
	c.advance(setUpLasts)
	if _, err := s.FinishTwoStep(t.Context(), &in.Principal, late.SetUp, twostep.Code(keyOf(t, late), c.now())); codeOf(err) != apierr.CodeConflict {
		t.Fatalf("a set-up an hour old: %v", err)
	}
}

// A set-up at sign-in finishes only while the account has none: once one
// is set up meanwhile, in another session, the password's session types
// that phone's code, and the set-up changes nothing.
func TestASetUpAtSignInAfterOneMeanwhile(t *testing.T) {
	s, gdb, c, _, _, sam, _, _ := withTwoStep(t)
	in := signIn(t, s, "sortiz", samPassword, laptop)
	if in.Needs() != NeedsSetUp {
		t.Fatalf("the password opened a session needing %q", in.Needs())
	}
	begun, err := s.BeginTwoStep(&in.Principal)
	if err != nil {
		t.Fatal(err)
	}
	setUpTwoStep(t, s, gdb, sam)
	// What footprint leaves out: the key and the backup codes.
	phone := func() string {
		var codes []models.BackupCode
		if err := gdb.Where("staff_id = ?", sam.ID).Order("id").Find(&codes).Error; err != nil {
			t.Fatal(err)
		}
		out := *reload(t, gdb, sam.ID).TwoStepSecret
		for _, code := range codes {
			out += " " + code.Hash
		}
		return out
	}
	before, keys := footprint(t, gdb, sam.ID), phone()
	_, err = s.FinishTwoStep(t.Context(), &in.Principal, begun.SetUp, twostep.Code(keyOf(t, begun), c.now()))
	wantCode(t, err, apierr.CodeUnauthorized)
	unchanged(t, gdb, sam.ID, before)
	if phone() != keys {
		t.Fatal("the set-up took the place of the phone set up meanwhile")
	}
}

// keyOf is the key a set-up begun gives the app, read back from its link.
func keyOf(t *testing.T, begun *NewTwoStep) []byte {
	t.Helper()
	_, rest, _ := strings.Cut(begun.Link, "?secret=")
	plain, _, _ := strings.Cut(rest, "&")
	if got := strings.ReplaceAll(begun.Key, " ", ""); got != plain {
		t.Fatalf("the key %q is not the link's %q", begun.Key, plain)
	}
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(plain)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// samPasswordAfter is Sam's password once the session in has chosen it in
// place of the temporary one, which it does the first time it is asked.
func samPasswordAfter(t *testing.T, s *Service, gdb *gorm.DB, in *SignedIn) string {
	t.Helper()
	if a := reload(t, gdb, in.Staff.ID); a.MustChoosePassword() {
		if _, err := s.ChoosePassword(t.Context(), &in.Principal, samPassword); err != nil {
			t.Fatalf("choose a first password: %v", err)
		}
	}
	return samPassword
}

// Setting two-step sign-in up on a new phone, in a session let in, keeps
// the session as it is and records no sign-in; the old phone's codes and
// backup codes stop working, and the new ones work.
func TestSettingTwoStepUpOnANewPhone(t *testing.T) {
	s, gdb, c, _, lee, _, old, oldCodes := withTwoStep(t)
	in := signIn(t, s, "lchen", leePassword, laptop)
	p, err := s.TypeCode(t.Context(), &in.Principal, twostep.Code(old, c.now()), laptop)
	if err != nil {
		t.Fatal(err)
	}
	c.advance(time.Minute)
	begun, err := s.BeginTwoStep(p)
	if err != nil {
		t.Fatal(err)
	}
	key := keyOf(t, begun)
	out, err := s.FinishTwoStep(t.Context(), p, begun.SetUp, twostep.Code(key, c.now()))
	if err != nil || out.Needs() != "" || out.Session.ID != p.Session.ID {
		t.Fatalf("FinishTwoStep = %+v, %v", out, err)
	}
	trail := actions(t, gdb)
	if got := actionsNamed(t, gdb); !slices.Equal(got, []string{ActionSignedIn, ActionTwoStepSetUp}) {
		t.Fatalf("the trail is %q", got)
	}
	if d := details(t, trail[1]); d["new_phone"] != true {
		t.Fatalf("set up with %v", d)
	}

	c.advance(30 * time.Second)
	again := signIn(t, s, "lchen", leePassword, phone)
	if _, err := s.TypeCode(t.Context(), &again.Principal, twostep.Code(old, c.now()), phone); codeOf(err) != apierr.CodeTwoStepCodeWrong {
		t.Fatalf("the old phone's code: %v", err)
	}
	if _, err := s.UseBackupCode(t.Context(), &again.Principal, oldCodes[0], phone); codeOf(err) != apierr.CodeTwoStepCodeWrong {
		t.Fatalf("an old backup code: %v", err)
	}
	if _, err := s.TypeCode(t.Context(), &again.Principal, twostep.Code(key, c.now()), phone); err != nil {
		t.Fatalf("the new phone's code: %v", err)
	}
	if a := reload(t, gdb, lee.ID); a.FailedSignIns != 0 {
		t.Fatalf("%d wrong after the right code", a.FailedSignIns)
	}
}

// New backup codes end the ones before, used or not, and are recorded.
func TestNewBackupCodes(t *testing.T) {
	s, gdb, c, p, lee, _, key, codes := withTwoStep(t)
	in := signIn(t, s, "lchen", leePassword, laptop)
	if _, err := s.UseBackupCode(t.Context(), &in.Principal, codes[0], laptop); err != nil {
		t.Fatal(err)
	}
	fresh, err := s.NewBackupCodes(t.Context(), &in.Principal)
	if err != nil || len(fresh) != 10 || slices.Contains(fresh, codes[1]) {
		t.Fatalf("NewBackupCodes = %q, %v", fresh, err)
	}
	if n := codesLeft(t, gdb, lee.ID); n != 10 {
		t.Fatalf("%d backup codes left, want 10", n)
	}
	var all int64
	gdb.Model(&models.BackupCode{}).Where("staff_id = ?", lee.ID).Count(&all)
	if all != 10 {
		t.Fatalf("%d backup codes kept, want the 10 new ones", all)
	}
	if got := actionsNamed(t, gdb); !slices.Equal(got, []string{ActionSignedIn, ActionBackupCodesMade}) {
		t.Fatalf("the trail is %q", got)
	}
	again := signIn(t, s, "lchen", leePassword, phone)
	if _, err := s.UseBackupCode(t.Context(), &again.Principal, codes[1], phone); codeOf(err) != apierr.CodeTwoStepCodeWrong {
		t.Fatalf("a backup code before the new ones: %v", err)
	}
	if _, err := s.UseBackupCode(t.Context(), &again.Principal, fresh[1], phone); err != nil {
		t.Fatalf("a new backup code: %v", err)
	}

	// Reset meanwhile, there is nothing to make codes for.
	if err := gdb.Model(&models.Staff{}).Where("id = ?", lee.ID).Update("two_step_secret", nil).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.NewBackupCodes(t.Context(), &in.Principal); codeOf(err) != apierr.CodeConflict {
		t.Fatalf("backup codes once reset: %v", err)
	}

	// While two-step sign-in is off, there is no setting it up, and no
	// backup codes to make.
	p.set(func(si *settings.SignIn) { si.TwoStep = false })
	if _, err := s.NewBackupCodes(t.Context(), &in.Principal); codeOf(err) != apierr.CodeConflict {
		t.Fatalf("backup codes while it is off: %v", err)
	}
	if _, err := s.BeginTwoStep(&in.Principal); codeOf(err) != apierr.CodeConflict {
		t.Fatalf("a set-up while it is off: %v", err)
	}
	if _, err := s.FinishTwoStep(t.Context(), &in.Principal, "", twostep.Code(key, c.now())); codeOf(err) != apierr.CodeConflict {
		t.Fatalf("a set-up finished while it is off: %v", err)
	}
}

// Turning two-step sign-in off ends a session that waited for a code,
// which was never let in, and asks nobody for one; turning it on again asks
// for one again, with the key and backup codes each person had, while a
// session let in when it was off goes on.
func TestTurningTwoStepOff(t *testing.T) {
	s, gdb, c, p, lee, _, key, _ := withTwoStep(t)
	waiting := signIn(t, s, "lchen", leePassword, laptop)
	p.set(func(si *settings.SignIn) { si.TwoStep = false })
	if got, err := s.Authenticate(t.Context(), waiting.Token); codeOf(err) != apierr.CodeUnauthorized {
		t.Fatalf("Authenticate while it is off = %+v, %v", got, err)
	}
	if n := len(sessionsOf(t, gdb, lee.ID)); n != 0 {
		t.Fatalf("%d sessions left once the one waiting ended", n)
	}
	in := signIn(t, s, "lchen", leePassword, laptop)
	if in.Needs() != "" || in.Staff.LastSignInAt == nil {
		t.Fatalf("a sign-in while it is off needs %q", in.Needs())
	}
	p.set(twoStepOn)
	if got, err := s.Authenticate(t.Context(), in.Token); err != nil || got.Needs() != "" {
		t.Fatalf("Authenticate once it is on again = %+v, %v", got, err)
	}
	again := signIn(t, s, "lchen", leePassword, laptop)
	if again.Needs() != NeedsCode {
		t.Fatalf("a sign-in once it is on again needs %q", again.Needs())
	}
	if _, err := s.TypeCode(t.Context(), &again.Principal, twostep.Code(key, c.now()), laptop); err != nil {
		t.Fatalf("the code once it is on again: %v", err)
	}
}

// Two-step sign-in as the pages say it: off, or on since when and by whom,
// and set up or not, with the backup codes left.
func TestTwoStepOf(t *testing.T) {
	s, gdb, c, p, _, sam, _, _ := withTwoStep(t)
	in := signIn(t, s, "lchen", leePassword, laptop)
	since := c.now().Add(-14 * 24 * time.Hour)
	p.stamp(twoStepSetting, settings.Stamp{At: since, By: "Alex Rivera"})

	two, err := s.TwoStepOf(t.Context(), &in.Principal)
	if err != nil || !two.On || !two.Since.Equal(since) || two.By != "Alex Rivera" || !two.SetUp || two.BackupCodesLeft != 10 {
		t.Fatalf("TwoStepOf = %+v, %v", two, err)
	}
	notYet := &Principal{Staff: reload(t, gdb, sam.ID)}
	if two, err := s.TwoStepOf(t.Context(), notYet); err != nil || two.SetUp || two.BackupCodesLeft != 0 || !two.On {
		t.Fatalf("TwoStepOf somebody not set up = %+v, %v", two, err)
	}
	p.set(func(si *settings.SignIn) { si.TwoStep = false })
	if two, err := s.TwoStepOf(t.Context(), &in.Principal); err != nil || two.On || !two.Since.IsZero() || two.By != "" {
		t.Fatalf("TwoStepOf while it is off = %+v, %v", two, err)
	}

	// A service given no settings has them as first start leaves them:
	// off, and changed by nobody.
	if two, err := newService(gdb, c).TwoStepOf(t.Context(), notYet); err != nil || two.On || two.By != "" {
		t.Fatalf("TwoStepOf as first start leaves it = %+v, %v", two, err)
	}

	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: "backup_codes"})
	if _, err := s.TwoStepOf(t.Context(), &in.Principal); err == nil {
		t.Fatal("TwoStepOf counted backup codes it could not read")
	}
}

// An Admin resets somebody else's two-step sign-in, for a lost phone: their
// key and backup codes go, they are signed out everywhere, and the trail
// says so. Their next sign-in sets it up afresh. Nobody resets their own,
// and resetting it for somebody who never set it up changes nothing.
func TestResettingTwoStep(t *testing.T) {
	s, gdb, c, _, lee, sam, key, _ := withTwoStep(t)
	for _, client := range []Client{laptop, phone} {
		in := signIn(t, s, "lchen", leePassword, client)
		if _, err := s.TypeCode(t.Context(), &in.Principal, twostep.Code(key, c.now()), client); err != nil {
			t.Fatal(err)
		}
		c.advance(30 * time.Second)
	}
	setUpTwoStep(t, s, gdb, sam)
	admin := &Principal{Staff: reload(t, gdb, sam.ID)}

	if _, err := s.ResetTwoStep(t.Context(), admin, sam.ID); codeOf(err) != apierr.CodeForbidden {
		t.Fatalf("resetting their own: %v", err)
	}
	out, err := s.ResetTwoStep(t.Context(), admin, lee.ID)
	if err != nil || !out.Reset || out.SignedOut != 2 || out.Staff.HasTwoStep() || out.Staff.ID != lee.ID {
		t.Fatalf("ResetTwoStep = %+v, %v", out, err)
	}
	a := reload(t, gdb, lee.ID)
	if a.HasTwoStep() || a.TwoStepSetAt != nil || a.TwoStepLastStep != 0 || codesLeft(t, gdb, lee.ID) != 0 ||
		len(sessionsOf(t, gdb, lee.ID)) != 0 {
		t.Fatalf("after the reset: %+v, %d backup codes, %d sessions", a, codesLeft(t, gdb, lee.ID), len(sessionsOf(t, gdb, lee.ID)))
	}
	trail := actions(t, gdb)
	last := trail[len(trail)-1]
	if d := details(t, last); last.Action != ActionTwoStepReset || last.ActorName != "Sam Ortiz" ||
		d["staff_id"] != float64(lee.ID) || d["name"] != "Lee Chen" || d["signed_out"] != float64(2) {
		t.Fatalf("recorded %s by %s: %v", last.Action, last.ActorName, d)
	}
	if in := signIn(t, s, "lchen", leePassword, laptop); in.Needs() != NeedsSetUp {
		t.Fatalf("the next sign-in needs %q", in.Needs())
	}

	entries := len(trail)
	again, err := s.ResetTwoStep(t.Context(), admin, lee.ID)
	if err != nil || again.Reset || len(actions(t, gdb)) != entries {
		t.Fatalf("resetting it again = %+v, %v", again, err)
	}
	if _, err := s.ResetTwoStep(t.Context(), admin, 9999); codeOf(err) != apierr.CodeNotFound {
		t.Fatalf("resetting nobody's: %v", err)
	}
}

// The command line resets it as an Admin would, recording that it was done
// on the server.
func TestTwoStepFromServer(t *testing.T) {
	s, gdb, _, _, lee, _, _, _ := withTwoStep(t)
	out, err := s.TwoStepFromServer(t.Context(), " LChen ")
	if err != nil || !out.Reset || out.Staff.ID != lee.ID {
		t.Fatalf("TwoStepFromServer = %+v, %v", out, err)
	}
	trail := actions(t, gdb)
	last := trail[len(trail)-1]
	if d := details(t, last); last.ActorKind != audit.System.Kind || d["via"] != viaCommandLine || d["signed_out"] != float64(0) {
		t.Fatalf("recorded by %s: %v", last.ActorKind, d)
	}
	if _, err := s.TwoStepFromServer(t.Context(), "nobody"); codeOf(err) != apierr.CodeNotFound {
		t.Fatalf("nobody: %v", err)
	}
	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: "staff"})
	if _, err := s.TwoStepFromServer(t.Context(), "lchen"); err == nil || codeOf(err) != "" {
		t.Fatalf("an account that cannot be read: %v", err)
	}
}

// Set up: N of M counts the staff who can sign in: every account turned on,
// but a directory account while the directory is off, or whose groups give
// it no role.
func TestTwoStepCount(t *testing.T) {
	s, gdb, c, p, _, _, _, _ := withTwoStep(t)
	off := addStaff(t, gdb, c, "pmoss", "Pat Moss", models.RoleStaff, "a password of pat's")
	setUpTwoStep(t, s, gdb, off)
	if err := gdb.Model(&models.Staff{}).Where("id = ?", off.ID).Update("disabled", true).Error; err != nil {
		t.Fatal(err)
	}
	for i, role := range []string{models.RoleAdmin, ""} {
		subject := fmt.Sprintf("%064d", i)
		dir := &models.Staff{
			Username: fmt.Sprintf("dir%d", i), Name: "From the directory", Email: fmt.Sprintf("dir%d@example.net", i),
			Role: role, Source: models.SourceDirectory, Subject: &subject, CreatedAt: c.now(), UpdatedAt: c.now(),
		}
		if err := gdb.Create(dir).Error; err != nil {
			t.Fatal(err)
		}
		setUpTwoStep(t, s, gdb, dir)
	}

	if set, of, err := s.TwoStepCount(t.Context()); err != nil || set != 1 || of != 2 {
		t.Fatalf("with the directory off: %d of %d, %v", set, of, err)
	}
	p.set(func(si *settings.SignIn) { si.Directory = true })
	if set, of, err := s.TwoStepCount(t.Context()); err != nil || set != 2 || of != 3 {
		t.Fatalf("with the directory on: %d of %d, %v", set, of, err)
	}
	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: "staff"})
	if _, _, err := s.TwoStepCount(t.Context()); err == nil {
		t.Fatal("counted a team it could not read")
	}
}

// A directory account takes the second step as a local one does: the
// directory's password opens a session that waits, and the sign-in the code
// lets in says it came through the directory.
func TestTheDirectorysPasswordIsFollowedByTheCode(t *testing.T) {
	server := company(t, []dirPerson{farah}, []dirPerson{farah}, nil)
	s, gdb, c, p := withDirectory(t, server)
	p.set(twoStepOn)

	in := signIn(t, s, "farah", farahPW, laptop)
	if in.Needs() != NeedsSetUp || in.Session.Via != models.SourceDirectory || in.Staff.LastSignInAt != nil {
		t.Fatalf("the directory's password opened a session needing %q, via %q", in.Needs(), in.Session.Via)
	}
	if got := actionsNamed(t, gdb); !slices.Equal(got, []string{ActionJoined}) {
		t.Fatalf("the trail is %q", got)
	}
	begun, err := s.BeginTwoStep(&in.Principal)
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.FinishTwoStep(t.Context(), &in.Principal, begun.SetUp, twostep.Code(keyOf(t, begun), c.now()))
	if err != nil || out.Needs() != "" {
		t.Fatalf("FinishTwoStep = %+v, %v", out, err)
	}
	trail := actions(t, gdb)
	if d := details(t, trail[len(trail)-1]); trail[len(trail)-1].Action != ActionSignedIn || d["via"] != models.SourceDirectory ||
		d["two_step"] != NeedsSetUp {
		t.Fatalf("signed in with %v", d)
	}

	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Create, Table: "staff_sessions"})
	if _, err := s.SignIn(t.Context(), "farah", farahPW, laptop); err == nil || codeOf(err) != "" {
		t.Fatalf("a session that could not be started: %v", err)
	}
}

// A temporary password signs in once: the code that follows it lets in a
// session that must choose a password, and the sign-in says it was made
// with a temporary password.
func TestTheCodeAfterATemporaryPassword(t *testing.T) {
	s, gdb, c, _, lee, _, key, _ := withTwoStep(t)
	setTemporary(t, gdb, c, lee, "fern-kettle-41-moss")
	in := signIn(t, s, "lchen", "fern-kettle-41-moss", laptop)
	out, err := s.TypeCode(t.Context(), &in.Principal, twostep.Code(key, c.now()), laptop)
	if err != nil || !out.Staff.MustChoosePassword() {
		t.Fatalf("TypeCode = %+v, %v", out, err)
	}
	trail := actions(t, gdb)
	if d := details(t, trail[len(trail)-1]); d["temporary"] != true {
		t.Fatalf("signed in with %v", d)
	}
}

// keys that fail to seal, as a broken source of randomness would make them.
type failingKeys struct {
	Keys
	setUp, key bool
}

func (k failingKeys) SealSetUp(plain []byte, staff, session uint64) (string, error) {
	if k.setUp {
		return "", errors.New("no randomness")
	}
	return k.Keys.SealSetUp(plain, staff, session)
}

func (k failingKeys) SealTwoStep(key []byte, staff uint64) (string, error) {
	if k.key {
		return "", errors.New("no randomness")
	}
	return k.Keys.SealTwoStep(key, staff)
}

// Each step of the second step that fails leaves the account as it was,
// and says nothing went in that did not.
func TestTheSecondStepWhenTheDatabaseFails(t *testing.T) {
	type scene struct {
		s     *Service
		gdb   *gorm.DB
		c     *clock
		in    *SignedIn
		full  *Principal
		key   []byte
		codes []string
		sam   *SignedIn
	}
	typeCode := func(sc *scene) error {
		_, err := sc.s.TypeCode(t.Context(), &sc.in.Principal, twostep.Code(sc.key, sc.c.now()), laptop)
		return err
	}
	useBackup := func(sc *scene) error {
		_, err := sc.s.UseBackupCode(t.Context(), &sc.in.Principal, sc.codes[0], laptop)
		return err
	}
	newPhone := func(sc *scene) error {
		begun, err := sc.s.BeginTwoStep(sc.full)
		if err != nil {
			return err
		}
		_, err = sc.s.FinishTwoStep(t.Context(), sc.full, begun.SetUp, twostep.Code(keyOf(t, begun), sc.c.now()))
		return err
	}
	atSignIn := func(sc *scene) error {
		begun, err := sc.s.BeginTwoStep(&sc.sam.Principal)
		if err != nil {
			return err
		}
		_, err = sc.s.FinishTwoStep(t.Context(), &sc.sam.Principal, begun.SetUp, twostep.Code(keyOf(t, begun), sc.c.now()))
		return err
	}
	newCodes := func(sc *scene) error {
		_, err := sc.s.NewBackupCodes(t.Context(), sc.full)
		return err
	}
	reset := func(sc *scene) error {
		_, err := sc.s.ResetTwoStep(t.Context(), &sc.sam.Principal, sc.in.Staff.ID)
		return err
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		call  func(*scene) error
	}{
		{"keeping the code's step", testsupport.Fault{Op: testsupport.Update, Table: "staff"}, typeCode},
		{"noting the sign-in", testsupport.Fault{Op: testsupport.Update, Table: "staff", After: 1}, typeCode},
		{"reading the account", testsupport.Fault{Op: testsupport.Query, Table: "staff"}, typeCode},
		{"reading the session", testsupport.Fault{Op: testsupport.Query, Table: "staff_sessions"}, typeCode},
		{"letting the session in", testsupport.Fault{Op: testsupport.Update, Table: "staff_sessions"}, typeCode},
		{"recording the sign-in", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, typeCode},
		{"reading the backup codes", testsupport.Fault{Op: testsupport.Query, Table: "backup_codes"}, useBackup},
		{"using the backup code", testsupport.Fault{Op: testsupport.Update, Table: "backup_codes"}, useBackup},
		{"ending the old backup codes", testsupport.Fault{Op: testsupport.Delete, Table: "backup_codes"}, newPhone},
		{"keeping the new backup codes", testsupport.Fault{Op: testsupport.Create, Table: "backup_codes"}, newPhone},
		{"keeping the new key", testsupport.Fault{Op: testsupport.Update, Table: "staff"}, newPhone},
		{"recording the new phone", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, newPhone},
		{"reading the account for the new phone", testsupport.Fault{Op: testsupport.Query, Table: "staff"}, newPhone},
		{"keeping the key at sign-in", testsupport.Fault{Op: testsupport.Update, Table: "staff"}, atSignIn},
		{"reading the account for new codes", testsupport.Fault{Op: testsupport.Query, Table: "staff"}, newCodes},
		{"keeping the new codes", testsupport.Fault{Op: testsupport.Create, Table: "backup_codes"}, newCodes},
		{"recording the new codes", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, newCodes},
		{"ending the sessions", testsupport.Fault{Op: testsupport.Delete, Table: "staff_sessions"}, reset},
		{"ending the backup codes", testsupport.Fault{Op: testsupport.Delete, Table: "backup_codes"}, reset},
		{"reading the account to reset", testsupport.Fault{Op: testsupport.Query, Table: "staff"}, reset},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, gdb, c, _, lee, sam, key, codes := withTwoStep(t)
			sc := &scene{s: s, gdb: gdb, c: c, key: key, codes: codes}
			sc.in = signIn(t, s, "lchen", leePassword, laptop)
			full := signIn(t, s, "lchen", leePassword, phone)
			p, err := s.TypeCode(t.Context(), &full.Principal, twostep.Code(key, c.now()), phone)
			if err != nil {
				t.Fatal(err)
			}
			sc.full = p
			c.advance(30 * time.Second)
			sc.sam = signIn(t, s, "sortiz", samPassword, laptop)
			before, beforeSam := footprint(t, gdb, lee.ID), footprint(t, gdb, sam.ID)
			setAt, left := reload(t, gdb, lee.ID).TwoStepSetAt, codesLeft(t, gdb, lee.ID)

			err = whileFailing(t, gdb, tt.fault, func() error { return tt.call(sc) })
			if err == nil || codeOf(err) != "" {
				t.Fatalf("err = %v, want a fault of the database", err)
			}
			unchanged(t, gdb, lee.ID, before)
			unchanged(t, gdb, sam.ID, beforeSam)
			if a := reload(t, gdb, lee.ID); !sameTimes(a.TwoStepSetAt, setAt) || codesLeft(t, gdb, lee.ID) != left {
				t.Fatalf("set up %v with %d codes, was %v with %d", a.TwoStepSetAt, codesLeft(t, gdb, lee.ID), setAt, left)
			}
		})
	}

	t.Run("sealing", func(t *testing.T) {
		for _, keys := range []failingKeys{{setUp: true}, {key: true}} {
			s, gdb, c, _, lee, _, key, _ := withTwoStep(t)
			keys.Keys = s.keys
			in := signIn(t, s, "lchen", leePassword, laptop)
			p, err := s.TypeCode(t.Context(), &in.Principal, twostep.Code(key, c.now()), laptop)
			if err != nil {
				t.Fatal(err)
			}
			begun, err := s.BeginTwoStep(p)
			if err != nil {
				t.Fatal(err)
			}
			s.keys = keys
			before := footprint(t, gdb, lee.ID)
			if keys.setUp {
				_, err = s.BeginTwoStep(p)
			} else {
				_, err = s.FinishTwoStep(t.Context(), p, begun.SetUp, twostep.Code(keyOf(t, begun), c.now()))
			}
			if err == nil || codeOf(err) != "" {
				t.Fatalf("%+v: err = %v, want a fault", keys, err)
			}
			unchanged(t, gdb, lee.ID, before)
		}
	})
}

// sameTimes reports whether two times that may be missing are the same.
func sameTimes(a, b *time.Time) bool {
	return (a == nil) == (b == nil) && (a == nil || a.Equal(*b))
}
