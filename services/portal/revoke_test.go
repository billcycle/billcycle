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
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// Revoking every link ends each sign-in link not used yet, whoever it was
// for and why it was sent, and each link to a document that might still
// open it, and records why and how many on Activity: whoever then opens one
// is told it has run out, with the address to send a fresh one to. Nobody
// signed in is signed out, a link used before stays used, and a link asked
// for after works as usual. Settings › Customer portal says when it was last
// done, by whom.
func TestRevokingEveryLink(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	if last, err := s.LastRevoked(t.Context()); err != nil || last != nil {
		t.Fatalf("before the first: %+v, %v", last, err)
	}

	in := askAndSignIn(t, s, box, "office@harborpine.example", laptop)
	if err := s.AskLink(t.Context(), "office@harborpine.example", false, laptop); err != nil {
		t.Fatal(err)
	}
	_, asked := box.last(t)
	if err := gdb.Transaction(func(tx *gorm.DB) error { return s.Invite(t.Context(), tx, sam, hp, c.now()) }); err != nil {
		t.Fatal(err)
	}
	_, invited := box.last(t)
	// A link to an invoice, sent to Harbor & Pine Dental, and one that ran
	// out long ago.
	sent := models.DocumentLink{Kind: models.LinkInvoice, DocumentID: 4, Email: "office@harborpine.example",
		CreatedAt: c.now(), ExpiresAt: c.now().Add(90 * 24 * time.Hour)}
	old := models.DocumentLink{Kind: models.LinkInvoice, DocumentID: 3, Email: "office@harborpine.example",
		CreatedAt: c.now().AddDate(-1, 0, 0), ExpiresAt: c.now().AddDate(-1, 3, 0)}
	for _, l := range []*models.DocumentLink{&sent, &old} {
		if err := gdb.Create(l).Error; err != nil {
			t.Fatal(err)
		}
	}
	c.advance(time.Minute)

	for _, why := range []string{"", "  ", strings.Repeat("x", 501)} {
		if _, err := s.RevokeEveryLink(t.Context(), sam, why); codeOf(err) != apierr.CodeValidation ||
			detail(err, "field") != "reason" {
			t.Fatalf("revoked for %q: %v, want it refused under the reason", why, err)
		}
	}
	got, err := s.RevokeEveryLink(t.Context(), sam, "  A forwarded email reached the wrong person ")
	if err != nil {
		t.Fatal(err)
	}
	if want := (Revoked{At: c.now(), By: "Sam Ortiz", Links: 1, SignInLinks: 2}); got != want {
		t.Fatalf("revoked %+v, want %+v", got, want)
	}
	e := lastEntry(t, gdb)
	var details map[string]any
	if err := json.Unmarshal([]byte(e.Details), &details); err != nil {
		t.Fatal(err)
	}
	if e.Action != ActionLinksRevoked || e.ActorName != "Sam Ortiz" || e.CustomerID != nil ||
		details["reason"] != "A forwarded email reached the wrong person" || details["count"] != 3.0 ||
		details["links"] != 1.0 || details["sign_in_links"] != 2.0 {
		t.Fatalf("recorded %+v", e)
	}

	// The links stopped; the session did not.
	for name, token := range map[string]string{"asked": asked, "invitation": invited} {
		_, err := s.SignInWithLink(t.Context(), token, laptop)
		if codeOf(err) != apierr.CodeSignInLinkExpired || detail(err, "email") != "office@harborpine.example" {
			t.Errorf("the %s link after: %v, want it run out, offering a fresh one", name, err)
		}
	}
	var after models.DocumentLink
	if err := gdb.Take(&after, sent.ID).Error; err != nil || after.RevokedAt == nil || !after.RevokedAt.Equal(c.now()) {
		t.Errorf("the link to the invoice: revoked at %v, %v", after.RevokedAt, err)
	}
	if p, err := s.Authenticate(t.Context(), in.Token); err != nil || p.Session.ID != in.Session.ID {
		t.Errorf("the session after: %+v, %v", p, err)
	}
	if used := linksOf(t, gdb, hp.ID)[0]; used.UsedAt == nil || used.ExpiresAt.Equal(c.now()) {
		t.Errorf("the link used before: %+v", used)
	}

	last, err := s.LastRevoked(t.Context())
	if err != nil || last == nil || *last != got {
		t.Fatalf("LastRevoked = %+v, %v, want %+v", last, err, got)
	}
	// A link asked for after works.
	c.advance(time.Minute)
	askAndSignIn(t, s, box, "office@harborpine.example", phone)
	again, err := s.RevokeEveryLink(t.Context(), sam, "Again")
	if err != nil || again.Links != 0 || again.SignInLinks != 0 {
		t.Fatalf("revoked again: %+v, %v, want nothing left to stop", again, err)
	}
	if last, _ := s.LastRevoked(t.Context()); last == nil || !last.At.Equal(c.now()) {
		t.Fatalf("LastRevoked after the second = %+v", last)
	}
}

// Each statement of revoking every link, failed in turn, is an error that
// says what was being done, and stops no link; reading when it was last done
// says what failed too.
func TestRevokingEveryLinkThatFails(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	if err := s.AskLink(t.Context(), "office@harborpine.example", false, laptop); err != nil {
		t.Fatal(err)
	}
	before := footprint(t, gdb, hp.ID)
	for _, tt := range []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"the links to documents", testsupport.Fault{Op: testsupport.Update, Table: "document_links"}, "revoke the links"},
		{"the sign-in links", testsupport.Fault{Op: testsupport.Update, Table: "sign_in_links"}, "end the sign-in links"},
		{"the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, "record portal.links_revoked"},
	} {
		err := whileFailing(t, gdb, tt.fault, func() error {
			_, err := s.RevokeEveryLink(t.Context(), sam, "A forwarded email reached the wrong person")
			return err
		})
		if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
			t.Fatalf("%s: %v, want the failure, saying %q", tt.name, err, tt.says)
		}
		unchanged(t, gdb, hp.ID, before)
	}
	err := whileFailing(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: "activity"}, func() error {
		_, err := s.LastRevoked(t.Context())
		return err
	})
	if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "find when every link was last revoked") {
		t.Fatalf("reading when it was last done: %v", err)
	}
}
