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
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/services/subscriptions"
)

// run makes the subscriptions' runs due on the day on, at 3 PM that day.
func (w *world) run(t *testing.T, on string) {
	t.Helper()
	d, err := time.Parse(time.DateOnly, on)
	if err != nil {
		t.Fatal(err)
	}
	w.clock = d.Add(15 * time.Hour)
	if _, err := w.subs.RunDue(t.Context(), on); err != nil {
		t.Fatal(err)
	}
}

// runInvoices are the invoices sub's runs made, the first first.
func (w *world) runInvoices(t *testing.T, sub uint64) []models.Invoice {
	t.Helper()
	var out []models.Invoice
	if err := w.db.Where("subscription_id = ?", sub).Order("id").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// A quote that bills what it bills once with the subscription it starts
// invoices nothing as it is approved: its one-time lines wait on the
// subscription, after the monthly ones, each a discount taking off what it
// took off the quote, until the first run bills them with the first month,
// on an invoice the quote's page lists as its own. The run takes them off,
// and the runs after it bill the month alone.
func TestApprovingAQuoteBilledWithItsSubscription(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	q := w.offered(t, c, func(in *quotes.Input) { in.OneTimeAs = models.QuoteOnceSubscription })
	p := w.approve(t, q.Number, yes)
	if len(p.Invoices) != 0 {
		t.Fatalf("invoices started = %+v, want none before the first run", p.Invoices)
	}
	sub := p.Joins.Subscription
	if sub.Amount != 15000 || sub.Monthly != 15000 || sub.StartsOn != "2027-01-01" {
		t.Fatalf("subscription = %+v, want 150.00 a month from January 1", sub)
	}
	want := []string{
		fmt.Sprintf("1 Hosting 15000 %d", q.ID),
		fmt.Sprintf("2 Web development 405000 %d once", q.ID),
		fmt.Sprintf("3 Launch discount -40500 %d once", q.ID),
	}
	if got := w.subscriptionLines(t, sub.ID); !slices.Equal(got, want) {
		t.Fatalf("lines = %q, want %q", got, want)
	}
	var off models.SubscriptionLine
	if err := w.db.Where("subscription_id = ? AND kind = ?", sub.ID, models.LineDiscount).Take(&off).Error; err != nil {
		t.Fatal(err)
	}
	if off.DiscountPercent != 0 || off.DiscountAmount != 40500 {
		t.Fatalf("discount = %d%% or %d off, want the 405.00 it took off the quote", off.DiscountPercent,
			off.DiscountAmount)
	}
	if part := subscriptions.PartOf(sub, p.Joins.Lines, q.ID); part == nil ||
		*part != (subscriptions.Part{On: "2027-01-01", Amount: 364500, With: 15000}) {
		t.Fatalf("part = %+v, want 3,645.00 with January's 150.00", part)
	}

	w.run(t, "2027-01-01")
	p, err := w.svc.Page(t.Context(), q.Number)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Invoices) != 1 {
		t.Fatalf("invoices started = %+v, want the first run's", p.Invoices)
	}
	inv := p.Invoices[0]
	if inv.QuotePart != models.QuotePartOneTime || inv.SubscriptionID == nil || *inv.SubscriptionID != sub.ID ||
		inv.RunOn == nil || *inv.RunOn != "2027-01-01" || inv.Subtotal != 379500 {
		t.Fatalf("invoice = %+v, want January's with the one-time part", inv)
	}
	_, ds := w.entry(t, invoices.ActionDraftMade)
	if ds["quote"] != q.Number || ds["subscription"] != "Hosting" || ds["run_on"] != "2027-01-01" {
		t.Fatalf("draft's entry = %v, want the run that billed the quote", ds)
	}
	if got := w.subscriptionLines(t, sub.ID); len(got) != 1 || got[0] != want[0] {
		t.Fatalf("lines = %q, want the month alone", got)
	}
	if part := subscriptions.PartOf(p.Joins.Subscription, p.Joins.Lines, q.ID); part != nil {
		t.Fatalf("part = %+v, want none once billed", part)
	}

	w.run(t, "2027-02-01")
	runs := w.runInvoices(t, sub.ID)
	if len(runs) != 2 || runs[1].Subtotal != 15000 || runs[1].QuoteID != nil {
		t.Fatalf("invoices = %+v, want February's for the month alone", runs)
	}
}

// One added to a subscription the customer has waits for its next run, as
// the monthly lines start with it; one the subscription cannot bill with
// the rest on one invoice starts a subscription of its own in its place.
func TestApprovingAQuoteBilledWithTheNextInvoice(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	care := w.subscription(t, c, "Website care", nil)
	q := w.offered(t, c, func(in *quotes.Input) {
		in.OneTimeAs, in.MonthlyAs, in.Subscription = models.QuoteOnceSubscription, models.QuoteMonthlyAdd, care.ID
	})
	p := w.approve(t, q.Number, yes)
	if p.Joins.Subscription.ID != care.ID || p.Joins.Subscription.Amount != 110000 {
		t.Fatalf("joins = %+v, want Website care at 1,100.00", p.Joins.Subscription)
	}
	want := []string{
		"1 Website care 95000 0",
		fmt.Sprintf("2 Hosting 15000 %d from 2027-01-01", q.ID),
		fmt.Sprintf("3 Web development 405000 %d from 2027-01-01 once", q.ID),
		fmt.Sprintf("4 Launch discount -40500 %d from 2027-01-01 once", q.ID),
	}
	if got := w.subscriptionLines(t, care.ID); !slices.Equal(got, want) {
		t.Fatalf("lines = %q, want %q", got, want)
	}
	if part := subscriptions.PartOf(p.Joins.Subscription, p.Joins.Lines, q.ID); part == nil ||
		*part != (subscriptions.Part{On: "2027-01-01", Amount: 364500, With: 110000}) {
		t.Fatalf("part = %+v, want 3,645.00 with January's 1,100.00", part)
	}

	full := w.subscription(t, c, "Managed IT", nil)
	more := make([]models.SubscriptionLine, 0, 198)
	for i := range 198 {
		more = append(more, models.SubscriptionLine{
			SubscriptionID: full.ID, LineNo: i + 2, Kind: models.LineItem, Description: "Seat", Quantity: 1000,
		})
	}
	if err := w.db.Create(&more).Error; err != nil {
		t.Fatal(err)
	}
	q = w.offered(t, c, func(in *quotes.Input) {
		in.OneTimeAs, in.MonthlyAs, in.Subscription = models.QuoteOnceSubscription, models.QuoteMonthlyAdd, full.ID
	})
	p = w.approve(t, q.Number, yes)
	if p.Joins.Subscription.ID == full.ID || len(w.subscriptionLines(t, full.ID)) != 199 {
		t.Fatalf("joins = %+v, want one of its own", p.Joins.Subscription)
	}
	if got := w.subscriptionLines(t, p.Joins.Subscription.ID); len(got) != 3 {
		t.Fatalf("its own lines = %q, want the quote's three", got)
	}
}

// A run that bills a quote's one-time part keeps its invoice as the part's
// unless the part has one already, which only an invoice made by hand could
// be: a quote has one invoice for each part.
func TestARunBillingAPartInvoicedAlready(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	q := w.offered(t, c, func(in *quotes.Input) { in.OneTimeAs = models.QuoteOnceSubscription })
	p := w.approve(t, q.Number, yes)
	byHand := models.Invoice{
		CustomerID: c.ID, Status: models.InvoiceDraft, Title: "Online store", IssuedOn: today, DueOn: today,
		Currency: "USD", CreatedBy: "Sam Ortiz", CreatedAt: now, UpdatedAt: now, QuoteID: &q.ID,
		QuotePart: models.QuotePartOneTime,
	}
	if err := w.db.Create(&byHand).Error; err != nil {
		t.Fatal(err)
	}
	w.run(t, "2027-01-01")
	runs := w.runInvoices(t, p.Joins.Subscription.ID)
	if len(runs) != 1 || runs[0].QuoteID != nil || runs[0].Subtotal != 379500 {
		t.Fatalf("invoices = %+v, want January's with the part, not kept as the quote's", runs)
	}
}

// The days an approved quote's parts are billed from, which notes beside
// its lines say: a subscription of its own's first run, or the start of the
// lines added to one, and the run billing the one-time part with them, as
// its subscription has it to come and then as the run's invoice keeps it.
func TestWhenAQuotesPartsAreBilledFrom(t *testing.T) {
	quote := uint64(7)
	other := uint64(8)
	jan, feb := "2027-01-01", "2027-02-01"
	own := models.Subscription{ID: 1, Status: models.SubscriptionScheduled, StartsOn: jan, NextRunOn: &jan,
		EveryCount: 1, EveryUnit: models.EveryMonths, OnDay: 1, QuoteID: &quote}
	grown := own
	grown.QuoteID, grown.Status, grown.StartsOn = &other, models.SubscriptionActive, "2026-06-01"
	monthly := models.SubscriptionLine{QuoteID: &quote, Amount: 7900}
	setup := models.SubscriptionLine{QuoteID: &quote, Amount: 60000, Once: true}
	from := func(l models.SubscriptionLine, on string) models.SubscriptionLine { l.StartsOn = &on; return l }
	billed := models.Invoice{QuoteID: &quote, QuotePart: models.QuotePartOneTime, RunOn: &jan}
	approved := func(as string) models.Quote {
		return models.Quote{ID: quote, Status: models.QuoteApproved, OneTimeAs: as}
	}
	tests := []struct {
		name     string
		q        models.Quote
		sub      *models.Subscription
		lines    []models.SubscriptionLine
		invoices []models.Invoice
		want     quotes.Starts
	}{
		{"its own, with the setup to come", approved(models.QuoteOnceSubscription), &own,
			[]models.SubscriptionLine{monthly, setup}, nil, quotes.Starts{Monthly: jan, Once: jan}},
		{"its own, the setup billed", approved(models.QuoteOnceSubscription), &own,
			[]models.SubscriptionLine{monthly}, []models.Invoice{billed}, quotes.Starts{Monthly: jan, Once: jan}},
		{"its own, the setup invoiced apart", approved(models.QuoteOnceInvoice), &own,
			[]models.SubscriptionLine{monthly}, nil, quotes.Starts{Monthly: jan}},
		{"one grown, from a later run", approved(models.QuoteOnceSubscription), &grown,
			[]models.SubscriptionLine{from(monthly, feb), from(setup, feb)}, nil, quotes.Starts{Monthly: feb, Once: feb}},
		{"one grown, its lines taken off", approved(models.QuoteOnceSubscription), &grown, nil, nil, quotes.Starts{}},
		{"one grown before starts were kept", approved(models.QuoteOnceLater), &grown,
			[]models.SubscriptionLine{monthly}, nil, quotes.Starts{}},
		{"none", approved(models.QuoteOnceInvoice), nil, nil, nil, quotes.Starts{}},
		{"not approved", models.Quote{ID: quote, Status: models.QuotePending}, &own,
			[]models.SubscriptionLine{monthly}, nil, quotes.Starts{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := quotes.StartsOf(tt.q, tt.sub, tt.lines, tt.invoices); got != tt.want {
				t.Errorf("StartsOf = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// The PDF of a quote approved is drawn with the days its parts are billed
// from.
func TestTheSignedCopyKnowsWhenThePartsAreBilled(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	q := w.offered(t, c, func(in *quotes.Input) { in.OneTimeAs = models.QuoteOnceSubscription })
	w.approve(t, q.Number, yes)
	if _, err := w.svc.PDF(t.Context(), q.Number); err != nil {
		t.Fatal(err)
	}
	if st := w.lastDrawn(t).Started; st == nil || st.MonthlyFrom != "2027-01-01" || st.OnceOn != "2027-01-01" {
		t.Fatalf("started = %+v, want both from January 1", st)
	}
}
