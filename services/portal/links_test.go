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
	billmail "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// A link asked for goes to the contact, in their customer's language, and
// works once within fifteen minutes; only its token's hash is kept.
func TestALinkIsSent(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)

	// Typed with spaces round it, and in capitals, as people do.
	if err := s.AskLink(t.Context(), "  Office@HarborPine.example ", false, laptop); err != nil {
		t.Fatal(err)
	}
	m, token := box.last(t)
	if m.Template != billmail.TemplateSignInLink || m.Language != "en" || m.To.Name != "Dana Whitlock" ||
		m.To.Address != "office@harborpine.example" || m.CustomerID == nil || *m.CustomerID != hp.ID || m.StaffID != nil ||
		m.Expires == nil || !m.Expires.Equal(c.now().Add(fifteenMinutes)) {
		t.Fatalf("queued %+v", m)
	}
	if m.Params["customer"] != "Harbor & Pine Dental" || m.Params["first"] != "Dana" || m.Params["minutes"] != 15 ||
		m.Params["link"] != linkPage+"#"+token {
		t.Fatalf("params %v", m.Params)
	}
	links := linksOf(t, gdb, hp.ID)
	if len(links) != 1 || links[0].TokenHash != utils.HashToken(token) || links[0].Email != "office@harborpine.example" ||
		links[0].Purpose != models.SignInAsked || !links[0].ExpiresAt.Equal(c.now().Add(fifteenMinutes)) || links[0].UsedAt != nil {
		t.Fatalf("links %+v", links)
	}
}

// Asking for a link answers alike for an address no contact has and for an
// archived customer's, and sends nothing to either.
func TestALinkIsNotSentToNobody(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	gone := addCustomer(t, gdb, c, "Copperline Logistics", "Marcus Bell", "ap@copperline.example")
	archive(t, gdb, c, gone)
	for _, email := range []string{"nobody@harborpine.example", "ap@copperline.example"} {
		if err := s.AskLink(t.Context(), email, false, laptop); err != nil {
			t.Fatalf("AskLink(%s) = %v, want the answer a link sent has", email, err)
		}
	}
	if sent := box.all(); len(sent) != 0 {
		t.Fatalf("sent %+v", sent)
	}
	if links := linksOf(t, gdb, gone.ID); len(links) != 0 {
		t.Fatalf("links %+v", links)
	}
}

// Only an address is taken.
func TestALinkNeedsAnAddress(t *testing.T) {
	s := newService(openDB(t), newClock(), &postbox{})
	for _, email := range []string{"", "   ", "harborpine.example", "Dana <office@harborpine.example>",
		strings.Repeat("a", 250) + "@harborpine.example"} {
		err := s.AskLink(t.Context(), email, false, laptop)
		if codeOf(err) != apierr.CodeValidation || detail(err, "field") != "email" {
			t.Fatalf("AskLink(%q) = %v, want the email refused", email, err)
		}
	}
}

// Asking for a sign-in link is answered as long after it was asked for
// whoever has the address, and whatever was done: the time an answer takes
// says no more than its words. A request given up is waited for no longer.
func TestAskingForALinkTakesAsLongForEverybody(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	harbor(t, gdb, c)
	for i, tt := range []struct {
		name, email string
		// before is how many times it was asked for already.
		before, sent int
	}{
		{"somebody", "office@harborpine.example", 0, 1},
		{"nobody", "nobody@harborpine.example", 0, 0},
		{"somebody asked for too often", "office@harborpine.example", linksPerAddress, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			from := Client{IP: fmt.Sprintf("192.0.2.%d", i+1)}
			held := &waits{}
			s.wait = held.wait
			for range tt.before {
				if err := s.AskLink(t.Context(), tt.email, false, from); err != nil {
					t.Fatal(err)
				}
			}
			held.asked = nil
			before, came := len(box.all()), time.Now()
			if err := s.AskLink(t.Context(), tt.email, false, from); err != nil {
				t.Fatal(err)
			}
			took := time.Since(came)
			if len(held.asked) != 1 || held.asked[0] > utils.AnswerAfter || held.asked[0]+took < utils.AnswerAfter {
				t.Fatalf("answered after %s and a wait of %s, want %s in all", took, held.asked, utils.AnswerAfter)
			}
			if sent := len(box.all()) - before; sent != tt.sent {
				t.Fatalf("%d sent, want %d", sent, tt.sent)
			}
			held.gone = context.Canceled
			if err := s.AskLink(t.Context(), tt.email, false, from); !errors.Is(err, context.Canceled) {
				t.Fatalf("given up = %v", err)
			}
		})
	}
}

// Three links to one address in a quarter of an hour, and ten from one
// network: past the first, nothing more is sent, saying nothing of it; past
// the second, the network is told to wait.
func TestLinksAskedForAreBounded(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	harbor(t, gdb, c)
	for i := range linksPerAddress + 2 {
		if err := s.AskLink(t.Context(), "office@harborpine.example", false, laptop); err != nil {
			t.Fatalf("ask %d: %v", i+1, err)
		}
	}
	if n := len(box.all()); n != linksPerAddress {
		t.Fatalf("%d sent, want %d", n, linksPerAddress)
	}
	// The rest of the network's ten, to addresses nobody has, then one more.
	for i := linksPerAddress + 2; i < linksPerNetwork; i++ {
		if err := s.AskLink(t.Context(), "nobody@harborpine.example", false, laptop); err != nil {
			t.Fatalf("ask %d: %v", i+1, err)
		}
	}
	if err := s.AskLink(t.Context(), "office@harborpine.example", false, laptop); codeOf(err) != apierr.CodeRateLimited {
		t.Fatalf("ask %d = %v, want the network told to wait", linksPerNetwork+1, err)
	}
	// Another network, after the quarter of an hour, gets one again.
	c.advance(linkWindow)
	if err := s.AskLink(t.Context(), "office@harborpine.example", false, phone); err != nil {
		t.Fatal(err)
	}
	if n := len(box.all()); n != linksPerAddress+1 {
		t.Fatalf("%d sent, want %d", n, linksPerAddress+1)
	}
}

// A link signs in once: a session for the contact, the link spent, and the
// visit noted.
func TestSigningInWithALink(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	if err := s.AskLink(t.Context(), "office@harborpine.example", false, laptop); err != nil {
		t.Fatal(err)
	}
	_, token := box.last(t)
	c.advance(10 * time.Minute)

	in, err := s.SignInWithLink(t.Context(), token, laptop)
	if err != nil {
		t.Fatal(err)
	}
	now := c.now()
	if in.Customer.ID != hp.ID || in.Token == "" || in.Session.TokenHash != utils.HashToken(in.Token) ||
		!in.Session.ExpiresAt.Equal(now.Add(unremembered)) || in.Session.Remember || in.Session.IPAddress != laptop.IP ||
		in.Session.UserAgent != laptop.UserAgent || in.Member.VisitedAt == nil || !in.Member.VisitedAt.Equal(now) ||
		in.Person.SignedInAt == nil || !in.Person.SignedInAt.Equal(now) {
		t.Fatalf("signed in %+v", in)
	}
	if got := placeOf(t, gdb, hp); got.VisitedAt == nil || !got.VisitedAt.Equal(now) {
		t.Fatalf("visited %v", got.VisitedAt)
	}
	if got := personAt(t, gdb, hp.Email); got.SignedInAt == nil || !got.SignedInAt.Equal(now) {
		t.Fatalf("signed in at %v", got.SignedInAt)
	}
	if links := linksOf(t, gdb, hp.ID); links[0].UsedAt == nil || !links[0].UsedAt.Equal(now) {
		t.Fatalf("the link %+v", links[0])
	}
	if sessions := sessionsOf(t, gdb, hp.ID); len(sessions) != 1 || sessions[0].ID != in.Session.ID {
		t.Fatalf("sessions %+v", sessions)
	}

	// Once used, it says so, with the address to send a new one to.
	_, err = s.SignInWithLink(t.Context(), token, phone)
	if codeOf(err) != apierr.CodeSignInLinkExpired || detail(err, "email") != "office@harborpine.example" {
		t.Fatalf("used again = %v, want it expired, with the address", err)
	}
}

// A link that ran out, or was never one, signs nobody in; one that ran out
// says where it went, one that never was says nothing, and counts against
// the network.
func TestALinkThatDoesNotWork(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	if err := s.AskLink(t.Context(), "office@harborpine.example", false, laptop); err != nil {
		t.Fatal(err)
	}
	_, token := box.last(t)
	c.advance(fifteenMinutes)
	before := footprint(t, gdb, hp.ID)
	_, err := s.SignInWithLink(t.Context(), token, laptop)
	if codeOf(err) != apierr.CodeSignInLinkExpired || detail(err, "email") != "office@harborpine.example" ||
		!strings.Contains(err.Error(), "within 15 minutes") {
		t.Fatalf("ran out = %v, want it expired, with the address", err)
	}
	unchanged(t, gdb, hp.ID, before)

	for _, bad := range []string{"", "never-a-token", strings.Repeat("x", maxToken+1)} {
		_, err := s.SignInWithLink(t.Context(), bad, phone)
		if codeOf(err) != apierr.CodeSignInLinkExpired || detail(err, "email") != nil {
			t.Fatalf("SignInWithLink(%q) = %v, want it expired, saying nothing more", bad, err)
		}
	}
	if !s.limits.Full(s.tries.Key(phone.IP), 3, failureWindow) {
		t.Fatal("the tokens that were never a link's were not counted against the network")
	}
	if s.limits.Full(s.tries.Key(laptop.IP), 1, failureWindow) {
		t.Fatal("a link that ran out was counted against the network")
	}
	unchanged(t, gdb, hp.ID, before)
}

// A link to a customer archived since, or for a person no longer the
// customer's, as the contact is once their address is changed, signs nobody
// in, and does not say where it went.
func TestALinkWhoseCustomerChanged(t *testing.T) {
	tests := []struct {
		name   string
		change func(t *testing.T, s *Service, cust *models.Customer)
	}{
		{"archived", func(t *testing.T, s *Service, cust *models.Customer) {
			t.Helper()
			archive(t, s.db, newClock(), cust)
		}},
		{"another address", func(t *testing.T, s *Service, cust *models.Customer) {
			t.Helper()
			if err := s.db.Model(cust).Updates(map[string]any{
				"email": "dana@harborpine.example", "email_key": "dana@harborpine.example",
			}).Error; err != nil {
				t.Fatal(err)
			}
			if err := people.SetContact(t.Context(), s.db, cust, "Sam Ortiz", s.now()); err != nil {
				t.Fatal(err)
			}
		}},
		{"the person at another address", func(t *testing.T, s *Service, cust *models.Customer) {
			t.Helper()
			if err := s.db.Model(&models.Person{}).Where("email_key = ?", cust.EmailKey).
				Updates(map[string]any{"email": "dana@harborpine.example", "email_key": "dana@harborpine.example"}).Error; err != nil {
				t.Fatal(err)
			}
		}},
		{"gone", func(t *testing.T, s *Service, cust *models.Customer) {
			t.Helper()
			if err := s.db.Delete(&models.Customer{}, cust.ID).Error; err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c, box := openDB(t), newClock(), &postbox{}
			s := newService(gdb, c, box)
			hp := harbor(t, gdb, c)
			if err := s.AskLink(t.Context(), "office@harborpine.example", false, laptop); err != nil {
				t.Fatal(err)
			}
			_, token := box.last(t)
			tt.change(t, s, hp)
			_, err := s.SignInWithLink(t.Context(), token, laptop)
			if codeOf(err) != apierr.CodeSignInLinkExpired || detail(err, "email") != nil {
				t.Fatalf("SignInWithLink = %v, want it expired, saying nothing more", err)
			}
			if sessions := sessionsOf(t, gdb, hp.ID); len(sessions) != 0 {
				t.Fatalf("sessions %+v", sessions)
			}
		})
	}
}

// A person taken out of their one customer as a link is asked for, between
// the customer being read and their place there, is sent none, as one who
// belongs to no customer is not.
func TestALinkForAPersonTakenOutMeanwhile(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	onRead(t, gdb, "customers", 1, true, func(*gorm.DB) { withNobody(t, gdb.Session(&gorm.Session{NewDB: true}), hp) })
	if err := s.AskLink(t.Context(), "office@harborpine.example", false, laptop); err != nil {
		t.Fatal(err)
	}
	if n := len(box.all()); n != 0 {
		t.Fatalf("sent %d", n)
	}
}

// A network that has sent too many tokens that were never a link's is told
// to wait, even with a link that works.
func TestALinkFromABusyNetwork(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	harbor(t, gdb, c)
	for range failuresPerNetwork {
		if _, err := s.SignInWithLink(t.Context(), "never-a-token", laptop); codeOf(err) != apierr.CodeSignInLinkExpired {
			t.Fatal(err)
		}
	}
	if err := s.AskLink(t.Context(), "office@harborpine.example", false, phone); err != nil {
		t.Fatal(err)
	}
	_, token := box.last(t)
	if _, err := s.SignInWithLink(t.Context(), token, laptop); codeOf(err) != apierr.CodeRateLimited {
		t.Fatalf("SignInWithLink = %v, want the network told to wait", err)
	}
	if _, err := s.SignInWithLink(t.Context(), token, phone); err != nil {
		t.Fatalf("from another network = %v", err)
	}
}

// With no way to send it, or an outbox that will not take it, no link is
// made: there is never a link without its email.
func TestALinkThatCannotBeSent(t *testing.T) {
	full := errors.New("the outbox is full")
	tests := []struct {
		name string
		box  *postbox
		said string
	}{
		{"with nothing to send it with", nil, "the service has no mailer"},
		{"with the outbox refusing", &postbox{fail: full}, "the outbox is full"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c, tt.box)
			hp := harbor(t, gdb, c)
			err := s.AskLink(t.Context(), "office@harborpine.example", false, laptop)
			if err == nil || codeOf(err) != "" || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("AskLink = %v, want a fault saying %q", err, tt.said)
			}
			if links := linksOf(t, gdb, hp.ID); len(links) != 0 {
				t.Fatalf("links %+v", links)
			}
		})
	}
}

// Asking for a link, or signing in with one, when the database fails is a
// fault, never an answer, and leaves the customer as it was.
func TestLinksWhenTheDatabaseFails(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		said  string
		// sign is whether it is signing in that fails, rather than asking.
		sign bool
	}{
		{"finding the person", testsupport.Fault{Op: testsupport.Query, Table: "people"}, "read the person", false},
		{"finding their customers", testsupport.Fault{Op: testsupport.Query, Table: "customers"},
			"read the person's customers", false},
		{"finding their places", testsupport.Fault{Op: testsupport.Query, Table: "customer_people"},
			"read the person's places", false},
		{"making the link", testsupport.Fault{Op: testsupport.Create, Table: "sign_in_links"}, "make a sign-in link", false},
		{"reading the link", testsupport.Fault{Op: testsupport.Query, Table: "sign_in_links"}, "read the sign-in link", true},
		{"reading the customer", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, "read the customer", true},
		{"reading the person's place", testsupport.Fault{Op: testsupport.Query, Table: "customer_people"},
			"read the person's place at the customer", true},
		{"reading the person", testsupport.Fault{Op: testsupport.Query, Table: "people"}, "read the person", true},
		{"spending the link", testsupport.Fault{Op: testsupport.Update, Table: "sign_in_links"}, "spend the sign-in link", true},
		{"starting the session", testsupport.Fault{Op: testsupport.Create, Table: "portal_sessions"}, "start the session", true},
		{"noting when they signed in", testsupport.Fault{Op: testsupport.Update, Table: "people"},
			"note when they signed in", true},
		{"noting the visit", testsupport.Fault{Op: testsupport.Update, Table: "customer_people"}, "note the visit", true},
		{"finding their customers to choose from", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1},
			"read the person's customers", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c, box := openDB(t), newClock(), &postbox{}
			s := newService(gdb, c, box)
			hp := harbor(t, gdb, c)
			ask := func() error { return s.AskLink(t.Context(), "office@harborpine.example", false, laptop) }
			call := ask
			if tt.sign {
				if err := ask(); err != nil {
					t.Fatal(err)
				}
				_, token := box.last(t)
				call = func() error { _, err := s.SignInWithLink(t.Context(), token, laptop); return err }
			}
			before := footprint(t, gdb, hp.ID)
			err := whileFailing(t, gdb, tt.fault, call)
			if !errors.Is(err, testsupport.ErrInjected) || codeOf(err) != "" || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("= %v, want a fault saying %q", err, tt.said)
			}
			unchanged(t, gdb, hp.ID, before)
		})
	}
}
