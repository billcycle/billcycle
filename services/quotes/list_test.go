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
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/quotes"
)

// quote saves a quote for c, dated issued and good until until, for title,
// and puts it where status says; it returns its number.
func (w *world) quote(t *testing.T, c models.Customer, issued, until, title, status string) string {
	t.Helper()
	in := store(c)
	in.IssuedOn, in.ValidUntil, in.Title = issued, until, title
	o := w.create(t, w.as("sam"), in)
	if status != models.QuoteDraft {
		w.stood(t, o.Quote.Number, status, until)
	}
	return o.Quote.Number
}

// listed is a list's quotes as "number status customer".
func listed(ls []quotes.Listed) []string {
	out := make([]string, 0, len(ls))
	for _, l := range ls {
		out = append(out, fmt.Sprintf("%s %s %s", strings.TrimPrefix(l.Quote.Number, "QUO-2026-"),
			l.Quote.Standing(today), l.Customer.Name))
	}
	return out
}

// quoted is a world with eight quotes: seven dated this year, one of every
// standing, and one last year, for four customers. The Woodstock ones come
// to 3,900.15 US dollars once, Kestrel's to 3,863.70 Canadian dollars and
// Sakura's to 386,370 yen; each bills 150.00, or 15,000 yen, every month.
func quoted(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	northwind := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	kestrel := w.customer(t, "Kestrel Law", "Burlington", "CAD")
	redtail := w.customer(t, "Redtail Outfitters", "Woodstock", "USD")
	sakura := w.customer(t, "Sakura Studio", "Burlington", "JPY")
	w.quote(t, northwind, "2026-03-02", "2026-04-01", "Online store", models.QuoteApproved)
	w.quote(t, kestrel, "2026-11-20", "2026-12-20", "Case tracking", models.QuotePending)
	w.quote(t, northwind, "2026-10-01", "2026-10-31", "Wholesale portal", models.QuotePending)
	w.quote(t, redtail, "2026-11-02", "2026-12-02", "Office network refresh", models.QuoteDeclined)
	w.quote(t, northwind, "2025-12-01", "2025-12-31", "Workstations", models.QuoteApproved)
	w.quote(t, redtail, today, "2027-01-07", "Online store", models.QuoteDraft)
	w.quote(t, sakura, "2026-12-01", "2026-12-31", "Brand refresh", models.QuoteDraft)
	w.quote(t, northwind, "2026-12-03", "2027-01-02", "Fleet tracking", models.QuotePending)
	return w
}

// The list is of this year's quotes unless the When filter says otherwise,
// the latest dated first; the Pending tab lists the soonest to run out first,
// and one past its last day is Expired.
func TestListingQuotes(t *testing.T) {
	w := quoted(t)
	tests := []struct {
		name string
		o    quotes.ListOptions
		want []string
	}{
		{"this year", quotes.ListOptions{}, []string{
			"0006 draft Redtail Outfitters", "0008 pending Northwind Cycles", "0007 draft Sakura Studio",
			"0002 pending Kestrel Law", "0004 declined Redtail Outfitters", "0003 expired Northwind Cycles",
			"0001 approved Northwind Cycles",
		}},
		{"drafts", quotes.ListOptions{Status: quotes.StatusDraft}, []string{
			"0006 draft Redtail Outfitters", "0007 draft Sakura Studio",
		}},
		{"pending", quotes.ListOptions{Status: quotes.StatusPending}, []string{
			"0002 pending Kestrel Law", "0008 pending Northwind Cycles",
		}},
		{"approved", quotes.ListOptions{Status: quotes.StatusApproved}, []string{"0001 approved Northwind Cycles"}},
		{"declined", quotes.ListOptions{Status: quotes.StatusDeclined}, []string{"0004 declined Redtail Outfitters"}},
		{"expired", quotes.ListOptions{Status: quotes.StatusExpired}, []string{"0003 expired Northwind Cycles"}},
		{"a customer's", quotes.ListOptions{Customer: "northwind-cycles", When: quotes.WhenAnyTime}, []string{
			"0008 pending Northwind Cycles", "0003 expired Northwind Cycles", "0001 approved Northwind Cycles",
			"0005 approved Northwind Cycles",
		}},
		{"the last 90 days", quotes.ListOptions{When: quotes.WhenLast90Days, Limit: 2, Offset: 4}, []string{
			"0004 declined Redtail Outfitters", "0003 expired Northwind Cycles",
		}},
		{"last year", quotes.ListOptions{When: quotes.WhenLastYear}, []string{"0005 approved Northwind Cycles"}},
		{"found by number", quotes.ListOptions{Query: "QUO-2026-0002"}, []string{"0002 pending Kestrel Law"}},
		{"found by title", quotes.ListOptions{Query: "  online  "}, []string{
			"0006 draft Redtail Outfitters", "0001 approved Northwind Cycles",
		}},
		{"found by customer", quotes.ListOptions{Query: "sakura"}, []string{"0007 draft Sakura Studio"}},
		{"found by total", quotes.ListOptions{Query: "$3,863.70"}, []string{"0002 pending Kestrel Law"}},
		{"found by total as French writes it", quotes.ListOptions{Query: "3 863,70"}, []string{"0002 pending Kestrel Law"}},
		{"found by total in yen", quotes.ListOptions{Query: "386,370"}, []string{"0007 draft Sakura Studio"}},
		{"found by what it bills every month", quotes.ListOptions{Query: "15000", Status: quotes.StatusDraft},
			[]string{"0007 draft Sakura Studio"}},
		{"not an amount", quotes.ListOptions{Query: "99999999999999"}, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.o.Limit == 0 {
				tt.o.Limit = 20
			}
			got, total, err := w.svc.List(t.Context(), tt.o)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(listed(got), tt.want) {
				t.Errorf("List = %v, want %v", listed(got), tt.want)
			}
			if tt.o.Offset == 0 && total != int64(len(tt.want)) {
				t.Errorf("total = %d, want %d", total, len(tt.want))
			}
		})
	}
}

// A status or a period the list does not have is refused, naming the filter.
func TestListingRefuses(t *testing.T) {
	w := newWorld(t)
	tests := []struct {
		o     quotes.ListOptions
		field string
	}{
		{quotes.ListOptions{Status: "sent"}, "status"},
		{quotes.ListOptions{When: "last-quarter"}, "when"},
	}
	for _, tt := range tests {
		_, _, err := w.svc.List(t.Context(), tt.o)
		if e, ok := apierr.As(err); !ok || e.Status != http.StatusUnprocessableEntity || e.Details["field"] != tt.field {
			t.Errorf("List(%+v) = %v, want it refused on %s", tt.o, err, tt.field)
		}
		if _, err := w.svc.Counts(t.Context(), tt.o); tt.field == "when" && err == nil {
			t.Errorf("Counts(%+v) was not refused", tt.o)
		}
	}
}

// Quotes are found by their numbers, each with its customer, leaving out a
// number no quote has; asking for none asks the database nothing.
func TestQuotesByNumber(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	first, second := w.create(t, w.as("sam"), store(c)), w.create(t, w.as("sam"), store(c))
	found, err := w.svc.ByNumbers(t.Context(), []string{second.Quote.Number, "QUO-2026-9999", first.Quote.Number})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range found {
		got = append(got, l.Quote.Number+" "+l.Customer.Name)
	}
	slices.Sort(got)
	if want := []string{"QUO-2026-0001 Northwind Cycles", "QUO-2026-0002 Northwind Cycles"}; !slices.Equal(got, want) {
		t.Errorf("ByNumbers = %q, want %q", got, want)
	}
	if none, err := w.svc.ByNumbers(t.Context(), nil); err != nil || none == nil || len(none) != 0 {
		t.Errorf("ByNumbers(nothing) = %v, %v, want an empty list", none, err)
	}
}

// Each tab counts what it would list with the other filters, and the page
// says how many quotes are dated this year whatever they are.
func TestCountingQuotes(t *testing.T) {
	w := quoted(t)
	tests := []struct {
		name string
		o    quotes.ListOptions
		want string
	}{
		{"this year", quotes.ListOptions{Status: quotes.StatusDraft}, "7: 2 draft, 2 pending, 1 approved, " +
			"1 declined, 1 expired; 7 this year"},
		{"a customer's", quotes.ListOptions{Customer: "northwind-cycles", When: quotes.WhenAnyTime},
			"4: 0 draft, 1 pending, 2 approved, 0 declined, 1 expired; 7 this year"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := w.svc.Counts(t.Context(), tt.o)
			if err != nil {
				t.Fatal(err)
			}
			got := fmt.Sprintf("%d: %d draft, %d pending, %d approved, %d declined, %d expired; %d this year", c.All,
				c.Draft, c.Pending, c.Approved, c.Declined, c.Expired, c.ThisYear)
			if got != tt.want {
				t.Errorf("Counts = %s, want %s", got, tt.want)
			}
		})
	}
	n, err := w.svc.Waiting(t.Context())
	if err != nil || n != 2 {
		t.Errorf("Waiting = %d, %v; want the 2 pending that have not run out", n, err)
	}
	with, err := w.svc.Customers(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range with {
		names = append(names, c.Name)
	}
	if want := []string{"Kestrel Law", "Northwind Cycles", "Redtail Outfitters", "Sakura Studio"}; !slices.Equal(names,
		want) {
		t.Errorf("Customers = %v, want %v", names, want)
	}
}

// sums is a figure's amounts as "USD 390015".
func sums(ss []quotes.Sum) []string {
	out := make([]string, 0, len(ss))
	for _, s := range ss {
		out = append(out, fmt.Sprintf("%s %d", s.Currency, s.Amount))
	}
	return out
}

// The figures are what waits on customers, what was approved this year, how
// many of this year's quotes were decided, which the approval rate is of,
// and the drafts, naming the newest; each amount in its currency, the
// business's first, even at nothing.
func TestTheFigures(t *testing.T) {
	t.Run("with quotes", func(t *testing.T) {
		w := quoted(t)
		f, err := w.svc.Figures(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		got := fmt.Sprintf("waiting %d %v and %v a month; approved %d %v and %v a month; %d decided; "+
			"%d drafts, the newest %s for %s", f.Waiting.Count, sums(f.Waiting.Once), sums(f.Waiting.Monthly),
			f.Approved.Count, sums(f.Approved.Once), sums(f.Approved.Monthly), f.Decided, f.Drafts,
			f.Newest.Quote.Number, f.Newest.Customer.Name)
		want := "waiting 2 [USD 390015 CAD 386370] and [USD 15000 CAD 15000] a month; approved 1 [USD 390015] " +
			"and [USD 15000] a month; 3 decided; 2 drafts, the newest QUO-2026-0007 for Sakura Studio"
		if got != want {
			t.Errorf("Figures =\n%s\nwant\n%s", got, want)
		}
	})
	t.Run("without", func(t *testing.T) {
		w := newWorld(t)
		f, err := w.svc.Figures(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		got := fmt.Sprintf("%d %v %v; %d %v; %d decided; %d drafts, newest %v", f.Waiting.Count, sums(f.Waiting.Once),
			sums(f.Waiting.Monthly), f.Approved.Count, sums(f.Approved.Once), f.Decided, f.Drafts, f.Newest)
		if want := "0 [USD 0] [USD 0]; 0 [USD 0]; 0 decided; 0 drafts, newest <nil>"; got != want {
			t.Errorf("Figures = %s, want %s", got, want)
		}
	})
}
