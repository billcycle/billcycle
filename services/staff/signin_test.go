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
	"github.com/billcycle/billcycle/services/password"
	"github.com/billcycle/billcycle/testsupport"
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
		!got.ExpiresAt.Equal(now.Add(sessionLasts)) || got.IPAddress != laptop.IP || got.UserAgent != laptop.UserAgent {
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

// Wrong passwords from one network stop being checked past a limit,
// whichever usernames they are for; other networks carry on.
func TestOneNetworkTryingMany(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)

	for i := range failuresPerNetwork {
		_, err := s.SignIn(t.Context(), fmt.Sprintf("guess%d", i), "wrong-but-long-enough", laptop)
		if codeOf(err) != apierr.CodeInvalidCredentials {
			t.Fatalf("try %d = %v", i+1, err)
		}
	}
	if _, err := s.SignIn(t.Context(), "lchen", leePassword, laptop); codeOf(err) != apierr.CodeRateLimited {
		t.Fatalf("from the same network = %v, want refused", err)
	}
	signIn(t, s, "lchen", leePassword, phone)
	c.advance(failureWindow)
	signIn(t, s, "lchen", leePassword, laptop)
}

// The addresses of one IPv6 line are one network, for the wrong passwords
// it sends and the reset links it asks for alike, and the next line is
// another.
func TestALineIsOneNetwork(t *testing.T) {
	line := func(i int) Client { return Client{IP: fmt.Sprintf("2001:db8:77:1:%x::1", i)} }
	next := Client{IP: "2001:db8:77:2::1"}
	for _, tt := range []struct {
		name string
		most int
		// send sends one more, as somebody nobody is, which is answered as
		// its code says; and right is one that would do.
		send     func(s *Service, from Client, i int) error
		answered apierr.Code
		right    func(s *Service, from Client) error
	}{
		{"wrong passwords", failuresPerNetwork, func(s *Service, from Client, i int) error {
			_, err := s.SignIn(t.Context(), fmt.Sprintf("guess%d", i), "wrong-but-long-enough", from)
			return err
		}, apierr.CodeInvalidCredentials, func(s *Service, from Client) error {
			_, err := s.SignIn(t.Context(), "lchen", leePassword, from)
			return err
		}},
		{"reset links", resetsPerNetwork, func(s *Service, from Client, i int) error {
			return s.RequestReset(t.Context(), fmt.Sprintf("guess%d", i), from)
		}, "", func(s *Service, from Client) error {
			return s.RequestReset(t.Context(), "lchen", from)
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newResetService(gdb, c, &postbox{})
			addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			for i := range tt.most {
				if err := tt.send(s, line(i), i); codeOf(err) != tt.answered {
					t.Fatalf("number %d = %v", i+1, err)
				}
			}
			if err := tt.right(s, line(tt.most)); codeOf(err) != apierr.CodeRateLimited {
				t.Fatalf("from another of its addresses = %v, want the network told to wait", err)
			}
			if err := tt.right(s, next); err != nil {
				t.Fatalf("from the next line = %v", err)
			}
		})
	}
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
	_, err := s.SignIn(t.Context(), "lchen", "maple-orbit-73-lantern", laptop)
	if codeOf(err) != apierr.CodeTemporaryExpired || detail(err, "minutes") != 24*60 {
		t.Fatalf("a day later = %v, saying %v minutes", err, detail(err, "minutes"))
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
	allTurnsTaken(s)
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

// A sign-in given up while its password waits its turn to be checked is a
// fault, not a wrong password: nothing is counted against the account, the
// username or the network.
func TestASignInGivenUpWhileItsPasswordWaits(t *testing.T) {
	for username, reads := range map[string]int{"lchen": 2, "nobody": 1} {
		t.Run(username, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			before := footprint(t, gdb, lee.ID)
			// Given up once the account has been read, and read again in
			// its turn, or the lack of one has.
			ctx := givenUpAfterReading(t, gdb, "staff", reads)
			allTurnsTaken(s)
			if _, err := s.SignIn(ctx, username, "wrong-but-long-enough", laptop); !errors.Is(err, context.Canceled) || codeOf(err) != "" {
				t.Fatalf("SignIn = %v, want it given up", err)
			}
			unchanged(t, gdb, lee.ID, before)
			if l := s.unknown.Get(username); l.Failures != 0 {
				t.Fatalf("%d wrong passwords counted against the username", l.Failures)
			}
			if s.limits.Full(s.tries.Key(laptop.IP), 1, failureWindow) {
				t.Fatal("a wrong password was counted against the network")
			}
		})
	}
}

// A sign-in that cannot be saved, at whichever step, starts no session and
// spends nothing: the temporary password it was made with still works, once.
func TestASignInThatCannotBeSaved(t *testing.T) {
	steps := []struct {
		name, said string
		fault      testsupport.Fault
	}{
		// The account is found by its username, read in its turn to check
		// the password, and read again, locked, to sign in.
		{"finding the account", "read the account", testsupport.Fault{Op: testsupport.Query, Table: "staff"}},
		{"reading the account in its turn", "read the account", testsupport.Fault{Op: testsupport.Query, Table: "staff", After: 1}},
		{"reading the account to sign in", "read the account", testsupport.Fault{Op: testsupport.Query, Table: "staff", After: 2}},
		{"noting the sign-in", "note the sign-in", testsupport.Fault{Op: testsupport.Update, Table: "staff"}},
		{"starting the session", "start the session", testsupport.Fault{Op: testsupport.Create, Table: "staff_sessions"}},
		{"recording it", "record " + ActionSignedIn, testsupport.Fault{Op: testsupport.Create, Table: "activity"}},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			setTemporary(t, gdb, c, lee, "maple-orbit-73-lantern")
			c.advance(time.Minute)
			before := footprint(t, gdb, lee.ID)

			err := whileFailing(t, gdb, tt.fault, func() error {
				_, err := s.SignIn(t.Context(), "lchen", "maple-orbit-73-lantern", laptop)
				return err
			})
			if !errors.Is(err, testsupport.ErrInjected) || codeOf(err) != "" || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("SignIn = %v, want the failure to %s", err, tt.said)
			}
			unchanged(t, gdb, lee.ID, before)
			signIn(t, s, "lchen", "maple-orbit-73-lantern", laptop)
		})
	}
}

// A sign-in whose password was right when checked loses to a change made to
// the account before it signs in: it is answered as that change says, and
// starts no session.
func TestASignInLosesToAChangeMadeMeanwhile(t *testing.T) {
	c := newClock()
	other, err := password.Hash("another-good-one-99")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		// temporary signs in with a temporary password rather than its own.
		temporary bool
		// change is what another request changes meanwhile.
		change map[string]any
		code   apierr.Code
	}{
		{"its password changed", false, map[string]any{"password_hash": other}, apierr.CodeInvalidCredentials},
		{"its temporary password used", true, map[string]any{"temporary_used_at": c.now()}, apierr.CodeTemporaryExpired},
		{"locked", false, map[string]any{"locked_until": c.now().Add(lockFor)}, apierr.CodeAccountLocked},
		{"turned off", false, map[string]any{"disabled": true}, apierr.CodeForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb := openDB(t)
			s := newService(gdb, c)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			plain := leePassword
			if tt.temporary {
				plain = "maple-orbit-73-lantern"
				setTemporary(t, gdb, c, lee, plain)
			}
			// The change lands while the password is checked against a first
			// reading of the account, before the sign-in reads it again to
			// sign in.
			if err := changedWhileChecking(t, s, func() {
				if err := gdb.Model(&models.Staff{}).Where("id = ?", lee.ID).Updates(tt.change).Error; err != nil {
					t.Errorf("the change meanwhile: %v", err)
				}
			}, func() error {
				_, err := s.SignIn(t.Context(), "lchen", plain, laptop)
				return err
			}); codeOf(err) != tt.code {
				t.Fatalf("SignIn = %v, want %s", err, tt.code)
			}
			// Nothing is noted of it: it is no sign-in, nor a wrong password.
			if a := reload(t, gdb, lee.ID); a.LastSignInAt != nil || a.FailedSignIns != 0 {
				t.Fatalf("noted a sign-in at %v, or %d wrong passwords", a.LastSignInAt, a.FailedSignIns)
			}
			if n := len(sessionsOf(t, gdb, lee.ID)); n != 0 {
				t.Fatalf("%d sessions", n)
			}
		})
	}
}

// A wrong password the database cannot count, at whichever step, is
// answered as one for a username nobody has is: a fault here, where such a
// username is refused as a wrong password, would tell anybody guessing while
// writes fail which usernames are real. Nothing is written, and no lock is
// made without its entry on the trail; the wrong password is counted in
// memory instead.
func TestAWrongPasswordThatCannotBeCounted(t *testing.T) {
	steps := []struct {
		name string
		// wrong is how many wrong passwords in a row come first.
		wrong int
		fault testsupport.Fault
	}{
		// The account is found, read in its turn to check the password, and
		// read again, locked, to count it.
		{"reading the account to count it", 0, testsupport.Fault{Op: testsupport.Query, Table: "staff", After: 2}},
		{"counting it", 0, testsupport.Fault{Op: testsupport.Update, Table: "staff"}},
		{"recording the lock it makes", failuresToLock - 1, testsupport.Fault{Op: testsupport.Create, Table: "activity"}},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			for range tt.wrong {
				if _, err := s.SignIn(t.Context(), "lchen", "wrong-but-long-enough", laptop); codeOf(err) != apierr.CodeInvalidCredentials {
					t.Fatal(err)
				}
			}
			c.advance(time.Minute)
			before := footprint(t, gdb, lee.ID)

			err := whileFailing(t, gdb, tt.fault, func() error {
				_, err := s.SignIn(t.Context(), "lchen", "wrong-but-long-enough", laptop)
				return err
			})
			if codeOf(err) != apierr.CodeInvalidCredentials {
				t.Fatalf("SignIn = %v, want the answer to a wrong password", err)
			}
			unchanged(t, gdb, lee.ID, before)
		})
	}
}

// Counted in memory, five wrong passwords in a row lock the account as five
// counted in the database do, with a username nobody has answered alike at
// each; the lock holds against the right password, at sign-in and when it
// is typed again to confirm a change, until it ends.
func TestWrongPasswordsCountedInMemoryLock(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)
	ctx := t.Context()
	t.Run("writes failing", func(t *testing.T) {
		testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Update, Table: "staff"})
		for i := 1; i <= failuresToLock; i++ {
			want := apierr.CodeInvalidCredentials
			if i == failuresToLock {
				want = apierr.CodeAccountLocked
			}
			_, known := s.SignIn(ctx, "lchen", "wrong-but-long-enough", laptop)
			_, unknown := s.SignIn(ctx, "nobody", "wrong-but-long-enough", phone)
			if codeOf(known) != want || codeOf(unknown) != want {
				t.Fatalf("wrong password %d: %v and %v, want %s for both", i, known, unknown, want)
			}
		}
	})
	if _, err := s.SignIn(ctx, "lchen", leePassword, laptop); codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("the right password while locked = %v", err)
	}
	if _, err := s.ConfirmPassword(ctx, &in.Principal, leePassword, laptop); codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("confirming while locked = %v", err)
	}
	c.advance(time.Hour)
	if _, err := s.SignIn(ctx, "lchen", leePassword, laptop); err != nil {
		t.Fatalf("once the lock has ended = %v", err)
	}
}
