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
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

func TestAuthenticate(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)

	p, err := s.Authenticate(t.Context(), in.Token)
	if err != nil || p.Staff.ID != lee.ID || p.Session.ID != in.Session.ID {
		t.Fatalf("Authenticate = %+v, %v", p, err)
	}
	for _, token := range []string{"", "not-a-token", in.Session.TokenHash} {
		if _, err := s.Authenticate(t.Context(), token); codeOf(err) != apierr.CodeUnauthorized {
			t.Fatalf("Authenticate(%q) = %v", token, err)
		}
	}
}

// Use is written down at most once a minute, which is all an idle timeout of
// an hour needs, rather than at every request.
func TestUseIsNotedOnceAMinute(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)
	start := c.now()

	c.advance(touchEvery - time.Second)
	if _, err := s.Authenticate(t.Context(), in.Token); err != nil {
		t.Fatal(err)
	}
	if got := sessionsOf(t, gdb, lee.ID)[0].LastSeenAt; !got.Equal(start) {
		t.Fatalf("last seen %s, want it left at %s", got, start)
	}
	c.advance(time.Second)
	p, err := s.Authenticate(t.Context(), in.Token)
	if err != nil {
		t.Fatal(err)
	}
	if got := sessionsOf(t, gdb, lee.ID)[0].LastSeenAt; !got.Equal(c.now()) || !p.Session.LastSeenAt.Equal(c.now()) {
		t.Fatalf("last seen %s, want %s", got, c.now())
	}
}

func TestSessionsEnd(t *testing.T) {
	tests := []struct {
		name string
		// use is how often the session is used until it is checked at the end.
		use, end time.Duration
	}{
		{"left unused for an hour", 0, idleAfter},
		{"used every half hour for twelve hours", 30 * time.Minute, sessionLasts},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			in := signIn(t, s, "lchen", leePassword, laptop)
			start := c.now()
			if tt.use > 0 {
				for c.now().Add(tt.use).Before(start.Add(tt.end)) {
					c.advance(tt.use)
					if _, err := s.Authenticate(t.Context(), in.Token); err != nil {
						t.Fatalf("at %s: %v", c.now().Sub(start), err)
					}
				}
			}
			c.set(start.Add(tt.end))
			if _, err := s.Authenticate(t.Context(), in.Token); codeOf(err) != apierr.CodeUnauthorized {
				t.Fatalf("at the end: %v", err)
			}
			if n := len(sessionsOf(t, gdb, lee.ID)); n != 0 {
				t.Fatalf("the ended session's row is still there (%d)", n)
			}
		})
	}
}

// The limits, to the second: checked with the clock alone, as a check
// through Authenticate would itself count as use.
func TestEnded(t *testing.T) {
	start := newClock().now()
	tests := []struct {
		name     string
		lastSeen time.Duration
		at       time.Duration
		expires  time.Duration
		want     bool
	}{
		{"just begun", 0, 0, sessionLasts, false},
		{"a second short of the idle timeout", 0, idleAfter - time.Second, sessionLasts, false},
		{"at the idle timeout", 0, idleAfter, sessionLasts, true},
		{"busy, a second short of the most", sessionLasts - time.Minute, sessionLasts - time.Second, sessionLasts, false},
		{"busy, at the most", sessionLasts - time.Minute, sessionLasts, sessionLasts, true},
		// Begun under a longer limit than today's: today's applies.
		{"begun under a longer limit", sessionLasts - time.Minute, sessionLasts, 2 * sessionLasts, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sess := models.StaffSession{CreatedAt: start, LastSeenAt: start.Add(tt.lastSeen), ExpiresAt: start.Add(tt.expires)}
			if got := ended(sess, sessionLasts, idleAfter, start.Add(tt.at)); got != tt.want {
				t.Fatalf("ended = %v, want %v", got, tt.want)
			}
		})
	}
}

// Turning an account off ends its sessions at their next use, wherever they
// are.
func TestATurnedOffAccountsSessionsEnd(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)
	signIn(t, s, "lchen", leePassword, phone)
	if err := gdb.Model(lee).Update("disabled", true).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(t.Context(), in.Token); codeOf(err) != apierr.CodeUnauthorized {
		t.Fatalf("Authenticate = %v", err)
	}
	if n := len(sessionsOf(t, gdb, lee.ID)); n != 0 {
		t.Fatalf("%d sessions left", n)
	}
}

func TestWhereSomebodyIsSignedIn(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	sam := addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	onPhone := signIn(t, s, "lchen", leePassword, phone)
	c.advance(41 * time.Minute)
	here := signIn(t, s, "lchen", leePassword, laptop)
	theirs := signIn(t, s, "sortiz", samPassword, laptop)
	p := &here.Principal

	list, err := s.Sessions(t.Context(), p)
	if err != nil || len(list) != 2 || list[0].ID != here.Session.ID || list[1].ID != onPhone.Session.ID {
		t.Fatalf("Sessions = %+v, %v", list, err)
	}
	// One left unused past the idle timeout is not listed as a place they
	// are signed in.
	c.advance(30 * time.Minute)
	if _, err := s.Authenticate(t.Context(), here.Token); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.Sessions(t.Context(), p); len(list) != 1 || list[0].ID != here.Session.ID {
		t.Fatalf("Sessions after the phone went idle = %+v", list)
	}

	if err := s.EndSession(t.Context(), p, here.Session.ID); codeOf(err) != apierr.CodeValidation {
		t.Fatalf("ending the session in use = %v", err)
	}
	if err := s.EndSession(t.Context(), p, theirs.Session.ID); codeOf(err) != apierr.CodeNotFound {
		t.Fatalf("ending somebody else's = %v", err)
	}
	if err := s.EndSession(t.Context(), p, onPhone.Session.ID); err != nil {
		t.Fatalf("ending the phone's = %v", err)
	}
	if err := s.EndSession(t.Context(), p, onPhone.Session.ID); codeOf(err) != apierr.CodeNotFound {
		t.Fatalf("ending it twice = %v", err)
	}
	if n := len(sessionsOf(t, gdb, sam.ID)); n != 1 {
		t.Fatalf("Sam has %d sessions", n)
	}

	if err := s.SignOut(t.Context(), here.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(t.Context(), here.Token); codeOf(err) != apierr.CodeUnauthorized {
		t.Fatalf("after signing out = %v", err)
	}
	// Signed out again, or with no cookie at all, there is nothing to end.
	for _, token := range []string{here.Token, ""} {
		if err := s.SignOut(t.Context(), token); err != nil {
			t.Fatalf("SignOut(%q) = %v", token, err)
		}
	}
	if n := len(sessionsOf(t, gdb, lee.ID)); n != 0 {
		t.Fatalf("Lee has %d sessions", n)
	}
}

func TestSignOutEverywhereElse(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	signIn(t, s, "lchen", leePassword, phone)
	signIn(t, s, "lchen", leePassword, phone)
	here := signIn(t, s, "lchen", leePassword, laptop)

	n, err := s.EndOtherSessions(t.Context(), &here.Principal)
	if err != nil || n != 2 {
		t.Fatalf("EndOtherSessions = %d, %v", n, err)
	}
	if rows := sessionsOf(t, gdb, lee.ID); len(rows) != 1 || rows[0].ID != here.Session.ID {
		t.Fatalf("sessions left %+v", rows)
	}
	trail := actions(t, gdb)
	if last := trail[len(trail)-1]; last.Action != ActionSignedOutOthers || details(t, last)["sessions"] != float64(2) {
		t.Fatalf("trail ends %+v", last)
	}
	// With nowhere else to sign out of, nothing is recorded.
	if n, err := s.EndOtherSessions(t.Context(), &here.Principal); err != nil || n != 0 {
		t.Fatalf("again = %d, %v", n, err)
	}
	if again := actions(t, gdb); len(again) != len(trail) {
		t.Fatalf("%d entries, want %d", len(again), len(trail))
	}
}

func TestConfirmPassword(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)
	p := &in.Principal

	if err := s.RequireRecent(p); err != nil {
		t.Fatalf("just signed in: %v", err)
	}
	c.advance(RecentWindow)
	p, err := s.Authenticate(t.Context(), in.Token)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RequireRecent(p); codeOf(err) != apierr.CodeRecentSignInRequired {
		t.Fatalf("fifteen minutes on: %v", err)
	}
	_, err = s.ConfirmPassword(t.Context(), p, "wrong-but-long-enough", laptop)
	if codeOf(err) != apierr.CodeValidation || detail(err, "field") != "password" {
		t.Fatalf("a wrong password = %v", err)
	}
	p, err = s.ConfirmPassword(t.Context(), p, leePassword, laptop)
	if err != nil || !p.Session.RecentAuthAt.Equal(c.now()) {
		t.Fatalf("ConfirmPassword = %+v, %v", p, err)
	}
	if again, _ := s.Authenticate(t.Context(), in.Token); s.RequireRecent(again) != nil {
		t.Fatal("the password typed is not remembered by the session")
	}
}

// A session left open is no way to guess the password behind it: wrong
// passwords typed to confirm one count towards the lock like any other.
func TestConfirmingCountsTowardsTheLock(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)

	for i := range failuresToLock - 1 {
		if _, err := s.ConfirmPassword(t.Context(), &in.Principal, "wrong-but-long-enough", laptop); codeOf(err) != apierr.CodeValidation {
			t.Fatalf("try %d = %v", i+1, err)
		}
	}
	if _, err := s.ConfirmPassword(t.Context(), &in.Principal, "wrong-but-long-enough", laptop); codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("the fifth = %v", err)
	}
	if _, err := s.ConfirmPassword(t.Context(), &in.Principal, leePassword, laptop); codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("the right one while locked = %v", err)
	}
	// The session itself goes on: the lock is on passwords, and must not
	// let a guesser sign the person out.
	if _, err := s.Authenticate(t.Context(), in.Token); err != nil {
		t.Fatalf("the session after the lock: %v", err)
	}
	for _, plain := range []string{"", strings.Repeat("a", 1025)} {
		if _, err := s.ConfirmPassword(t.Context(), &in.Principal, plain, laptop); codeOf(err) != apierr.CodeValidation {
			t.Fatalf("ConfirmPassword(%d characters) = %v", len(plain), err)
		}
	}
}

func TestEndedSessionsAreSwept(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	signIn(t, s, "lchen", leePassword, phone)
	c.advance(idleAfter - time.Minute)
	live := signIn(t, s, "lchen", leePassword, laptop)
	c.advance(time.Minute)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		s.Run(ctx)
		close(done)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for len(sessionsOf(t, gdb, lee.ID)) != 1 {
		if time.Now().After(deadline) {
			t.Fatalf("the idle session was not swept: %+v", sessionsOf(t, gdb, lee.ID))
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	if rows := sessionsOf(t, gdb, lee.ID); rows[0].ID != live.Session.ID {
		t.Fatalf("the live session was swept: %+v", rows)
	}
}

// fakeRuns passes on what each clean-up recorded.
type fakeRuns struct{ got chan string }

func (f fakeRuns) Done(_ context.Context, name string) { f.got <- "done " + name }
func (f fakeRuns) Failed(_ context.Context, name string, problem error) {
	f.got <- "failed " + name + ": " + problem.Error()
}

// Each clean-up is recorded for Settings › Server: that it was done, or what
// stopped it.
func TestEachCleanUpIsRecorded(t *testing.T) {
	tests := []struct {
		name   string
		before func(t *testing.T, gdb *gorm.DB)
		more   func(context.Context) error
		want   string
	}{
		{"done", nil, nil, "done cleanup"},
		{"done, with more swept", nil, func(context.Context) error { return nil }, "done cleanup"},
		{"stopped at what more it sweeps", nil, func(context.Context) error { return errors.New("delete the portal's sessions") },
			"failed cleanup: delete the portal's sessions"},
		{"stopped", func(t *testing.T, gdb *gorm.DB) {
			if err := gdb.Migrator().DropTable(&models.StaffSession{}); err != nil {
				t.Fatal(err)
			}
		}, nil, "failed cleanup: delete ended sessions: "},
		{"stopped at the reset links", func(t *testing.T, gdb *gorm.DB) {
			testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Delete, Table: "password_resets"})
		}, nil, "failed cleanup: delete reset links that ran out: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb := openDB(t)
			if tt.before != nil {
				tt.before(t, gdb)
			}
			runs := fakeRuns{got: make(chan string, 1)}
			s := New(gdb, Options{Now: newClock().now, Runs: runs, AlsoSweep: tt.more}, testsupport.Logger())
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan struct{})
			go func() {
				s.Run(ctx)
				close(done)
			}()
			var got string
			select {
			case got = <-runs.got:
			case <-time.After(5 * time.Second):
				t.Fatal("no clean-up was recorded")
			}
			cancel()
			<-done
			if !strings.HasPrefix(got, tt.want) {
				t.Fatalf("recorded %q, want %q…", got, tt.want)
			}
		})
	}
}

// With the database gone, every call fails as a fault, never as an answer a
// page could take for a wrong password or an empty list.
func TestWithoutTheDatabase(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)
	p := &in.Principal
	pool, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Close(); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	calls := map[string]func() error{
		"SignIn":       func() error { _, err := s.SignIn(ctx, "lchen", leePassword, laptop); return err },
		"Authenticate": func() error { _, err := s.Authenticate(ctx, in.Token); return err },
		"SignOut":      func() error { return s.SignOut(ctx, in.Token) },
		"Sessions":     func() error { _, err := s.Sessions(ctx, p); return err },
		"EndSession":   func() error { return s.EndSession(ctx, p, p.Session.ID+1) },
		"EndOthers":    func() error { _, err := s.EndOtherSessions(ctx, p); return err },
		"Confirm":      func() error { _, err := s.ConfirmPassword(ctx, p, leePassword, laptop); return err },
		"Change": func() error {
			_, err := s.ChangePassword(ctx, p, leePassword, "quiet-harbor-maple-88", laptop)
			return err
		},
		"UpdateProfile": func() error {
			_, err := s.UpdateProfile(ctx, p, Profile{Name: "Lee Chen", Email: "lee@harborpine.example"})
			return err
		},
		"sweep":  func() error { return s.sweep(ctx) },
		"Team":   func() error { _, err := s.Team(ctx); return err },
		"Admins": func() error { _, err := s.Admins(ctx); return err },
		"Add": func() error {
			_, err := s.Add(ctx, p, NewMember{Name: "Pat Moss", Username: "pmoss", Email: "pat@harborpine.example", Role: models.RoleViewer})
			return err
		},
		"AddAdminFromServer": func() error {
			_, err := s.AddAdminFromServer(ctx, NewMember{Name: "Pat Moss", Username: "pmoss", Email: "pat@harborpine.example"})
			return err
		},
		"TemporaryPasswordFromServer": func() error { _, err := s.TemporaryPasswordFromServer(ctx, "lchen"); return err },
		"TurnOn":                      func() error { _, err := s.TurnOn(ctx, p, p.Staff.ID+1); return err },
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			if err := call(); err == nil || codeOf(err) != "" {
				t.Fatalf("%s = %v, want a fault", name, err)
			}
		})
	}
}

// A clean-up cut short by the server stopping is recorded neither as done
// nor as failed, being neither.
func TestACleanUpCutShortIsNotRecorded(t *testing.T) {
	runs := fakeRuns{got: make(chan string, 1)}
	s := New(openDB(t), Options{Now: newClock().now, Runs: runs}, testsupport.Logger())
	done := make(chan struct{})
	go func() {
		s.Run(givenUp(t))
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the clean-up carried on after the server stopped")
	}
	select {
	case got := <-runs.got:
		t.Fatalf("recorded %q", got)
	default:
	}
}

// A session whose account has gone, as one removed from the database by
// hand has, signs nobody in.
func TestASessionWhoseAccountIsGone(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)
	if err := gdb.Delete(&models.Staff{}, lee.ID).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(t.Context(), in.Token); codeOf(err) != apierr.CodeUnauthorized {
		t.Fatalf("Authenticate = %v, want signed out", err)
	}
}

// A session that cannot be checked is a fault, never a principal, nor a
// refusal that would sign the page out over a database's trouble.
func TestASessionThatCannotBeChecked(t *testing.T) {
	steps := []struct {
		name, said string
		fault      testsupport.Fault
		// after is how long after signing in the session is used.
		after time.Duration
	}{
		{"reading its account", "read the account", testsupport.Fault{Op: testsupport.Query, Table: "staff"}, 0},
		{"noting its use", "note the session's use", testsupport.Fault{Op: testsupport.Update, Table: "staff_sessions"}, touchEvery},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			in := signIn(t, s, "lchen", leePassword, laptop)
			c.advance(tt.after)
			before := footprint(t, gdb, lee.ID)
			err := whileFailing(t, gdb, tt.fault, func() error {
				_, err := s.Authenticate(t.Context(), in.Token)
				return err
			})
			if !errors.Is(err, testsupport.ErrInjected) || codeOf(err) != "" || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("Authenticate = %v, want the failure to %s", err, tt.said)
			}
			unchanged(t, gdb, lee.ID, before)
		})
	}
}

// A session that has ended is refused even when its row cannot be deleted
// then: the failure is logged, and the row goes at a later use or sweep.
func TestEndedSessionsThatCannotBeDeleted(t *testing.T) {
	tests := []struct {
		name string
		end  func(t *testing.T, gdb *gorm.DB, c *clock, a *models.Staff)
		said string
	}{
		{"left unused", func(_ *testing.T, _ *gorm.DB, c *clock, _ *models.Staff) { c.advance(idleAfter) },
			"could not delete an ended session"},
		{"of an account turned off", func(t *testing.T, gdb *gorm.DB, _ *clock, a *models.Staff) {
			if err := gdb.Model(a).Update("disabled", true).Error; err != nil {
				t.Fatal(err)
			}
		}, "could not end a turned-off account's sessions"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s, log := newLoggedService(gdb, c)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			in := signIn(t, s, "lchen", leePassword, laptop)
			tt.end(t, gdb, c, lee)
			err := whileFailing(t, gdb, testsupport.Fault{Op: testsupport.Delete, Table: "staff_sessions"}, func() error {
				_, err := s.Authenticate(t.Context(), in.Token)
				return err
			})
			if codeOf(err) != apierr.CodeUnauthorized {
				t.Fatalf("Authenticate = %v, want signed out", err)
			}
			if said := log.String(); !strings.Contains(said, tt.said) || !strings.Contains(said, testsupport.ErrInjected.Error()) {
				t.Fatalf("logged %q, want %q and the failure", said, tt.said)
			}
			if n := len(sessionsOf(t, gdb, lee.ID)); n != 1 {
				t.Fatalf("%d sessions, want the one that could not be deleted", n)
			}
		})
	}
}

// Signing out elsewhere that fails, at whichever step, signs out of nowhere.
func TestSigningOutElsewhereThatFails(t *testing.T) {
	steps := []struct {
		name, said string
		fault      testsupport.Fault
	}{
		{"finding the sessions", "read the sessions", testsupport.Fault{Op: testsupport.Query, Table: "staff_sessions"}},
		{"ending them", "end the sessions", testsupport.Fault{Op: testsupport.Delete, Table: "staff_sessions"}},
		{"recording it", "record " + ActionSignedOutOthers, testsupport.Fault{Op: testsupport.Create, Table: "activity"}},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			signIn(t, s, "lchen", leePassword, phone)
			here := signIn(t, s, "lchen", leePassword, laptop)
			before := footprint(t, gdb, lee.ID)
			err := whileFailing(t, gdb, tt.fault, func() error {
				_, err := s.EndOtherSessions(t.Context(), &here.Principal)
				return err
			})
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("EndOtherSessions = %v, want the failure to %s", err, tt.said)
			}
			unchanged(t, gdb, lee.ID, before)
		})
	}
}

// A password confirmed that cannot be noted on the session is a fault: the
// session does not count it as typed lately.
func TestAConfirmedPasswordThatCannotBeNoted(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)
	c.advance(RecentWindow)
	before := footprint(t, gdb, lee.ID)
	err := whileFailing(t, gdb, testsupport.Fault{Op: testsupport.Update, Table: "staff_sessions"}, func() error {
		_, err := s.ConfirmPassword(t.Context(), &in.Principal, leePassword, laptop)
		return err
	})
	if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "note the password") {
		t.Fatalf("ConfirmPassword = %v, want the failure", err)
	}
	unchanged(t, gdb, lee.ID, before)
}

// While SQLite is busy with a long write, such as an import's, a session is
// found without its use being noted, which would wait out the busy timeout
// and then fail: the next request notes it. Elsewhere it is noted then.
func TestUseIsNotedLaterWhileSQLiteWrites(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)
	start := c.now()
	c.advance(touchEvery)

	release := testsupport.HoldWrite(t, gdb)
	p, err := s.Authenticate(t.Context(), in.Token)
	release()
	if err != nil || p.Staff.ID != lee.ID {
		t.Fatalf("Authenticate = %+v, %v", p, err)
	}
	want := c.now()
	if db.IsSQLite(gdb) {
		want = start
	}
	if got := sessionsOf(t, gdb, lee.ID)[0].LastSeenAt; !got.Equal(want) || !p.Session.LastSeenAt.Equal(want) {
		t.Fatalf("last seen %s, want %s", got, want)
	}
	if _, err := s.Authenticate(t.Context(), in.Token); err != nil {
		t.Fatal(err)
	}
	if got := sessionsOf(t, gdb, lee.ID)[0].LastSeenAt; !got.Equal(c.now()) {
		t.Fatalf("last seen %s once the write ended, want %s", got, c.now())
	}
}
