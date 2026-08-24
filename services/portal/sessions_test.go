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
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/testsupport"
)

// A session's cookie finds its customer. Used within a minute of when it was
// last noted it writes nothing; used later, it lasts from then as long as it
// lasts, thirty days on a device the person ticked as their own, as first
// start leaves the settings, and the customer's visit is then.
func TestASessionIsFound(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	in := askAndKeep(t, s, box, "office@harborpine.example", laptop)
	started := c.now()

	c.advance(touchEvery - time.Second)
	before := footprint(t, gdb, hp.ID)
	p, err := s.Authenticate(t.Context(), in.Token)
	if err != nil {
		t.Fatal(err)
	}
	if p.Customer.ID != hp.ID || p.Session.ID != in.Session.ID || !p.Session.ExpiresAt.Equal(started.Add(thirtyDays)) || p.Renewed {
		t.Fatalf("found %+v", p)
	}
	unchanged(t, gdb, hp.ID, before)

	c.advance(time.Second)
	now := c.now()
	p, err = s.Authenticate(t.Context(), in.Token)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Session.LastSeenAt.Equal(now) || !p.Session.ExpiresAt.Equal(now.Add(thirtyDays)) || !p.Renewed ||
		p.Member.VisitedAt == nil || !p.Member.VisitedAt.Equal(now) {
		t.Fatalf("found %+v", p)
	}
	sess := sessionsOf(t, gdb, hp.ID)[0]
	if !sess.LastSeenAt.Equal(now) || !sess.ExpiresAt.Equal(now.Add(thirtyDays)) {
		t.Fatalf("the session after %+v", sess)
	}
	if got := placeOf(t, gdb, hp); got.VisitedAt == nil || !got.VisitedAt.Equal(now) {
		t.Fatalf("visited %v", got.VisitedAt)
	}
	// A visit is not a sign-in: the person signed in when the session began.
	if got := personAt(t, gdb, hp.Email); got.SignedInAt == nil || !got.SignedInAt.Equal(started) {
		t.Fatalf("signed in at %v", got.SignedInAt)
	}

	// Used now and then, it goes on; left a month, it ends, and goes.
	c.advance(thirtyDays - time.Second)
	if _, err := s.Authenticate(t.Context(), in.Token); err != nil {
		t.Fatalf("used again within thirty days: %v", err)
	}
	c.advance(thirtyDays)
	if _, err := s.Authenticate(t.Context(), in.Token); codeOf(err) != apierr.CodeUnauthorized {
		t.Fatalf("thirty days unused = %v", err)
	}
	if n := len(sessionsOf(t, gdb, hp.ID)); n != 0 {
		t.Fatalf("%d sessions left", n)
	}
}

// A cookie that is no session's signs nobody in.
func TestACookieThatIsNoSessions(t *testing.T) {
	s := newService(openDB(t), newClock(), nil)
	for _, token := range []string{"", "never-a-token", strings.Repeat("x", maxToken+1)} {
		_, err := s.Authenticate(t.Context(), token)
		if codeOf(err) != apierr.CodeUnauthorized || !strings.Contains(err.Error(), "Sign in") {
			t.Fatalf("Authenticate(%q) = %v", token, err)
		}
	}
}

// Archiving a customer signs its contact out everywhere, the next time any
// of their sessions is used; deleting it does too.
func TestACustomerArchivedOrGone(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	first := askAndSignIn(t, s, box, "office@harborpine.example", laptop)
	askAndSignIn(t, s, box, "office@harborpine.example", phone)
	archive(t, gdb, c, hp)
	if _, err := s.Authenticate(t.Context(), first.Token); codeOf(err) != apierr.CodeUnauthorized {
		t.Fatalf("archived = %v", err)
	}
	if n := len(sessionsOf(t, gdb, hp.ID)); n != 0 {
		t.Fatalf("%d sessions left", n)
	}

	cl := addCustomer(t, gdb, c, "Copperline Logistics", "Marcus Bell", "ap@copperline.example")
	in := askAndSignIn(t, s, box, "ap@copperline.example", laptop)
	if err := gdb.Delete(&models.Customer{}, cl.ID).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(t.Context(), in.Token); codeOf(err) != apierr.CodeUnauthorized {
		t.Fatalf("gone = %v", err)
	}
}

// A person no longer one of the customer's people is signed out of it: their
// address changed on the customer's form ends their sessions there, and a
// session that slipped past, started as they were taken out, ends when it
// is next used, even when deleting it fails, which is only logged.
func TestAPersonNoLongerTheCustomers(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	in := askAndSignIn(t, s, box, "office@harborpine.example", laptop)
	p, err := s.Authenticate(t.Context(), in.Token)
	if err != nil {
		t.Fatal(err)
	}
	if p.Person.ID != in.Person.ID || p.Person.Name != "Dana Whitlock" || p.Member.Role != models.MemberOwner ||
		!p.Member.Contact || p.Actor().Name != "Dana Whitlock" || *p.Actor().ID != hp.ID {
		t.Fatalf("found %+v", p)
	}

	hp.Email, hp.EmailKey = "front@harborpine.example", "front@harborpine.example"
	if err := gdb.Model(hp).Select("email", "email_key").Updates(hp).Error; err != nil {
		t.Fatal(err)
	}
	if err := people.SetContact(t.Context(), gdb, hp, "Sam Ortiz", c.now()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(t.Context(), in.Token); codeOf(err) != apierr.CodeUnauthorized {
		t.Fatalf("after the address moved = %v", err)
	}
	if n := len(sessionsOf(t, gdb, hp.ID)); n != 0 {
		t.Fatalf("%d sessions left", n)
	}

	for _, deleting := range []bool{true, false} {
		in := askAndSignIn(t, s, box, "front@harborpine.example", laptop)
		withNobody(t, gdb, hp)
		var err error
		if deleting {
			_, err = s.Authenticate(t.Context(), in.Token)
		} else {
			err = whileFailing(t, gdb, testsupport.Fault{Op: testsupport.Delete, Table: "portal_sessions"}, func() error {
				_, err := s.Authenticate(t.Context(), in.Token)
				return err
			})
		}
		if codeOf(err) != apierr.CodeUnauthorized {
			t.Fatalf("taken out, deleting %v = %v", deleting, err)
		}
		if err := people.SetContact(t.Context(), gdb, hp, "Sam Ortiz", c.now()); err != nil {
			t.Fatal(err)
		}
	}
}

// Signing out ends the one session, and no other.
func TestSigningOut(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	in := askAndSignIn(t, s, box, "office@harborpine.example", laptop)
	other := askAndSignIn(t, s, box, "office@harborpine.example", phone)
	if viewing, err := s.SignOut(t.Context(), in.Token); err != nil || viewing {
		t.Fatalf("SignOut = %v, %v", viewing, err)
	}
	if _, err := s.Authenticate(t.Context(), in.Token); codeOf(err) != apierr.CodeUnauthorized {
		t.Fatalf("after signing out = %v", err)
	}
	// Signed out again, or with no cookie at all, there is nothing to end.
	for _, token := range []string{in.Token, "", strings.Repeat("x", maxToken+1)} {
		if viewing, err := s.SignOut(t.Context(), token); err != nil || viewing {
			t.Fatalf("SignOut(%.8q) = %v, %v", token, viewing, err)
		}
	}
	if _, err := s.Authenticate(t.Context(), other.Token); err != nil {
		t.Fatalf("the other session: %v", err)
	}
	if sessions := sessionsOf(t, gdb, hp.ID); len(sessions) != 1 || sessions[0].ID != other.Session.ID {
		t.Fatalf("sessions %+v", sessions)
	}
}

// The clean-up deletes the sessions that ended and the links a week past
// their end, and keeps the rest.
func TestTheCleanUp(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	old := askAndKeep(t, s, box, "office@harborpine.example", laptop)
	c.advance(thirtyDays / 2)
	kept := askAndKeep(t, s, box, "office@harborpine.example", phone)
	c.advance(thirtyDays / 2)
	if err := s.Sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	if sessions := sessionsOf(t, gdb, hp.ID); len(sessions) != 1 || sessions[0].ID != kept.Session.ID {
		t.Fatalf("sessions %+v, want only %d (not %d)", sessions, kept.Session.ID, old.Session.ID)
	}
	// The first link ran out a month ago, the second a fortnight ago: both
	// go. One sent now stays, used or not, to say where it went.
	if err := s.AskLink(t.Context(), "office@harborpine.example", false, laptop); err != nil {
		t.Fatal(err)
	}
	if err := s.Sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	links := linksOf(t, gdb, hp.ID)
	if len(links) != 1 || links[0].UsedAt != nil {
		t.Fatalf("links %+v", links)
	}
	c.advance(fifteenMinutes + linkKept - time.Second)
	if err := s.Sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := len(linksOf(t, gdb, hp.ID)); n != 1 {
		t.Fatalf("%d links a moment before the week is out", n)
	}
	c.advance(time.Second)
	if err := s.Sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := len(linksOf(t, gdb, hp.ID)); n != 0 {
		t.Fatalf("%d links after the week", n)
	}
}

// Finding a session when the database fails is a fault, never "sign in";
// failing to delete what ended is only logged, as the clean-up will.
func TestSessionsWhenTheDatabaseFails(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		// wait is how long after signing in the session is used.
		wait time.Duration
		// archive archives the customer first.
		archive bool
		// said is what the fault says was being done; "" means it is not
		// one, and the answer is code.
		said string
		code apierr.Code
	}{
		{"reading the session", testsupport.Fault{Op: testsupport.Query, Table: "portal_sessions"}, 0, false, "read the session", ""},
		{"reading the customer", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, 0, false, "read the customer", ""},
		{"reading the person's place", testsupport.Fault{Op: testsupport.Query, Table: "customer_people"}, 0, false,
			"read the person's place at the customer", ""},
		{"noting its use", testsupport.Fault{Op: testsupport.Update, Table: "portal_sessions"}, touchEvery, false, "note the session's use", ""},
		{"noting the visit", testsupport.Fault{Op: testsupport.Update, Table: "customer_people"}, touchEvery, false,
			"note the visit", ""},
		{"deleting one that ended", testsupport.Fault{Op: testsupport.Delete, Table: "portal_sessions"}, unremembered, false, "", apierr.CodeUnauthorized},
		{"deleting an archived customer's", testsupport.Fault{Op: testsupport.Delete, Table: "portal_sessions"}, 0, true, "", apierr.CodeUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c, box := openDB(t), newClock(), &postbox{}
			s := newService(gdb, c, box)
			hp := harbor(t, gdb, c)
			in := askAndSignIn(t, s, box, "office@harborpine.example", laptop)
			if tt.archive {
				archive(t, gdb, c, hp)
			}
			c.advance(tt.wait)
			before := footprint(t, gdb, hp.ID)
			err := whileFailing(t, gdb, tt.fault, func() error {
				_, err := s.Authenticate(t.Context(), in.Token)
				return err
			})
			if tt.said == "" {
				if codeOf(err) != tt.code {
					t.Fatalf("Authenticate = %v, want %s", err, tt.code)
				}
				return
			}
			if !errors.Is(err, testsupport.ErrInjected) || codeOf(err) != "" || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("Authenticate = %v, want the failure to %s", err, tt.said)
			}
			if tt.name != "noting the visit" {
				unchanged(t, gdb, hp.ID, before)
			}
		})
	}
}

// Signing out, or the clean-up, when the database fails is a fault.
func TestEndingSessionsWhenTheDatabaseFails(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		call  func(s *Service, in *SignedIn) error
		said  string
		// sessionsGo is whether the ended sessions are deleted all the same:
		// the clean-up deletes them before the links, and each delete stands
		// on its own.
		sessionsGo bool
	}{
		{"signing out", testsupport.Fault{Op: testsupport.Delete, Table: "portal_sessions"},
			func(s *Service, in *SignedIn) error { _, err := s.SignOut(t.Context(), in.Token); return err }, "end the session", false},
		// The second delete, of a session that is no view: the first, of a
		// live view, found none.
		{"signing out of no view", testsupport.Fault{Op: testsupport.Delete, Table: "portal_sessions", After: 1},
			func(s *Service, in *SignedIn) error { _, err := s.SignOut(t.Context(), in.Token); return err }, "end the session", false},
		{"sweeping sessions", testsupport.Fault{Op: testsupport.Delete, Table: "portal_sessions"},
			func(s *Service, _ *SignedIn) error { return s.Sweep(t.Context()) }, "delete the portal's ended sessions", false},
		{"sweeping links", testsupport.Fault{Op: testsupport.Delete, Table: "sign_in_links"},
			func(s *Service, _ *SignedIn) error { return s.Sweep(t.Context()) }, "delete old sign-in links", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c, box := openDB(t), newClock(), &postbox{}
			s := newService(gdb, c, box)
			hp := harbor(t, gdb, c)
			in := askAndSignIn(t, s, box, "office@harborpine.example", laptop)
			c.advance(unremembered + linkKept)
			before := footprint(t, gdb, hp.ID)
			err := whileFailing(t, gdb, tt.fault, func() error { return tt.call(s, in) })
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("= %v, want the failure to %s", err, tt.said)
			}
			if links := linksOf(t, gdb, hp.ID); len(links) != 1 {
				t.Fatalf("links %+v", links)
			}
			if !tt.sessionsGo {
				unchanged(t, gdb, hp.ID, before)
			} else if n := len(sessionsOf(t, gdb, hp.ID)); n != 0 {
				t.Fatalf("%d sessions", n)
			}
		})
	}
}

// Without a clock of its own the service keeps the time in UTC, as the
// database does.
func TestTheServicesClock(t *testing.T) {
	s := New(openDB(t), Options{}, testsupport.Logger())
	if now := s.now(); now.Location() != time.UTC || time.Since(now).Abs() > time.Minute {
		t.Fatalf("now = %v", now)
	}
}

// While SQLite is busy with a long write, such as an import's, a session is
// found without its use being noted or the session renewed, which would wait
// out the busy timeout and then fail: the next request renews it. Elsewhere
// it is renewed then.
func TestASessionIsRenewedLaterWhileSQLiteWrites(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	in := askAndKeep(t, s, box, "office@harborpine.example", laptop)
	started := c.now()
	c.advance(touchEvery)

	release := testsupport.HoldWrite(t, gdb)
	p, err := s.Authenticate(t.Context(), in.Token)
	release()
	if err != nil || p.Customer.ID != hp.ID {
		t.Fatalf("Authenticate = %+v, %v", p, err)
	}
	busy := db.IsSQLite(gdb)
	want := c.now()
	if busy {
		want = started
	}
	if p.Renewed == busy || !p.Session.LastSeenAt.Equal(want) || !sessionsOf(t, gdb, hp.ID)[0].LastSeenAt.Equal(want) {
		t.Fatalf("renewed %v, last seen %s, want %s", p.Renewed, p.Session.LastSeenAt, want)
	}
	if p, err = s.Authenticate(t.Context(), in.Token); err != nil || p.Renewed == !busy {
		t.Fatalf("Authenticate once the write ended = %+v, %v", p, err)
	}
	if got := sessionsOf(t, gdb, hp.ID)[0].LastSeenAt; !got.Equal(c.now()) {
		t.Fatalf("last seen %s once the write ended, want %s", got, c.now())
	}
}
