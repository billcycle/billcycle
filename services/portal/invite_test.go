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
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	billmail "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// sam is the member of staff who invites contacts.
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
// week, the customer marked invited, and the invitation on its Activity as
// Sam's.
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
		m.Params["by"] != "Sam Ortiz" || m.Params["link"] != linkPage+"#"+token {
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
	if got := reload(t, gdb, hp.ID); got.PortalInvitedAt == nil || !got.PortalInvitedAt.Equal(c.now()) ||
		hp.PortalInvitedAt == nil || !hp.PortalInvitedAt.Equal(c.now()) {
		t.Fatalf("invited at %v, the customer given %v", got.PortalInvitedAt, hp.PortalInvitedAt)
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
		{"making its link", &testsupport.Fault{Op: testsupport.Create, Table: "sign_in_links"}, nil},
		{"marking the customer", &testsupport.Fault{Op: testsupport.Update, Table: "customers"}, nil},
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
			if got := reload(t, gdb, hp.ID); got.PortalInvitedAt != nil || len(linksOf(t, gdb, hp.ID)) != 0 {
				t.Fatalf("left %v and %d links", got.PortalInvitedAt, len(linksOf(t, gdb, hp.ID)))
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
