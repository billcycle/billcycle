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

package quotes_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
)

// A link sent to somebody opens the quote as its customer reads it, and the
// first open since it was sent is kept as viewed, by the name the link was
// sent to; opened again, or by staff's own link, it is viewed no more. Its
// PDF opens as the page does.
func TestOpeningALink(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	w.create(t, w.as("sam"), store(c))
	o := w.sent(t, "QUO-2026-0001", "northwind-cycles@example.com", "owner@northwind-cycles.example")
	ls := w.linksOf(t, o.Quote.ID)

	w.clock = now.Add(time.Hour)
	staff, err := w.svc.Open(t.Context(), w.links.Token(ls[2]))
	if err != nil || staff.Quote.ViewedAt != nil {
		t.Fatalf("staff's link: %+v, %v", staff, err)
	}
	opened, err := w.svc.Open(t.Context(), w.links.Token(ls[0]))
	if err != nil {
		t.Fatal(err)
	}
	if q := opened.Quote; q.ViewedAt == nil || !q.ViewedAt.Equal(w.clock) || q.ViewedBy != "Gerald Park" ||
		len(opened.Lines) != 3 {
		t.Errorf("viewed %v by %q", q.ViewedAt, q.ViewedBy)
	}
	w.clock = now.Add(2 * time.Hour)
	if _, err := w.svc.Open(t.Context(), w.links.Token(ls[1])); err != nil {
		t.Fatal(err)
	}
	if q := w.fresh(t, "QUO-2026-0001"); !q.ViewedAt.Equal(now.Add(time.Hour)) || q.ViewedBy != "Gerald Park" {
		t.Errorf("viewed again: %v by %q", q.ViewedAt, q.ViewedBy)
	}
	var seen models.DocumentLink
	if err := w.db.Take(&seen, ls[1].ID).Error; err != nil || seen.Views != 1 {
		t.Errorf("the link was not seen: %+v, %v", seen, err)
	}
	var viewed models.Activity
	if err := w.db.Where("action = ?", "quotes.viewed").Take(&viewed).Error; err != nil {
		t.Fatal(err)
	}
	if viewed.ActorKind != models.ActorCustomer || viewed.ActorName != "Gerald Park" ||
		!strings.Contains(viewed.Details, `"version":1`) {
		t.Errorf("trail: %s %s %s", viewed.ActorKind, viewed.ActorName, viewed.Details)
	}

	file, err := w.svc.LinkPDF(t.Context(), w.links.Token(ls[1]))
	if err != nil || !strings.HasPrefix(string(file.Data), "%PDF-") {
		t.Errorf("PDF: %v", err)
	}
	if got := w.trail(t); !slices.Equal(got, []string{
		"quotes.draft_made QUO-2026-0001", "quotes.sent QUO-2026-0001", "quotes.viewed QUO-2026-0001",
	}) {
		t.Errorf("trail %v", got)
	}

	// Someone with an address that is not the customer's is named by it.
	w2 := newWorld(t)
	c2 := w2.customer(t, "Northwind Cycles", "Woodstock", "USD")
	w2.create(t, w2.as("sam"), store(c2))
	o2 := w2.sent(t, "QUO-2026-0001", "owner@northwind-cycles.example")
	if got, err := w2.svc.Open(t.Context(), w2.links.Token(w2.linksOf(t, o2.Quote.ID)[0])); err != nil ||
		got.Quote.ViewedBy != "owner@northwind-cycles.example" {
		t.Errorf("viewed by %q, %v", got.Quote.ViewedBy, err)
	}
}

// A quote answered or run out still opens, and is viewed by nobody: only a
// quote waiting on its customer is.
func TestOpeningAQuoteAnswered(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	w.create(t, w.as("sam"), store(c))
	o := w.sent(t, "QUO-2026-0001", "northwind-cycles@example.com")
	w.stood(t, "QUO-2026-0001", models.QuoteDeclined, "2027-01-07")
	got, err := w.svc.Open(t.Context(), w.links.Token(w.linksOf(t, o.Quote.ID)[0]))
	if err != nil || got.Quote.ViewedAt != nil || got.Quote.Status != models.QuoteDeclined {
		t.Errorf("opened %+v, %v", got, err)
	}
}

// A link that names nothing, or a draft, is not found, alike; one that ran
// out is refused as expired, saying which quote it opened, when it stopped
// and where a fresh one would go, masked, as is its PDF.
func TestOpeningALinkRefused(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	w.create(t, w.as("sam"), store(c))
	o := w.sent(t, "QUO-2026-0001", "northwind-cycles@example.com")
	ls := w.linksOf(t, o.Quote.ID)
	token := w.links.Token(ls[0])

	for name, tok := range map[string]string{"nothing": "nope", "a draft's": func() string {
		w.create(t, w.as("sam"), store(c))
		var d models.Quote
		if err := w.db.Where("number = ?", "QUO-2026-0002").Take(&d).Error; err != nil {
			t.Fatal(err)
		}
		l, err := w.links.Make(t.Context(), w.db, models.LinkQuote, d.ID, "a@b.example", "")
		if err != nil {
			t.Fatal(err)
		}
		return w.links.Token(l)
	}()} {
		if _, err := w.svc.Open(t.Context(), tok); !isCode(err, apierr.CodeNotFound) {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := w.svc.LinkPDF(t.Context(), tok); !isCode(err, apierr.CodeNotFound) {
			t.Errorf("%s's PDF: %v", name, err)
		}
		if _, err := w.svc.Renew(t.Context(), tok); !isCode(err, apierr.CodeNotFound) {
			t.Errorf("%s renewed: %v", name, err)
		}
	}

	w.clock = now.AddDate(0, 0, 91)
	for name, do := range map[string]func() error{
		"opened":  func() error { _, err := w.svc.Open(t.Context(), token); return err },
		"its PDF": func() error { _, err := w.svc.LinkPDF(t.Context(), token); return err },
	} {
		err := do()
		e, ok := apierr.As(err)
		if !ok || e.Code != apierr.CodeLinkExpired || e.Details["number"] != "QUO-2026-0001" ||
			e.Details["sent_to"] != "n•••s@example.com" {
			t.Errorf("%s: %v %+v", name, err, e)
		}
	}
	// Revoked before it ran out, it stopped when it was revoked.
	revoked := now.Add(time.Hour)
	if err := w.db.Model(&ls[1]).Update("revoked_at", revoked).Error; err != nil {
		t.Fatal(err)
	}
	_, err := w.svc.Open(t.Context(), w.links.Token(ls[1]))
	e, ok := apierr.As(err)
	if !ok {
		t.Fatalf("staff's revoked link: %v", err)
	}
	if stopped, _ := e.Details["stopped_at"].(time.Time); !stopped.Equal(revoked) || e.Details["sent_to"] != "" {
		t.Errorf("staff's revoked link: %v", err)
	}
}

// A link closed, as the address it was sent to reaches the customer no
// longer, opens the quote no more, nor its PDF, and says so with no address
// to send a fresh one to; asked for one all the same, it is refused, and
// nothing is emailed.
func TestAClosedLinkOpensNothing(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	w.create(t, w.as("sam"), store(c))
	o := w.sent(t, "QUO-2026-0001", "northwind-cycles@example.com")
	l := w.linksOf(t, o.Quote.ID)[0]
	w.clock = now.Add(time.Hour)
	if err := w.db.Model(&l).Update("closed_at", w.clock).Error; err != nil {
		t.Fatal(err)
	}
	token := w.links.Token(l)
	for name, do := range map[string]func() error{
		"opened":  func() error { _, err := w.svc.Open(t.Context(), token); return err },
		"its PDF": func() error { _, err := w.svc.LinkPDF(t.Context(), token); return err },
	} {
		err := do()
		e, ok := apierr.As(err)
		if !ok || e.Code != apierr.CodeLinkExpired || e.Details["sent_to"] != "" {
			t.Errorf("%s: %v %+v", name, err, e)
			continue
		}
		if stopped, _ := e.Details["stopped_at"].(time.Time); !stopped.Equal(w.clock) {
			t.Errorf("%s: stopped at %v, want %v", name, stopped, w.clock)
		}
	}
	if _, err := w.svc.Renew(t.Context(), token); !isCode(err, apierr.CodeConflict) ||
		!strings.Contains(err.Error(), "This link has been closed") {
		t.Errorf("renewed: %v", err)
	}
	if n := len(w.outbox(t)); n != 1 {
		t.Errorf("%d emails, want the send's alone", n)
	}
}

// A link that ran out is renewed by email to the address it was sent to, in
// the quote's email as its template writes it, once in a while however
// often it is asked; one that still opens, or staff's own, is not.
func TestRenewingALink(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	w.create(t, w.as("sam"), store(c))
	o := w.sent(t, "QUO-2026-0001", "northwind-cycles@example.com")
	ls := w.linksOf(t, o.Quote.ID)
	token := w.links.Token(ls[0])

	if _, err := w.svc.Renew(t.Context(), token); !isCode(err, apierr.CodeConflict) {
		t.Errorf("renewed a link that opens: %v", err)
	}
	w.clock = now.AddDate(0, 0, 91)
	if _, err := w.svc.Renew(t.Context(), w.links.Token(ls[1])); !isCode(err, apierr.CodeConflict) {
		t.Errorf("renewed staff's: %v", err)
	}
	for range 2 {
		masked, err := w.svc.Renew(t.Context(), token)
		if err != nil || masked != "n•••s@example.com" {
			t.Fatalf("renewed to %q, %v", masked, err)
		}
	}
	mails := w.outbox(t)
	if len(mails) != 2 {
		t.Fatalf("%d emails, want the send's and one fresh link", len(mails))
	}
	m := mails[1]
	ls = w.linksOf(t, o.Quote.ID)
	if m.Template != "quote" || m.ToAddress != "northwind-cycles@example.com" || m.ToName != "Gerald Park" ||
		m.Subject != "Quote: Online store" || m.Params["link"] != w.links.URL(ls[2]) || ls[2].Name != "Gerald Park" {
		t.Errorf("fresh link %s to %s %q: %s, %v", m.Template, m.ToAddress, m.ToName, m.Subject, m.Params)
	}
	var renewed models.Activity
	if err := w.db.Where("action = ?", "quotes.link_renewed").Take(&renewed).Error; err != nil {
		t.Fatal(err)
	}
	if renewed.ActorName != "Gerald Park" || !strings.Contains(renewed.Details, `"email":"northwind-cycles@example.com"`) {
		t.Errorf("trail %s %s", renewed.ActorName, renewed.Details)
	}
	// After a while, asked again, it sends another.
	w.clock = w.clock.Add(20 * time.Minute)
	if _, err := w.svc.Renew(t.Context(), token); err != nil || len(w.outbox(t)) != 3 {
		t.Errorf("asked later: %v", err)
	}
}
