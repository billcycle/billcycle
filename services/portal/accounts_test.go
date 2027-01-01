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
	"github.com/billcycle/billcycle/services/password"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/testsupport"
)

// jamiePassword is the password Jamie Cole chose, when a test has her
// choose one.
const jamiePassword = "cole-bookkeeping-books"

// bookkeeper is Jamie Cole, who keeps the books of several customers: she
// joins each of joins, at the customer, as the role beside it, and chooses
// a password.
func bookkeeper(t *testing.T, gdb *gorm.DB, c *clock, joins map[*models.Customer]string) *models.Person {
	t.Helper()
	jamie, err := people.Make(t.Context(), gdb, "Jamie Cole", "jamie.cole@bookkeeping.example", c.now())
	if err != nil {
		t.Fatal(err)
	}
	for cust, role := range joins {
		if _, err := people.Join(t.Context(), gdb, cust.ID, jamie, role, false, "Sam Ortiz", c.now()); err != nil {
			t.Fatal(err)
		}
	}
	hash, err := password.Hash(jamiePassword)
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.Model(jamie).Update("password_hash", hash).Error; err != nil {
		t.Fatal(err)
	}
	return jamie
}

// slugsOf are the accounts' customers by their address names, with each
// role there.
func slugsOf(all []Account) string {
	var out []string
	for _, a := range all {
		out = append(out, a.Customer.Slug+" "+a.Member.Role)
	}
	return strings.Join(out, ", ")
}

// One sign-in opens every customer a person may sign in for. Jamie keeps the
// books of Harbor & Pine, owns Alder Dental, only gets copies from Bluebird
// Bakery, and kept Copperline's books until it was archived: her password
// opens Alder, the first by name, and asks her to choose; she may switch to
// Harbor & Pine in the same session, as Pays invoices there, which notes her
// visit; and Bluebird, Copperline and a customer that is not hers are not
// found.
func TestOneSignInForSeveralCustomers(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	alder := addCustomer(t, gdb, c, "Alder Dental", "Lee Park", "lee@alderdental.example")
	bluebird := addCustomer(t, gdb, c, "Bluebird Bakery", "Ana Ruiz", "ana@bluebird.example")
	copperline := addCustomer(t, gdb, c, "Copperline Logistics", "Marcus Bell", "ap@copperline.example")
	archive(t, gdb, c, copperline)
	kestrel := addCustomer(t, gdb, c, "Kestrel Law", "Ivy Moss", "billing@kestrel.example")
	jamie := bookkeeper(t, gdb, c, map[*models.Customer]string{
		hp: models.MemberPays, alder: models.MemberOwner, bluebird: models.MemberEmail, copperline: models.MemberPays,
	})

	in, err := s.SignInWithPassword(t.Context(), jamie.Email, jamiePassword, false, laptop)
	if err != nil {
		t.Fatal(err)
	}
	if in.Customer.ID != alder.ID || in.Member.Role != models.MemberOwner || !in.Choose {
		t.Fatalf("signed in to %q as %q, choosing %v; want Alder Dental as owner, choosing", in.Customer.Name,
			in.Member.Role, in.Choose)
	}
	p, err := s.Authenticate(t.Context(), in.Token)
	if err != nil {
		t.Fatal(err)
	}
	all, err := s.Accounts(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	if got := slugsOf(all); got != "alder-dental owner, harbor-pine-dental pays" {
		t.Fatalf("her accounts: %s", got)
	}
	about, err := s.About(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	if about.Accounts != 2 || about.Contact == nil || about.Contact.Name != "Lee Park" {
		t.Fatalf("about %+v", about)
	}

	same, err := s.Switch(t.Context(), p, alder.Slug)
	if err != nil || same != p {
		t.Fatalf("switching to the one open = %+v, %v; want it as it was", same, err)
	}
	c.advance(time.Hour)
	moved, err := s.Switch(t.Context(), p, hp.Slug)
	if err != nil {
		t.Fatal(err)
	}
	if moved.Customer.ID != hp.ID || moved.Member.Role != models.MemberPays || moved.Person.ID != jamie.ID ||
		moved.Session.ID != p.Session.ID || moved.Session.CustomerID != hp.ID ||
		!moved.Session.ExpiresAt.Equal(c.now().Add(unremembered)) {
		t.Fatalf("switched to %+v", moved)
	}
	again, err := s.Authenticate(t.Context(), in.Token)
	if err != nil || again.Customer.ID != hp.ID || again.Member.Role != models.MemberPays {
		t.Fatalf("the session after switching = %+v, %v", again, err)
	}
	if m, err := people.MembershipOf(t.Context(), gdb, hp.ID, jamie.ID, false); err != nil || m.VisitedAt == nil ||
		!m.VisitedAt.Equal(c.now()) {
		t.Fatalf("her visit at Harbor & Pine: %+v, %v", m, err)
	}
	about, err = s.About(t.Context(), again)
	if err != nil || about.Contact == nil || about.Contact.Name != "Dana Whitlock" {
		t.Fatalf("about Harbor & Pine %+v, %v", about, err)
	}

	for _, slug := range []string{bluebird.Slug, copperline.Slug, kestrel.Slug, "nobody"} {
		if _, err := s.Switch(t.Context(), again, slug); codeOf(err) != apierr.CodeNotFound {
			t.Errorf("switching to %s = %v, want not found", slug, err)
		}
	}
	if again, err := s.Authenticate(t.Context(), in.Token); err != nil || again.Customer.ID != hp.ID {
		t.Fatalf("after the refusals = %+v, %v", again, err)
	}
}

// Who chooses: a person who may sign in for two customers or more, signed in
// from the sign-in page, with a password or a link asked for there. A link
// sent for a customer opens it; one sign-in for one customer has nothing to
// choose.
func TestWhoChoosesACustomer(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	alder := addCustomer(t, gdb, c, "Alder Dental", "Lee Park", "lee@alderdental.example")
	choosePassword(t, gdb, c, hp, danaPassword)
	jamie := bookkeeper(t, gdb, c, map[*models.Customer]string{hp: models.MemberPays, alder: models.MemberPays})

	dana, err := s.SignInWithPassword(t.Context(), hp.Email, danaPassword, false, laptop)
	if err != nil || dana.Choose {
		t.Fatalf("Dana's password = %+v, %v; want her one customer, nothing to choose", dana, err)
	}
	if in := askAndSignIn(t, s, box, hp.Email, laptop); in.Choose {
		t.Fatal("Dana's link asked for chooses")
	}
	if in := askAndSignIn(t, s, box, jamie.Email, laptop); !in.Choose || in.Customer.ID != alder.ID {
		t.Fatalf("Jamie's link asked for: %q, choosing %v", in.Customer.Name, in.Choose)
	}

	// Dana joins Alder too, and Harbor & Pine sends her a link.
	if _, err := people.Join(t.Context(), gdb, alder.ID, &dana.Person, models.MemberQuotes, false, "Sam Ortiz",
		c.now()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SendLink(t.Context(), sam, hp.Slug, 0); err != nil {
		t.Fatal(err)
	}
	_, token := box.last(t)
	sent, err := s.SignInWithLink(t.Context(), token, laptop)
	if err != nil || sent.Choose || sent.Customer.ID != hp.ID {
		t.Fatalf("the link Harbor & Pine sent = %+v, %v; want Harbor & Pine, nothing to choose", sent, err)
	}
	if in, err := s.SignInWithPassword(t.Context(), hp.Email, danaPassword, false, laptop); err != nil || !in.Choose {
		t.Fatalf("Dana's password now = %+v, %v; want her to choose", in, err)
	}
}

// Staff viewing the portal as somebody see the one customer viewed, and
// switch to no other.
func TestAViewSwitchesNowhere(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	alder := addCustomer(t, gdb, c, "Alder Dental", "Lee Park", "lee@alderdental.example")
	dana := personAt(t, gdb, hp.Email)
	if _, err := people.Join(t.Context(), gdb, alder.ID, &dana, models.MemberPays, false, "Sam Ortiz", c.now()); err != nil {
		t.Fatal(err)
	}
	_, by := addViewer(t, gdb, c)
	v, err := s.View(t.Context(), by, hp.Slug, 0, staffBrowser)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Authenticate(t.Context(), v.Token)
	if err != nil {
		t.Fatal(err)
	}
	all, err := s.Accounts(t.Context(), p)
	if err != nil || slugsOf(all) != "harbor-pine-dental owner" {
		t.Fatalf("a view's accounts: %s, %v", slugsOf(all), err)
	}
	if about, err := s.About(t.Context(), p); err != nil || about.Accounts != 1 {
		t.Fatalf("about a view: %+v, %v", about, err)
	}
	if _, err := s.Switch(t.Context(), p, alder.Slug); codeOf(err) != apierr.CodeNotFound {
		t.Fatalf("a view switching = %v, want not found", err)
	}
}

// A session signed out of on another device, as it switches, switches
// nothing, and says to sign in.
func TestSwitchingASessionSignedOutOf(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	alder := addCustomer(t, gdb, c, "Alder Dental", "Lee Park", "lee@alderdental.example")
	bookkeeper(t, gdb, c, map[*models.Customer]string{hp: models.MemberPays, alder: models.MemberPays})
	in := askAndSignIn(t, s, box, "jamie.cole@bookkeeping.example", laptop)
	p, err := s.Authenticate(t.Context(), in.Token)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SignOut(t.Context(), in.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Switch(t.Context(), p, hp.Slug); codeOf(err) != apierr.CodeUnauthorized {
		t.Fatalf("Switch = %v, want sign in", err)
	}
	if m, err := people.MembershipOf(t.Context(), gdb, hp.ID, p.Person.ID, false); err != nil || m.VisitedAt != nil {
		t.Fatalf("a visit noted at Harbor & Pine: %+v, %v", m, err)
	}
}

// When the database fails, reading the accounts, what the frame says of the
// session, and switching are faults, and a switch that fails part way
// leaves the session where it was.
func TestAccountsWhenTheDatabaseFails(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		call  func(s *Service, p *Principal, to string) error
		said  string
	}{
		{"reading the accounts", testsupport.Fault{Op: testsupport.Query, Table: "customers"},
			func(s *Service, p *Principal, _ string) error { _, err := s.Accounts(t.Context(), p); return err },
			"read the person's customers"},
		{"reading them for the frame", testsupport.Fault{Op: testsupport.Query, Table: "customers"},
			func(s *Service, p *Principal, _ string) error { _, err := s.About(t.Context(), p); return err },
			"read the person's customers"},
		{"reading the contact", testsupport.Fault{Op: testsupport.Query, Table: "customer_people", After: 1},
			func(s *Service, p *Principal, _ string) error { _, err := s.About(t.Context(), p); return err },
			"read the customer's contact"},
		{"reading them to switch", testsupport.Fault{Op: testsupport.Query, Table: "customers"},
			func(s *Service, p *Principal, to string) error { _, err := s.Switch(t.Context(), p, to); return err },
			"read the person's customers"},
		{"opening the other", testsupport.Fault{Op: testsupport.Update, Table: "portal_sessions"},
			func(s *Service, p *Principal, to string) error { _, err := s.Switch(t.Context(), p, to); return err },
			"open the other customer"},
		{"noting the visit", testsupport.Fault{Op: testsupport.Update, Table: "customer_people"},
			func(s *Service, p *Principal, to string) error { _, err := s.Switch(t.Context(), p, to); return err },
			"note the visit"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c, box := openDB(t), newClock(), &postbox{}
			s := newService(gdb, c, box)
			hp := harbor(t, gdb, c)
			alder := addCustomer(t, gdb, c, "Alder Dental", "Lee Park", "lee@alderdental.example")
			bookkeeper(t, gdb, c, map[*models.Customer]string{hp: models.MemberPays, alder: models.MemberPays})
			in := askAndSignIn(t, s, box, "jamie.cole@bookkeeping.example", laptop)
			p, err := s.Authenticate(t.Context(), in.Token)
			if err != nil {
				t.Fatal(err)
			}
			err = whileFailing(t, gdb, tt.fault, func() error { return tt.call(s, p, hp.Slug) })
			if !errors.Is(err, testsupport.ErrInjected) || codeOf(err) != "" || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("= %v, want a fault saying %q", err, tt.said)
			}
			if again, err := s.Authenticate(t.Context(), in.Token); err != nil || again.Customer.ID != alder.ID {
				t.Fatalf("the session after = %+v, %v; want Alder still", again, err)
			}
		})
	}
}
