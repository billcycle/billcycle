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
	"errors"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/testsupport"
)

// lastDrawn is the quote the PDF last drawn was drawn from.
func (w *world) lastDrawn(t *testing.T) documents.Quote {
	t.Helper()
	if len(w.drawing.asked) == 0 {
		t.Fatal("no quote was drawn")
	}
	return w.drawing.asked[len(w.drawing.asked)-1]
}

// A quote's PDF says to answer it only where Settings › Customer portal
// takes an answer now.
func TestAQuotesPDFSaysWhereItIsAnswered(t *testing.T) {
	const there = "billing.fjordworks.example"
	for _, tt := range []struct {
		name           string
		portal, byLink bool
		site           string
		linkOnlyToRead bool
	}{
		{"both", true, true, there, false},
		{"the link", false, true, "", false},
		{"the portal", true, false, there, true},
		{"neither", false, false, "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.rules.v.Portal.Approve, w.rules.v.Portal.ApproveFromLink = tt.portal, tt.byLink
			q := w.offered(t, w.customer(t, "Northwind Cycles", "Woodstock", "USD"), nil)
			if _, err := w.svc.PDF(t.Context(), q.Number); err != nil {
				t.Fatal(err)
			}
			if d := w.lastDrawn(t); d.Site != tt.site || d.LinkReads != tt.linkOnlyToRead {
				t.Errorf("drawn with %q and its link only to read %v, want %q and %v", d.Site, d.LinkReads, tt.site,
					tt.linkOnlyToRead)
			}
		})
	}
}

// The PDF of a quote approved online is its signed copy: drawn with the
// answer, at the time it was given where the business is, and with what
// approving it started, here the deposit invoice and the subscription made
// for it. One whose monthly lines went to a subscription the customer had
// says that it grew it. A quote waiting is drawn with neither.
func TestTheSignedCopy(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	q := w.offered(t, c, func(in *quotes.Input) { in.OneTimeAs, in.DepositPercent = models.QuoteOnceDeposit, 25 })
	if _, err := w.svc.PDF(t.Context(), q.Number); err != nil {
		t.Fatal(err)
	}
	if d := w.lastDrawn(t); d.Decision != nil || d.Started != nil {
		t.Fatalf("a quote waiting is drawn answered %v, starting %v", d.Decision, d.Started)
	}
	token := w.links.Token(w.linksOf(t, q.ID)[0])
	if _, err := w.svc.ApproveByLink(t.Context(), token, signed(ownTerms(t))); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.PDF(t.Context(), q.Number); err != nil {
		t.Fatal(err)
	}
	d := w.lastDrawn(t)
	if d.Standing != models.QuoteApproved || d.Decision == nil || d.Decision.TypedName != "Gerald Park" ||
		d.Decision.Through != models.QuoteThroughLink || d.Decision.IPAddress != "203.0.113.7" {
		t.Fatalf("drawn %s, answered %+v", d.Standing, d.Decision)
	}
	if zone := d.Decision.DecidedAt.Location().String(); zone != "America/New_York" {
		t.Errorf("the answer is drawn at its time in %s, want the business's", zone)
	}
	st := d.Started
	if st == nil || st.Subscription != "Hosting" || !st.Made || st.From == "" || len(st.Invoices) != 1 ||
		st.Invoices[0].QuotePart != models.QuotePartDeposit || st.Invoices[0].Number == nil {
		t.Fatalf("drawn starting %+v, want the subscription made and the deposit invoice", st)
	}

	// Another quote adds its monthly lines to the subscription the first
	// made, and invoices the rest when the work is done.
	next := w.offered(t, c, func(in *quotes.Input) {
		in.OneTimeAs = models.QuoteOnceLater
		in.MonthlyAs, in.Subscription = models.QuoteMonthlyAdd, *w.fresh(t, q.Number).SubscriptionID
	})
	w.approve(t, next.Number, quotes.Approval{By: "Gerald Park", How: models.QuoteGivenPhone, On: today,
		Version: 1})
	if _, err := w.svc.PDF(t.Context(), next.Number); err != nil {
		t.Fatal(err)
	}
	d = w.lastDrawn(t)
	if d.Decision == nil || d.Decision.Through != models.QuoteThroughStaff || d.Started == nil ||
		d.Started.Subscription != "Hosting" || d.Started.Made || len(d.Started.Invoices) != 0 {
		t.Errorf("drawn answered %+v, starting %+v, want the subscription grown", d.Decision, d.Started)
	}
}

// signedCopies are the emails queued carrying a quote's signed copy, the
// first first.
func (w *world) signedCopies(t *testing.T) []mailed {
	t.Helper()
	var out []mailed
	for _, m := range w.outbox(t) {
		if m.Template == "quote_approved" {
			out = append(out, m)
		}
	}
	return out
}

// A quote whose editor asked for it emails its signed copy, the PDF
// attached, to each address it was sent to once the customer approves it
// online, by its link or in the portal: who signed it, as what, where and
// when. One that did not ask emails none, and nor does a yes staff record
// for the customer, which nobody signed.
func TestTheSignedCopyIsEmailed(t *testing.T) {
	terms := ownTerms(t)
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	asked := func(in *quotes.Input) { in.SignedCopy = true }
	q := w.offered(t, c, asked)
	if !q.SignedCopy {
		t.Fatal("the quote is kept without its signed copy asked for")
	}
	if err := w.db.Model(&q).Update("send_to", `["owner@northwind-cycles.example","ap@northwind-cycles.example"]`).
		Error; err != nil {
		t.Fatal(err)
	}
	token := w.links.Token(w.linksOf(t, q.ID)[0])
	if _, err := w.svc.ApproveByLink(t.Context(), token, signed(terms)); err != nil {
		t.Fatal(err)
	}
	got := w.signedCopies(t)
	if len(got) != 2 || got[0].ToAddress != "owner@northwind-cycles.example" ||
		got[1].ToAddress != "ap@northwind-cycles.example" {
		t.Fatalf("signed copies %+v, want one to each address the quote went to", got)
	}
	m := got[0]
	if m.Subject != "Quote approved: Online store" || !m.AttachPDF || m.DocumentKind != models.LinkQuote ||
		m.DocumentID == nil || *m.DocumentID != q.ID || m.CustomerID == nil || *m.CustomerID != c.ID ||
		m.Language != "en" {
		t.Errorf("signed copy %q, attached %v, about %s %v", m.Subject, m.AttachPDF, m.DocumentKind, m.DocumentID)
	}
	p := m.Params
	if p["typed"] != "Gerald Park" || p["through"] != models.QuoteThroughLink || p["number"] != q.Number ||
		p["when"] != "December 8, 2026 at 3:00 PM" || p["link"] != nil {
		t.Errorf("signed copy said %v", p)
	}

	// In the portal, the same.
	theirs := w.offered(t, c, asked)
	if _, err := w.svc.ApproveTheirs(t.Context(), c.ID, theirs.Number, audit.Contact(c), signed(terms)); err != nil {
		t.Fatal(err)
	}
	if got := w.signedCopies(t); len(got) != 3 || got[2].Params["through"] != models.QuoteThroughPortal {
		t.Errorf("signed copies %+v, want one more, from the portal", got)
	}

	// Neither a quote that did not ask for it nor a yes recorded by staff
	// emails one.
	plain := w.offered(t, c, nil)
	if _, err := w.svc.ApproveByLink(t.Context(), w.links.Token(w.linksOf(t, plain.ID)[0]), signed(terms)); err != nil {
		t.Fatal(err)
	}
	recorded := w.offered(t, c, asked)
	w.approve(t, recorded.Number, quotes.Approval{By: "Gerald Park", How: models.QuoteGivenPhone, On: today,
		Version: 1})
	if got := w.signedCopies(t); len(got) != 3 {
		t.Errorf("%d signed copies, want no more", len(got))
	}
}

// A signed copy that cannot read the answer the quote was given, or what
// approving it started, is not drawn: it would say less than happened.
func TestTheSignedCopyWhenTheDatabaseFails(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"the answer", testsupport.Fault{Op: testsupport.Query, Table: "quote_decisions"},
			"read the quote's answer"},
		{"the invoices", testsupport.Fault{Op: testsupport.Query, Table: "invoices"},
			"read the invoices the quote started"},
		{"the subscription", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"},
			"read the subscription the quote started"},
		{"its lines", testsupport.Fault{Op: testsupport.Query, Table: "subscription_lines"},
			"read the lines the quote added to the subscription"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
			q := w.offered(t, c, nil)
			w.approve(t, q.Number, yes)
			testsupport.Fail(t, w.db, tt.fault)
			_, err := w.svc.PDF(t.Context(), q.Number)
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
			}
		})
	}
}
