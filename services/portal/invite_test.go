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
	"github.com/billcycle/billcycle/services/audit"
	billmail "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// sam is the member of staff who invites contacts, and sends them links.
var sam = audit.Staff(1, "Sam Ortiz")

// lastEntry is the newest activity entry.
func lastEntry(t *testing.T, gdb *gorm.DB) models.Activity {
	t.Helper()
	var e models.Activity
	if err := gdb.Order("id DESC").Take(&e).Error; err != nil {
		t.Fatal(err)
	}
	return e
}

// A new customer's contact is invited in the transaction that adds the
// customer: the invitation's own email, a link that works once within a
// week, the contact marked invited at the customer, and the invitation on
// its Activity as Sam's.
func TestInvitingAContact(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)

	if err := gdb.Transaction(func(tx *gorm.DB) error { return s.Invite(t.Context(), tx, sam, hp, c.now()) }); err != nil {
		t.Fatal(err)
	}
	m, token := box.last(t)
	week := c.now().Add(7 * 24 * time.Hour)
	if m.Template != billmail.TemplatePortalInvite || m.To.Address != "office@harborpine.example" || m.To.Name != "Dana Whitlock" ||
		m.CustomerID == nil || *m.CustomerID != hp.ID || m.Expires == nil || !m.Expires.Equal(week) {
		t.Fatalf("queued %+v", m)
	}
	if m.Params["customer"] != "Harbor & Pine Dental" || m.Params["first"] != "Dana" || m.Params["days"] != 7 ||
		m.Params["by"] != "Sam Ortiz" || m.Params["link"] != linkPage+"#"+token || m.Params["passwords"] != true {
		t.Fatalf("params %v", m.Params)
	}
	if _, ok := m.Params["minutes"]; ok {
		t.Fatalf("an invitation counts days, not minutes: %v", m.Params)
	}
	links := linksOf(t, gdb, hp.ID)
	if len(links) != 1 || links[0].Purpose != models.SignInInvited || !links[0].ExpiresAt.Equal(week) ||
		links[0].TokenHash != utils.HashToken(token) {
		t.Fatalf("links %+v", links)
	}
	if got := placeOf(t, gdb, hp); got.InvitedAt == nil || !got.InvitedAt.Equal(c.now()) {
		t.Fatalf("invited at %v", got.InvitedAt)
	}
	e := lastEntry(t, gdb)
	if e.Action != ActionInvited || e.ActorName != "Sam Ortiz" || e.CustomerID == nil || *e.CustomerID != hp.ID ||
		e.Details != `{"contact":"Dana Whitlock","name":"Harbor & Pine Dental","to":"office@harborpine.example"}` {
		t.Fatalf("the trail: %+v", e)
	}

	// The link signs Dana in within the week, and says it was an invitation
	// once the week is out.
	c.advance(6 * 24 * time.Hour)
	if _, err := s.SignInWithLink(t.Context(), token, laptop); err != nil {
		t.Fatal(err)
	}
	if err := gdb.Transaction(func(tx *gorm.DB) error { return s.Invite(t.Context(), tx, sam, hp, c.now()) }); err != nil {
		t.Fatal(err)
	}
	_, late := box.last(t)
	c.advance(7*24*time.Hour + time.Second)
	_, err := s.SignInWithLink(t.Context(), late, laptop)
	if codeOf(err) != apierr.CodeSignInLinkExpired || detail(err, "invited") != true ||
		detail(err, "email") != "office@harborpine.example" {
		t.Fatalf("an invitation run out: %v", err)
	}
	var ae *apierr.Error
	if !errors.As(err, &ae) || ae.Message != "That invitation has expired. An invitation works once, within 7 days of being sent." {
		t.Fatalf("said %v", err)
	}
}

// An invitation that cannot be queued, or recorded, fails the transaction
// it is in, so that the customer is not added as invited without one.
func TestAnInvitationThatFails(t *testing.T) {
	tests := []struct {
		name  string
		fault *testsupport.Fault
		box   error
	}{
		{"queueing its email", nil, errors.New("the outbox is full")},
		{"reading the contact", &testsupport.Fault{Op: testsupport.Query, Table: "customer_people"}, nil},
		{"making its link", &testsupport.Fault{Op: testsupport.Create, Table: "sign_in_links"}, nil},
		{"marking the contact", &testsupport.Fault{Op: testsupport.Update, Table: "customer_people"}, nil},
		{"writing the trail", &testsupport.Fault{Op: testsupport.Create, Table: "activity"}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gdb, c, box := openDB(t), newClock(), &postbox{fail: tc.box}
			s := newService(gdb, c, box)
			hp := harbor(t, gdb, c)
			invite := func() error {
				return gdb.Transaction(func(tx *gorm.DB) error { return s.Invite(t.Context(), tx, sam, hp, c.now()) })
			}
			var err error
			if tc.fault != nil {
				err = whileFailing(t, gdb, *tc.fault, invite)
			} else {
				err = invite()
			}
			if err == nil {
				t.Fatal("invited")
			}
			if got := placeOf(t, gdb, hp); got.InvitedAt != nil || len(linksOf(t, gdb, hp.ID)) != 0 {
				t.Fatalf("left %v and %d links", got.InvitedAt, len(linksOf(t, gdb, hp.ID)))
			}
		})
	}

	// Without a mailer there is nothing to send it with.
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c, nil)
	hp := harbor(t, gdb, c)
	if err := gdb.Transaction(func(tx *gorm.DB) error { return s.Invite(t.Context(), tx, sam, hp, c.now()) }); err == nil {
		t.Fatal("invited with no mailer")
	}
}

// Staff send a contact a sign-in link from the customer's form: the sign-in
// email, saying who sent it, which works once within fifteen minutes; the
// contact is marked invited at the customer, which is answered, and
// Activity says Sam sent it.
func TestSendingAContactALink(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)

	got, err := s.SendLink(t.Context(), sam, hp.Slug, 0)
	if err != nil {
		t.Fatal(err)
	}
	if invited := placeOf(t, gdb, hp).InvitedAt; got.ID != hp.ID || invited == nil || !invited.Equal(c.now()) {
		t.Fatalf("answered %+v, invited at %v", got, invited)
	}
	m, token := box.last(t)
	if m.Template != billmail.TemplateSignInLink || m.To.Address != "office@harborpine.example" ||
		m.Expires == nil || !m.Expires.Equal(c.now().Add(fifteenMinutes)) || m.Params["by"] != "Sam Ortiz" ||
		m.Params["minutes"] != 15 || m.Params["link"] != linkPage+"#"+token {
		t.Fatalf("queued %+v", m)
	}
	links := linksOf(t, gdb, hp.ID)
	if len(links) != 1 || links[0].Purpose != models.SignInSent || !links[0].ExpiresAt.Equal(c.now().Add(fifteenMinutes)) {
		t.Fatalf("links %+v", links)
	}
	if e := lastEntry(t, gdb); e.Action != ActionLinkSent || e.ActorName != "Sam Ortiz" ||
		e.Details != `{"contact":"Dana Whitlock","name":"Harbor & Pine Dental","to":"office@harborpine.example"}` {
		t.Fatalf("the trail: %+v", e)
	}
	// It signs Dana in, as a link she asked for would.
	if _, err := s.SignInWithLink(t.Context(), token, laptop); err != nil {
		t.Fatal(err)
	}
}

// Somebody an account owner adds in the portal is invited as those staff add
// are, but the invitation says that the owner, at the customer, added them
// (added), as they did not hear of the business from its staff; and the
// trail says the owner invited them.
func TestInvitingSomebodyAnOwnerAdded(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	nora := join(t, gdb, c, hp, "Dr. Nora Fields", "nora@harborpine.example", models.MemberQuotes)
	dana := audit.Person(personAt(t, gdb, "office@harborpine.example"), hp.ID)
	place, err := people.At(t.Context(), gdb, hp.ID, nora.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.Transaction(func(tx *gorm.DB) error {
		return s.InvitePerson(t.Context(), tx, dana, hp, place, c.now())
	}); err != nil {
		t.Fatal(err)
	}
	m, _ := box.last(t)
	if m.Template != billmail.TemplatePortalInvite || m.To.Address != nora.Email || m.Params["by"] != "Dana Whitlock" ||
		m.Params["added"] != true || m.Params["customer"] != "Harbor & Pine Dental" {
		t.Fatalf("queued %+v", m)
	}
	if e := lastEntry(t, gdb); e.Action != ActionInvited || e.ActorKind != models.ActorCustomer ||
		e.ActorName != "Dana Whitlock" || !strings.Contains(e.Details, `"person":"Dr. Nora Fields"`) {
		t.Fatalf("the trail: %+v", e)
	}
}

// Anyone staff add who can sign in is invited as the contact is, naming the
// customer that added them, whose portal the invitation opens though they
// sign in for another customer too; and staff may send any of them a link.
// Somebody who only gets copies is invited to nothing, and sent no link, and
// a link for somebody not among the customer's people is not found.
func TestInvitingAndSendingLinksToItsPeople(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	kestrel := addCustomer(t, gdb, c, "Kestrel Law", "Ivy Moss", "billing@kestrel.example")
	jamie := bookkeeper(t, gdb, c, map[*models.Customer]string{kestrel: models.MemberOwner, hp: models.MemberPays})
	ana := join(t, gdb, c, hp, "Ana Ruiz", "ana@harborpine.example", models.MemberEmail)

	place, err := people.At(t.Context(), gdb, hp.ID, jamie.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.Transaction(func(tx *gorm.DB) error {
		return s.InvitePerson(t.Context(), tx, sam, hp, place, c.now())
	}); err != nil {
		t.Fatal(err)
	}
	m, token := box.last(t)
	if m.Template != billmail.TemplatePortalInvite || m.To.Address != jamie.Email || m.Params["customer"] != "Harbor & Pine Dental" ||
		m.Params["first"] != "Jamie" || m.Params["by"] != "Sam Ortiz" || m.Params["added"] != false {
		t.Fatalf("queued %+v", m)
	}
	if e := lastEntry(t, gdb); e.Action != ActionInvited ||
		e.Details != `{"name":"Harbor & Pine Dental","person":"Jamie Cole","to":"jamie.cole@bookkeeping.example"}` {
		t.Fatalf("the trail: %+v", e)
	}
	in, err := s.SignInWithLink(t.Context(), token, laptop)
	if err != nil || in.Customer.ID != hp.ID || in.Member.Role != models.MemberPays || in.Choose {
		t.Fatalf("the invitation opens %+v, %v; want Harbor & Pine, with nothing to choose", in, err)
	}

	sent, err := s.SendLink(t.Context(), sam, hp.Slug, jamie.ID)
	if err != nil || sent.ID != hp.ID {
		t.Fatalf("SendLink to Jamie = %+v, %v", sent, err)
	}
	if m, _ := box.last(t); m.Template != billmail.TemplateSignInLink || m.To.Address != jamie.Email {
		t.Fatalf("queued %+v", m)
	}
	if e := lastEntry(t, gdb); e.Action != ActionLinkSent || !strings.Contains(e.Details, `"person":"Jamie Cole"`) {
		t.Fatalf("the trail: %+v", e)
	}

	for _, tt := range []struct {
		name     string
		personID uint64
		code     apierr.Code
	}{
		{"one who only gets copies", ana.ID, apierr.CodeConflict},
		{"another customer's", personAt(t, gdb, "billing@kestrel.example").ID, apierr.CodeNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			before := len(box.all())
			if _, err := s.SendLink(t.Context(), sam, hp.Slug, tt.personID); codeOf(err) != tt.code {
				t.Fatalf("SendLink = %v, want %q", err, tt.code)
			}
			if len(box.all()) != before {
				t.Fatal("sent a link")
			}
		})
	}
	anaPlace, err := people.At(t.Context(), gdb, hp.ID, ana.ID)
	if err != nil {
		t.Fatal(err)
	}
	err = gdb.Transaction(func(tx *gorm.DB) error { return s.InvitePerson(t.Context(), tx, sam, hp, anaPlace, c.now()) })
	if err == nil || codeOf(err) != "" {
		t.Fatalf("inviting one who only gets copies = %v, want a mistake of the caller's", err)
	}
}

// A link is not sent for a customer nobody has, nor to an archived one's
// contact, nor to a customer with nobody to send it to, nor past the bound
// on links to one address, which links asked for on the sign-in page count
// towards too.
func TestALinkStaffCannotSend(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	gone := addCustomer(t, gdb, c, "Copperline Logistics", "Marcus Bell", "ap@copperline.example")
	archive(t, gdb, c, gone)

	if _, err := s.SendLink(t.Context(), sam, "nobody", 0); codeOf(err) != apierr.CodeNotFound {
		t.Fatalf("for nobody: %v", err)
	}
	if _, err := s.SendLink(t.Context(), sam, gone.Slug, 0); codeOf(err) != apierr.CodeConflict {
		t.Fatalf("for an archived customer: %v", err)
	}
	alone := addCustomer(t, gdb, c, "Bluebird Bakery", "Ana Ruiz", "ana@bluebird.example")
	withNobody(t, gdb, alone)
	if _, err := s.SendLink(t.Context(), sam, alone.Slug, 0); codeOf(err) != apierr.CodeConflict ||
		!strings.Contains(err.Error(), "Bluebird Bakery has no email address") {
		t.Fatalf("for a customer with nobody: %v", err)
	}
	if err := s.AskLink(t.Context(), hp.Email, false, laptop); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := s.SendLink(t.Context(), sam, hp.Slug, 0); err != nil {
			t.Fatal(err)
		}
	}
	_, err := s.SendLink(t.Context(), sam, hp.Slug, 0)
	var ae *apierr.Error
	if codeOf(err) != apierr.CodeRateLimited || !errors.As(err, &ae) ||
		ae.Message != "3 sign-in links have gone to office@harborpine.example in the last 15 minutes. Wait a few minutes before sending another." {
		t.Fatalf("a fourth: %v", err)
	}
	if n := len(box.all()); n != 3 {
		t.Fatalf("sent %d", n)
	}
	// The bound is a window: a quarter of an hour on, another goes.
	c.advance(15*time.Minute + time.Second)
	if _, err := s.SendLink(t.Context(), sam, hp.Slug, 0); err != nil {
		t.Fatal(err)
	}
}

// A link that cannot be sent leaves the customer as it was.
func TestALinkStaffSendThatFails(t *testing.T) {
	for _, f := range []testsupport.Fault{
		{Op: testsupport.Query, Table: "customers"},
		{Op: testsupport.Query, Table: "customer_people"},
		{Op: testsupport.Create, Table: "sign_in_links"},
		{Op: testsupport.Update, Table: "customer_people"},
		{Op: testsupport.Create, Table: "activity"},
	} {
		t.Run(string(f.Op)+" "+f.Table, func(t *testing.T) {
			gdb, c, box := openDB(t), newClock(), &postbox{}
			s := newService(gdb, c, box)
			hp := harbor(t, gdb, c)
			err := whileFailing(t, gdb, f, func() error {
				_, err := s.SendLink(t.Context(), sam, hp.Slug, 0)
				return err
			})
			if err == nil || codeOf(err) != "" {
				t.Fatalf("SendLink = %v, want a failure of its own", err)
			}
			if got := placeOf(t, gdb, hp); got.InvitedAt != nil || len(linksOf(t, gdb, hp.ID)) != 0 {
				t.Fatalf("left %v and %d links", got.InvitedAt, len(linksOf(t, gdb, hp.ID)))
			}
		})
	}
}
