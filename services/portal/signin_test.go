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
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/password"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// The wrong password the tests type.
const wrong = "harbor-pine-back-door"

// The right password signs the contact in, however the address is typed, and
// clears the wrong ones typed before it, which were counted on the person.
func TestSigningInWithAPassword(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c, nil)
	hp := harbor(t, gdb, c)
	choosePassword(t, gdb, c, hp, danaPassword)
	for range 2 {
		if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", wrong, false, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
			t.Fatal(err)
		}
	}
	c.advance(time.Minute)

	in, err := s.SignInWithPassword(t.Context(), " OFFICE@harborpine.example\t", danaPassword, false, phone)
	if err != nil {
		t.Fatal(err)
	}
	now := c.now()
	dana := personAt(t, gdb, hp.Email)
	if in.Customer.ID != hp.ID || in.Person.ID != dana.ID || in.Member.CustomerID != hp.ID || in.Token == "" ||
		in.Session.TokenHash != utils.HashToken(in.Token) || in.Session.PersonID != dana.ID ||
		!in.Session.ExpiresAt.Equal(now.Add(unremembered)) || in.Session.Remember || in.Session.IPAddress != phone.IP ||
		in.Person.FailedSignIns != 0 || in.Person.FailedAt != nil {
		t.Fatalf("signed in %+v", in)
	}
	if dana.FailedSignIns != 0 || dana.FailedAt != nil || dana.LockedUntil != nil {
		t.Fatalf("the person after %+v", dana)
	}
	if got := placeOf(t, gdb, hp); got.VisitedAt == nil || !got.VisitedAt.Equal(now) || dana.SignedInAt == nil ||
		!dana.SignedInAt.Equal(now) {
		t.Fatalf("visited %v, signed in at %v", got.VisitedAt, dana.SignedInAt)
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
		_, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", wrong, false, laptop)
		if codeOf(err) != apierr.CodeInvalidCredentials || !strings.Contains(err.Error(), "do not match") {
			t.Fatalf("wrong password %d = %v", i+1, err)
		}
		if got := personAt(t, gdb, hp.Email); got.FailedSignIns != i+1 || got.LockedUntil != nil {
			t.Fatalf("after wrong password %d: %d counted, locked until %v", i+1, got.FailedSignIns, got.LockedUntil)
		}
	}
	until := c.now().Add(password.LockFor)
	_, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", wrong, false, laptop)
	if codeOf(err) != apierr.CodeAccountLocked || detail(err, "until") != until {
		t.Fatalf("the fifth = %v, want the password locked until %s", err, until)
	}
	if got := personAt(t, gdb, hp.Email); got.LockedUntil == nil || !got.LockedUntil.Equal(until) {
		t.Fatalf("locked until %v", got.LockedUntil)
	}

	c.advance(password.LockFor - time.Second)
	if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, false, laptop); codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("the right password while locked = %v", err)
	}
	askAndSignIn(t, s, box, "office@harborpine.example", laptop)

	c.advance(time.Second)
	if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, false, laptop); err != nil {
		t.Fatalf("after the lock: %v", err)
	}
	if got := personAt(t, gdb, hp.Email); got.FailedSignIns != 0 || got.LockedUntil != nil {
		t.Fatalf("still %d counted, locked until %v", got.FailedSignIns, got.LockedUntil)
	}
}

// While Settings › Customer portal takes no passwords, every one is refused,
// the right one too, saying so and naming the business, and none is counted
// towards a lock; an emailed link signs in as ever, and an invitation does
// not say a password can be added. The password chosen is kept, and signs in
// again once passwords are taken again.
func TestPasswordsTurnedOff(t *testing.T) {
	gdb, c, box, r := openDB(t), newClock(), &postbox{}, newRules()
	s := newServiceWith(gdb, c, box, r)
	hp := harbor(t, gdb, c)
	choosePassword(t, gdb, c, hp, danaPassword)
	r.set(func(p *settings.Portal) { p.Passwords = false })
	for _, w := range []struct{ name, business, says string }{
		{"before the business has a name", "",
			"Signing in with a password is turned off. Email yourself a sign-in link."},
		{"once it has one", "Fjord Works",
			"Fjord Works has turned off signing in with a password. Email yourself a sign-in link."},
	} {
		t.Run(w.name, func(t *testing.T) {
			r.mu.Lock()
			r.v.General.BusinessName = w.business
			r.mu.Unlock()
			for _, typed := range []string{danaPassword, wrong} {
				_, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", typed, true, laptop)
				var ae *apierr.Error
				if !errors.As(err, &ae) || ae.Code != apierr.CodeTurnedOff || ae.Message != w.says ||
					detail(err, "setting") != "passwords" {
					t.Fatalf("signing in with %q = %v", typed, err)
				}
			}
		})
	}
	if got := personAt(t, gdb, hp.Email); got.FailedSignIns != 0 || got.PasswordHash == "" {
		t.Fatalf("with passwords off, %d counted, password kept: %t", got.FailedSignIns, got.PasswordHash != "")
	}
	if err := gdb.Transaction(func(tx *gorm.DB) error { return s.Invite(t.Context(), tx, sam, hp, c.now()) }); err != nil {
		t.Fatal(err)
	}
	if m, _ := box.last(t); m.Params["passwords"] != false {
		t.Errorf("the invitation says passwords are %v", m.Params["passwords"])
	}
	askAndSignIn(t, s, box, "office@harborpine.example", laptop)

	r.set(func(p *settings.Portal) { p.Passwords = true })
	if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, false, laptop); err != nil {
		t.Fatalf("with passwords on again: %v", err)
	}
}

// A contact who never chose a password is answered as a wrong password is,
// whatever is typed, and locked the same way.
func TestNoPasswordChosen(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c, nil)
	hp := harbor(t, gdb, c)
	for range password.FailuresToLock - 1 {
		if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, false, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
			t.Fatal(err)
		}
	}
	// Nothing typed is not even a wrong password: it is not counted.
	if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", "", false, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
		t.Fatalf("no password typed = %v", err)
	}
	if got := personAt(t, gdb, hp.Email); got.FailedSignIns != password.FailuresToLock-1 {
		t.Fatalf("%d counted, want %d", got.FailedSignIns, password.FailuresToLock-1)
	}
	if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, false, laptop); codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("the fifth = %v, want the password locked", err)
	}
}

// A person's password, its lock and the devices they sign in on are theirs,
// whichever of their customers they sign in for. Dana also keeps the books
// of Alder Dental, which comes first by name: her password signs her in to
// it, a link sent from Harbor & Pine's form signs her in to Harbor & Pine,
// both sessions are hers, and five wrong passwords lock her out of both,
// with nobody else at either customer locked with her.
func TestAPersonsPasswordSpansTheirCustomers(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	alder := addCustomer(t, gdb, c, "Alder Dental", "Lee Park", "lee@alderdental.example")
	dana := personAt(t, gdb, hp.Email)
	if _, err := people.Join(t.Context(), gdb, alder.ID, &dana, models.MemberPays, false, "Sam Ortiz", c.now()); err != nil {
		t.Fatal(err)
	}
	choosePassword(t, gdb, c, hp, danaPassword)
	choosePassword(t, gdb, c, alder, "alder-front-desk")

	in, err := s.SignInWithPassword(t.Context(), hp.Email, danaPassword, false, laptop)
	if err != nil {
		t.Fatal(err)
	}
	if in.Person.ID != dana.ID || in.Customer.ID != alder.ID {
		t.Fatalf("signed in as %q to %q, want Dana to Alder Dental, the first of hers by name", in.Person.Name,
			in.Customer.Name)
	}
	if _, err := s.SendLink(t.Context(), sam, hp.Slug, 0); err != nil {
		t.Fatal(err)
	}
	_, token := box.last(t)
	sent, err := s.SignInWithLink(t.Context(), token, laptop)
	if err != nil {
		t.Fatal(err)
	}
	if sent.Person.ID != dana.ID || sent.Customer.ID != hp.ID {
		t.Fatalf("the link signed in %q to %q, want Dana to Harbor & Pine Dental", sent.Person.Name, sent.Customer.Name)
	}
	how, err := s.SigningIn(t.Context(), &sent.Principal)
	if err != nil {
		t.Fatal(err)
	}
	var where []uint64
	for _, r := range how.Sessions {
		where = append(where, r.CustomerID)
	}
	if !slices.Equal(where, []uint64{hp.ID, alder.ID}) {
		t.Fatalf("her sessions are on customers %v, want Harbor & Pine's and Alder's", where)
	}

	for range password.FailuresToLock {
		_, err = s.SignInWithPassword(t.Context(), hp.Email, wrong, false, laptop)
	}
	if codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("the fifth wrong password = %v, want the password locked", err)
	}
	if _, err := s.SignInWithPassword(t.Context(), hp.Email, danaPassword, false, laptop); codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("her password while locked = %v, want it locked for every customer of hers", err)
	}
	if lee := personAt(t, gdb, alder.Email); lee.FailedSignIns != 0 || lee.LockedUntil != nil {
		t.Fatalf("Alder's contact: %d counted, locked until %v", lee.FailedSignIns, lee.LockedUntil)
	}
	if _, err := s.SignInWithPassword(t.Context(), alder.Email, "alder-front-desk", false, laptop); err != nil {
		t.Fatalf("Alder's contact, with her own password: %v", err)
	}
}

// Email only gets copies by email and cannot sign in. Jamie keeps the books
// of Harbor & Pine, and only gets copies from Alder Dental, which comes
// first by name: her password and her links open Harbor & Pine. Made Email
// only there too, she is answered as an address nobody has: her password is
// a wrong one, a link she asks for is not sent, one sent before no longer
// works, and the session she had ends when it is next used.
func TestEmailOnlyCannotSignIn(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	alder := addCustomer(t, gdb, c, "Alder Dental", "Lee Park", "lee@alderdental.example")
	jamie, err := people.Make(t.Context(), gdb, "Jamie Cole", "jamie.cole@bookkeeping.example", c.now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := people.Join(t.Context(), gdb, alder.ID, jamie, models.MemberEmail, false, "Sam Ortiz", c.now()); err != nil {
		t.Fatal(err)
	}
	place, err := people.Join(t.Context(), gdb, hp.ID, jamie, models.MemberPays, false, "Sam Ortiz", c.now())
	if err != nil {
		t.Fatal(err)
	}
	hash, err := password.Hash("cole-bookkeeping-books")
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.Model(jamie).Update("password_hash", hash).Error; err != nil {
		t.Fatal(err)
	}

	byLink := askAndSignIn(t, s, box, jamie.Email, laptop)
	byPassword, err := s.SignInWithPassword(t.Context(), jamie.Email, "cole-bookkeeping-books", false, phone)
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range []*SignedIn{byLink, byPassword} {
		if in.Person.ID != jamie.ID || in.Customer.ID != hp.ID || in.Member.Role != models.MemberPays {
			t.Fatalf("signed in to %q as %q, want Harbor & Pine as Pays invoices", in.Customer.Name, in.Member.Role)
		}
	}
	if err := s.AskLink(t.Context(), jamie.Email, false, laptop); err != nil {
		t.Fatal(err)
	}
	_, unused := box.last(t)

	place.Role = models.MemberEmail
	if err := people.Change(t.Context(), gdb, place, c.now()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(t.Context(), byLink.Token); codeOf(err) != apierr.CodeUnauthorized {
		t.Fatalf("her session = %v, want it ended", err)
	}
	if _, err := s.SignInWithLink(t.Context(), unused, laptop); codeOf(err) != apierr.CodeSignInLinkExpired {
		t.Fatalf("the link sent before = %v, want it expired", err)
	}
	if _, err := s.SignInWithPassword(t.Context(), jamie.Email, "cole-bookkeeping-books", false, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
		t.Fatalf("her password = %v, want it answered as a wrong one", err)
	}
	sent := len(box.all())
	if err := s.AskLink(t.Context(), jamie.Email, false, laptop); err != nil {
		t.Fatal(err)
	}
	if len(box.all()) != sent {
		t.Fatal("a link was sent to Email only")
	}
	for _, sess := range sessionsOf(t, gdb, hp.ID) {
		if sess.ID == byLink.Session.ID {
			t.Fatal("the session ended is still there")
		}
	}
}

// A password for an address nobody has is answered as a wrong one, and five
// lock the address as five lock a person's password, with nothing written.
func TestAPasswordForNobody(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c, nil)
	for range password.FailuresToLock - 1 {
		if _, err := s.SignInWithPassword(t.Context(), "nobody@harborpine.example", wrong, false, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
			t.Fatal(err)
		}
	}
	until := c.now().Add(password.LockFor)
	if _, err := s.SignInWithPassword(t.Context(), "Nobody@HarborPine.example", wrong, false, laptop); codeOf(err) != apierr.CodeAccountLocked ||
		detail(err, "until") != until {
		t.Fatalf("the fifth = %v, want the address locked until %s", err, until)
	}
	if _, err := s.SignInWithPassword(t.Context(), "nobody@harborpine.example", wrong, false, phone); codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("while locked = %v", err)
	}
	if !s.limits.Full(s.tries.Key(laptop.IP), password.FailuresToLock, failureWindow) {
		t.Fatal("the wrong passwords were not counted against the network")
	}
	if s.limits.Full(s.tries.Key(phone.IP), 1, failureWindow) {
		t.Fatal("a password refused for the lock alone was counted against the network")
	}
	var n int64
	if err := gdb.Model(&models.Person{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("%d people, %v", n, err)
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
	if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", wrong, false, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
		t.Fatalf("a wrong password = %v", err)
	}
	before := footprint(t, gdb, hp.ID)
	_, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, false, laptop)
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
			if _, err := s.SignInWithPassword(t.Context(), tt.email, tt.plain, false, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
				t.Fatalf("SignInWithPassword = %v", err)
			}
		})
	}
	unchanged(t, gdb, hp.ID, before)
	if s.limits.Full(s.tries.Key(laptop.IP), 1, failureWindow) {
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
		if _, err := s.SignInWithPassword(t.Context(), email, wrong, false, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
			t.Fatalf("%s = %v", email, err)
		}
		c.advance(time.Second)
	}
	before := footprint(t, gdb, hp.ID)
	if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, false, laptop); codeOf(err) != apierr.CodeRateLimited {
		t.Fatalf("SignInWithPassword = %v, want the network told to wait", err)
	}
	unchanged(t, gdb, hp.ID, before)
	if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, false, phone); err != nil {
		t.Fatalf("from another network = %v", err)
	}
}

// The addresses of one IPv6 line are one network, for the wrong passwords
// it sends and the sign-in links it asks for alike, and the next line is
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
			_, err := s.SignInWithPassword(t.Context(), fmt.Sprintf("nobody%d@harborpine.example", i), wrong, false, from)
			return err
		}, apierr.CodeInvalidCredentials, func(s *Service, from Client) error {
			_, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, false, from)
			return err
		}},
		{"sign-in links", linksPerNetwork, func(s *Service, from Client, i int) error {
			return s.AskLink(t.Context(), fmt.Sprintf("nobody%d@harborpine.example", i), false, from)
		}, "", func(s *Service, from Client) error {
			return s.AskLink(t.Context(), "office@harborpine.example", false, from)
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c, &postbox{})
			choosePassword(t, gdb, c, harbor(t, gdb, c), danaPassword)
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

// A stored hash that cannot be read refuses the password without counting
// it, as no password could match it; a link still signs the contact in.
func TestAHashThatCannotBeRead(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	setHash(t, gdb, hp, "$argon2id$v=19$not-a-hash")
	before := footprint(t, gdb, hp.ID)
	if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, false, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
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
			in, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", tt.plain, false, laptop)
			if err != nil {
				t.Fatal(err)
			}
			got := personAt(t, gdb, hp.Email)
			if in.Person.PasswordHash != got.PasswordHash || (got.PasswordHash != cheap) != tt.redone {
				t.Fatalf("the hash after = %q, was %q", got.PasswordHash, cheap)
			}
			if tt.redone && password.NeedsRehash(got.PasswordHash) {
				t.Fatalf("redone at less than today's cost: %q", got.PasswordHash)
			}
			if err := password.Verify(tt.plain, got.PasswordHash); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// A sign-in given up while its password waits its turn to be checked, or to
// be hashed again, is a fault, not a wrong password: nothing is counted
// against the person, the address or the network.
func TestASignInGivenUpWhileItsPasswordWaits(t *testing.T) {
	tests := []struct {
		name, email string
		// rehash stores a hash to be made again, and gives the sign-in up
		// once the password has been checked, as it waits to hash it again;
		// otherwise it is given up as it waits to check the password, once
		// table has been read reads times, the last read before it: for a
		// customer's person, their places, read for their customers and
		// again on their own; for an address nobody has, the person not
		// found.
		rehash bool
		table  string
		reads  int
	}{
		{"a customer's", "office@harborpine.example", false, "customer_people", 2},
		{"nobody's", "nobody@harborpine.example", false, "people", 1},
		{"one to hash again", "office@harborpine.example", true, "", 0},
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
					_, err := s.SignInWithPassword(ctx, tt.email, danaPassword, false, laptop)
					return err
				})
			} else {
				ctx := givenUpAfterReading(t, gdb, tt.table, tt.reads)
				allTurnsTaken(s)
				_, err = s.SignInWithPassword(ctx, tt.email, danaPassword, false, laptop)
			}
			if !errors.Is(err, context.Canceled) || codeOf(err) != "" {
				t.Fatalf("SignInWithPassword = %v, want it given up", err)
			}
			unchanged(t, gdb, hp.ID, before)
			if l := s.unknown.Get(utils.FoldEmail(tt.email)); l.Failures != 0 {
				t.Fatalf("%d wrong passwords counted against the address", l.Failures)
			}
			if s.limits.Full(s.tries.Key(laptop.IP), 1, failureWindow) {
				t.Fatal("counted against the network")
			}
		})
	}
}

// A change made to the person, or to their customer, while the password is
// checked, before the sign-in reads them again to sign in, is answered as
// that change says, and starts no session. The people table has been read
// twice by then: the person found by the address, and read in their turn.
func TestASignInLosesToAChangeMadeMeanwhile(t *testing.T) {
	c := newClock()
	other, err := password.Hash("another-good-one-99")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		// change is what another request changes meanwhile, through tx.
		change func(tx *gorm.DB, hp *models.Customer, dana uint64) error
		code   apierr.Code
	}{
		{"its password changed", func(tx *gorm.DB, _ *models.Customer, dana uint64) error {
			return tx.Model(&models.Person{}).Where("id = ?", dana).Update("password_hash", other).Error
		}, apierr.CodeInvalidCredentials},
		{"its password taken away", func(tx *gorm.DB, _ *models.Customer, dana uint64) error {
			return tx.Model(&models.Person{}).Where("id = ?", dana).Update("password_hash", "").Error
		}, apierr.CodeInvalidCredentials},
		{"locked", func(tx *gorm.DB, _ *models.Customer, dana uint64) error {
			return tx.Model(&models.Person{}).Where("id = ?", dana).Update("locked_until", c.now().Add(password.LockFor)).Error
		}, apierr.CodeAccountLocked},
		{"the customer archived", func(tx *gorm.DB, hp *models.Customer, _ uint64) error {
			return tx.Model(&models.Customer{}).Where("id = ?", hp.ID).Update("archived_at", c.now()).Error
		}, apierr.CodeForbidden},
		{"taken out of the customer", func(tx *gorm.DB, hp *models.Customer, dana uint64) error {
			return tx.Where("customer_id = ? AND person_id = ?", hp.ID, dana).Delete(&models.Membership{}).Error
		}, apierr.CodeInvalidCredentials},
		{"deleted", func(tx *gorm.DB, _ *models.Customer, dana uint64) error {
			return tx.Delete(&models.Person{}, dana).Error
		}, apierr.CodeInvalidCredentials},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb := openDB(t)
			s := newService(gdb, c, nil)
			hp := harbor(t, gdb, c)
			choosePassword(t, gdb, c, hp, danaPassword)
			dana := personAt(t, gdb, hp.Email)
			if err := changedWhileChecking(t, s, func() {
				if err := tt.change(gdb.Session(&gorm.Session{NewDB: true}), hp, dana.ID); err != nil {
					t.Errorf("the change meanwhile: %v", err)
				}
			}, func() error {
				_, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, false, laptop)
				return err
			}); codeOf(err) != tt.code {
				t.Fatalf("SignInWithPassword = %v, want %s", err, tt.code)
			}
			if n := len(sessionsOf(t, gdb, hp.ID)); n != 0 {
				t.Fatalf("%d sessions", n)
			}
		})
	}
}

// A wrong password for a person deleted while it was checked is answered as
// a wrong password, with nothing to count it on.
func TestAWrongPasswordForAPersonDeletedMeanwhile(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c, nil)
	hp := harbor(t, gdb, c)
	choosePassword(t, gdb, c, hp, danaPassword)
	dana := personAt(t, gdb, hp.Email)
	if err := changedWhileChecking(t, s, func() {
		if err := gdb.Session(&gorm.Session{NewDB: true}).Delete(&models.Person{}, dana.ID).Error; err != nil {
			t.Errorf("delete: %v", err)
		}
	}, func() error {
		_, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", wrong, false, laptop)
		return err
	}); codeOf(err) != apierr.CodeInvalidCredentials {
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
		// The person is found by their address, read in their turn, and
		// read again, locked, to count it.
		{"reading the person to count it", testsupport.Fault{Op: testsupport.Query, Table: "people", After: 2}},
		{"counting it", testsupport.Fault{Op: testsupport.Update, Table: "people"}},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c, nil)
			hp := harbor(t, gdb, c)
			choosePassword(t, gdb, c, hp, danaPassword)
			before := footprint(t, gdb, hp.ID)
			err := whileFailing(t, gdb, tt.fault, func() error {
				_, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", wrong, false, laptop)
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
		testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Update, Table: "people"})
		for i := 1; i <= password.FailuresToLock; i++ {
			want := apierr.CodeInvalidCredentials
			if i == password.FailuresToLock {
				want = apierr.CodeAccountLocked
			}
			_, known := s.SignInWithPassword(ctx, "office@harborpine.example", wrong, false, laptop)
			_, unknown := s.SignInWithPassword(ctx, "nobody@harborpine.example", wrong, false, phone)
			if codeOf(known) != want || codeOf(unknown) != want {
				t.Fatalf("wrong password %d: %v and %v, want %s for both", i, known, unknown, want)
			}
		}
	})
	if _, err := s.SignInWithPassword(ctx, "office@harborpine.example", danaPassword, false, laptop); codeOf(err) != apierr.CodeAccountLocked {
		t.Fatalf("the right password while locked = %v", err)
	}
	c.advance(time.Hour)
	if _, err := s.SignInWithPassword(ctx, "office@harborpine.example", danaPassword, false, laptop); err != nil {
		t.Fatalf("once the lock has ended = %v", err)
	}
}

// The right password that cannot sign in, at whichever step, is a fault, and
// leaves the customer and the person as they were: no session, and the
// wrong passwords before it still counted.
func TestASignInThatCannotBeSaved(t *testing.T) {
	steps := []struct {
		name, said string
		fault      testsupport.Fault
	}{
		{"finding the person", "read the person", testsupport.Fault{Op: testsupport.Query, Table: "people"}},
		{"finding their customers", "read the person's customers", testsupport.Fault{Op: testsupport.Query, Table: "customers"}},
		{"finding their places", "read the person's places",
			testsupport.Fault{Op: testsupport.Query, Table: "customer_people"}},
		{"reading them in their turn", "read the person", testsupport.Fault{Op: testsupport.Query, Table: "people", After: 1}},
		{"reading them again, locked", "read the person", testsupport.Fault{Op: testsupport.Query, Table: "people", After: 2}},
		{"finding their customers again", "read the person's customers",
			testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1}},
		{"finding their places again", "read the person's places",
			testsupport.Fault{Op: testsupport.Query, Table: "customer_people", After: 1}},
		{"noting the sign-in", "note the sign-in", testsupport.Fault{Op: testsupport.Update, Table: "people"}},
		{"starting the session", "start the session", testsupport.Fault{Op: testsupport.Create, Table: "portal_sessions"}},
		{"noting when they signed in", "note when they signed in",
			testsupport.Fault{Op: testsupport.Update, Table: "people", After: 1}},
		{"noting the visit", "note the visit", testsupport.Fault{Op: testsupport.Update, Table: "customer_people"}},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c, nil)
			hp := harbor(t, gdb, c)
			choosePassword(t, gdb, c, hp, danaPassword)
			if _, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", wrong, false, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
				t.Fatal(err)
			}
			c.advance(time.Minute)
			before := footprint(t, gdb, hp.ID)
			err := whileFailing(t, gdb, tt.fault, func() error {
				_, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, false, laptop)
				return err
			})
			if !errors.Is(err, testsupport.ErrInjected) || codeOf(err) != "" || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("SignInWithPassword = %v, want the failure to %s", err, tt.said)
			}
			unchanged(t, gdb, hp.ID, before)
		})
	}
}
