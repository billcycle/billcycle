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
	"fmt"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/password"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// The wrong password the tests type.
const wrong = "harbor-pine-back-door"

// The right password signs the contact in, however the address is typed, and
// clears the wrong ones typed before it.
func TestSigningInWithAPassword(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c, nil)
	hp := harbor(t, gdb, c)
	choosePassword(t, gdb, c, hp, danaPassword)
	for range 2 {
		if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", wrong, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
			t.Fatal(err)
		}
	}
	c.advance(time.Minute)

	in, err := s.SignInWithPassword(t.Context(), " OFFICE@harborpine.example\t", danaPassword, phone)
	if err != nil {
		t.Fatal(err)
	}
	now := c.now()
	if in.Customer.ID != hp.ID || in.Token == "" || in.Session.TokenHash != utils.HashToken(in.Token) ||
		!in.Session.ExpiresAt.Equal(now.Add(SessionFor)) || in.Session.IPAddress != phone.IP ||
		in.Customer.PortalFailedSignIns != 0 || in.Customer.PortalFailedAt != nil {
		t.Fatalf("signed in %+v", in)
	}
	got := reload(t, gdb, hp.ID)
	if got.PortalFailedSignIns != 0 || got.PortalFailedAt != nil || got.PortalLockedUntil != nil ||
		got.PortalVisitedAt == nil || !got.PortalVisitedAt.Equal(now) {
		t.Fatalf("the customer after %+v", got)
	}
	if sessions := sessionsOf(t, gdb, hp.ID); len(sessions) != 1 || sessions[0].ID != in.Session.ID {
		t.Fatalf("sessions %+v", sessions)
	}
}

// Five wrong passwords in a row lock the password for fifteen minutes, saying
// until when, the right one included; an emailed link still works, and the
// password does again once the lock is over.
func TestWrongPasswordsLockThePassword(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	choosePassword(t, gdb, c, hp, danaPassword)
	for i := range password.FailuresToLock - 1 {
		_, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", wrong, laptop)
		if codeOf(err) != apierr.CodeInvalidCredentials || !strings.Contains(err.Error(), "do not match") {
			t.Fatalf("wrong password %d = %v", i+1, err)
		}
		if got := reload(t, gdb, hp.ID); got.PortalFailedSignIns != i+1 || got.PortalLockedUntil != nil {
			t.Fatalf("after wrong password %d: %d counted, locked until %v", i+1, got.PortalFailedSignIns, got.PortalLockedUntil)
		}
	}
	until := c.now().Add(password.LockFor)
	_, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", wrong, laptop)
	if codeOf(err) != apierr.CodeAccountLocked || detail(err, "until") != until {
		t.Fatalf("the fifth = %v, want the password locked until %s", err, until)
	}
	if got := reload(t, gdb, hp.ID); got.PortalLockedUntil == nil || !got.PortalLockedUntil.Equal(until) {
		t.Fatalf("locked until %v", got.PortalLockedUntil)
	}

	c.advance(password.LockFor - time.Second)
	if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, laptop); codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("the right password while locked = %v", err)
	}
	askAndSignIn(t, s, box, "office@harborpine.example", laptop)

	c.advance(time.Second)
	if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, laptop); err != nil {
		t.Fatalf("after the lock: %v", err)
	}
	if got := reload(t, gdb, hp.ID); got.PortalFailedSignIns != 0 || got.PortalLockedUntil != nil {
		t.Fatalf("still %d counted, locked until %v", got.PortalFailedSignIns, got.PortalLockedUntil)
	}
}

// A contact who never chose a password is answered as a wrong password is,
// whatever is typed, and locked the same way.
func TestNoPasswordChosen(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c, nil)
	hp := harbor(t, gdb, c)
	for range password.FailuresToLock - 1 {
		if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
			t.Fatal(err)
		}
	}
	// Nothing typed is not even a wrong password: it is not counted.
	if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", "", laptop); codeOf(err) != apierr.CodeInvalidCredentials {
		t.Fatalf("no password typed = %v", err)
	}
	if got := reload(t, gdb, hp.ID); got.PortalFailedSignIns != password.FailuresToLock-1 {
		t.Fatalf("%d counted, want %d", got.PortalFailedSignIns, password.FailuresToLock-1)
	}
	if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, laptop); codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("the fifth = %v, want the password locked", err)
	}
}

// A password for an address nobody has is answered as a wrong one, and five
// lock the address as five lock a customer's password, with nothing written.
func TestAPasswordForNobody(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c, nil)
	for range password.FailuresToLock - 1 {
		if _, err := s.SignInWithPassword(t.Context(), "nobody@harborpine.example", wrong, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
			t.Fatal(err)
		}
	}
	until := c.now().Add(password.LockFor)
	if _, err := s.SignInWithPassword(t.Context(), "Nobody@HarborPine.example", wrong, laptop); codeOf(err) != apierr.CodeAccountLocked ||
		detail(err, "until") != until {
		t.Fatalf("the fifth = %v, want the address locked until %s", err, until)
	}
	if _, err := s.SignInWithPassword(t.Context(), "nobody@harborpine.example", wrong, phone); codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("while locked = %v", err)
	}
	if !s.limits.Full(networkKey(laptop), password.FailuresToLock, failureWindow) {
		t.Fatal("the wrong passwords were not counted against the network")
	}
	if s.limits.Full(networkKey(phone), 1, failureWindow) {
		t.Fatal("a password refused for the lock alone was counted against the network")
	}
	var n int64
	if err := gdb.Model(&models.Customer{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("%d customers, %v", n, err)
	}
}

// An archived customer's contact is told the account is closed, but only
// once the right password has been typed: a wrong one is just wrong.
func TestAnArchivedCustomersPassword(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c, nil)
	hp := harbor(t, gdb, c)
	choosePassword(t, gdb, c, hp, danaPassword)
	archive(t, gdb, c, hp)
	if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", wrong, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
		t.Fatalf("a wrong password = %v", err)
	}
	before := footprint(t, gdb, hp.ID)
	_, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, laptop)
	if codeOf(err) != apierr.CodeForbidden || !strings.Contains(err.Error(), "closed") {
		t.Fatalf("the right password = %v, want the account closed", err)
	}
	unchanged(t, gdb, hp.ID, before)
}

// What cannot be an email and a password is answered as a wrong password,
// unchecked and uncounted.
func TestWhatIsNotAPassword(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c, nil)
	hp := harbor(t, gdb, c)
	choosePassword(t, gdb, c, hp, danaPassword)
	before := footprint(t, gdb, hp.ID)
	tests := []struct{ name, email, plain string }{
		{"no address", "  ", danaPassword},
		{"too long an address", strings.Repeat("a", 250) + "@harborpine.example", danaPassword},
		{"no password", "office@harborpine.example", ""},
		{"too long a password", "office@harborpine.example", strings.Repeat("p", password.MaxLength+1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := s.SignInWithPassword(t.Context(), tt.email, tt.plain, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
				t.Fatalf("SignInWithPassword = %v", err)
			}
		})
	}
	unchanged(t, gdb, hp.ID, before)
	if s.limits.Full(networkKey(laptop), 1, failureWindow) {
		t.Fatal("counted against the network")
	}
}

// A network that has sent too many wrong passwords is told to wait, the
// right one unchecked; another network is not.
func TestPasswordsFromABusyNetwork(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c, nil)
	hp := harbor(t, gdb, c)
	choosePassword(t, gdb, c, hp, danaPassword)
	// Each to an address of its own, as a network trying many would: one
	// address locks after five, and is then refused without being counted.
	for i := range failuresPerNetwork {
		email := fmt.Sprintf("nobody%d@harborpine.example", i)
		if _, err := s.SignInWithPassword(t.Context(), email, wrong, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
			t.Fatalf("%s = %v", email, err)
		}
		c.advance(time.Second)
	}
	before := footprint(t, gdb, hp.ID)
	if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, laptop); codeOf(err) != apierr.CodeRateLimited {
		t.Fatalf("SignInWithPassword = %v, want the network told to wait", err)
	}
	unchanged(t, gdb, hp.ID, before)
	if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, phone); err != nil {
		t.Fatalf("from another network = %v", err)
	}
}

// A stored hash that cannot be read refuses the password without counting
// it, as no password could match it; a link still signs the contact in.
func TestAHashThatCannotBeRead(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	setHash(t, gdb, hp, "$argon2id$v=19$not-a-hash")
	before := footprint(t, gdb, hp.ID)
	if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
		t.Fatalf("SignInWithPassword = %v", err)
	}
	unchanged(t, gdb, hp.ID, before)
	askAndSignIn(t, s, box, "office@harborpine.example", laptop)
}

// A hash made at less than today's cost is made again at the sign-in that
// has the password at hand, unless today's rules would refuse the password,
// when the old hash is kept and still signs in.
func TestACheaperHashIsRedone(t *testing.T) {
	tests := []struct {
		name, plain string
		redone      bool
	}{
		{"a password today's rules take", danaPassword, true},
		{"one they refuse", "pine", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c, nil)
			hp := harbor(t, gdb, c)
			cheap := cheapHash(tt.plain)
			setHash(t, gdb, hp, cheap)
			in, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", tt.plain, laptop)
			if err != nil {
				t.Fatal(err)
			}
			got := reload(t, gdb, hp.ID)
			if in.Customer.PortalPasswordHash != got.PortalPasswordHash || (got.PortalPasswordHash != cheap) != tt.redone {
				t.Fatalf("the hash after = %q, was %q", got.PortalPasswordHash, cheap)
			}
			if tt.redone && password.NeedsRehash(got.PortalPasswordHash) {
				t.Fatalf("redone at less than today's cost: %q", got.PortalPasswordHash)
			}
			if err := password.Verify(tt.plain, got.PortalPasswordHash); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// A sign-in given up while its password waits its turn to be checked, or to
// be hashed again, is a fault, not a wrong password: nothing is counted
// against the customer, the address or the network.
func TestASignInGivenUpWhileItsPasswordWaits(t *testing.T) {
	tests := []struct {
		name, email string
		// rehash stores a hash to be made again, and gives the sign-in up
		// once the password has been checked, as it waits to hash it again;
		// otherwise it is given up once the customer, or the lack of one,
		// has been read, as it waits to check the password.
		rehash bool
	}{
		{"a customer's", "office@harborpine.example", false},
		{"nobody's", "nobody@harborpine.example", false},
		{"one to hash again", "office@harborpine.example", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c, nil)
			hp := harbor(t, gdb, c)
			choosePassword(t, gdb, c, hp, danaPassword)
			before := footprint(t, gdb, hp.ID)
			var err error
			if tt.rehash {
				setHash(t, gdb, hp, cheapHash(danaPassword))
				before = footprint(t, gdb, hp.ID)
				err = givenUpAfterHashing(t, s, 1, func(ctx context.Context) error {
					_, err := s.SignInWithPassword(ctx, tt.email, danaPassword, laptop)
					return err
				})
			} else {
				ctx := givenUpAfterReading(t, gdb, "customers", 1)
				allTurnsTaken(s)
				_, err = s.SignInWithPassword(ctx, tt.email, danaPassword, laptop)
			}
			if !errors.Is(err, context.Canceled) || codeOf(err) != "" {
				t.Fatalf("SignInWithPassword = %v, want it given up", err)
			}
			unchanged(t, gdb, hp.ID, before)
			if l := s.unknown.Get(utils.FoldEmail(tt.email)); l.Failures != 0 {
				t.Fatalf("%d wrong passwords counted against the address", l.Failures)
			}
			if s.limits.Full(networkKey(laptop), 1, failureWindow) {
				t.Fatal("counted against the network")
			}
		})
	}
}

// A change made to the customer while its password is checked, before the
// sign-in reads it again to sign in, is answered as that change says, and
// starts no session.
func TestASignInLosesToAChangeMadeMeanwhile(t *testing.T) {
	c := newClock()
	other, err := password.Hash("another-good-one-99")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		// change is what another request changes meanwhile; nil deletes the
		// customer.
		change map[string]any
		code   apierr.Code
	}{
		{"its password changed", map[string]any{"portal_password_hash": other}, apierr.CodeInvalidCredentials},
		{"its password taken away", map[string]any{"portal_password_hash": ""}, apierr.CodeInvalidCredentials},
		{"locked", map[string]any{"portal_locked_until": c.now().Add(password.LockFor)}, apierr.CodeAccountLocked},
		{"archived", map[string]any{"archived_at": c.now()}, apierr.CodeForbidden},
		{"deleted", nil, apierr.CodeInvalidCredentials},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb := openDB(t)
			s := newService(gdb, c, nil)
			hp := harbor(t, gdb, c)
			choosePassword(t, gdb, c, hp, danaPassword)
			onRead(t, gdb, "customers", 2, false, func(*gorm.DB) {
				q := gdb.Session(&gorm.Session{NewDB: true}).Model(&models.Customer{}).Where("id = ?", hp.ID)
				var err error
				if tt.change == nil {
					err = gdb.Session(&gorm.Session{NewDB: true}).Delete(&models.Customer{}, hp.ID).Error
				} else {
					err = q.Updates(tt.change).Error
				}
				if err != nil {
					t.Errorf("the change meanwhile: %v", err)
				}
			})
			if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, laptop); codeOf(err) != tt.code {
				t.Fatalf("SignInWithPassword = %v, want %s", err, tt.code)
			}
			if n := len(sessionsOf(t, gdb, hp.ID)); n != 0 {
				t.Fatalf("%d sessions", n)
			}
		})
	}
}

// A wrong password for a customer deleted while it was checked is answered
// as a wrong password, with nothing to count it on.
func TestAWrongPasswordForACustomerDeletedMeanwhile(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c, nil)
	hp := harbor(t, gdb, c)
	choosePassword(t, gdb, c, hp, danaPassword)
	onRead(t, gdb, "customers", 2, false, func(*gorm.DB) {
		if err := gdb.Session(&gorm.Session{NewDB: true}).Delete(&models.Customer{}, hp.ID).Error; err != nil {
			t.Errorf("delete: %v", err)
		}
	})
	if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", wrong, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
		t.Fatalf("SignInWithPassword = %v", err)
	}
}

// A wrong password the database cannot count, at whichever step, is
// answered as one for an address nobody has is: a fault here, where such an
// address is refused as a wrong password, would tell anybody guessing while
// writes fail who is a customer. Nothing is written; the wrong password is
// counted in memory instead.
func TestAWrongPasswordThatCannotBeCounted(t *testing.T) {
	steps := []struct {
		name  string
		fault testsupport.Fault
	}{
		// The customer is read to check the password, and again, locked, to
		// count it.
		{"reading the customer to count it", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1}},
		{"counting it", testsupport.Fault{Op: testsupport.Update, Table: "customers"}},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c, nil)
			hp := harbor(t, gdb, c)
			choosePassword(t, gdb, c, hp, danaPassword)
			before := footprint(t, gdb, hp.ID)
			err := whileFailing(t, gdb, tt.fault, func() error {
				_, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", wrong, laptop)
				return err
			})
			if codeOf(err) != apierr.CodeInvalidCredentials {
				t.Fatalf("SignInWithPassword = %v, want the answer to a wrong password", err)
			}
			unchanged(t, gdb, hp.ID, before)
		})
	}
}

// Counted in memory, five wrong passwords in a row lock the password as five
// counted in the database do, with an address nobody has answered alike at
// each; the lock holds against the right password until it ends.
func TestWrongPasswordsCountedInMemoryLock(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c, nil)
	hp := harbor(t, gdb, c)
	choosePassword(t, gdb, c, hp, danaPassword)
	ctx := t.Context()
	t.Run("writes failing", func(t *testing.T) {
		testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Update, Table: "customers"})
		for i := 1; i <= password.FailuresToLock; i++ {
			want := apierr.CodeInvalidCredentials
			if i == password.FailuresToLock {
				want = apierr.CodeAccountLocked
			}
			_, known := s.SignInWithPassword(ctx, "office@harborpine.example", wrong, laptop)
			_, unknown := s.SignInWithPassword(ctx, "nobody@harborpine.example", wrong, phone)
			if codeOf(known) != want || codeOf(unknown) != want {
				t.Fatalf("wrong password %d: %v and %v, want %s for both", i, known, unknown, want)
			}
		}
	})
	if _, err := s.SignInWithPassword(ctx, "office@harborpine.example", danaPassword, laptop); codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("the right password while locked = %v", err)
	}
	c.advance(time.Hour)
	if _, err := s.SignInWithPassword(ctx, "office@harborpine.example", danaPassword, laptop); err != nil {
		t.Fatalf("once the lock has ended = %v", err)
	}
}

// The right password that cannot sign in, at whichever step, is a fault, and
// leaves the customer as it was: no session, and the wrong passwords before
// it still counted.
func TestASignInThatCannotBeSaved(t *testing.T) {
	steps := []struct {
		name, said string
		fault      testsupport.Fault
	}{
		{"finding the customer", "read the customer", testsupport.Fault{Op: testsupport.Query, Table: "customers"}},
		{"reading it again, locked", "read the customer", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1}},
		{"noting the sign-in", "note the sign-in", testsupport.Fault{Op: testsupport.Update, Table: "customers"}},
		{"starting the session", "start the session", testsupport.Fault{Op: testsupport.Create, Table: "portal_sessions"}},
		{"noting the visit", "note the visit", testsupport.Fault{Op: testsupport.Update, Table: "customers", After: 1}},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c, nil)
			hp := harbor(t, gdb, c)
			choosePassword(t, gdb, c, hp, danaPassword)
			if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", wrong, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
				t.Fatal(err)
			}
			c.advance(time.Minute)
			before := footprint(t, gdb, hp.ID)
			err := whileFailing(t, gdb, tt.fault, func() error {
				_, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, laptop)
				return err
			})
			if !errors.Is(err, testsupport.ErrInjected) || codeOf(err) != "" || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("SignInWithPassword = %v, want the failure to %s", err, tt.said)
			}
			unchanged(t, gdb, hp.ID, before)
		})
	}
}
