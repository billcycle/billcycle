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

package invoices_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
)

// sentToKestrel is a world with the redesign sent to Kestrel Law's billing
// address and to Dr. Nora Fields at the firm's own, and its links: the
// billing address's, the contact's, and staff's.
func sentToKestrel(t *testing.T) (*world, *models.Customer, []models.DocumentLink) {
	t.Helper()
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.fields(t)
	d := w.make(t, redesign(c))
	w.send(t, d, "billing@kestrel.example", "kestrel-law@example.com")
	return w, c, w.linksOf(t, d.Invoice.ID)
}

// An invoice's link opens it, and the first time each link sent to somebody
// does, the trail says who opened it; opening it again is counted on the link
// alone, and staff's own link, which names nobody, makes no entry.
func TestOpen(t *testing.T) {
	w, c, ls := sentToKestrel(t)
	w.clock = now.Add(2 * time.Hour)

	opened, err := w.svc.Open(t.Context(), w.links.Token(ls[0]))
	if err != nil {
		t.Fatal(err)
	}
	if *opened.Invoice.Number != "INV-2026-0001" || len(opened.Lines) != 3 || len(opened.Taxes) != 2 {
		t.Errorf("opened %v with %d lines and %d taxes", opened.Invoice.Number, len(opened.Lines), len(opened.Taxes))
	}
	var row models.Activity
	if err := w.db.Order("id DESC").Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.ActorKind != models.ActorCustomer || row.ActorID == nil || *row.ActorID != c.ID ||
		row.ActorName != "billing@kestrel.example" || row.Action != invoices.ActionViewed ||
		row.Details != `{"by":"","email":"billing@kestrel.example","number":"INV-2026-0001"}` {
		t.Errorf("entry %+v", row)
	}

	// Opened again an hour later, the link counts it, and the trail has
	// nothing more to say.
	entries := len(w.entries(t))
	w.clock = now.Add(3 * time.Hour)
	if _, err := w.svc.Open(t.Context(), w.links.Token(ls[0])); err != nil {
		t.Fatal(err)
	}
	var l models.DocumentLink
	if err := w.db.Take(&l, ls[0].ID).Error; err != nil {
		t.Fatal(err)
	}
	if l.Views != 2 || l.FirstViewedAt == nil || !l.FirstViewedAt.Equal(now.Add(2*time.Hour)) ||
		l.LastViewedAt == nil || !l.LastViewedAt.Equal(w.clock) {
		t.Errorf("link seen %d times, first %v, last %v", l.Views, l.FirstViewedAt, l.LastViewedAt)
	}
	if n := len(w.entries(t)); n != entries {
		t.Errorf("%d entries after opening it again, want %d", n, entries)
	}

	// The link sent to the contact names them.
	if _, err := w.svc.Open(t.Context(), w.links.Token(ls[1])); err != nil {
		t.Fatal(err)
	}
	e := w.last(t)
	if e.Actor != "Dr. Nora Fields" || e.Action != invoices.ActionViewed ||
		said(t, e.Details) != `{"by":"Dr. Nora Fields","email":"kestrel-law@example.com","number":"INV-2026-0001"}` {
		t.Errorf("entry %+v", e)
	}

	// Staff's own opens it and counts, and makes no entry.
	entries = len(w.entries(t))
	if _, err := w.svc.Open(t.Context(), w.links.Token(ls[2])); err != nil {
		t.Fatal(err)
	}
	var staffs models.DocumentLink
	if err := w.db.Take(&staffs, ls[2].ID).Error; err != nil {
		t.Fatal(err)
	}
	if staffs.Views != 1 || len(w.entries(t)) != entries {
		t.Errorf("staff's link seen %d times, %d entries; want once, and %d", staffs.Views, len(w.entries(t)), entries)
	}

	// A void invoice still opens, for the page to say it is void.
	if _, err := w.svc.Void(t.Context(), sam, "INV-2026-0001", "Billed twice.", "INV-2026-0001"); err != nil {
		t.Fatal(err)
	}
	if opened, err := w.svc.Open(t.Context(), w.links.Token(ls[0])); err != nil || opened.Invoice.Status != models.InvoiceVoid {
		t.Errorf("the void invoice opened as %v, %v", opened, err)
	}
}

// closedLink adds a link to the invoice with id, sent to somebody whose
// address reaches its customer no longer: closed at at (links.Close).
func (w *world) closedLink(t *testing.T, id uint64, at time.Time) models.DocumentLink {
	t.Helper()
	l, err := w.links.Make(t.Context(), w.db, models.LinkInvoice, id, "owen@marsh-books.example", "Owen Marsh")
	if err != nil {
		t.Fatal(err)
	}
	l.ClosedAt = &at
	if err := w.db.Model(&l).Update("closed_at", at).Error; err != nil {
		t.Fatal(err)
	}
	return l
}

// A link that opens nothing is not found, whatever the reason; one that has
// run out is refused as expired, saying which invoice it opened, when it
// stopped, and where a fresh one would go, masked: nowhere, for one closed.
func TestOpenRefuses(t *testing.T) {
	w, c, ls := sentToKestrel(t)
	another := w.make(t, redesign(c))
	toDraft, err := w.links.Make(t.Context(), w.db, models.LinkInvoice, another.Invoice.ID, "billing@kestrel.example", "")
	if err != nil {
		t.Fatal(err)
	}
	revokedAt := now.Add(time.Hour)
	if err := w.db.Model(&models.DocumentLink{}).Where("id = ?", ls[1].ID).Update("revoked_at", revokedAt).Error; err != nil {
		t.Fatal(err)
	}
	closed := w.closedLink(t, ls[0].DocumentID, revokedAt)

	t.Run("not found", func(t *testing.T) {
		for _, token := range []string{"", "nothing", "1-AAAAAAAAAAAAAAAAAAAAAA", w.links.Token(toDraft)} {
			_, err := w.svc.Open(t.Context(), token)
			e, _ := refusal(t, err)
			if e.Code != apierr.CodeNotFound || e.Message != "This link opens nothing. Check that it was copied whole from the email." {
				t.Errorf("%q: %s %q", token, e.Code, e.Message)
			}
		}
	})

	t.Run("expired", func(t *testing.T) {
		w.clock = ls[0].ExpiresAt.UTC()
		tests := []struct {
			name    string
			link    models.DocumentLink
			stopped time.Time
			sentTo  string
		}{
			{"run out", ls[0], ls[0].ExpiresAt, "b•••g@kestrel.example"},
			{"revoked", ls[1], revokedAt, "k•••w@example.com"},
			{"staff's own", ls[2], ls[2].ExpiresAt, ""},
			{"closed", closed, revokedAt, ""},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				before := w.snapshot(t)
				_, err := w.svc.Open(t.Context(), w.links.Token(tt.link))
				e, _ := refusal(t, err)
				if e.Code != apierr.CodeLinkExpired || e.Status != 410 || e.Message != "This link to invoice INV-2026-0001 has run out." {
					t.Errorf("got %s %d %q", e.Code, e.Status, e.Message)
				}
				stopped, _ := e.Details["stopped_at"].(time.Time)
				if e.Details["number"] != "INV-2026-0001" || !stopped.Equal(tt.stopped) || e.Details["sent_to"] != tt.sentTo {
					t.Errorf("details %v, want it stopped at %v, sent to %q", e.Details, tt.stopped, tt.sentTo)
				}
				if after := w.snapshot(t); after != before {
					t.Errorf("an expired link changed what was there:\nbefore %s\nafter  %s", before, after)
				}
			})
		}
	})
}

// An expired link offers a fresh one, emailed to the address it was sent to,
// with the email the invoice would be sent with; asking again at once sends
// nothing more, so that a page asked twice fills nobody's inbox.
func TestRenew(t *testing.T) {
	w, c, ls := sentToKestrel(t)
	w.clock = ls[0].ExpiresAt.UTC()

	masked, err := w.svc.Renew(t.Context(), w.links.Token(ls[1]))
	if err != nil {
		t.Fatal(err)
	}
	if masked != "k•••w@example.com" {
		t.Errorf("sent to %q, want k•••w@example.com", masked)
	}
	all := w.linksOf(t, ls[0].DocumentID)
	if len(all) != 4 {
		t.Fatalf("%d links, want a fourth", len(all))
	}
	fresh := all[3]
	if fresh.Email != "kestrel-law@example.com" || fresh.Name != "Dr. Nora Fields" ||
		!fresh.ExpiresAt.Equal(w.clock.AddDate(0, 0, 90)) || !w.links.Opens(fresh) {
		t.Errorf("fresh link %+v", fresh)
	}
	mail := w.outbox(t)
	if len(mail) != 3 {
		t.Fatalf("%d emails, want a third", len(mail))
	}
	m := mail[2]
	if m.ToAddress != "kestrel-law@example.com" || m.ToName != "Dr. Nora Fields" || m.Subject != "New invoice: Website redesign" ||
		m.Params["link"] != w.links.URL(fresh) || m.Params["message"] != "Hi Nora,\n\nHere is invoice INV-2026-0001, for Website redesign." ||
		*m.DedupeKey != fmt.Sprintf("invoice:%d:link:%d", fresh.DocumentID, fresh.ID) {
		t.Errorf("email to %q <%s>, %q, %v, key %s", m.ToName, m.ToAddress, m.Subject, m.Params, *m.DedupeKey)
	}
	e := w.last(t)
	if e.Actor != "Dr. Nora Fields" || e.Action != invoices.ActionLinkRenewed || *e.Customer != c.ID ||
		said(t, e.Details) != `{"by":"Dr. Nora Fields","email":"kestrel-law@example.com","number":"INV-2026-0001"}` {
		t.Errorf("entry %+v", e)
	}
	if _, err := w.svc.Open(t.Context(), w.links.Token(fresh)); err != nil {
		t.Errorf("the fresh link: %v", err)
	}

	// Asked again within the quarter hour, by the same link or another to
	// the same address, it says where it sent the last and sends nothing.
	w.clock = w.clock.Add(14 * time.Minute)
	before := w.snapshot(t)
	if masked, err := w.svc.Renew(t.Context(), w.links.Token(ls[1])); err != nil || masked != "k•••w@example.com" {
		t.Errorf("asked again: %q, %v", masked, err)
	}
	if after := w.snapshot(t); after != before {
		t.Errorf("asking again changed what was there:\nbefore %s\nafter  %s", before, after)
	}

	// The billing address is another, and is sent its own.
	if masked, err := w.svc.Renew(t.Context(), w.links.Token(ls[0])); err != nil || masked != "b•••g@kestrel.example" {
		t.Errorf("the billing address's: %q, %v", masked, err)
	}
	if n := len(w.outbox(t)); n != 4 {
		t.Errorf("%d emails, want a fourth, to the billing address", n)
	}

	// Once the quarter hour is out, asking sends another.
	w.clock = w.clock.Add(2 * time.Minute)
	if _, err := w.svc.Renew(t.Context(), w.links.Token(ls[1])); err != nil {
		t.Fatal(err)
	}
	if n := len(w.outbox(t)); n != 5 {
		t.Errorf("%d emails, want a fifth", n)
	}

	t.Run("refused", func(t *testing.T) {
		tests := []struct {
			name  string
			token string
			code  apierr.Code
			says  string
		}{
			{"a link that still opens", w.links.Token(fresh), apierr.CodeConflict, "This link still opens the invoice."},
			{"staff's own", w.links.Token(ls[2]), apierr.CodeConflict,
				"This link was copied from the invoice's page, so it was sent to nobody: ask for a fresh one."},
			{"one closed", w.links.Token(w.closedLink(t, fresh.DocumentID, w.clock)), apierr.CodeConflict,
				"This link has been closed, so no fresh one is emailed in its place: ask for one."},
			{"no link", "nothing", apierr.CodeNotFound, "This link opens nothing. Check that it was copied whole from the email."},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				before := w.snapshot(t)
				_, err := w.svc.Renew(t.Context(), tt.token)
				e, _ := refusal(t, err)
				if e.Code != tt.code || e.Message != tt.says {
					t.Errorf("got %s %q, want %s %q", e.Code, e.Message, tt.code, tt.says)
				}
				if after := w.snapshot(t); after != before {
					t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
				}
			})
		}
	})
}
