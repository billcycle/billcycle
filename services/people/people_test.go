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

package people_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// now is when the tests' changes are made, and later a while after.
var (
	now   = time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC)
	later = now.Add(time.Hour)
)

func openDB(t *testing.T) *gorm.DB {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	return gdb
}

// addCustomer adds a customer whose contact is contact, at email, as a row of
// its own, with nobody belonging to it yet.
func addCustomer(t *testing.T, gdb *gorm.DB, name, contact, email string) *models.Customer {
	t.Helper()
	c := &models.Customer{
		Slug: utils.Slug(name, "customer"), Name: name, NameKey: utils.FoldName(name), Contact: contact,
		Email: email, EmailKey: utils.FoldEmail(email), SendTo: []string{email}, Country: "US", TermsDays: 15,
		Currency: "USD", Language: "en", Since: now.Format(time.DateOnly), AddedBy: "Sam Ortiz",
		CreatedAt: now, UpdatedAt: now,
	}
	if err := gdb.Create(c).Error; err != nil {
		t.Fatal(err)
	}
	return c
}

// signIn opens a session for person p on customer c, as the portal does.
func signIn(t *testing.T, gdb *gorm.DB, p *models.Person, c *models.Customer) models.PortalSession {
	t.Helper()
	s := models.PortalSession{
		CustomerID: c.ID, PersonID: p.ID, TokenHash: utils.HashToken(utils.NewToken()), CreatedAt: now,
		LastSeenAt: now, ExpiresAt: now.Add(24 * time.Hour), IPAddress: "203.0.113.24", UserAgent: "Safari",
	}
	if err := gdb.Create(&s).Error; err != nil {
		t.Fatal(err)
	}
	return s
}

func newPerson(t *testing.T, gdb *gorm.DB, name, email string) *models.Person {
	t.Helper()
	p, err := people.Make(t.Context(), gdb, name, email, now)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func join(t *testing.T, gdb *gorm.DB, c *models.Customer, p *models.Person, role string, contact bool) *models.Membership {
	t.Helper()
	m, err := people.Join(t.Context(), gdb, c.ID, p, role, contact, "Sam Ortiz", now)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// setContact makes c's contact one of its people, as saving its form does.
func setContact(t *testing.T, gdb *gorm.DB, c *models.Customer, at time.Time) {
	t.Helper()
	if err := gdb.Transaction(func(tx *gorm.DB) error {
		return people.SetContact(t.Context(), tx, c, "Sam Ortiz", at)
	}); err != nil {
		t.Fatal(err)
	}
}

// membersOf is a customer's people, each written "name <address> role", with
// "contact" after the contact, in the order Of gives them.
func membersOf(t *testing.T, gdb *gorm.DB, c *models.Customer) string {
	t.Helper()
	ms, err := people.Of(t.Context(), gdb, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range ms {
		s := fmt.Sprintf("%s <%s> %s", m.Person.Name, m.Person.Email, m.Membership.Role)
		if m.Membership.Contact {
			s += " contact"
		}
		out = append(out, s)
	}
	return strings.Join(out, "; ")
}

func count(t *testing.T, gdb *gorm.DB, model any, query ...any) int64 {
	t.Helper()
	q := gdb.Model(model)
	if len(query) > 0 {
		q = q.Where(query[0], query[1:]...)
	}
	var n int64
	if err := q.Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// A person is their address, folded: making one at an address somebody has,
// in any case, finds them, keeping their name, and one made with no name is
// named by the address.
func TestAPersonIsTheirAddress(t *testing.T) {
	gdb := openDB(t)
	dana := newPerson(t, gdb, " Dana Whitlock ", " Office@HarborPine.example ")
	if dana.Name != "Dana Whitlock" || dana.Email != "Office@HarborPine.example" ||
		dana.EmailKey != "office@harborpine.example" || !dana.CreatedAt.Equal(now) || !dana.UpdatedAt.Equal(now) {
		t.Fatalf("made %+v", dana)
	}
	tests := []struct {
		name, as, email string
		want            uint64
		named           string
	}{
		{"the same address", "Dana W.", "office@harborpine.example", dana.ID, "Dana Whitlock"},
		{"in capitals", "", "OFFICE@HARBORPINE.EXAMPLE", dana.ID, "Dana Whitlock"},
		{"another address, named", "Jamie Cole", "jamie.cole@bookkeeping.example", 0, "Jamie Cole"},
		{"another address, unnamed", "  ", "frontdesk@harborpine.example", 0, "frontdesk@harborpine.example"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newPerson(t, gdb, tt.as, tt.email)
			if (tt.want != 0 && p.ID != tt.want) || (tt.want == 0 && p.ID == dana.ID) || p.Name != tt.named {
				t.Fatalf("found %d named %q, want %d named %q", p.ID, p.Name, tt.want, tt.named)
			}
			found, err := people.Find(t.Context(), gdb, utils.FoldEmail(tt.email))
			if err != nil || found == nil || found.ID != p.ID {
				t.Fatalf("Find = %+v, %v", found, err)
			}
		})
	}
	if n := count(t, gdb, &models.Person{}); n != 3 {
		t.Fatalf("%d people, want 3", n)
	}
	if p, err := people.Find(t.Context(), gdb, "nobody@harborpine.example"); p != nil || err != nil {
		t.Fatalf("Find nobody = %+v, %v", p, err)
	}
	if _, err := people.Make(t.Context(), gdb, "Nobody", "  ", now); err == nil {
		t.Fatal("made a person with no address")
	}
}

// A person belongs to a customer once, however many customers they belong
// to; leaving one signs them out of it alone.
func TestJoiningAndLeaving(t *testing.T) {
	gdb := openDB(t)
	harbor := addCustomer(t, gdb, "Harbor & Pine Dental", "Dana Whitlock", "office@harborpine.example")
	bluebird := addCustomer(t, gdb, "Bluebird Bakery", "Ana Ruiz", "ana@bluebird.example")
	jamie := newPerson(t, gdb, "Jamie Cole", "jamie.cole@bookkeeping.example")
	dana := newPerson(t, gdb, "Dana Whitlock", "office@harborpine.example")
	m := join(t, gdb, harbor, jamie, models.MemberPays, false)
	if m.CustomerID != harbor.ID || m.PersonID != jamie.ID || m.Role != models.MemberPays || m.Contact ||
		m.AddedBy != "Sam Ortiz" || !m.CreatedAt.Equal(now) || !m.UpdatedAt.Equal(now) {
		t.Fatalf("joined %+v", m)
	}
	join(t, gdb, bluebird, jamie, models.MemberPays, false)
	join(t, gdb, harbor, dana, models.MemberOwner, true)
	_, err := people.Join(t.Context(), gdb, harbor.ID, jamie, models.MemberOwner, false, "Sam Ortiz", now)
	if !errors.Is(err, gorm.ErrDuplicatedKey) && !db.IsDuplicateKey(err) {
		t.Fatalf("joining again = %v, want the pair's index to refuse it", err)
	}
	if got, err := people.MembershipOf(t.Context(), gdb, harbor.ID, jamie.ID, true); err != nil || got == nil || got.ID != m.ID {
		t.Fatalf("MembershipOf = %+v, %v", got, err)
	}

	atHarbor := signIn(t, gdb, jamie, harbor)
	atBluebird := signIn(t, gdb, jamie, bluebird)
	danas := signIn(t, gdb, dana, harbor)
	for range 2 {
		if err := people.Leave(t.Context(), gdb, harbor.ID, jamie.ID); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := people.MembershipOf(t.Context(), gdb, harbor.ID, jamie.ID, false); err != nil || got != nil {
		t.Fatalf("still belongs: %+v, %v", got, err)
	}
	if count(t, gdb, &models.PortalSession{}, "id = ?", atHarbor.ID) != 0 {
		t.Fatal("still signed in to the customer left")
	}
	if count(t, gdb, &models.PortalSession{}, "id IN ?", []uint64{atBluebird.ID, danas.ID}) != 2 {
		t.Fatal("signed out of another customer, or somebody else signed out")
	}
	if got := membersOf(t, gdb, bluebird); got != "Jamie Cole <jamie.cole@bookkeeping.example> pays" {
		t.Fatalf("Bluebird's people = %s", got)
	}
}

// What a person is at a customer is saved as changed, and when.
func TestChangingWhatAPersonIs(t *testing.T) {
	gdb := openDB(t)
	harbor := addCustomer(t, gdb, "Harbor & Pine Dental", "Dana Whitlock", "office@harborpine.example")
	m := join(t, gdb, harbor, newPerson(t, gdb, "Jamie Cole", "jamie.cole@bookkeeping.example"), models.MemberPays, false)
	m.Role, m.Title, m.Contact = models.MemberOwner, "Outside bookkeeper", true
	m.ReceiptsOff, m.QuotesOff, m.RemindersOff, m.KnownAs = true, true, true, "Our bookkeeper"
	if err := people.Change(t.Context(), gdb, m, later); err != nil {
		t.Fatal(err)
	}
	got, err := people.MembershipOf(t.Context(), gdb, harbor.ID, m.PersonID, false)
	if err != nil || got.Role != models.MemberOwner || got.Title != "Outside bookkeeper" || !got.Contact ||
		!got.ReceiptsOff || !got.QuotesOff || !got.RemindersOff || got.KnownAs != "Our bookkeeper" ||
		!got.UpdatedAt.Equal(later) || !got.CreatedAt.Equal(now) {
		t.Fatalf("saved %+v, %v", got, err)
	}
	// Each turned off again is saved as off, which is a column's zero.
	got.ReceiptsOff, got.QuotesOff, got.RemindersOff, got.Contact = false, false, false, false
	if err := people.Change(t.Context(), gdb, got, later); err != nil {
		t.Fatal(err)
	}
	if again, _ := people.MembershipOf(t.Context(), gdb, harbor.ID, m.PersonID, false); again.ReceiptsOff ||
		again.QuotesOff || again.RemindersOff || again.Contact {
		t.Fatalf("saved %+v", again)
	}
}

// A customer's people come with the contact first, then by name whatever its
// case; customers are read at once, and one with nobody has none.
func TestACustomersPeople(t *testing.T) {
	gdb := openDB(t)
	harbor := addCustomer(t, gdb, "Harbor & Pine Dental", "Dana Whitlock", "office@harborpine.example")
	bluebird := addCustomer(t, gdb, "Bluebird Bakery", "Ana Ruiz", "ana@bluebird.example")
	empty := addCustomer(t, gdb, "Ember & Oak Bistro", "", "hello@emberoak.example")
	// Ana is made before Jamie, and Dana after, so that each customer's
	// contact is read in a different place among the others.
	ana := newPerson(t, gdb, "Ana Ruiz", "ana@bluebird.example")
	jamie := newPerson(t, gdb, "jamie Cole", "jamie.cole@bookkeeping.example")
	join(t, gdb, harbor, newPerson(t, gdb, "Front desk", "frontdesk@harborpine.example"), models.MemberEmail, false)
	join(t, gdb, harbor, jamie, models.MemberPays, false)
	join(t, gdb, harbor, newPerson(t, gdb, "Dana Whitlock", "office@harborpine.example"), models.MemberOwner, true)
	join(t, gdb, bluebird, ana, models.MemberOwner, true)
	join(t, gdb, bluebird, jamie, models.MemberPays, false)
	if got := membersOf(t, gdb, bluebird); got != "Ana Ruiz <ana@bluebird.example> owner contact; "+
		"jamie Cole <jamie.cole@bookkeeping.example> pays" {
		t.Fatalf("Bluebird's people = %s", got)
	}
	want := "Dana Whitlock <office@harborpine.example> owner contact; " +
		"Front desk <frontdesk@harborpine.example> email; jamie Cole <jamie.cole@bookkeeping.example> pays"
	if got := membersOf(t, gdb, harbor); got != want {
		t.Fatalf("Harbor's people = %s, want %s", got, want)
	}
	all, err := people.OfCustomers(t.Context(), gdb, []uint64{harbor.ID, bluebird.ID, empty.ID})
	if err != nil || len(all) != 2 || len(all[harbor.ID]) != 3 || len(all[bluebird.ID]) != 2 {
		t.Fatalf("OfCustomers = %v, %v", all, err)
	}
	if got := membersOf(t, gdb, empty); got != "" {
		t.Fatalf("Ember & Oak's people = %s", got)
	}
	if got, err := people.ContactOf(t.Context(), gdb, empty.ID); got != nil || err != nil {
		t.Fatalf("ContactOf nobody = %+v, %v", got, err)
	}
	if got, err := people.ContactOf(t.Context(), gdb, harbor.ID); err != nil || got.Person.Name != "Dana Whitlock" {
		t.Fatalf("ContactOf = %+v, %v", got, err)
	}
	// A place whose person is gone names nobody.
	if err := gdb.Where("email_key = ?", "frontdesk@harborpine.example").Delete(&models.Person{}).Error; err != nil {
		t.Fatal(err)
	}
	if got := membersOf(t, gdb, harbor); strings.Contains(got, "Front desk") || !strings.Contains(got, "jamie Cole") {
		t.Fatalf("Harbor's people = %s", got)
	}
	t.Run("of no customer", func(t *testing.T) {
		testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: "customer_people"})
		if got, err := people.OfCustomers(t.Context(), gdb, nil); err != nil || len(got) != 0 {
			t.Fatalf("OfCustomers() = %v, %v, want nothing, unasked", got, err)
		}
	})
}

// The portal lists a customer's people as the customer knows them, in the
// order of those names: somebody an account owner added is where the name
// typed puts them, until they come.
func TestACustomersPeopleAsItKnowsThem(t *testing.T) {
	member := func(id uint64, name, email string, at models.Membership) models.Member {
		at.ID, at.PersonID = id, id
		return models.Member{Person: models.Person{ID: id, Name: name, Email: email, EmailKey: utils.FoldEmail(email)}, Membership: at}
	}
	all := []models.Member{
		member(1, "Dana Whitlock", "office@harborpine.example", models.Membership{Contact: true}),
		member(2, "Aaron Abel", "Aaron@abel.example", models.Membership{KnownAs: "Zed at the bank"}),
		member(3, "Jamie Cole", "jamie.cole@bookkeeping.example", models.Membership{}),
		member(4, "Bea Lund", "Bea@lund.example", models.Membership{KnownAs: "Yusuf", VisitedAt: &later}),
		member(5, "Aaron Adler", "zoe@adler.example", models.Membership{KnownAs: "zoe@adler.example"}),
	}
	said := func(all []models.Member) string {
		var out []string
		for _, m := range all {
			out = append(out, fmt.Sprintf("%d %s <%s>", m.Membership.ID, m.Person.Named(), m.Person.Email))
		}
		return strings.Join(out, "; ")
	}
	want := "1 Dana Whitlock <office@harborpine.example>; 4 Bea Lund <Bea@lund.example>; " +
		"3 Jamie Cole <jamie.cole@bookkeeping.example>; 2 Zed at the bank <aaron@abel.example>; 5  <zoe@adler.example>"
	before := said(all)
	if got := said(people.Known(all)); got != want {
		t.Errorf("the customer knows them as %s\nwant %s", got, want)
	}
	if said(all) != before {
		t.Errorf("the people read were changed: %s", said(all))
	}
	if got := people.Known(nil); len(got) != 0 {
		t.Errorf("nobody is known as %v", got)
	}
}

// The contact is the customer's form's: made, or found, at its address,
// named as it names them, an owner marked as the contact; a new address
// moves the contact, and the one before stops reaching the customer.
func TestTheContact(t *testing.T) {
	type step struct {
		contact, email string
		want           string
	}
	tests := []struct {
		name  string
		steps []step
	}{
		{"a new customer's", []step{
			{"Dana Whitlock", "office@harborpine.example", "Dana Whitlock <office@harborpine.example> owner contact"},
		}},
		{"one with no name", []step{
			{"", "office@harborpine.example", "office@harborpine.example <office@harborpine.example> owner contact"},
		}},
		{"renamed", []step{
			{"Dana Whitlock", "office@harborpine.example", "Dana Whitlock <office@harborpine.example> owner contact"},
			{"Dana Whitlock-Reyes", "office@harborpine.example",
				"Dana Whitlock-Reyes <office@harborpine.example> owner contact"},
			{"", "office@harborpine.example", "office@harborpine.example <office@harborpine.example> owner contact"},
		}},
		{"written in another case", []step{
			{"Dana Whitlock", "office@harborpine.example", "Dana Whitlock <office@harborpine.example> owner contact"},
			{"Dana Whitlock", "Office@HarborPine.example", "Dana Whitlock <Office@HarborPine.example> owner contact"},
		}},
		{"moved", []step{
			{"Dana Whitlock", "office@harborpine.example", "Dana Whitlock <office@harborpine.example> owner contact"},
			{"Nora Fields", "nora@harborpine.example", "Nora Fields <nora@harborpine.example> owner contact"},
			{"Dana Whitlock", "office@harborpine.example", "Dana Whitlock <office@harborpine.example> owner contact"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb := openDB(t)
			c := addCustomer(t, gdb, "Harbor & Pine Dental", "", "office@harborpine.example")
			for i, s := range tt.steps {
				c.Contact, c.Email, c.EmailKey = s.contact, s.email, utils.FoldEmail(s.email)
				setContact(t, gdb, c, now.Add(time.Duration(i)*time.Hour))
				if got := membersOf(t, gdb, c); got != s.want {
					t.Fatalf("after step %d: %s, want %s", i+1, got, s.want)
				}
			}
			m, err := people.ContactOf(t.Context(), gdb, c.ID)
			if err != nil || m.Membership.AddedBy != "Sam Ortiz" {
				t.Fatalf("the contact %+v, %v", m, err)
			}
		})
	}
}

// A new address moves the contact: the person who had the old one keeps
// their password and their other customers, and is signed out of this one
// alone; the person at the new one keeps theirs too, and is made the
// contact whatever they were here before.
func TestTheContactMoves(t *testing.T) {
	gdb := openDB(t)
	harbor := addCustomer(t, gdb, "Harbor & Pine Dental", "Dana Whitlock", "office@harborpine.example")
	bluebird := addCustomer(t, gdb, "Bluebird Bakery", "Ana Ruiz", "ana@bluebird.example")
	setContact(t, gdb, harbor, now)
	dana, err := people.Find(t.Context(), gdb, "office@harborpine.example")
	if err != nil || dana == nil {
		t.Fatal(dana, err)
	}
	if err := gdb.Model(dana).Update("password_hash", "a-hash").Error; err != nil {
		t.Fatal(err)
	}
	join(t, gdb, bluebird, dana, models.MemberPays, false)
	nora := newPerson(t, gdb, "Dr. Nora Fields", "nora@harborpine.example")
	join(t, gdb, harbor, nora, models.MemberQuotes, false)
	atHarbor, atBluebird := signIn(t, gdb, dana, harbor), signIn(t, gdb, dana, bluebird)
	norasOwn := signIn(t, gdb, nora, harbor)

	harbor.Contact, harbor.Email, harbor.EmailKey = "Nora Fields", "nora@harborpine.example", "nora@harborpine.example"
	setContact(t, gdb, harbor, later)
	if got := membersOf(t, gdb, harbor); got != "Nora Fields <nora@harborpine.example> owner contact" {
		t.Fatalf("Harbor's people = %s", got)
	}
	m, err := people.MembershipOf(t.Context(), gdb, harbor.ID, nora.ID, false)
	if err != nil || m == nil || !m.UpdatedAt.Equal(later) || !m.CreatedAt.Equal(now) {
		t.Fatalf("Nora's place %+v, %v: want the one she had, changed", m, err)
	}
	if count(t, gdb, &models.PortalSession{}, "id = ?", atHarbor.ID) != 0 {
		t.Fatal("the contact before is still signed in to the customer")
	}
	if count(t, gdb, &models.PortalSession{}, "id IN ?", []uint64{atBluebird.ID, norasOwn.ID}) != 2 {
		t.Fatal("a session on another customer, or the new contact's, ended")
	}
	if got := membersOf(t, gdb, bluebird); got != "Dana Whitlock <office@harborpine.example> pays" {
		t.Fatalf("Bluebird's people = %s", got)
	}
	if kept, _ := people.Find(t.Context(), gdb, "office@harborpine.example"); kept.PasswordHash != "a-hash" {
		t.Fatalf("the contact before lost their password: %+v", kept)
	}
}

// linkTo adds an invoice of customer c's and a link to it sent to email, and
// answers with the link's ID.
func linkTo(t *testing.T, gdb *gorm.DB, c *models.Customer, email string) uint64 {
	t.Helper()
	inv := models.Invoice{CustomerID: c.ID, SendTo: []string{email}, CreatedAt: now, UpdatedAt: now}
	if err := gdb.Create(&inv).Error; err != nil {
		t.Fatal(err)
	}
	l := models.DocumentLink{Kind: models.LinkInvoice, DocumentID: inv.ID, Email: email, CreatedAt: now,
		ExpiresAt: now.AddDate(0, 0, 90)}
	if err := gdb.Create(&l).Error; err != nil {
		t.Fatal(err)
	}
	return l.ID
}

// closedAt is when the link with id was closed, nil while it was not.
func closedAt(t *testing.T, gdb *gorm.DB, id uint64) *time.Time {
	t.Helper()
	var l models.DocumentLink
	if err := gdb.Take(&l, id).Error; err != nil {
		t.Fatal(err)
	}
	return l.ClosedAt
}

// The links the contact before was sent stop with them once the address
// reaches the customer no longer: not while the customer's invoices still go
// there, and not at another customer they belong to.
func TestTheLinksOfTheContactBefore(t *testing.T) {
	tests := []struct {
		name   string
		sendTo []string
		closed bool
	}{
		{"the invoices go to the new contact", []string{"nora@harborpine.example"}, true},
		{"the invoices still go to the one before", []string{"Office@HarborPine.example"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb := openDB(t)
			harbor := addCustomer(t, gdb, "Harbor & Pine Dental", "Dana Whitlock", "office@harborpine.example")
			bluebird := addCustomer(t, gdb, "Bluebird Bakery", "Ana Ruiz", "ana@bluebird.example")
			setContact(t, gdb, harbor, now)
			danas, elsewhere := linkTo(t, gdb, harbor, "Office@harborpine.example"), linkTo(t, gdb, bluebird, "office@harborpine.example")

			harbor.Contact, harbor.Email, harbor.EmailKey = "Nora Fields", "nora@harborpine.example", "nora@harborpine.example"
			harbor.SendTo = tt.sendTo
			setContact(t, gdb, harbor, later)
			switch at := closedAt(t, gdb, danas); {
			case tt.closed && (at == nil || !at.Equal(later)):
				t.Errorf("the link the contact before was sent is closed at %v, want %v", at, later)
			case !tt.closed && at != nil:
				t.Errorf("the link was closed at %v, though the invoices still go to it", at)
			}
			if at := closedAt(t, gdb, elsewhere); at != nil {
				t.Errorf("the link to another customer's invoice was closed at %v", at)
			}
		})
	}
}

// An address is let go once it is neither one of the customer's people's nor
// one their invoices go to, however it is written; while it is either, what
// it was sent goes on opening.
func TestLettingAnAddressGo(t *testing.T) {
	gdb := openDB(t)
	harbor := addCustomer(t, gdb, "Harbor & Pine Dental", "Dana Whitlock", "office@harborpine.example")
	setContact(t, gdb, harbor, now)
	jamie := newPerson(t, gdb, "Jamie Cole", "jamie@cole-books.example")
	join(t, gdb, harbor, jamie, models.MemberEmail, false)
	id := linkTo(t, gdb, harbor, "jamie@cole-books.example")
	letGo := func() *time.Time {
		t.Helper()
		if err := people.LetGo(t.Context(), gdb, harbor, "Jamie@Cole-Books.example", "", later); err != nil {
			t.Fatal(err)
		}
		return closedAt(t, gdb, id)
	}
	if at := letGo(); at != nil {
		t.Fatalf("closed at %v, though Jamie is one of the customer's people", at)
	}
	if err := people.Leave(t.Context(), gdb, harbor.ID, jamie.ID); err != nil {
		t.Fatal(err)
	}
	harbor.SendTo = append(harbor.SendTo, "JAMIE@cole-books.example")
	if at := letGo(); at != nil {
		t.Fatalf("closed at %v, though the invoices go to Jamie", at)
	}
	harbor.SendTo = harbor.SendTo[:1]
	if at := letGo(); at == nil || !at.Equal(later) {
		t.Fatalf("closed at %v, want %v, as the address reaches the customer no longer", at, later)
	}
}

// document adds a document of customer c's, an invoice or a quote, which
// stands at status and goes to sendTo.
func document(t *testing.T, gdb *gorm.DB, c *models.Customer, row any, status string, sendTo ...string) {
	t.Helper()
	switch d := row.(type) {
	case *models.Invoice:
		d.CustomerID, d.Status, d.SendTo, d.CreatedAt, d.UpdatedAt = c.ID, status, sendTo, now, now
	case *models.Quote:
		n := count(t, gdb, &models.Quote{}, "1 = 1") + 1
		d.Number, d.CustomerID, d.Status, d.SendTo = fmt.Sprintf("QUO-%d", n), c.ID, status, sendTo
		d.CreatedAt, d.UpdatedAt = now, now
	}
	if err := gdb.Create(row).Error; err != nil {
		t.Fatal(err)
	}
}

// Letting an address go takes it off what is still open of the customer's:
// their due invoices, their scheduled drafts and their quotes waiting for an
// answer. The address that took its place takes it there, once; and what is
// left with nobody goes where the customer's do. What was paid, voided or
// answered keeps its list, as a draft nobody scheduled does, and as the
// documents of another customer do.
func TestWhereOpenDocumentsGo(t *testing.T) {
	const office, jamie, nora, desk = "office@harborpine.example", "jamie@cole-books.example", "nora@harborpine.example",
		"ap@harborpine.example"
	tests := []struct {
		name     string
		to       string
		had, has []string
	}{
		{"taken off", "", []string{office, "Jamie@Cole-Books.example", desk}, []string{office, desk}},
		{"another in its place", nora, []string{office, jamie, desk}, []string{office, nora, desk}},
		{"another, who has it already", nora, []string{jamie, "Nora@HarborPine.example"}, []string{"Nora@HarborPine.example"}},
		{"nobody left", "", []string{jamie}, []string{office}},
		{"another when nobody is left", nora, []string{jamie}, []string{nora}},
		{"never there", nora, []string{desk}, []string{desk}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb := openDB(t)
			harbor := addCustomer(t, gdb, "Harbor & Pine Dental", "Dana Whitlock", office)
			setContact(t, gdb, harbor, now)
			bluebird := addCustomer(t, gdb, "Bluebird Bakery", "Ana Ruiz", "ana@bluebird.example")
			var due, scheduled, draft, paid, void, theirs models.Invoice
			document(t, gdb, harbor, &due, models.InvoiceDue, tt.had...)
			document(t, gdb, harbor, &scheduled, models.InvoiceDraft, tt.had...)
			send := models.ScheduledSend{InvoiceID: scheduled.ID, SendAt: later, SendTo: tt.had, CreatedAt: now}
			if err := gdb.Create(&send).Error; err != nil {
				t.Fatal(err)
			}
			document(t, gdb, harbor, &draft, models.InvoiceDraft, tt.had...)
			document(t, gdb, harbor, &paid, models.InvoicePaid, tt.had...)
			document(t, gdb, harbor, &void, models.InvoiceVoid, tt.had...)
			document(t, gdb, bluebird, &theirs, models.InvoiceDue, tt.had...)
			var pending, approved, declined models.Quote
			document(t, gdb, harbor, &pending, models.QuotePending, tt.had...)
			document(t, gdb, harbor, &approved, models.QuoteApproved, tt.had...)
			document(t, gdb, harbor, &declined, models.QuoteDeclined, tt.had...)

			if err := people.LetGo(t.Context(), gdb, harbor, jamie, tt.to, later); err != nil {
				t.Fatal(err)
			}
			for _, d := range []struct {
				name   string
				row    any
				sendTo *[]string
				want   []string
			}{
				{"the due invoice", &due, &due.SendTo, tt.has},
				{"the scheduled draft", &scheduled, &scheduled.SendTo, tt.has},
				{"its send", &send, &send.SendTo, tt.has},
				{"the quote waiting", &pending, &pending.SendTo, tt.has},
				{"the draft", &draft, &draft.SendTo, tt.had},
				{"the paid invoice", &paid, &paid.SendTo, tt.had},
				{"the void one", &void, &void.SendTo, tt.had},
				{"the quote approved", &approved, &approved.SendTo, tt.had},
				{"the one declined", &declined, &declined.SendTo, tt.had},
				{"another customer's invoice", &theirs, &theirs.SendTo, tt.had},
			} {
				if err := gdb.Take(d.row).Error; err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(*d.sendTo, d.want) {
					t.Errorf("%s goes to %q, want %q", d.name, *d.sendTo, d.want)
				}
			}
		})
	}
}

// A database that fails at any step of letting an address go fails it,
// naming the step.
func TestLettingAnAddressGoWhenTheDatabaseFails(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		said  string
	}{
		{"finding whether it still reaches them", testsupport.Fault{Op: testsupport.Query, Table: "customer_people"},
			"find whether the address is still one"},
		{"finding their invoices", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, "find the customer's open invoices"},
		{"finding their sends", testsupport.Fault{Op: testsupport.Query, Table: "scheduled_sends"},
			"find the customer's scheduled sends"},
		{"finding their quotes", testsupport.Fault{Op: testsupport.Query, Table: "quotes"}, "find the customer's open quotes"},
		{"changing an invoice", testsupport.Fault{Op: testsupport.Update, Table: "invoices"}, "change where an open document goes"},
		{"changing a send", testsupport.Fault{Op: testsupport.Update, Table: "scheduled_sends"},
			"change where an open document goes"},
		{"finding who their quotes go to", testsupport.Fault{Op: testsupport.Query, Table: "customer_people", After: 1},
			"read the customers' people"},
		{"changing a quote", testsupport.Fault{Op: testsupport.Update, Table: "quotes"}, "change where an open document goes"},
		{"closing their links", testsupport.Fault{Op: testsupport.Query, Table: "document_links"},
			"find the links sent to the address"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb := openDB(t)
			harbor := addCustomer(t, gdb, "Harbor & Pine Dental", "Dana Whitlock", "office@harborpine.example")
			const jamie = "jamie@cole-books.example"
			var scheduled models.Invoice
			document(t, gdb, harbor, &models.Quote{}, models.QuotePending, jamie)
			document(t, gdb, harbor, &scheduled, models.InvoiceDraft, jamie)
			if err := gdb.Create(&models.ScheduledSend{InvoiceID: scheduled.ID, SendAt: later, SendTo: []string{jamie},
				CreatedAt: now}).Error; err != nil {
				t.Fatal(err)
			}
			testsupport.Fail(t, gdb, tt.fault)
			err := people.LetGo(t.Context(), gdb, harbor, jamie, "", later)
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("LetGo = %v, want the failure to %s", err, tt.said)
			}
		})
	}
}

// Saving a contact that is so already writes nothing.
func TestTheContactAsItIs(t *testing.T) {
	gdb := openDB(t)
	c := addCustomer(t, gdb, "Harbor & Pine Dental", "Dana Whitlock", "office@harborpine.example")
	setContact(t, gdb, c, now)
	for _, op := range []testsupport.Op{testsupport.Create, testsupport.Update, testsupport.Delete} {
		testsupport.Fail(t, gdb, testsupport.Fault{Op: op})
	}
	setContact(t, gdb, c, later)
	c.EmailKey = ""
	if err := people.SetContact(t.Context(), gdb, c, "Sam Ortiz", later); err == nil {
		t.Fatal("made a contact with no address")
	}
}

// A database that fails at any step of saving the contact fails the save,
// naming the step.
func TestTheContactWhenTheDatabaseFails(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		said  string
	}{
		{"finding the person", testsupport.Fault{Op: testsupport.Query, Table: "people"}, "read the person"},
		{"making the person", testsupport.Fault{Op: testsupport.Create, Table: "people"}, "make the person"},
		{"renaming the person", testsupport.Fault{Op: testsupport.Update, Table: "people"}, "rename the contact"},
		{"reading their place", testsupport.Fault{Op: testsupport.Query, Table: "customer_people"},
			"read the person's place"},
		{"joining", testsupport.Fault{Op: testsupport.Create, Table: "customer_people"}, "add the person"},
		{"making them the contact", testsupport.Fault{Op: testsupport.Update, Table: "customer_people"},
			"change what the person is"},
		{"reading the contact before", testsupport.Fault{Op: testsupport.Query, Table: "customer_people", After: 1},
			"read the customer's contact before"},
		{"taking the contact before out", testsupport.Fault{Op: testsupport.Delete, Table: "customer_people"},
			"take the person out"},
		{"signing them out", testsupport.Fault{Op: testsupport.Delete, Table: "portal_sessions"},
			"sign the person out"},
		{"reading who they were", testsupport.Fault{Op: testsupport.Query, Table: "people", After: 1},
			"read the customer's contact before"},
		{"finding whether they are still here", testsupport.Fault{Op: testsupport.Query, Table: "customer_people", After: 2},
			"find whether the address is still one"},
		{"closing their links", testsupport.Fault{Op: testsupport.Query, Table: "document_links"},
			"find the links sent to the address"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb := openDB(t)
			c := addCustomer(t, gdb, "Harbor & Pine Dental", "Dana Whitlock", "office@harborpine.example")
			// The customer has a contact at another address, who is a
			// member here already but not the contact, under a name the
			// form has since changed: each step has something to do.
			setContact(t, gdb, c, now)
			nora := newPerson(t, gdb, "Nora", "nora@harborpine.example")
			join(t, gdb, c, nora, models.MemberQuotes, false)
			if tt.name == "making the person" {
				c.Email, c.EmailKey = "frontdesk@harborpine.example", "frontdesk@harborpine.example"
			} else {
				c.Contact, c.Email, c.EmailKey = "Dr. Nora Fields", "nora@harborpine.example", "nora@harborpine.example"
			}
			c.SendTo = []string{c.Email}
			if tt.name == "joining" {
				if err := people.Leave(t.Context(), gdb, c.ID, nora.ID); err != nil {
					t.Fatal(err)
				}
			}
			var err error
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, gdb, tt.fault)
				err = gdb.Transaction(func(tx *gorm.DB) error {
					return people.SetContact(t.Context(), tx, c, "Sam Ortiz", later)
				})
			})
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("SetContact = %v, want the failure to %s", err, tt.said)
			}
		})
	}
}

// A database that fails as a customer's people are read fails the reading,
// whichever table it fails on.
func TestReadingPeopleWhenTheDatabaseFails(t *testing.T) {
	gdb := openDB(t)
	c := addCustomer(t, gdb, "Harbor & Pine Dental", "Dana Whitlock", "office@harborpine.example")
	setContact(t, gdb, c, now)
	// The contact, by the ID the database gave them, read before any
	// statement fails.
	contact, err := people.ContactOf(t.Context(), gdb, c.ID)
	if err != nil || contact == nil {
		t.Fatalf("the contact = %+v, %v", contact, err)
	}
	dana := contact.Person.ID
	tests := []struct {
		name string
		f    testsupport.Fault
		call func() error
	}{
		{"their places", testsupport.Fault{Op: testsupport.Query, Table: "customer_people"},
			func() error { _, err := people.Of(t.Context(), gdb, c.ID); return err }},
		{"who they are", testsupport.Fault{Op: testsupport.Query, Table: "people"},
			func() error { _, err := people.Of(t.Context(), gdb, c.ID); return err }},
		{"the contact's place", testsupport.Fault{Op: testsupport.Query, Table: "customer_people"},
			func() error { _, err := people.ContactOf(t.Context(), gdb, c.ID); return err }},
		{"the contact", testsupport.Fault{Op: testsupport.Query, Table: "people"},
			func() error { _, err := people.ContactOf(t.Context(), gdb, c.ID); return err }},
		{"a person's place", testsupport.Fault{Op: testsupport.Query, Table: "customer_people"},
			func() error { _, err := people.At(t.Context(), gdb, c.ID, dana); return err }},
		{"the person in it", testsupport.Fault{Op: testsupport.Query, Table: "people"},
			func() error { _, err := people.At(t.Context(), gdb, c.ID, dana); return err }},
		{"a person's customers", testsupport.Fault{Op: testsupport.Query, Table: "customers"},
			func() error { _, err := people.CustomersOf(t.Context(), gdb, dana); return err }},
		{"a person's places", testsupport.Fault{Op: testsupport.Query, Table: "customer_people"},
			func() error { _, err := people.PlacesOf(t.Context(), gdb, dana); return err }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var err error
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, gdb, tt.f)
				err = tt.call()
			})
			if !errors.Is(err, testsupport.ErrInjected) {
				t.Fatalf("err = %v, want the failure", err)
			}
		})
	}
}

// A person at a customer is found with their place there while they belong
// to it, and not once they have left it, nor when they are gone; and a
// person's customers are every one they belong to, by name, archived or not,
// with their place at each.
func TestAPersonAndTheirCustomers(t *testing.T) {
	gdb := openDB(t)
	harbor := addCustomer(t, gdb, "Harbor & Pine Dental", "Dana Whitlock", "office@harborpine.example")
	bluebird := addCustomer(t, gdb, "Bluebird Bakery", "Ana Ruiz", "ana@bluebird.example")
	alder := addCustomer(t, gdb, "Alder Street Clinic", "Rae Kim", "rae@alder.example")
	if err := gdb.Model(alder).Update("archived_at", now).Error; err != nil {
		t.Fatal(err)
	}
	jamie := newPerson(t, gdb, "Jamie Cole", "jamie.cole@bookkeeping.example")
	join(t, gdb, harbor, jamie, models.MemberPays, false)
	join(t, gdb, alder, jamie, models.MemberOwner, false)
	gone := newPerson(t, gdb, "Front desk", "desk@harborpine.example")
	join(t, gdb, harbor, gone, models.MemberEmail, false)
	if err := gdb.Delete(gone).Error; err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		customer *models.Customer
		person   uint64
		want     string
	}{
		{"one of theirs", harbor, jamie.ID, "Jamie Cole pays"},
		{"not one of theirs", bluebird, jamie.ID, "nobody"},
		{"a person gone", harbor, gone.ID, "nobody"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, err := people.At(t.Context(), gdb, tt.customer.ID, tt.person)
			if err != nil {
				t.Fatal(err)
			}
			got := "nobody"
			if m != nil {
				got = m.Person.Name + " " + m.Membership.Role
			}
			if got != tt.want {
				t.Errorf("At = %s, want %s", got, tt.want)
			}
		})
	}

	theirs, err := people.CustomersOf(t.Context(), gdb, jamie.ID)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range theirs {
		names = append(names, fmt.Sprintf("%s archived %t", c.Name, c.Archived()))
	}
	if got := strings.Join(names, "; "); got != "Alder Street Clinic archived true; Harbor & Pine Dental archived false" {
		t.Errorf("Jamie's customers: %s", got)
	}
	if none, err := people.CustomersOf(t.Context(), gdb, 404); err != nil || len(none) != 0 {
		t.Errorf("nobody's customers: %v, %v", none, err)
	}

	places, err := people.PlacesOf(t.Context(), gdb, jamie.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(places) != 2 || places[harbor.ID].Role != models.MemberPays || places[alder.ID].Role != models.MemberOwner ||
		places[harbor.ID].PersonID != jamie.ID {
		t.Errorf("Jamie's places: %+v", places)
	}
	if none, err := people.PlacesOf(t.Context(), gdb, 404); err != nil || len(none) != 0 {
		t.Errorf("nobody's places: %v, %v", none, err)
	}
}

// Where the people of one customer are elsewhere is each other customer they
// belong to, by name, with their place there; archived customers are left
// out, as is a person with nowhere else, and asking about nobody reads
// nothing.
func TestWhereItsPeopleAreElsewhere(t *testing.T) {
	gdb := openDB(t)
	harbor := addCustomer(t, gdb, "Harbor & Pine Dental", "Dana Whitlock", "office@harborpine.example")
	kestrel := addCustomer(t, gdb, "Kestrel Law", "Ivy Moss", "billing@kestrel.example")
	bluebird := addCustomer(t, gdb, "Bluebird Bakery", "Ana Ruiz", "ana@bluebird.example")
	alder := addCustomer(t, gdb, "Alder Street Clinic", "Rae Kim", "rae@alder.example")
	if err := gdb.Model(alder).Update("archived_at", now).Error; err != nil {
		t.Fatal(err)
	}
	jamie := newPerson(t, gdb, "Jamie Cole", "jamie.cole@bookkeeping.example")
	dana := newPerson(t, gdb, "Dana Whitlock", "office@harborpine.example")
	for c, role := range map[*models.Customer]string{
		harbor: models.MemberPays, kestrel: models.MemberOwner, bluebird: models.MemberQuotes, alder: models.MemberPays,
	} {
		join(t, gdb, c, jamie, role, false)
	}
	join(t, gdb, harbor, dana, models.MemberOwner, true)

	got, err := people.Elsewhere(t.Context(), gdb, harbor.ID, []uint64{jamie.ID, dana.ID})
	if err != nil {
		t.Fatal(err)
	}
	var places []string
	for _, p := range got[jamie.ID] {
		places = append(places, p.Customer.Name+" "+p.Membership.Role)
	}
	if len(got) != 1 || strings.Join(places, "; ") != "Bluebird Bakery quotes; Kestrel Law owner" {
		t.Fatalf("elsewhere: %v (%d people)", places, len(got))
	}
	if none, err := people.Elsewhere(t.Context(), gdb, harbor.ID, nil); err != nil || len(none) != 0 {
		t.Fatalf("nobody's elsewhere: %v, %v", none, err)
	}
	for _, table := range []string{"customer_people", "customers"} {
		t.Run("failing to read "+table, func(t *testing.T) {
			var err error
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: table})
				_, err = people.Elsewhere(t.Context(), gdb, harbor.ID, []uint64{jamie.ID})
			})
			if !errors.Is(err, testsupport.ErrInjected) {
				t.Fatalf("err = %v, want the failure", err)
			}
		})
	}
}
