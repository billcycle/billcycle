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
	"context"
	"errors"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// ownTerms are BillCycle's own terms on quotes, in English, which a
// customer agrees to while Settings has none of the business's.
func ownTerms(t *testing.T) string {
	t.Helper()
	docs, err := documents.New()
	if err != nil {
		t.Fatal(err)
	}
	return docs.QuoteTerms("en")
}

// signed is an approval of a quote as first sent, signed "Gerald Park"
// with terms agreed to, from a phone.
func signed(terms string) quotes.Answer {
	return quotes.Answer{
		Version: 1, Name: "Gerald Park", Agreed: true, Terms: terms,
		Client: quotes.Client{IP: "203.0.113.7", UserAgent: "Mozilla/5.0 (iPhone)"},
	}
}

// A quote approved by its link is the link's to approve: the answer keeps
// the name typed, the terms agreed to and where it came from, starts what
// approving starts, as staff's Approve for them does, and the page then
// shows it with what it started. A link staff copied answers for the
// customer's contact.
func TestAnsweringAQuoteByItsLink(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	terms := ownTerms(t)
	q := w.offered(t, c, func(in *quotes.Input) { in.OneTimeAs, in.DepositPercent = models.QuoteOnceDeposit, 25 })
	token := w.links.Token(w.linksOf(t, q.ID)[0])
	opened, err := w.svc.Open(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	if opened.Terms != terms || opened.Signer != "" || opened.BilledIn != "USD" || opened.Joins != nil ||
		opened.Decision != nil || len(opened.Invoices) != 0 {
		t.Fatalf("opened with terms %q, signer %q, in %s, joining %v, answered %v, started %v", opened.Terms,
			opened.Signer, opened.BilledIn, opened.Joins, opened.Decision, opened.Invoices)
	}

	w.clock = now.Add(time.Hour)
	got, err := w.svc.ApproveByLink(t.Context(), token, signed(terms))
	if err != nil {
		t.Fatal(err)
	}
	d := got.Decision
	if got.Quote.Status != models.QuoteApproved || got.Terms != "" || d == nil {
		t.Fatalf("approved as %s with terms %q and %+v", got.Quote.Status, got.Terms, d)
	}
	if d.Answer != models.QuoteApproved || d.Through != models.QuoteThroughLink ||
		d.ByName != "owner@northwind-cycles.example" || d.TypedName != "Gerald Park" || d.Terms != terms ||
		d.IPAddress != "203.0.113.7" || d.UserAgent != "Mozilla/5.0 (iPhone)" || d.GivenOn != today ||
		!d.DecidedAt.Equal(w.clock) || d.Version != 1 || d.Reason != "" {
		t.Errorf("the approval is %+v", d)
	}
	if len(got.Invoices) != 1 || got.Invoices[0].QuotePart != models.QuotePartDeposit || got.Invoices[0].Number == nil {
		t.Errorf("it started %+v, want the deposit sent", got.Invoices)
	}
	if got.Joins == nil || got.Joins.Subscription.QuoteID == nil || *got.Joins.Subscription.QuoteID != q.ID {
		t.Errorf("it joins %+v, want the subscription it started", got.Joins)
	}
	a, ds := w.entry(t, quotes.ActionApproved)
	if a.ActorKind != models.ActorCustomer || a.ActorName != "owner@northwind-cycles.example" ||
		ds["typed"] != "Gerald Park" || ds["through"] != models.QuoteThroughLink || ds["deposit"] == nil {
		t.Errorf("the trail says %s %s %v", a.ActorKind, a.ActorName, ds)
	}
	again, err := w.svc.Open(t.Context(), token)
	if err != nil || again.Decision == nil || len(again.Invoices) != 1 || again.Joins == nil || again.Terms != "" {
		t.Errorf("opened again: %+v, %v", again, err)
	}

	// A quote sent to the customer's own address opens for its contact to
	// sign; staff's own link declines it for the contact, and the deposit
	// it drafted is thrown away.
	in := store(c)
	in.OneTimeAs, in.DepositPercent = models.QuoteOnceDeposit, 25
	q2 := w.create(t, w.as("sam"), in).Quote
	w.sent(t, q2.Number, c.Email)
	ls := w.linksOf(t, q2.ID)
	named, err := w.svc.Open(t.Context(), w.links.Token(ls[0]))
	if err != nil || named.Signer != "Gerald Park" {
		t.Fatalf("the contact's link signs as %q, %v", named.Signer, err)
	}
	staffs := w.links.Token(ls[1])
	declined, err := w.svc.DeclineByLink(t.Context(), staffs, quotes.Answer{Version: 1, Reason: " Not now. "})
	if err != nil {
		t.Fatal(err)
	}
	if d := declined.Decision; declined.Quote.Status != models.QuoteDeclined || declined.Signer != "Gerald Park" ||
		d == nil || d.Answer != models.QuoteDeclined || d.ByName != "Gerald Park" || d.Reason != "Not now." ||
		d.Through != models.QuoteThroughLink || len(declined.Invoices) != 0 || w.deposit(t, q2.ID) != "none" {
		t.Errorf("declined %+v with %+v", declined.Quote, d)
	}
	if a, ds := w.entry(t, quotes.ActionDeclined); a.ActorName != "Gerald Park" || ds["reason"] != "Not now." {
		t.Errorf("the trail says %s %v", a.ActorName, ds)
	}
}

// In the portal, the person signed in answers their customer's quote as
// the link's holder does, and the page then shows the answer: an approval
// adds to the subscription the quote joins; a decline throws the deposit
// it drafted away, and a quote declined is answered for good.
func TestAnsweringAQuoteInThePortal(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	terms := ownTerms(t)
	care := w.subscription(t, c, "Website care", nil)
	q := w.offered(t, c, func(in *quotes.Input) {
		in.MonthlyAs, in.Subscription = models.QuoteMonthlyAdd, care.ID
	})
	who := audit.Contact(c)
	theirs, err := w.svc.Their(t.Context(), c.ID, q.Number, who, false)
	if err != nil {
		t.Fatal(err)
	}
	if theirs.Terms != terms || theirs.Signer != "Gerald Park" || theirs.Joins == nil ||
		theirs.Joins.Subscription.ID != care.ID {
		t.Fatalf("opened with terms %q, signer %q, joining %+v", theirs.Terms, theirs.Signer, theirs.Joins)
	}
	got, err := w.svc.ApproveTheirs(t.Context(), c.ID, q.Number, who, signed(terms))
	if err != nil {
		t.Fatal(err)
	}
	if d := got.Decision; got.Quote.Status != models.QuoteApproved || d == nil ||
		d.Through != models.QuoteThroughPortal || d.ByName != "Gerald Park" || got.Joins == nil ||
		got.Joins.Subscription.ID != care.ID || got.Joins.Subscription.Monthly != 95000+15000 {
		t.Errorf("approved %+v with %+v, joining %+v", got.Quote, d, got.Joins)
	}

	declining := w.offered(t, c, func(in *quotes.Input) { in.OneTimeAs, in.DepositPercent = models.QuoteOnceDeposit, 25 })
	if w.deposit(t, declining.ID) == "none" {
		t.Fatal("no deposit was drafted")
	}
	w.clock = now.Add(time.Hour)
	declined, err := w.svc.DeclineTheirs(t.Context(), c.ID, declining.Number, who, quotes.Answer{
		Version: 1, Reason: "  The timing does not work.  ",
		Client: quotes.Client{IP: "198.51.100.4", UserAgent: "Mozilla/5.0 (Macintosh)"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if d := declined.Decision; declined.Quote.Status != models.QuoteDeclined || d == nil ||
		d.Answer != models.QuoteDeclined || d.Through != models.QuoteThroughPortal || d.ByName != "Gerald Park" ||
		d.Reason != "The timing does not work." || d.TypedName != "" || d.Terms != "" || d.IPAddress != "198.51.100.4" ||
		!d.DecidedAt.Equal(w.clock) || declined.Terms != "" || w.deposit(t, declining.ID) != "none" {
		t.Errorf("declined %+v with %+v", declined.Quote, d)
	}
	if a, ds := w.entry(t, quotes.ActionDeclined); a.ActorKind != models.ActorCustomer ||
		ds["through"] != models.QuoteThroughPortal || ds["reason"] != "The timing does not work." {
		t.Errorf("the trail says %s %v", a.ActorKind, ds)
	}
	for name, answer := range map[string]func() error{
		"approving": func() error {
			_, err := w.svc.ApproveTheirs(t.Context(), c.ID, declining.Number, who, signed(terms))
			return err
		},
		"declining": func() error {
			_, err := w.svc.DeclineTheirs(t.Context(), c.ID, declining.Number, who, quotes.Answer{Version: 1})
			return err
		},
	} {
		e, ok := apierr.As(answer())
		if !ok || e.Code != apierr.CodeConflict || e.Message != declining.Number+" was declined already." {
			t.Errorf("%s again: %v", name, e)
		}
	}
}

// An answer is refused, keeping nothing, when it lacks what it needs, when
// the quote is no longer waiting on the customer as the page showed it, or
// when it cannot be approved online for whom it is now.
func TestAnsweringAQuoteIsRefused(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	other := w.customer(t, "Juniper Ridge", "Stowe", "USD")
	terms := ownTerms(t)
	q := w.offered(t, c, func(in *quotes.Input) { in.OneTimeAs, in.DepositPercent = models.QuoteOnceDeposit, 25 })
	draft := w.create(t, w.as("sam"), store(c)).Quote
	link := w.linksOf(t, q.ID)[0]
	token := w.links.Token(link)
	who := audit.Contact(c)
	with := func(edit func(*quotes.Answer)) quotes.Answer {
		a := signed(terms)
		edit(&a)
		return a
	}
	byLink := func(a quotes.Answer) func() error {
		return func() error {
			_, err := w.svc.ApproveByLink(t.Context(), token, a)
			return err
		}
	}
	declineByLink := func(a quotes.Answer) func() error {
		return func() error {
			_, err := w.svc.DeclineByLink(t.Context(), token, a)
			return err
		}
	}
	stand := func(status, until string) func(t *testing.T) {
		return func(t *testing.T) { w.stood(t, q.Number, status, until) }
	}
	customer := func(column string, value any) func(t *testing.T) {
		return func(t *testing.T) {
			if err := w.db.Model(&c).Update(column, value).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	tests := []struct {
		name   string
		before func(t *testing.T)
		do     func() error
		code   apierr.Code
		want   string
	}{
		{"no name typed", nil, byLink(with(func(a *quotes.Answer) { a.Name = "  " })), apierr.CodeValidation,
			"Type your full name to sign."},
		{"a name too long", nil, byLink(with(func(a *quotes.Answer) { a.Name = strings.Repeat("n", 256) })),
			apierr.CodeValidation, "A name is 255 characters at most."},
		{"the box not ticked", nil, byLink(with(func(a *quotes.Answer) { a.Agreed = false })), apierr.CodeValidation,
			"Tick the box to say you approve the quote and accept the terms."},
		{"a reason too long", nil, declineByLink(quotes.Answer{Version: 1, Reason: strings.Repeat("é", 1001)}),
			apierr.CodeValidation, "Say why in 1000 characters at most."},
		{"terms that changed", nil, byLink(with(func(a *quotes.Answer) { a.Terms = "Pay up front." })),
			apierr.CodeWordsChanged, "The terms have changed. Read them again before you approve the quote."},
		{"a version sent before", nil, declineByLink(quotes.Answer{Version: 0}), apierr.CodeConflict,
			q.Number + " was changed and sent again since this page was opened: read it again before you answer it."},
		{"one that ran out", stand(models.QuotePending, "2026-12-07"), byLink(signed(terms)), apierr.CodeConflict,
			q.Number + " ran out on December 7, 2026, so it can no longer be answered: ask for a new quote."},
		{"one approved", stand(models.QuoteApproved, q.ValidUntil), declineByLink(quotes.Answer{Version: 1}),
			apierr.CodeConflict, q.Number + " was approved already."},
		{"one declined", stand(models.QuoteDeclined, q.ValidUntil), byLink(signed(terms)), apierr.CodeConflict,
			q.Number + " was declined already."},
		{"a customer archived", customer("archived_at", now), byLink(signed(terms)), apierr.CodeConflict,
			q.Number + " can no longer be approved online: ask about it."},
		{"a customer billed in another currency", customer("currency", "CAD"), byLink(signed(terms)),
			apierr.CodeConflict, q.Number + " is in USD, and you are billed in CAD now: ask for it to be sent again " +
				"in CAD."},
		{"a link run out", func(t *testing.T) {
			if err := w.db.Model(&link).Update("expires_at", now.Add(-time.Hour)).Error; err != nil {
				t.Fatal(err)
			}
		}, declineByLink(quotes.Answer{Version: 1}), apierr.CodeLinkExpired, "This link to quote " + q.Number +
			" has run out."},
		{"a link that opens nothing", nil, func() error {
			_, err := w.svc.ApproveByLink(t.Context(), "nothing", signed(terms))
			return err
		}, apierr.CodeNotFound, "This link opens nothing. Check that it was copied whole from the email."},
		{"another customer's quote", nil, func() error {
			_, err := w.svc.ApproveTheirs(t.Context(), other.ID, q.Number, who, signed(terms))
			return err
		}, apierr.CodeNotFound, "You have no quote " + q.Number + "."},
		{"a draft in the portal", nil, func() error {
			_, err := w.svc.DeclineTheirs(t.Context(), c.ID, draft.Number, who, quotes.Answer{Version: 0})
			return err
		}, apierr.CodeNotFound, "You have no quote " + draft.Number + "."},
		{"no name typed in the portal", nil, func() error {
			_, err := w.svc.ApproveTheirs(t.Context(), c.ID, q.Number, who, quotes.Answer{Version: 1, Agreed: true})
			return err
		}, apierr.CodeValidation, "Type your full name to sign."},
		{"a reason too long in the portal", nil, func() error {
			_, err := w.svc.DeclineTheirs(t.Context(), c.ID, q.Number, who, quotes.Answer{
				Version: 1, Reason: strings.Repeat("n", 1001),
			})
			return err
		}, apierr.CodeValidation, "Say why in 1000 characters at most."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w.stood(t, q.Number, models.QuotePending, q.ValidUntil)
			if err := w.db.Model(&c).Updates(map[string]any{"archived_at": nil, "currency": "USD"}).Error; err != nil {
				t.Fatal(err)
			}
			if err := w.db.Model(&link).Update("expires_at", now.AddDate(0, 0, 90)).Error; err != nil {
				t.Fatal(err)
			}
			if tt.before != nil {
				tt.before(t)
			}
			e, ok := apierr.As(tt.do())
			if !ok || e.Code != tt.code || e.Message != tt.want {
				t.Fatalf("got %v, want %s %q", e, tt.code, tt.want)
			}
			var decisions int64
			w.db.Model(&models.QuoteDecision{}).Count(&decisions)
			if decisions != 0 || w.deposit(t, q.ID) == "none" {
				t.Fatalf("%d decisions kept, deposit %s, want nothing changed", decisions, w.deposit(t, q.ID))
			}
		})
	}
	// Terms that changed are said as they are now, for the page to show.
	_, err := w.svc.ApproveByLink(t.Context(), token, with(func(a *quotes.Answer) { a.Terms = "Pay up front." }))
	if e, ok := apierr.As(err); !ok || e.Details["words"] != terms {
		t.Errorf("the terms as they are now: %v", err)
	}
	// The business's own terms are the ones agreed to once Settings has
	// them, word for word, whatever line ends the page sent them with.
	w.rules.v.Invoicing.QuoteTerms = "Work starts in ten days.\nPay the deposit first."
	got, err := w.svc.ApproveByLink(t.Context(), token, with(func(a *quotes.Answer) {
		a.Terms = " Work starts in ten days.\r\nPay the deposit first. "
	}))
	if err != nil || got.Decision.Terms != w.rules.v.Invoicing.QuoteTerms {
		t.Errorf("approved with the business's terms: %+v, %v", got, err)
	}
}

// When the database fails as a quote is answered, nothing of the answer is
// kept.
func TestWhenTheDatabaseFailsOnAnAnswer(t *testing.T) {
	q, on := queryFault, opFault
	terms := ownTerms(t)
	who := audit.Actor{Kind: models.ActorCustomer, Name: "Gerald Park"}
	approve := func(ctx context.Context, w *world, m made) error {
		_, err := w.svc.ApproveByLink(ctx, m.token, signed(terms))
		return err
	}
	decline := func(ctx context.Context, w *world, m made) error {
		_, err := w.svc.DeclineByLink(ctx, m.token, quotes.Answer{Version: 1, Reason: "No."})
		return err
	}
	// The signed copy is emailed before staff are told.
	approveSigned := func(ctx context.Context, w *world, m made) error {
		if err := w.db.Model(&models.Quote{}).Where("number = ?", "QUO-2026-0002").
			Update("signed_copy", true).Error; err != nil {
			return err
		}
		return approve(ctx, w, m)
	}
	approveTheirs := func(ctx context.Context, w *world, m made) error {
		_, err := w.svc.ApproveTheirs(ctx, m.customer, "QUO-2026-0002", who, signed(terms))
		return err
	}
	declineTheirs := func(ctx context.Context, w *world, m made) error {
		_, err := w.svc.DeclineTheirs(ctx, m.customer, "QUO-2026-0002", who, quotes.Answer{Version: 1})
		return err
	}
	failing(t, []sendingFault{
		{"finding the link", q("document_links", 0), decline, "find a link"},
		{"finding the linked quote", q("quotes", 0), decline, "find the linked quote"},
		{"locking it", q("quotes", 1), approve, "find quote QUO-2026-0002"},
		{"the link's customer", q("customers", 0), decline, "find the quote's customer"},
		{"keeping the approval", on(testsupport.Create, "quote_decisions", 0), approve, "keep the quote's approval"},
		{"keeping the decline", on(testsupport.Create, "quote_decisions", 0), decline, "keep the quote's decline"},
		{"finding the deposit", q("invoices", 0), decline, "find the quote's deposit"},
		{"declining it", on(testsupport.Update, "quotes", 0), decline, "decline the quote"},
		{"the trail of the decline", on(testsupport.Create, "activity", 0), decline, "record quotes.declined"},
		{"finding theirs", q("quotes", 0), declineTheirs, "find quote QUO-2026-0002"},
		{"their customer", q("customers", 0), declineTheirs, "find the quote's customer"},
		{"their approval", on(testsupport.Create, "quote_decisions", 0), approveTheirs, "keep the quote's approval"},
		// The deposit's draft and the subscription made are written to the
		// trail before the approval is.
		{"the trail of the approval", on(testsupport.Create, "activity", 2), approve, "record quotes.approved"},
		{"finding the staff to tell", q("staff", 0), decline, "find the staff to tell"},
		{"telling staff of a decline", on(testsupport.Create, "emails", 0), decline,
			"queue the quote_decided email"},
		{"telling staff of an approval", on(testsupport.Create, "emails", 0), approve,
			"queue the quote_decided email"},
		{"naming the signed copy's addresses", q("customer_people", 0), approveSigned, "read the customers' people"},
		{"emailing the signed copy", on(testsupport.Create, "emails", 0), approveSigned,
			"queue the quote_approved email"},
	})
}

// told are the emails queued telling staff of an answer to a quote, the
// first first.
func (w *world) told(t *testing.T) []mailed {
	t.Helper()
	var out []mailed
	for _, m := range w.outbox(t) {
		if m.Template == "quote_decided" {
			out = append(out, m)
		}
	}
	return out
}

// Each Admin and each member of Billing who can be emailed is told of a
// customer's answer given online, once, with who gave it, where and when,
// and what approving it started or why it was declined. An answer staff
// gave for the customer tells nobody.
func TestStaffAreToldOfAnAnswer(t *testing.T) {
	w := newWorld(t)
	// An Admin with no address of their own is left out, as Ana is, being
	// turned off, and Jo, who turned the email off in her profile; Lee and
	// Vic are neither Admin nor Billing.
	for _, m := range []models.Staff{
		{Username: "kim", Name: "Kim Ito", Role: models.RoleAdmin},
		{Username: "jo", Name: "Jo Sato", Email: "jo@fjordworks.example", Role: models.RoleBilling,
			QuoteNoticesOff: true},
	} {
		m.CreatedAt, m.UpdatedAt = now, now
		if err := w.db.Create(&m).Error; err != nil {
			t.Fatal(err)
		}
	}
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	terms := ownTerms(t)
	q := w.offered(t, c, func(in *quotes.Input) { in.OneTimeAs, in.DepositPercent = models.QuoteOnceDeposit, 25 })
	w.clock = now.Add(time.Hour)
	if _, err := w.svc.ApproveByLink(t.Context(), w.links.Token(w.linksOf(t, q.ID)[0]), signed(terms)); err != nil {
		t.Fatal(err)
	}
	got := w.told(t)
	if len(got) != 1 {
		t.Fatalf("told %d, want Sam alone", len(got))
	}
	sam := w.team["sam"]
	m := got[0]
	if m.ToAddress != "sam@fjordworks.example" || m.StaffID == nil || *m.StaffID != sam.ID ||
		m.CustomerID == nil || *m.CustomerID != c.ID || m.DocumentKind != models.LinkQuote ||
		m.DocumentID == nil || *m.DocumentID != q.ID || m.Subject != "Northwind Cycles approved "+q.Number {
		t.Errorf("told %+v", m.Email)
	}
	want := map[string]any{
		"customer": "Northwind Cycles", "number": q.Number, "title": "Online store", "approved": true,
		"by": "owner@northwind-cycles.example", "through": "link", "staff_link": false,
		"when": "Tuesday, December 8 at 4:00 PM", "typed": "Gerald Park", "reason": "", "amount": utils.Money(q.Total, "USD"), "monthly": "$150.00",
		"deposit": utils.Money(q.Deposit, "USD"), "invoiced": "", "subscription": "Hosting",
		"subscription_made": true, "link": site + "/admin/quotes/" + q.Number,
	}
	if !maps.Equal(m.Params, want) {
		t.Errorf("told %v\nwant %v", m.Params, want)
	}

	// A decline in the portal says why; one invoiced all at once, approved
	// for them by staff, tells nobody.
	declining := w.offered(t, c, nil)
	if _, err := w.svc.DeclineTheirs(t.Context(), c.ID, declining.Number, audit.Contact(c),
		quotes.Answer{Version: 1, Reason: "Not this year."}); err != nil {
		t.Fatal(err)
	}
	staffs := w.offered(t, c, func(in *quotes.Input) { in.OneTimeAs = models.QuoteOnceInvoice })
	w.approve(t, staffs.Number, quotes.Approval{By: "Gerald Park", How: models.QuoteGivenPhone, On: today,
		Version: 1})
	got = w.told(t)
	if len(got) != 2 {
		t.Fatalf("told %d, want the approval and the decline", len(got))
	}
	m = got[1]
	if m.Subject != "Northwind Cycles declined "+declining.Number || m.Params["approved"] != false ||
		m.Params["through"] != "portal" || m.Params["by"] != "Gerald Park" || m.Params["typed"] != "" ||
		m.Params["reason"] != "Not this year." || m.Params["deposit"] != "" || m.Params["subscription"] != "" {
		t.Errorf("told of the decline as %q, %v", m.Subject, m.Params)
	}
}

// An answer kept is kept even when the page cannot be read back after it:
// the customer reads it again, answered. A page that fails to read what
// the quote's answer started fails too, keeping nothing of the read.
func TestAnAnswerNotReadBack(t *testing.T) {
	terms := ownTerms(t)
	tests := []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"the quote", testsupport.Fault{Op: testsupport.Query, Table: "quotes", After: 2}, "find quote"},
		{"its lines", testsupport.Fault{Op: testsupport.Query, Table: "quote_lines"}, "read the quote's lines"},
		{"its answer", testsupport.Fault{Op: testsupport.Query, Table: "quote_decisions"}, "read the quote's answer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
			o := w.offered(t, c, nil)
			token := w.links.Token(w.linksOf(t, o.ID)[0])
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				_, err := w.svc.DeclineByLink(t.Context(), token, quotes.Answer{Version: 1})
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
			})
			if got := w.fresh(t, o.Number); got.Status != models.QuoteDeclined {
				t.Errorf("the quote is %s, want the decline kept", got.Status)
			}
		})
	}

	// An approval is kept though the subscription it made cannot be read
	// back.
	t.Run("the subscription it made", func(t *testing.T) {
		w := newWorld(t)
		c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
		o := w.offered(t, c, nil)
		token := w.links.Token(w.linksOf(t, o.ID)[0])
		t.Run("failing", func(t *testing.T) {
			testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"})
			_, err := w.svc.ApproveByLink(t.Context(), token, signed(terms))
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "find the subscription") {
				t.Fatalf("got %v, want the failure", err)
			}
		})
		if got := w.fresh(t, o.Number); got.Status != models.QuoteApproved {
			t.Errorf("the quote is %s, want the approval kept", got.Status)
		}
	})

	// An approved quote opened again, by its link or in the portal, reads
	// what it started.
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	o := w.offered(t, c, nil)
	token := w.links.Token(w.linksOf(t, o.ID)[0])
	if _, err := w.svc.ApproveByLink(t.Context(), token, signed(terms)); err != nil {
		t.Fatal(err)
	}
	open := func(ctx context.Context) error {
		_, err := w.svc.Open(ctx, token)
		return err
	}
	their := func(ctx context.Context) error {
		_, err := w.svc.Their(ctx, c.ID, o.Number, audit.Contact(c), true)
		return err
	}
	for _, tt := range []struct {
		name  string
		fault testsupport.Fault
		read  func(ctx context.Context) error
		says  string
	}{
		{"what it started", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, open,
			"read the invoices the quote started"},
		{"the subscription it made", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"}, open,
			"find the subscription"},
		{"the subscription in the portal", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"}, their,
			"find the subscription"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, w.db, tt.fault)
			if err := tt.read(t.Context()); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), tt.says) {
				t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
			}
		})
	}
}
