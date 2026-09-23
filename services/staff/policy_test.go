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
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/password"
	"github.com/billcycle/billcycle/services/settings"
)

// noChange leaves Staff sign-in as first start leaves it.
func noChange(*settings.SignIn) {}

// quietHarbor is a password of 21 characters, on no list.
const quietHarbor = "quiet-harbor-maple-88"

// A password is chosen to Settings › Staff sign-in's rules as they stand when
// it is chosen, in each of the three ways one is: in place of a temporary
// password, on a profile, and with a reset link.
func TestChosenPasswordsFollowTheSettings(t *testing.T) {
	rules := []struct {
		name   string
		change func(*settings.SignIn)
		plain  string
		// rule is the rule broken, or "" for a password taken.
		rule string
	}{
		{"shorter than the least length", func(p *settings.SignIn) { p.PasswordLength = 22 }, quietHarbor, password.RuleLength},
		{"as long as the least length", func(p *settings.SignIn) { p.PasswordLength = 21 }, quietHarbor, ""},
		{"common, while they are refused", noChange, "qwertyuiop12", password.RuleCommon},
		{"common, once they are not", func(p *settings.SignIn) { p.RefuseCommon = false }, "qwertyuiop12", ""},
		{"shorter than any rules allow", func(p *settings.SignIn) { p.RefuseCommon = false }, "harbor26", password.RuleLength},
	}
	ways := []struct {
		name, field string
		choose      func(t *testing.T, gdb *gorm.DB, c *clock, s *Service, box *postbox, plain string) error
	}{
		{"in place of a temporary one", "password", func(t *testing.T, gdb *gorm.DB, c *clock, s *Service, _ *postbox, plain string) error {
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			setTemporary(t, gdb, c, lee, "maple-orbit-73-lantern")
			in := signIn(t, s, "lchen", "maple-orbit-73-lantern", laptop)
			_, err := s.ChoosePassword(t.Context(), &in.Principal, plain)
			return err
		}},
		{"on a profile", "new_password", func(t *testing.T, gdb *gorm.DB, c *clock, s *Service, _ *postbox, plain string) error {
			addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			in := signIn(t, s, "lchen", leePassword, laptop)
			_, err := s.ChangePassword(t.Context(), &in.Principal, leePassword, plain, laptop)
			return err
		}},
		{"with a reset link", "password", func(t *testing.T, gdb *gorm.DB, c *clock, s *Service, box *postbox, plain string) error {
			addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			if err := s.RequestReset(t.Context(), "lchen", laptop); err != nil {
				t.Fatal(err)
			}
			_, token := box.last(t)
			_, err := s.Reset(t.Context(), token, plain, laptop)
			return err
		}},
	}
	for _, way := range ways {
		for _, tt := range rules {
			t.Run(way.name+", "+tt.name, func(t *testing.T) {
				gdb, c, box := openDB(t), newClock(), &postbox{}
				s := newServiceUnder(gdb, c, newPolicy(tt.change), box)
				err := way.choose(t, gdb, c, s, box, tt.plain)
				switch {
				case tt.rule == "" && err != nil:
					t.Fatalf("%q refused: %v", tt.plain, err)
				case tt.rule != "" && (codeOf(err) != apierr.CodeValidation || detail(err, "rule") != tt.rule ||
					detail(err, "field") != way.field):
					t.Fatalf("%q: %v, want the %s rule on %s", tt.plain, err, tt.rule, way.field)
				}
			})
		}
	}
}

// A longer least length says how long beside the rule broken.
func TestALongerLeastLengthSaysSo(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newServiceUnder(gdb, c, newPolicy(func(p *settings.SignIn) { p.PasswordLength = 30 }), &postbox{})
	addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)
	_, err := s.ChangePassword(t.Context(), &in.Principal, leePassword, quietHarbor, laptop)
	if e, ok := apierr.As(err); !ok || e.Message != "A password needs at least 30 characters." {
		t.Fatalf("ChangePassword = %v", err)
	}
}

// Raising the least length is for the passwords chosen after: one chosen
// before goes on signing in.
func TestAPasswordChosenBeforeTheLeastLengthRose(t *testing.T) {
	gdb, c := openDB(t), newClock()
	rules := newPolicy(noChange)
	s := newServiceUnder(gdb, c, rules, &postbox{})
	addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	rules.set(func(p *settings.SignIn) { p.PasswordLength = settings.MaxPasswordLength })
	signIn(t, s, "lchen", leePassword, laptop)
}

// While a password is typed, it is said to be common only while common
// passwords are refused: on the first password's page and on a reset link's.
func TestCheckingAPasswordFollowsTheSettings(t *testing.T) {
	tests := []struct {
		name   string
		change func(*settings.SignIn)
		common bool
	}{
		{"refused", noChange, true},
		{"allowed", func(p *settings.SignIn) { p.RefuseCommon = false }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c, box := openDB(t), newClock(), &postbox{}
			s := newServiceUnder(gdb, c, newPolicy(tt.change), box)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			if err := s.RequestReset(t.Context(), "lchen", laptop); err != nil {
				t.Fatal(err)
			}
			_, token := box.last(t)
			check, err := s.CheckReset(t.Context(), token, "qwertyuiop12", laptop)
			want := password.Rules{MinLength: password.MinLength, RefuseCommon: tt.common}
			if err != nil || check.Common != tt.common || check.Rules != want {
				t.Fatalf("CheckReset = %+v, %v, want common %v under %+v", check, err, tt.common, want)
			}

			setTemporary(t, gdb, c, lee, "maple-orbit-73-lantern")
			in := signIn(t, s, "lchen", "maple-orbit-73-lantern", laptop)
			got, err := s.CheckFirstPassword(t.Context(), &in.Principal, "qwertyuiop12")
			if err != nil || got != (FirstPasswordCheck{Common: tt.common}) {
				t.Fatalf("CheckFirstPassword = %+v, %v, want common %v", got, err, tt.common)
			}
		})
	}
}

// The first Admin chooses a password to BillCycle's own rules, as the setup
// page says them, whatever the settings: nobody could have changed them yet.
func TestTheFirstAdminChoosesToBillCyclesRules(t *testing.T) {
	loose := newPolicy(func(p *settings.SignIn) { p.PasswordLength, p.RefuseCommon = 30, false })
	tests := []struct {
		name, plain, rule string
	}{
		{"common", "qwertyuiop12", password.RuleCommon},
		{"as long as BillCycle's rules ask", quietHarbor, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newServiceUnder(gdb, c, loose, &postbox{})
			_, err := s.FirstAdmin(t.Context(), sam, tt.plain)
			if (tt.rule == "" && err != nil) || (tt.rule != "" && detail(err, "rule") != tt.rule) {
				t.Fatalf("FirstAdmin(%q) = %v, want rule %q", tt.plain, err, tt.rule)
			}
		})
	}
}

// A temporary password is never shorter than a password its owner could
// choose in its place, however long the settings ask for.
func TestATemporaryPasswordIsLongEnough(t *testing.T) {
	for _, least := range []int{password.MinLength, 30, settings.MaxPasswordLength} {
		t.Run(fmt.Sprintf("%d characters", least), func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newServiceUnder(gdb, c, newPolicy(func(p *settings.SignIn) { p.PasswordLength = least }), &postbox{})
			addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			admin := signIn(t, s, "sortiz", samPassword, laptop)
			set, err := s.SetTemporaryPassword(t.Context(), &admin.Principal, lee.ID)
			if err != nil {
				t.Fatal(err)
			}
			if n := utf8.RuneCountInString(set.Temporary); n < least {
				t.Fatalf("%q is %d characters, want %d at least", set.Temporary, n, least)
			}
			signIn(t, s, "lchen", set.Temporary, phone)
		})
	}
}

// How staff sign in is said as the settings have it now.
func TestTheRulesSaid(t *testing.T) {
	rules := newPolicy(noChange)
	s := newServiceUnder(openDB(t), newClock(), rules, &postbox{})
	want := Rules{
		Passwords: password.Standard, IdleFor: idleAfter, SessionFor: sessionLasts, ResetFor: resetLasts,
		RecentFor: RecentWindow, TemporaryFor: TemporaryLifetime,
	}
	if got := s.Rules(); got != want {
		t.Fatalf("as first start leaves them: %+v, want %+v", got, want)
	}
	rules.set(func(p *settings.SignIn) {
		p.PasswordLength, p.RefuseCommon = 16, false
		p.IdleAfter, p.SessionLasts, p.ResetLinkLasts = 4*time.Hour, 24*time.Hour, time.Hour
	})
	want.Passwords = password.Rules{MinLength: 16}
	want.IdleFor, want.SessionFor, want.ResetFor = 4*time.Hour, 24*time.Hour, time.Hour
	if got := s.Rules(); got != want {
		t.Fatalf("changed: %+v, want %+v", got, want)
	}
}

// Wrong passwords lock an account as Settings › Staff sign-in says, and a
// username nobody has alike: every answer says the lock, the tries and the
// minutes, for the sign-in page.
func TestTheLockFollowsTheSettings(t *testing.T) {
	for _, username := range []string{"lchen", "nobody"} {
		t.Run(username, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newServiceUnder(gdb, c, newPolicy(func(p *settings.SignIn) { p.LockTries, p.LockMinutes = 3, 60 }),
				&postbox{})
			addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			for i := range 2 {
				_, err := s.SignIn(t.Context(), username, "wrong-but-long-enough", laptop)
				if codeOf(err) != apierr.CodeInvalidCredentials || detail(err, "tries") != 3 || detail(err, "minutes") != 60 {
					t.Fatalf("try %d: %v", i+1, err)
				}
			}
			_, err := s.SignIn(t.Context(), username, "wrong-but-long-enough", laptop)
			e, _ := apierr.As(err)
			if codeOf(err) != apierr.CodeAccountLocked || !sameTime(detail(err, "until"), c.now().Add(time.Hour)) ||
				detail(err, "tries") != 3 || e.Message != "This account is locked for now: 3 wrong passwords were typed in a row." {
				t.Fatalf("the third: %v", err)
			}
		})
	}
}

// A lock of fewer tries than were typed already locks at the next wrong
// password, and a longer one is for the locks after.
func TestAChangedLockAppliesAtTheNextTry(t *testing.T) {
	gdb, c := openDB(t), newClock()
	rules := newPolicy(noChange)
	s := newServiceUnder(gdb, c, rules, &postbox{})
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	for range 3 {
		_, _ = s.SignIn(t.Context(), "lchen", "wrong-but-long-enough", laptop)
	}
	rules.set(func(p *settings.SignIn) { p.LockTries, p.LockMinutes = 3, 5 })
	if _, err := s.SignIn(t.Context(), "lchen", "wrong-but-long-enough", laptop); codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("the fourth, with three to lock: %v", err)
	}
	if a := reload(t, gdb, lee.ID); a.LockedUntil == nil || !a.LockedUntil.Equal(c.now().Add(5*time.Minute)) {
		t.Fatalf("locked until %v", a.LockedUntil)
	}
}

// A session ends as Settings › Staff sign-in says at each request: once it
// has gone unused as long as they say now, and at the latest as long after
// it began as they say now or said when it began, whichever is sooner. The
// list of where somebody is signed in, and the clean-up, agree.
func TestSessionsFollowTheSettings(t *testing.T) {
	tests := []struct {
		name   string
		change func(*settings.SignIn)
		// busy has the session used every half hour until at; otherwise it
		// goes unused until then.
		busy  bool
		at    time.Duration
		ended bool
	}{
		{"unused, when a shorter time unused ends it", func(p *settings.SignIn) { p.IdleAfter = 30 * time.Minute },
			false, 30 * time.Minute, true},
		{"unused, when a longer time unused keeps it", func(p *settings.SignIn) { p.IdleAfter = 4 * time.Hour },
			false, 4*time.Hour - time.Second, false},
		{"busy, when a shorter longest ends it", func(p *settings.SignIn) { p.SessionLasts = 8 * time.Hour },
			true, 8 * time.Hour, true},
		{"busy, a second short of a shorter longest", func(p *settings.SignIn) { p.SessionLasts = 8 * time.Hour },
			true, 8*time.Hour - time.Second, false},
		{"busy, when a longer longest came after it began", func(p *settings.SignIn) { p.SessionLasts = 24 * time.Hour },
			true, sessionLasts, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c, rules := openDB(t), newClock(), newPolicy(noChange)
			s := newServiceUnder(gdb, c, rules, &postbox{})
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			in := signIn(t, s, "lchen", leePassword, laptop)
			start := c.now()
			rules.set(tt.change)
			for tt.busy && c.now().Add(30*time.Minute).Before(start.Add(tt.at)) {
				c.advance(30 * time.Minute)
				if _, err := s.Authenticate(t.Context(), in.Token); err != nil {
					t.Fatalf("at %s: %v", c.now().Sub(start), err)
				}
			}
			c.set(start.Add(tt.at))

			// A session begun now lasts as long as the settings say now.
			now := signIn(t, s, "lchen", leePassword, phone)
			if lasts := rules.Current().SignIn.SessionLasts; !now.Session.ExpiresAt.Equal(c.now().Add(lasts)) {
				t.Fatalf("a new session ends at %s, want %s", now.Session.ExpiresAt, c.now().Add(lasts))
			}
			listed, err := s.Sessions(t.Context(), &now.Principal)
			if err != nil {
				t.Fatal(err)
			}
			if open := slices.ContainsFunc(listed, func(r models.StaffSession) bool { return r.ID == in.Session.ID }); open == tt.ended {
				t.Fatalf("listed %+v, want the first ended %v", listed, tt.ended)
			}
			if err := s.sweep(t.Context()); err != nil {
				t.Fatal(err)
			}
			if kept := len(sessionsOf(t, gdb, lee.ID)) == 2; kept == tt.ended {
				t.Fatalf("swept to %+v, want the first ended %v", sessionsOf(t, gdb, lee.ID), tt.ended)
			}
			_, err = s.Authenticate(t.Context(), in.Token)
			if tt.ended && codeOf(err) != apierr.CodeUnauthorized || !tt.ended && err != nil {
				t.Fatalf("Authenticate = %v, want ended %v", err, tt.ended)
			}
		})
	}
}

// A reset link works for as long as Settings › Staff sign-in said when it
// was sent, which its email says, whatever they say after. A link that no
// longer works says how long one sent now would.
func TestAResetLinkKeepsItsTime(t *testing.T) {
	tests := []struct {
		name      string
		sent, now time.Duration
		said      string
	}{
		{"sent for an hour, then fifteen minutes", time.Hour, 15 * time.Minute, "within 15 minutes"},
		{"sent for fifteen minutes, then an hour", 15 * time.Minute, time.Hour, "within an hour"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c, box := openDB(t), newClock(), &postbox{}
			rules := newPolicy(func(p *settings.SignIn) { p.ResetLinkLasts = tt.sent })
			s := newServiceUnder(gdb, c, rules, box)
			addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			if err := s.RequestReset(t.Context(), "lchen", laptop); err != nil {
				t.Fatal(err)
			}
			m, token := box.last(t)
			if m.Params["minutes"] != int(tt.sent/time.Minute) || !m.Expires.Equal(c.now().Add(tt.sent)) {
				t.Fatalf("the email says %v minutes and goes at %s", m.Params["minutes"], m.Expires)
			}
			rules.set(func(p *settings.SignIn) { p.ResetLinkLasts = tt.now })
			c.advance(tt.sent - time.Second)
			if _, err := s.CheckReset(t.Context(), token, "", laptop); err != nil {
				t.Fatalf("a second before its time: %v", err)
			}
			c.advance(time.Second)
			_, err := s.CheckReset(t.Context(), token, "", laptop)
			if codeOf(err) != apierr.CodeResetLinkExpired || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("at its time: %v, want %q", err, tt.said)
			}
		})
	}
}

// A reset link's length is said as a sentence says it: whole hours in hours,
// one of them as "an hour", and anything else in minutes.
func TestLengthSaid(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{15 * time.Minute, "15 minutes"},
		{30 * time.Minute, "30 minutes"},
		{90 * time.Minute, "90 minutes"},
		{time.Hour, "an hour"},
		{4 * time.Hour, "4 hours"},
	}
	for _, tt := range tests {
		t.Run(tt.d.String(), func(t *testing.T) {
			if got := lengthSaid(tt.d); got != tt.want {
				t.Errorf("lengthSaid(%s) = %q, want %q", tt.d, got, tt.want)
			}
		})
	}
}
