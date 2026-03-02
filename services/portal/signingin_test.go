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

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// tablet is a third browser, for a contact signed in in three places.
var tablet = Client{IP: "192.0.2.77", UserAgent: "Mozilla/5.0 (iPad; CPU OS 18_2 like Mac OS X) Mobile/15E148 Safari/604.1"}

// endedAlready marks a session as having ended unseen, as one left thirty
// days unused has, without moving the clock past every other session too.
func endedAlready(t *testing.T, gdb *gorm.DB, c *clock, in *SignedIn) {
	t.Helper()
	if err := gdb.Model(&models.PortalSession{}).Where("id = ?", in.Session.ID).
		Update("expires_at", c.now().Add(-time.Second)).Error; err != nil {
		t.Fatal(err)
	}
}

// idsOf is the sessions' ids, in their order.
func idsOf(rows []models.PortalSession) []uint64 {
	ids := make([]uint64, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	return ids
}

func sameIDs(a, b []uint64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Signing in lists where the contact is signed in, the latest used first,
// leaving out sessions that ended and other customers'. It says whether they
// have a password, and since when when that is known.
func TestSigningIn(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	addCustomer(t, gdb, c, "Maple Street Bakery", "Ana Reyes", "hello@maplestreet.example")
	in := askAndSignIn(t, s, box, "office@harborpine.example", laptop)
	other := askAndSignIn(t, s, box, "office@harborpine.example", phone)
	gone := askAndSignIn(t, s, box, "office@harborpine.example", tablet)
	endedAlready(t, gdb, c, gone)
	askAndSignIn(t, s, box, "hello@maplestreet.example", laptop)

	got, err := s.SigningIn(t.Context(), &in.Principal)
	if err != nil {
		t.Fatal(err)
	}
	// Signed in at the same moment, the later session comes first.
	if want := []uint64{other.Session.ID, in.Session.ID}; got.Email != "office@harborpine.example" ||
		got.Password || got.PasswordAt != nil || !sameIDs(idsOf(got.Sessions), want) {
		t.Fatalf("SigningIn = %+v, want sessions %v and no password", got, want)
	}
	if got.Sessions[1].IPAddress != laptop.IP || got.Sessions[1].UserAgent != laptop.UserAgent {
		t.Fatalf("the laptop's session %+v", got.Sessions[1])
	}

	c.advance(2 * time.Hour)
	if _, err := s.Authenticate(t.Context(), in.Token); err != nil {
		t.Fatal(err)
	}
	got, err = s.SigningIn(t.Context(), &in.Principal)
	if err != nil {
		t.Fatal(err)
	}
	if want := []uint64{in.Session.ID, other.Session.ID}; !sameIDs(idsOf(got.Sessions), want) {
		t.Fatalf("after the laptop was used: %v, want %v", idsOf(got.Sessions), want)
	}

	// A password brought in from elsewhere has no day it was chosen.
	setHash(t, gdb, hp, cheapHash(danaPassword))
	if got, err = s.SigningIn(t.Context(), &in.Principal); err != nil || !got.Password || got.PasswordAt != nil {
		t.Fatalf("with a hash and no day = %+v, %v", got, err)
	}
	chosen := c.now()
	choosePassword(t, gdb, c, hp, danaPassword)
	if got, err = s.SigningIn(t.Context(), &in.Principal); err != nil || !got.Password ||
		got.PasswordAt == nil || !got.PasswordAt.Equal(chosen) {
		t.Fatalf("with a password = %+v, %v", got, err)
	}
}

// Another of the contact's sessions can be ended from here, and is then no
// way in. The one in use is refused, as signing out ends it, and a session
// that is not theirs is not found. Neither is recorded, as staff's single
// sign-outs are not.
func TestEndingASession(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	maple := addCustomer(t, gdb, c, "Maple Street Bakery", "Ana Reyes", "hello@maplestreet.example")
	in := askAndSignIn(t, s, box, "office@harborpine.example", laptop)
	other := askAndSignIn(t, s, box, "office@harborpine.example", phone)
	theirs := askAndSignIn(t, s, box, "hello@maplestreet.example", laptop)

	for _, tt := range []struct {
		name string
		id   uint64
		code apierr.Code
	}{
		{"the one in use", in.Session.ID, apierr.CodeValidation},
		{"another customer's", theirs.Session.ID, apierr.CodeNotFound},
		{"one that never was", theirs.Session.ID + 100, apierr.CodeNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := s.EndSession(t.Context(), &in.Principal, tt.id); codeOf(err) != tt.code {
				t.Fatalf("EndSession = %v, want %s", err, tt.code)
			}
			if n, m := len(sessionsOf(t, gdb, hp.ID)), len(sessionsOf(t, gdb, maple.ID)); n != 2 || m != 1 {
				t.Fatalf("%d and %d sessions left", n, m)
			}
		})
	}

	if err := s.EndSession(t.Context(), &in.Principal, other.Session.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(t.Context(), other.Token); codeOf(err) != apierr.CodeUnauthorized {
		t.Fatalf("the ended session = %v", err)
	}
	if _, err := s.Authenticate(t.Context(), in.Token); err != nil {
		t.Fatalf("the one in use: %v", err)
	}
	if err := s.EndSession(t.Context(), &in.Principal, other.Session.ID); codeOf(err) != apierr.CodeNotFound {
		t.Fatalf("ending it again = %v", err)
	}
	if n := len(trailOf(t, gdb)); n != 0 {
		t.Fatalf("%d entries", n)
	}
}

// Signing out everywhere else ends every other session the contact has,
// counts those that had not ended, and records how many. With none left to
// end it records nothing. Other customers' sessions are left alone.
func TestEndingTheOthers(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	maple := addCustomer(t, gdb, c, "Maple Street Bakery", "Ana Reyes", "hello@maplestreet.example")
	in := askAndSignIn(t, s, box, "office@harborpine.example", laptop)
	askAndSignIn(t, s, box, "office@harborpine.example", phone)
	askAndSignIn(t, s, box, "office@harborpine.example", tablet)
	c.advance(linkWindow)
	gone := askAndSignIn(t, s, box, "office@harborpine.example", phone)
	endedAlready(t, gdb, c, gone)
	askAndSignIn(t, s, box, "hello@maplestreet.example", laptop)

	n, err := s.EndOthers(t.Context(), &in.Principal)
	if err != nil || n != 2 {
		t.Fatalf("EndOthers = %d, %v; want 2", n, err)
	}
	if left := sessionsOf(t, gdb, hp.ID); len(left) != 1 || left[0].ID != in.Session.ID {
		t.Fatalf("left %+v", left)
	}
	if m := len(sessionsOf(t, gdb, maple.ID)); m != 1 {
		t.Fatalf("Maple Street's sessions: %d", m)
	}
	trail := trailOf(t, gdb)
	if len(trail) != 1 || trail[0].Details != `{"sessions":2}` {
		t.Fatalf("trail %+v", trail)
	}
	byDana(t, trail[0], ActionSignedOutOthers, hp.ID)

	if n, err := s.EndOthers(t.Context(), &in.Principal); err != nil || n != 0 {
		t.Fatalf("again = %d, %v", n, err)
	}
	if n := len(trailOf(t, gdb)); n != 1 {
		t.Fatalf("%d entries after ending none", n)
	}
}

// Reading or ending sessions when the database fails is a fault, and ends
// nothing: signing out everywhere else and its entry stand or fall together.
func TestSigningInWhenTheDatabaseFails(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		call  func(s *Service, in, other *SignedIn) error
		said  string
	}{
		{"reading the customer", testsupport.Fault{Op: testsupport.Query, Table: "customers"},
			func(s *Service, in, _ *SignedIn) error {
				_, err := s.SigningIn(t.Context(), &in.Principal)
				return err
			}, "read the customer"},
		{"reading the sessions", testsupport.Fault{Op: testsupport.Query, Table: "portal_sessions"},
			func(s *Service, in, _ *SignedIn) error {
				_, err := s.SigningIn(t.Context(), &in.Principal)
				return err
			}, "read the sessions"},
		{"ending one", testsupport.Fault{Op: testsupport.Delete, Table: "portal_sessions"},
			func(s *Service, in, other *SignedIn) error {
				return s.EndSession(t.Context(), &in.Principal, other.Session.ID)
			}, "end the session"},
		{"reading the others", testsupport.Fault{Op: testsupport.Query, Table: "portal_sessions"},
			func(s *Service, in, _ *SignedIn) error {
				_, err := s.EndOthers(t.Context(), &in.Principal)
				return err
			}, "read the sessions"},
		{"ending the others", testsupport.Fault{Op: testsupport.Delete, Table: "portal_sessions"},
			func(s *Service, in, _ *SignedIn) error {
				_, err := s.EndOthers(t.Context(), &in.Principal)
				return err
			}, "end the sessions"},
		{"recording their end", testsupport.Fault{Op: testsupport.Create, Table: "activity"},
			func(s *Service, in, _ *SignedIn) error {
				n, err := s.EndOthers(t.Context(), &in.Principal)
				if n != 0 {
					t.Errorf("counted %d", n)
				}
				return err
			}, "record " + ActionSignedOutOthers},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c, box := openDB(t), newClock(), &postbox{}
			s := newService(gdb, c, box)
			hp := harbor(t, gdb, c)
			in := askAndSignIn(t, s, box, "office@harborpine.example", laptop)
			other := askAndSignIn(t, s, box, "office@harborpine.example", phone)
			err := whileFailing(t, gdb, tt.fault, func() error { return tt.call(s, in, other) })
			if !errors.Is(err, testsupport.ErrInjected) || codeOf(err) != "" || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("= %v, want the failure to %s", err, tt.said)
			}
			if n := len(sessionsOf(t, gdb, hp.ID)); n != 2 {
				t.Fatalf("%d sessions left", n)
			}
			if n := len(trailOf(t, gdb)); n != 0 {
				t.Fatalf("%d entries", n)
			}
		})
	}
}
