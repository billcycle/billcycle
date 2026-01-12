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
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/argon2"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/staff/password"
	"github.com/billcycle/billcycle/utils"
)

func TestSignIn(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)

	in := signIn(t, s, "  LChen ", leePassword, laptop)
	if in.Staff.ID != lee.ID || in.Token == "" || in.Session.TokenHash != utils.HashToken(in.Token) {
		t.Fatalf("signed in as %+v with token %q", in.Staff, in.Token)
	}
	now := c.now()
	rows := sessionsOf(t, gdb, lee.ID)
	if len(rows) != 1 {
		t.Fatalf("%d sessions", len(rows))
	}
	got := rows[0]
	if got.TokenHash != utils.HashToken(in.Token) || strings.Contains(got.TokenHash, in.Token) ||
		!got.CreatedAt.Equal(now) || !got.LastSeenAt.Equal(now) || !got.RecentAuthAt.Equal(now) ||
		!got.ExpiresAt.Equal(now.Add(SessionMaxAge)) || got.IPAddress != laptop.IP || got.UserAgent != laptop.UserAgent {
		t.Fatalf("session row %+v", got)
	}
	if a := reload(t, gdb, lee.ID); a.LastSignInAt == nil || !a.LastSignInAt.Equal(now) {
		t.Fatalf("last sign-in = %v", a.LastSignInAt)
	}
	trail := actions(t, gdb)
	if len(trail) != 1 || trail[0].Action != ActionSignedIn || trail[0].ActorKind != models.ActorStaff ||
		*trail[0].ActorID != lee.ID || trail[0].ActorName != "Lee Chen" || len(details(t, trail[0])) != 0 {
		t.Fatalf("trail %+v", trail)
	}
}

func TestSignInRefusals(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)

	tests := []struct {
		name, username, plain string
		counted               bool
	}{
		{"a wrong password", "lchen", "quiet-ledger-maple-78", true},
		{"the right one in another case", "lchen", strings.ToUpper(leePassword), true},
		{"no password", "lchen", "", false},
		{"no username", "", leePassword, false},
		{"a password too long to be anybody's", "lchen", strings.Repeat("a", password.MaxLength+1), false},
		{"a username too long to be anybody's", strings.Repeat("l", maxUsername+1), leePassword, false},
	}
	want := 0
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.SignIn(t.Context(), tt.username, tt.plain, laptop)
			if codeOf(err) != apierr.CodeInvalidCredentials {
				t.Fatalf("SignIn = %v, want a wrong password", err)
			}
			if tt.counted {
				want++
			}
			if a := reload(t, gdb, lee.ID); a.FailedSignIns != want {
				t.Fatalf("%d wrong passwords counted, want %d", a.FailedSignIns, want)
			}
		})
	}
	if n := len(sessionsOf(t, gdb, lee.ID)); n != 0 {
		t.Fatalf("%d sessions after refusals", n)
	}
}

// Five wrong passwords in a row lock the account for fifteen minutes, during
// which even the right one is refused unchecked, as the sign-in page says.
func TestFiveWrongInARowLock(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)

	for i := range failuresToLock - 1 {
		if _, err := s.SignIn(t.Context(), "lchen", "wrong-but-long-enough", laptop); codeOf(err) != apierr.CodeInvalidCredentials {
			t.Fatalf("try %d: %v", i+1, err)
		}
		c.advance(time.Minute)
	}
	_, err := s.SignIn(t.Context(), "lchen", "wrong-but-long-enough", laptop)
	until := c.now().Add(lockFor)
	if codeOf(err) != apierr.CodeAccountLocked || !sameTime(detail(err, "until"), until) {
		t.Fatalf("the fifth wrong password = %v (until %v), want locked until %s", err, detail(err, "until"), until)
	}
	a := reload(t, gdb, lee.ID)
	if a.LockedUntil == nil || !a.LockedUntil.Equal(until) || a.FailedSignIns != 0 {
		t.Fatalf("row locked until %v with %d failures", a.LockedUntil, a.FailedSignIns)
	}
	trail := actions(t, gdb)
	if len(trail) != 1 || trail[0].Action != ActionLocked || trail[0].ActorKind != models.ActorSystem ||
		details(t, trail[0])["name"] != "Lee Chen" {
		t.Fatalf("trail %+v", trail)
	}

	c.advance(lockFor - time.Second)
	if _, err := s.SignIn(t.Context(), "lchen", leePassword, laptop); codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("the right password while locked = %v", err)
	}
	c.advance(time.Second)
	signIn(t, s, "lchen", leePassword, laptop)
	if a := reload(t, gdb, lee.ID); a.LockedUntil != nil || a.FailedSignIns != 0 || a.LastFailedSignInAt != nil {
		t.Fatalf("after signing in: locked until %v, %d failures, last at %v", a.LockedUntil, a.FailedSignIns, a.LastFailedSignInAt)
	}
}

// A wrong password is forgotten after fifteen quiet minutes, so a typo now
// and then never adds up to a lock; and a sign-in starts the count again.
func TestWrongPasswordsAreForgotten(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)

	wrong := func() error {
		_, err := s.SignIn(t.Context(), "lchen", "wrong-but-long-enough", laptop)
		return err
	}
	for range failuresToLock - 1 {
		_ = wrong()
	}
	c.advance(failuresForgotten)
	if err := wrong(); codeOf(err) != apierr.CodeInvalidCredentials {
		t.Fatalf("after a quiet spell = %v", err)
	}
	if a := reload(t, gdb, lee.ID); a.FailedSignIns != 1 {
		t.Fatalf("%d in a row, want 1", a.FailedSignIns)
	}
	for range failuresToLock - 2 {
		_ = wrong()
	}
	signIn(t, s, "lchen", leePassword, laptop)
	if err := wrong(); codeOf(err) != apierr.CodeInvalidCredentials {
		t.Fatalf("after a sign-in = %v", err)
	}
}

// A username nobody has is answered exactly as an account is, try for try,
// and locks at the same moment until the same time: nothing tells one from
// the other.
func TestAUsernameNobodyHasLocksTheSame(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)

	answers := func(username string) []string {
		var out []string
		for range failuresToLock + 2 {
			_, err := s.SignIn(t.Context(), username, "wrong-but-long-enough", laptop)
			out = append(out, fmt.Sprintf("%s %v %v", codeOf(err), detail(err, "until"), err))
			c.advance(2 * time.Minute)
		}
		return out
	}
	start := c.now()
	known := answers("lchen")
	c.set(start)
	unknown := answers("nobody")
	if strings.Join(known, "\n") != strings.Join(unknown, "\n") {
		t.Fatalf("answers differ:\nknown:\n%s\n\nunknown:\n%s", strings.Join(known, "\n"), strings.Join(unknown, "\n"))
	}
	if !strings.HasPrefix(known[failuresToLock-1], string(apierr.CodeAccountLocked)) {
		t.Fatalf("not locked at the fifth: %v", known)
	}
}

// Wrong passwords from one address stop being checked past a limit,
// whichever usernames they are for; other addresses carry on.
func TestOneAddressTryingMany(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)

	for i := range failuresPerAddress {
		_, err := s.SignIn(t.Context(), fmt.Sprintf("guess%d", i), "wrong-but-long-enough", laptop)
		if codeOf(err) != apierr.CodeInvalidCredentials {
			t.Fatalf("try %d = %v", i+1, err)
		}
	}
	if _, err := s.SignIn(t.Context(), "lchen", leePassword, laptop); codeOf(err) != apierr.CodeRateLimited {
		t.Fatalf("from the same address = %v, want refused", err)
	}
	signIn(t, s, "lchen", leePassword, phone)
	c.advance(failureWindow)
	signIn(t, s, "lchen", leePassword, laptop)
}

// Only somebody who typed an account's password learns it is turned off.
func TestATurnedOffAccount(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	if err := gdb.Model(lee).Update("disabled", true).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.SignIn(t.Context(), "lchen", "wrong-but-long-enough", laptop); codeOf(err) != apierr.CodeInvalidCredentials {
		t.Fatalf("a wrong password = %v", err)
	}
	if _, err := s.SignIn(t.Context(), "lchen", leePassword, laptop); codeOf(err) != apierr.CodeForbidden {
		t.Fatalf("the right password = %v, want turned off", err)
	}
	if n := len(sessionsOf(t, gdb, lee.ID)); n != 0 {
		t.Fatalf("%d sessions", n)
	}
}

func TestTemporaryPasswords(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	setAt := c.now()
	setTemporary(t, gdb, c, lee, "maple-orbit-73-lantern")

	// The password it replaced stops working at once.
	if _, err := s.SignIn(t.Context(), "lchen", leePassword, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
		t.Fatalf("the old password = %v", err)
	}
	c.advance(time.Hour)
	in := signIn(t, s, "lchen", "maple-orbit-73-lantern", laptop)
	if !in.Staff.MustChoosePassword() || in.Staff.TemporaryUsedAt == nil {
		t.Fatalf("signed in with a temporary password as %+v", in.Staff)
	}
	if a := reload(t, gdb, lee.ID); a.TemporaryUsedAt == nil || !a.TemporaryUsedAt.Equal(c.now()) {
		t.Fatalf("used at %v", a.TemporaryUsedAt)
	}
	trail := actions(t, gdb)
	if last := trail[len(trail)-1]; last.Action != ActionSignedIn || details(t, last)["temporary"] != true {
		t.Fatalf("trail ends %+v", last)
	}

	// It works once: the second time, the page says who set it and when.
	_, err := s.SignIn(t.Context(), "lchen", "maple-orbit-73-lantern", phone)
	if codeOf(err) != apierr.CodeTemporaryExpired || detail(err, "set_by") != "Alex Rivera" ||
		!sameTime(detail(err, "set_at"), setAt) || detail(err, "email") != "lchen@harborpine.example" {
		t.Fatalf("the second time = %v %v", err, detail(err, "set_at"))
	}
	if _, err := s.SignIn(t.Context(), "lchen", "wrong-but-long-enough", phone); codeOf(err) != apierr.CodeInvalidCredentials {
		t.Fatalf("a wrong password = %v", err)
	}
}

// Two sign-ins at once with one temporary password: it works once, so the
// one that comes second is refused, however close behind.
func TestATemporaryPasswordWorksOnceEvenAtOnce(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	setTemporary(t, gdb, c, lee, "maple-orbit-73-lantern")

	errs := make([]error, 2)
	var tries sync.WaitGroup
	for i := range errs {
		tries.Go(func() {
			_, errs[i] = s.SignIn(t.Context(), "lchen", "maple-orbit-73-lantern", []Client{laptop, phone}[i])
		})
	}
	tries.Wait()
	in, expired := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			in++
		case codeOf(err) == apierr.CodeTemporaryExpired:
			expired++
		default:
			t.Fatalf("SignIn = %v", err)
		}
	}
	if in != 1 || expired != 1 || len(sessionsOf(t, gdb, lee.ID)) != 1 {
		t.Fatalf("%d signed in and %d refused, with %d sessions", in, expired, len(sessionsOf(t, gdb, lee.ID)))
	}
}

func TestATemporaryPasswordExpires(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	setTemporary(t, gdb, c, lee, "maple-orbit-73-lantern")

	c.advance(TemporaryLifetime)
	if _, err := s.SignIn(t.Context(), "lchen", "maple-orbit-73-lantern", laptop); codeOf(err) != apierr.CodeTemporaryExpired {
		t.Fatalf("a day later = %v", err)
	}
	if a := reload(t, gdb, lee.ID); a.TemporaryUsedAt != nil || a.FailedSignIns != 0 {
		t.Fatalf("an expired password was used or counted: %+v", a)
	}
}

// An account with no password at all matches nothing, not even the phrase
// the dummy hash was made from.
func TestAnAccountWithNoPassword(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	if err := gdb.Model(lee).Update("password_hash", "").Error; err != nil {
		t.Fatal(err)
	}
	for _, plain := range []string{"not a password anybody has, or ever will", leePassword} {
		if _, err := s.SignIn(t.Context(), "lchen", plain, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
			t.Fatalf("SignIn(%q) = %v", plain, err)
		}
	}
	if _, err := s.SignIn(t.Context(), "nobody", "not a password anybody has, or ever will", laptop); codeOf(err) != apierr.CodeInvalidCredentials {
		t.Fatalf("a username nobody has, with the dummy's phrase = %v", err)
	}
}

// A hash the server cannot read is a fault to fix, not a wrong password to
// count: it is logged, and the answer is the same as a wrong one.
func TestAStoredHashThatCannotBeRead(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	if err := gdb.Model(lee).Update("password_hash", "$2a$10$notargon").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.SignIn(t.Context(), "lchen", leePassword, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
		t.Fatalf("SignIn = %v", err)
	}
	if a := reload(t, gdb, lee.ID); a.FailedSignIns != 0 {
		t.Fatalf("%d failures counted", a.FailedSignIns)
	}
}

// A hash made at less than today's cost is made again at the sign-in that
// has the password at hand.
func TestACheaperHashIsRedone(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	salt := []byte("sixteen byte slt")
	key := argon2.IDKey([]byte(leePassword), salt, 1, 32*1024, 4, 32)
	cheap := fmt.Sprintf("$argon2id$v=%d$m=32768,t=1,p=4$%s$%s", argon2.Version,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
	if err := gdb.Model(lee).Update("password_hash", cheap).Error; err != nil {
		t.Fatal(err)
	}
	in := signIn(t, s, "lchen", leePassword, laptop)
	a := reload(t, gdb, lee.ID)
	if a.PasswordHash == cheap || password.NeedsRehash(a.PasswordHash) || in.Staff.PasswordHash != a.PasswordHash {
		t.Fatalf("hash after sign-in = %q", a.PasswordHash)
	}
	if err := password.Verify(leePassword, a.PasswordHash); err != nil {
		t.Fatal(err)
	}
}

// A request given up while waiting for its turn to hash is not kept waiting.
func TestWaitingToHashEndsWithTheRequest(t *testing.T) {
	s := newService(openDB(t), newClock())
	for range hashesAtOnce {
		s.hashing <- struct{}{}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.verify(ctx, leePassword, password.Dummy()); !errors.Is(err, context.Canceled) {
		t.Fatalf("verify = %v", err)
	}
	if _, err := s.hash(ctx, leePassword); !errors.Is(err, context.Canceled) {
		t.Fatalf("hash = %v", err)
	}
	if _, err := s.SignIn(ctx, "nobody", leePassword, laptop); err == nil {
		t.Fatal("signed in with no turn to hash")
	}
}

func TestNormalizeUsername(t *testing.T) {
	for in, want := range map[string]string{"LChen": "lchen", "  sam.ortiz\t": "sam.ortiz", "": ""} {
		if got := NormalizeUsername(in); got != want {
			t.Errorf("NormalizeUsername(%q) = %q, want %q", in, got, want)
		}
	}
}
