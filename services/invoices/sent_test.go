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
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/invoices"
)

// A sent invoice's page shows it as it was sent, whatever has changed since,
// with the customer as they are now, the newest link staff can copy, and
// what has happened to it.
func TestSentShowsTheInvoiceAsItWasSent(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.kestrel(t)
	d := w.make(t, redesign(c))
	number := *w.send(t, d, "billing@kestrel.example").Invoice.Number

	// The business and the customer change their names after it was sent.
	w.rules.v.General.BusinessName = "Fjord Works Group"
	if err := w.db.Model(c).Update("name", "Kestrel & Finch Law").Error; err != nil {
		t.Fatal(err)
	}

	got, err := w.svc.Sent(t.Context(), number)
	if err != nil {
		t.Fatal(err)
	}
	if got.Invoice.SentAs == nil || got.Invoice.SentAs.Business.Name != "Fjord Works" ||
		got.Invoice.SentAs.Customer.Name != "Kestrel Law" || got.Customer.Name != "Kestrel & Finch Law" {
		t.Errorf("sent as %+v to %q, want it as sent, to the customer as they are now", got.Invoice.SentAs, got.Customer.Name)
	}
	if !slices.Equal(lineWords(got.Lines), lineWords(d.Lines)) || !slices.Equal(taxWords(got.Taxes), taxWords(d.Taxes)) {
		t.Errorf("lines %q, taxes %q", lineWords(got.Lines), taxWords(got.Taxes))
	}
	ls := w.linksOf(t, d.Invoice.ID)
	if got.StaffLink != w.links.URL(ls[1]) || !got.Linked {
		t.Errorf("staff's link %q, linked %v, want %q", got.StaffLink, got.Linked, w.links.URL(ls[1]))
	}
	if acts := actions(got.History); !slices.Equal(acts, []string{invoices.ActionSent, invoices.ActionDraftMade}) {
		t.Errorf("history %q", acts)
	}

	// Autopay's work at it is news on its page: a try the bank declined,
	// giving up after the last, and a new card asked for. Autopay turned on
	// for the customer is not, about the invoice or not.
	for _, action := range []string{
		"payments.autopay_declined", "payments.autopay_gave_up", "payments.autopay_asked", "payments.autopay_on",
	} {
		if err := audit.Record(t.Context(), w.db, w.clock, audit.Event{
			Actor: audit.System, Action: action, About: audit.Invoice(d.Invoice.ID, c.ID),
		}); err != nil {
			t.Fatal(err)
		}
	}
	tried, err := w.svc.Sent(t.Context(), number)
	if err != nil {
		t.Fatal(err)
	}
	if acts := actions(tried.History); !slices.Equal(acts, []string{
		"payments.autopay_asked", "payments.autopay_gave_up", "payments.autopay_declined", invoices.ActionSent,
		invoices.ActionDraftMade,
	}) {
		t.Errorf("history with autopay's tries %q", acts)
	}

	// A saved change to a draft is not news on the invoice's page: only
	// what changed where it stands is.
	other := w.make(t, redesign(c))
	in := redesign(c)
	in.Title = "Website redesign, second half"
	if _, err := w.svc.Change(t.Context(), sam, other.Invoice.ID, in); err != nil {
		t.Fatal(err)
	}
	sentOther := w.send(t, other, "billing@kestrel.example")
	if acts := actions(sentOther.History); !slices.Equal(acts, []string{invoices.ActionSent, invoices.ActionDraftMade}) {
		t.Errorf("the second's history %q", acts)
	}

	// A fresh link for staff is the one the page offers while the first
	// still opens it too.
	made, err := w.svc.MakeLink(t.Context(), sam, number)
	if err != nil {
		t.Fatal(err)
	}
	ls = w.linksOf(t, d.Invoice.ID)
	if len(ls) != 3 || !ls[2].IsStaffs() || made.StaffLink != w.links.URL(ls[2]) {
		t.Fatalf("made %q, links %+v", made.StaffLink, ls)
	}

	// Ninety days on, staff's links have run out, and the page has none to
	// copy until a fresh one is made.
	w.clock = ls[2].ExpiresAt.UTC()
	if got, err := w.svc.Sent(t.Context(), number); err != nil || got.StaffLink != "" || !got.Linked {
		t.Errorf("staff's link %q, linked %v, %v, want none, though links were made", got.StaffLink, got.Linked, err)
	}
	if made, err = w.svc.MakeLink(t.Context(), sam, number); err != nil {
		t.Fatal(err)
	}
	ls = w.linksOf(t, d.Invoice.ID)
	if made.StaffLink != w.links.URL(ls[3]) || !strings.HasPrefix(made.StaffLink, site+"/i/") {
		t.Errorf("made %q, want %q", made.StaffLink, w.links.URL(ls[3]))
	}
	if !ls[3].ExpiresAt.Equal(w.clock.AddDate(0, 0, 90)) {
		t.Errorf("the fresh link stops at %v, want 90 days on", ls[3].ExpiresAt)
	}

	// Staff making links is not news to anybody, so the trail says nothing.
	if e := w.last(t); e.Action != invoices.ActionSent {
		t.Errorf("the last entry is %s, want the second invoice's sending", e.Action)
	}

	for _, call := range []struct {
		name string
		do   func() error
	}{
		{"the page", func() error { _, err := w.svc.Sent(t.Context(), "INV-2026-0099"); return err }},
		{"a link", func() error { _, err := w.svc.MakeLink(t.Context(), sam, "INV-2026-0099"); return err }},
	} {
		e, _ := refusal(t, call.do())
		if e.Code != apierr.CodeNotFound || e.Message != "There is no invoice INV-2026-0099." {
			t.Errorf("%s of no invoice: %s %q", call.name, e.Code, e.Message)
		}
	}
}

// Voiding keeps the invoice and its number, owed nothing, saying why and who
// voided it; the page asks for the reason and the number typed to be sure.
func TestVoid(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.kestrel(t)
	d := w.make(t, redesign(c))
	number := *w.send(t, d, "billing@kestrel.example").Invoice.Number
	w.clock = now.Add(48 * time.Hour)

	t.Run("refused", func(t *testing.T) {
		tests := []struct {
			name, number, reason, typed string
			code                        apierr.Code
			field, says                 string
		}{
			{"no reason", number, " \n ", number, apierr.CodeValidation, "reason", "Say why it is voided."},
			{"a reason too long", number, strings.Repeat("a", 1001), number,
				apierr.CodeValidation, "reason", "That is too long: 1000 characters at most."},
			{"another number typed", number, "Billed twice.", "INV-2026-0002",
				apierr.CodeValidation, "confirm", "Type INV-2026-0001 to confirm."},
			{"nothing typed", number, "Billed twice.", "", apierr.CodeValidation, "confirm", "Type INV-2026-0001 to confirm."},
			{"no such invoice", "INV-2026-0099", "Billed twice.", "INV-2026-0099",
				apierr.CodeNotFound, "", "There is no invoice INV-2026-0099."},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				before := w.snapshot(t)
				_, err := w.svc.Void(t.Context(), sam, tt.number, tt.reason, tt.typed)
				e, field := refusal(t, err)
				if e.Code != tt.code || field != tt.field || e.Message != tt.says {
					t.Errorf("got %s on %q: %q; want %s on %q: %q", e.Code, field, e.Message, tt.code, tt.field, tt.says)
				}
				if after := w.snapshot(t); after != before {
					t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
				}
			})
		}
	})

	voided, err := w.svc.Void(t.Context(), sam, number, "  Billed twice:\n\nsee INV-2026-0002.  ", " INV-2026-0001 ")
	if err != nil {
		t.Fatal(err)
	}
	inv := voided.Invoice
	if inv.Status != models.InvoiceVoid || inv.VoidedAt == nil || !inv.VoidedAt.Equal(w.clock) || inv.VoidedBy != "Sam Ortiz" ||
		inv.VoidReason != "Billed twice:\n\nsee INV-2026-0002." || !inv.UpdatedAt.Equal(w.clock) {
		t.Errorf("voided: %s at %v by %q: %q", inv.Status, inv.VoidedAt, inv.VoidedBy, inv.VoidReason)
	}
	if *inv.Number != number || inv.Total != 227412 || inv.IsOverdue(today) {
		t.Errorf("void %s comes to %d; want its number and what it came to, and never overdue", *inv.Number, inv.Total)
	}
	e := w.last(t)
	if e.Actor != "Sam Ortiz" || e.Action != invoices.ActionVoided || *e.Customer != c.ID ||
		said(t, e.Details) != `{"currency":"USD","number":"INV-2026-0001","reason":"Billed twice:\n\nsee INV-2026-0002.",`+
			`"title":"Website redesign","total":227412}` {
		t.Errorf("entry %+v", e)
	}
	if acts := actions(voided.History); !slices.Equal(acts,
		[]string{invoices.ActionVoided, invoices.ActionSent, invoices.ActionDraftMade}) {
		t.Errorf("history %q", acts)
	}

	// Voiding cannot be undone, or done twice.
	before := w.snapshot(t)
	_, err = w.svc.Void(t.Context(), sam, number, "Again.", number)
	if e, _ := refusal(t, err); e.Code != apierr.CodeConflict || e.Message != "INV-2026-0001 was voided already." {
		t.Errorf("voiding again: %s %q", e.Code, e.Message)
	}
	if after := w.snapshot(t); after != before {
		t.Errorf("voiding again changed what was there:\nbefore %s\nafter  %s", before, after)
	}
}

// Each tab lists the invoices that stand where it says: a sent invoice is due
// up to its due day and overdue after it, in the business's time, and the
// Overdue tab puts the longest overdue first.
func TestTheTabsFollowWhereEachInvoiceStands(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.kestrel(t)
	draft := func(title, issued string, terms int) *invoices.Draft {
		in := redesign(c)
		in.Title, in.IssuedOn, in.TermsDays = title, issued, terms
		return w.make(t, in)
	}
	sent := func(title, issued string, terms int) string {
		return *w.send(t, draft(title, issued, terms), "billing@kestrel.example").Invoice.Number
	}
	sent("Due", today, 15)                // due December 23
	sent("Late", "2026-11-02", 30)        // due December 2
	sent("Later", "2026-11-20", 15)       // due December 5
	sent("Due today", "2026-11-23", 15)   // due December 8
	void := sent("Void", "2026-11-01", 7) // due November 8, but void
	if _, err := w.svc.Void(t.Context(), sam, void, "Sent in error.", void); err != nil {
		t.Fatal(err)
	}
	draft("Draft", "2026-11-01", 7)

	titles := func(status string) []string {
		t.Helper()
		got, total, err := w.svc.List(t.Context(), invoices.ListOptions{Status: status, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		out := make([]string, 0, len(got))
		for _, l := range got {
			out = append(out, l.Invoice.Title)
		}
		if total != int64(len(out)) {
			t.Errorf("%s: %d in all, but %d listed", status, total, len(out))
		}
		return out
	}
	tabs := []struct {
		status string
		want   []string
	}{
		// Every invoice: those sent, the void one among them, before the draft.
		{"", []string{"Due", "Due today", "Later", "Late", "Void", "Draft"}},
		{invoices.StatusDraft, []string{"Draft"}},
		{invoices.StatusDue, []string{"Due", "Due today"}},
		{invoices.StatusOverdue, []string{"Late", "Later"}},
		{invoices.StatusVoid, []string{"Void"}},
	}
	for _, tab := range tabs {
		if got := titles(tab.status); !slices.Equal(got, tab.want) {
			t.Errorf("tab %q lists %q, want %q", tab.status, got, tab.want)
		}
	}
	counts, err := w.svc.Counts(t.Context(), invoices.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if want := (invoices.Counts{All: 6, Draft: 1, Due: 2, Overdue: 2, Void: 1, ThisYear: 6}); counts != want {
		t.Errorf("counts %+v, want %+v", counts, want)
	}
	if o, err := w.svc.Overdue(t.Context()); err != nil || o.Count != 2 {
		t.Errorf("overdue %+v, %v; want 2", o, err)
	}

	// Past midnight where the business is, the one due yesterday is late too.
	w.clock = time.Date(2026, 12, 9, 5, 0, 0, 0, time.UTC)
	if got := titles(invoices.StatusOverdue); !slices.Equal(got, []string{"Late", "Later", "Due today"}) {
		t.Errorf("a day on, Overdue lists %q", got)
	}
	if o, err := w.svc.Overdue(t.Context()); err != nil || o.Count != 3 {
		t.Errorf("a day on, overdue %+v, %v; want 3", o, err)
	}
}

// An invoice is overdue when it is due and today is past its due day, and
// then stands as overdue; otherwise it stands as its status says.
func TestStanding(t *testing.T) {
	tests := []struct {
		status, dueOn string
		overdue       bool
		standing      string
	}{
		{models.InvoiceDue, "2026-12-07", true, models.InvoiceOverdue},
		{models.InvoiceDue, today, false, models.InvoiceDue},
		{models.InvoiceDue, "2026-12-09", false, models.InvoiceDue},
		{models.InvoiceDraft, "2026-12-07", false, models.InvoiceDraft},
		{models.InvoiceVoid, "2026-12-07", false, models.InvoiceVoid},
	}
	for _, tt := range tests {
		inv := models.Invoice{Status: tt.status, DueOn: tt.dueOn}
		if got := inv.IsOverdue(today); got != tt.overdue {
			t.Errorf("%s, due %s: overdue %v, want %v", tt.status, tt.dueOn, got, tt.overdue)
		}
		if got := inv.Standing(today); got != tt.standing {
			t.Errorf("%s, due %s: stands %q, want %q", tt.status, tt.dueOn, got, tt.standing)
		}
	}
}
