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
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
)

// shelf is a world with drafts over three years, to three customers and an
// archived one, none of whom pays tax (no state is listed).
func shelf(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	kestrel := w.kestrel(t)
	birch := w.customer(t, "Birch Books", "Burlington", "VT")
	harbor := w.customer(t, "Harbor Sushi", "Burlington", "VT", func(c *models.Customer) { c.Currency = "JPY" })
	mill := w.customer(t, "Old Mill", "Burlington", "VT")
	w.customer(t, "Quiet Pines", "Burlington", "VT")
	for _, d := range []struct {
		to          *models.Customer
		title, day  string
		price       int64
		archiveThen bool
	}{
		{mill, "Spring cleanup", "2025-05-02", 150000, true},
		{kestrel, "Old retainer", "2024-03-01", 90000, false},
		{kestrel, "Summer audit", "2026-08-15", 45000, false},
		{harbor, "Catering menu", "2026-11-20", 1500, false},
		{birch, "Hosting, December", "2026-12-01", 5000, false},
		{birch, "Hosting, extra space", "2026-12-01", 1050, false},
		{kestrel, "Website redesign", today, 227412, false},
	} {
		w.make(t, invoices.Input{
			Customer: d.to.Slug, Title: d.title, IssuedOn: d.day,
			Lines: []invoices.LineInput{item(d.title, 1000, d.price, false)},
		})
		if d.archiveThen {
			if err := w.db.Model(d.to).Update("archived_at", now).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	return w
}

// titles are a list's invoices by what they are for, with who each is to.
func titles(ls []invoices.Listed) []string {
	out := make([]string, 0, len(ls))
	for _, l := range ls {
		out = append(out, l.Invoice.Title+" / "+l.Customer.Name)
	}
	return out
}

// A list is of the invoices its options choose, the latest dated first and
// the latest made first on one day, a page at a time, with how many there are
// in all.
func TestList(t *testing.T) {
	w := shelf(t)
	// Two of them a subscription made, one this year and one long ago, as a
	// run would have.
	for title, run := range map[string]string{"Hosting, December": "2026-12-01", "Old retainer": "2024-03-01"} {
		if err := w.db.Model(&models.Invoice{}).Where("title = ?", title).
			Updates(map[string]any{"subscription_id": 7, "run_on": run}).Error; err != nil {
			t.Fatal(err)
		}
	}
	var (
		redesign = "Website redesign / Kestrel Law"
		extra    = "Hosting, extra space / Birch Books"
		hosting  = "Hosting, December / Birch Books"
		catering = "Catering menu / Harbor Sushi"
		audit    = "Summer audit / Kestrel Law"
		spring   = "Spring cleanup / Old Mill"
		retainer = "Old retainer / Kestrel Law"
	)
	tests := []struct {
		name  string
		o     invoices.ListOptions
		want  []string
		total int64
	}{
		{"this year, by default", invoices.ListOptions{}, []string{redesign, extra, hosting, catering, audit}, 5},
		{"this year", invoices.ListOptions{When: invoices.WhenThisYear}, []string{redesign, extra, hosting, catering, audit}, 5},
		{"the drafts", invoices.ListOptions{Status: invoices.StatusDraft}, []string{redesign, extra, hosting, catering, audit}, 5},
		{"the last 30 days", invoices.ListOptions{When: invoices.WhenLast30Days}, []string{redesign, extra, hosting, catering}, 4},
		{"last quarter, July to September", invoices.ListOptions{When: invoices.WhenLastQuarter}, []string{audit}, 1},
		{"last year", invoices.ListOptions{When: invoices.WhenLastYear}, []string{spring}, 1},
		{"any time", invoices.ListOptions{When: invoices.WhenAnyTime}, []string{redesign, extra, hosting, catering, audit, spring, retainer}, 7},
		{"a page of them", invoices.ListOptions{When: invoices.WhenAnyTime, Limit: 2, Offset: 2}, []string{hosting, catering}, 7},
		{"one customer's", invoices.ListOptions{Customer: "kestrel-law", When: invoices.WhenAnyTime}, []string{redesign, audit, retainer}, 3},
		{"an archived customer's", invoices.ListOptions{Customer: "old-mill", When: invoices.WhenAnyTime}, []string{spring}, 1},
		{"a customer nobody has", invoices.ListOptions{Customer: "nobody"}, []string{}, 0},
		{"made by subscriptions", invoices.ListOptions{Made: invoices.MadeBySubscription, When: invoices.WhenAnyTime},
			[]string{hosting, retainer}, 2},
		{"one customer's made by subscriptions",
			invoices.ListOptions{Customer: "kestrel-law", Made: invoices.MadeBySubscription, When: invoices.WhenAnyTime},
			[]string{retainer}, 1},
		{"made by anything", invoices.ListOptions{Customer: "birch-books"}, []string{extra, hosting}, 2},
		{"found by what it is for", invoices.ListOptions{Query: "HOSTING"}, []string{extra, hosting}, 2},
		{"found by the customer's name", invoices.ListOptions{Query: " birch "}, []string{extra, hosting}, 2},
		{"found by its total", invoices.ListOptions{Query: "$2,274.12"}, []string{redesign}, 1},
		{"found by its total as Spanish writes it", invoices.ListOptions{Query: "2.274,12"}, []string{redesign}, 1},
		{"found by its total, without the thousands marked", invoices.ListOptions{Query: "2274.12"}, []string{redesign}, 1},
		{"found by its total in cents and in yen", invoices.ListOptions{Query: "1,500", When: invoices.WhenAnyTime}, []string{catering, spring}, 2},
		{"found by its total, with half a dollar", invoices.ListOptions{Query: "10.5"}, []string{extra}, 1},
		{"a search narrows the period rather than widening it", invoices.ListOptions{Query: "redesign", When: invoices.WhenLastYear}, []string{}, 0},
		{"a search for a wildcard is for it", invoices.ListOptions{Query: "100%"}, []string{}, 0},
		{"a number past any total, which is only text", invoices.ListOptions{Query: "100000000000", When: invoices.WhenAnyTime}, []string{}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.o.Limit == 0 {
				tt.o.Limit = 50
			}
			got, total, err := w.svc.List(t.Context(), tt.o)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(titles(got), tt.want) || total != tt.total {
				t.Errorf("listed %q of %d, want %q of %d", titles(got), total, tt.want, tt.total)
			}
		})
	}
}

// A list of every invoice has what was billed first, the latest dated first,
// and the drafts after it, the latest first too, so that a draft made today
// does not head it; a tab of one status, and the Overdue tab, keep their own
// order.
func TestListSentFirst(t *testing.T) {
	w := shelf(t)
	// Two of the drafts were sent, one long paid and one overdue since the
	// summer, each before the drafts made since.
	for title, edit := range map[string]map[string]any{
		"Summer audit":  {"status": models.InvoicePaid, "number": "INV-2026-0001", "due_on": "2026-08-30"},
		"Catering menu": {"status": models.InvoiceDue, "number": "INV-2026-0002", "due_on": "2026-11-30"},
	} {
		if err := w.db.Model(&models.Invoice{}).Where("title = ?", title).Updates(edit).Error; err != nil {
			t.Fatal(err)
		}
	}
	var (
		redesign = "Website redesign / Kestrel Law"
		extra    = "Hosting, extra space / Birch Books"
		hosting  = "Hosting, December / Birch Books"
		catering = "Catering menu / Harbor Sushi"
		audit    = "Summer audit / Kestrel Law"
		spring   = "Spring cleanup / Old Mill"
		retainer = "Old retainer / Kestrel Law"
	)
	tests := []struct {
		name string
		o    invoices.ListOptions
		want []string
	}{
		{"every invoice this year", invoices.ListOptions{}, []string{catering, audit, redesign, extra, hosting}},
		{"every invoice", invoices.ListOptions{When: invoices.WhenAnyTime},
			[]string{catering, audit, redesign, extra, hosting, spring, retainer}},
		{"a page of them, past the sent ones", invoices.ListOptions{When: invoices.WhenAnyTime, Limit: 2, Offset: 2},
			[]string{redesign, extra}},
		{"one customer's", invoices.ListOptions{Customer: "kestrel-law", When: invoices.WhenAnyTime},
			[]string{audit, redesign, retainer}},
		{"the drafts", invoices.ListOptions{Status: invoices.StatusDraft}, []string{redesign, extra, hosting}},
		{"the paid ones", invoices.ListOptions{Status: invoices.StatusPaid}, []string{audit}},
		{"the overdue ones", invoices.ListOptions{Status: invoices.StatusOverdue}, []string{catering}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.o.Limit == 0 {
				tt.o.Limit = 50
			}
			got, _, err := w.svc.List(t.Context(), tt.o)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(titles(got), tt.want) {
				t.Errorf("listed %q, want %q", titles(got), tt.want)
			}
		})
	}
}

// A list's periods are the calendar's, worked out from the day it is where
// the business is: in January, last quarter is the last three months of the
// year before.
func TestListPeriodsInJanuary(t *testing.T) {
	w := shelf(t)
	w.clock = time.Date(2027, 1, 15, 15, 0, 0, 0, time.UTC)
	got, _, err := w.svc.List(t.Context(), invoices.ListOptions{When: invoices.WhenLastQuarter, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Website redesign / Kestrel Law", "Hosting, extra space / Birch Books", "Hosting, December / Birch Books", "Catering menu / Harbor Sushi"}
	if !slices.Equal(titles(got), want) {
		t.Errorf("last quarter %q, want %q", titles(got), want)
	}
	if got, _, _ := w.svc.List(t.Context(), invoices.ListOptions{Limit: 50}); len(got) != 0 {
		t.Errorf("this year %q, want none yet", titles(got))
	}
}

// A list of a status or a period there is not is refused, saying which.
func TestListRefuses(t *testing.T) {
	w := newWorld(t)
	tests := []struct {
		name  string
		o     invoices.ListOptions
		field string
		says  string
	}{
		{"a status there is not", invoices.ListOptions{Status: "sent"}, "status", `There is no status "sent": it is draft, due, overdue, paid or void, or left out for every invoice.`},
		{"a period there is not", invoices.ListOptions{When: "fortnight"}, "when",
			`There is no period "fortnight": it is this-year, last-30-days, last-quarter, last-year, any-time.`},
		{"a maker there is not", invoices.ListOptions{Made: "estimate"}, "made",
			`There is no maker "estimate": it is subscription, or left out for every invoice.`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := w.svc.List(t.Context(), tt.o)
			e, field := refusal(t, err)
			if e.Code != apierr.CodeValidation || field != tt.field || e.Message != tt.says {
				t.Errorf("refused %s %q (%s)", e.Code, e.Message, field)
			}
		})
	}
}

// Each tab counts what it would list with the list's period, customer, maker
// and search, whatever tab is open; the heading counts those dated this
// year, whatever the filters.
func TestCounts(t *testing.T) {
	w := newWorld(t)
	if c, err := w.svc.Counts(t.Context(), invoices.ListOptions{}); err != nil || c != (invoices.Counts{}) {
		t.Errorf("counts with no invoices = %+v, %v", c, err)
	}
	w = shelf(t)
	if err := w.db.Model(&models.Invoice{}).Where("title = ?", "Summer audit").
		Updates(map[string]any{"status": "sent", "number": "INV-2026-0001"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&models.Invoice{}).Where("title = ?", "Hosting, December").
		Updates(map[string]any{"subscription_id": 7, "run_on": "2026-12-01"}).Error; err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		o    invoices.ListOptions
		want invoices.Counts
	}{
		{"this year, by default", invoices.ListOptions{}, invoices.Counts{All: 5, Draft: 4, ThisYear: 5}},
		{"any time", invoices.ListOptions{When: invoices.WhenAnyTime}, invoices.Counts{All: 7, Draft: 6, ThisYear: 5}},
		{"one customer's", invoices.ListOptions{Customer: "kestrel-law", When: invoices.WhenAnyTime},
			invoices.Counts{All: 3, Draft: 2, ThisYear: 5}},
		{"a search", invoices.ListOptions{Query: "hosting"}, invoices.Counts{All: 2, Draft: 2, ThisYear: 5}},
		{"what subscriptions made", invoices.ListOptions{Made: invoices.MadeBySubscription},
			invoices.Counts{All: 1, Draft: 1, ThisYear: 5}},
		{"whatever tab is open", invoices.ListOptions{Status: invoices.StatusDraft, Limit: 1, Offset: 1},
			invoices.Counts{All: 5, Draft: 4, ThisYear: 5}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := w.svc.Counts(t.Context(), tt.o)
			if err != nil || c != tt.want {
				t.Errorf("counts = %+v, %v; want %+v", c, err, tt.want)
			}
		})
	}
	_, err := w.svc.Counts(t.Context(), invoices.ListOptions{When: "fortnight"})
	if e, field := refusal(t, err); e.Code != apierr.CodeValidation || field != "when" {
		t.Errorf("counts for a period there is not: refused %s %q (%s)", e.Code, e.Message, field)
	}
}

// The Customer filter offers the customers who have invoices, by name,
// archived or not.
func TestCustomers(t *testing.T) {
	w := shelf(t)
	got, err := w.svc.Customers(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range got {
		names = append(names, c.Name)
	}
	if want := []string{"Birch Books", "Harbor Sushi", "Kestrel Law", "Old Mill"}; !slices.Equal(names, want) {
		t.Errorf("customers %q, want %q", names, want)
	}
}

// A draft can be to any customer on the lists, by name, and never to an
// archived one.
func TestBillable(t *testing.T) {
	w := shelf(t)
	got, err := w.svc.Billable(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range got {
		names = append(names, c.Name)
	}
	if want := []string{"Birch Books", "Harbor Sushi", "Kestrel Law", "Quiet Pines"}; !slices.Equal(names, want) {
		t.Errorf("billable %q, want %q", names, want)
	}
}

// The editor's choices are the settings as they stand: the terms offered,
// new customers' terms, how tax is charged and shown, the note on every
// invoice, and who invoices are from.
func TestChoices(t *testing.T) {
	w := newWorld(t)
	w.rules.v.Invoicing.PaymentTerms, w.rules.v.Invoicing.InvoiceNote = 15, "Thank you."
	w.rules.v.Payments.PartPayments, w.rules.v.Payments.PartPaymentLeast = true, 5000
	w.rules.v.Taxes.Heading = true
	got := w.svc.Choices()
	if got.Today != today || got.Currency != "USD" || !slices.Equal(got.Terms, []int{0, 7, 15, 30, 45, 60}) ||
		got.TermsDays != 15 ||
		got.TaxBy != "location" || !got.ShowRates || !got.TaxHeading || got.Note != "Thank you." || got.Business.BusinessName != "Fjord Works" ||
		got.Least != 5000 {
		t.Errorf("choices = %+v", got)
	}
	got.Terms[0] = 99
	if w.svc.Choices().Terms[0] != 0 {
		t.Error("the terms offered were changed through a copy")
	}
}
