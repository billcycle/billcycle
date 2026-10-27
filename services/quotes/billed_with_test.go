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
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/testsupport"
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

// A run that cannot find the quote whose one-time part it bills, or whether
// that part has an invoice, makes nothing, saying so, and the part's lines
// wait on the subscription for the next pass.
func TestARunBillingAPartWhenTheDatabaseFails(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"the quote", testsupport.Fault{Op: testsupport.Query, Table: "quotes"}, "find the quote the run bills"},
		{"its invoice", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, "find the quote's invoice"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
			q := w.offered(t, c, func(in *quotes.Input) { in.OneTimeAs = models.QuoteOnceSubscription })
			sub := w.approve(t, q.Number, yes).Joins.Subscription
			lines := w.subscriptionLines(t, sub.ID)
			w.clock = time.Date(2027, 1, 1, 15, 0, 0, 0, time.UTC)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				_, err := w.subs.RunDue(t.Context(), "2027-01-01")
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
			})
			if runs := w.runInvoices(t, sub.ID); len(runs) != 0 {
				t.Errorf("invoices = %+v, want none", runs)
			}
			if got := w.subscriptionLines(t, sub.ID); !slices.Equal(got, lines) {
				t.Errorf("lines = %q, want them waiting still, %q", got, lines)
			}
		})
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

// The start of what an approved quote started moves to a later run while
// no run has billed it: a subscription of its own starts then, with the
// setup billed with it, and the lines added to one start then, those
// billed once too. The subscription's trail says from what day to what.
func TestMovingTheStartOfAQuote(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	q := w.offered(t, c, func(in *quotes.Input) { in.OneTimeAs = models.QuoteOnceSubscription })
	w.approve(t, q.Number, yes)
	if _, err := w.svc.MoveStart(t.Context(), w.as("sam"), q.Number, "2027-01-01"); err != nil {
		t.Fatalf("MoveStart to the start it has = %v, want nothing to do", err)
	}
	p, err := w.svc.MoveStart(t.Context(), w.as("sam"), q.Number, "2027-03-01")
	if err != nil {
		t.Fatal(err)
	}
	if sub := p.Joins.Subscription; sub.StartsOn != "2027-03-01" || *sub.NextRunOn != "2027-03-01" {
		t.Fatalf("subscription = %+v, want it starting March 1", sub)
	}
	_, ds := w.entry(t, subscriptions.ActionStartMoved)
	if ds["number"] != q.Number || ds["from"] != "2027-01-01" || ds["starts_on"] != "2027-03-01" ||
		ds["name"] != "Hosting" {
		t.Fatalf("entry = %v, want the move from January 1 to March 1", ds)
	}
	var moved int64
	w.db.Model(&models.Activity{}).Where("action = ?", subscriptions.ActionStartMoved).Count(&moved)
	if moved != 1 {
		t.Fatalf("%d moves recorded, want the one that moved it", moved)
	}
	w.run(t, "2027-03-01")
	runs := w.runInvoices(t, p.Joins.Subscription.ID)
	if len(runs) != 1 || *runs[0].RunOn != "2027-03-01" || runs[0].Subtotal != 379500 {
		t.Fatalf("invoices = %+v, want March's with the setup", runs)
	}

	// Back before that first run, a quote grows another subscription.
	w.clock = now
	care := w.subscription(t, c, "Website care", nil)
	q = w.offered(t, c, func(in *quotes.Input) {
		in.OneTimeAs, in.MonthlyAs, in.Subscription = models.QuoteOnceSubscription, models.QuoteMonthlyAdd, care.ID
	})
	w.approve(t, q.Number, yes)
	if _, err := w.svc.MoveStart(t.Context(), w.as("sam"), q.Number, "2027-02-01"); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"1 Website care 95000 0",
		fmt.Sprintf("2 Hosting 15000 %d from 2027-02-01", q.ID),
		fmt.Sprintf("3 Web development 405000 %d from 2027-02-01 once", q.ID),
		fmt.Sprintf("4 Launch discount -40500 %d from 2027-02-01 once", q.ID),
	}
	if got := w.subscriptionLines(t, care.ID); !slices.Equal(got, want) {
		t.Fatalf("lines = %q, want %q", got, want)
	}
	w.run(t, "2027-01-01")
	w.run(t, "2027-02-01")
	runs = w.runInvoices(t, care.ID)
	if len(runs) != 2 || runs[0].Subtotal != 95000 || runs[1].Subtotal != 474500 || runs[1].QuoteID == nil {
		t.Fatalf("invoices = %+v, want January's alone, and the quote's from February", runs)
	}
}

// A start is moved only to a later run of the subscription's year to come,
// only while no run has billed what the quote started, and only for a
// quote approved that started one.
func TestMovingTheStartIsRefused(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	q := w.offered(t, c, nil)
	w.approve(t, q.Number, yes)
	waiting := w.offered(t, c, nil)
	once := w.offered(t, c, func(in *quotes.Input) { in.Lines = in.Lines[:2] })
	w.approve(t, once.Number, yes)
	// The subscription's editor takes off the lines a quote added to it.
	care := w.subscription(t, c, "Website care", nil)
	grew := w.offered(t, c, func(in *quotes.Input) { in.MonthlyAs, in.Subscription = models.QuoteMonthlyAdd, care.ID })
	w.approve(t, grew.Number, yes)
	if err := w.db.Where("quote_id = ?", grew.ID).Delete(&models.SubscriptionLine{}).Error; err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, number, on string
		status           int
		says             string
	}{
		{"on no day", q.Number, "soon", http.StatusUnprocessableEntity, "Choose the run it starts on."},
		{"on a day it does not run", q.Number, "2027-02-15", http.StatusUnprocessableEntity,
			"February 15, 2027 is not one of the runs of Hosting it can start on."},
		{"more than a year on", q.Number, "2028-02-01", http.StatusUnprocessableEntity, "not one of the runs"},
		{"not approved", waiting.Number, "2027-02-01", http.StatusConflict, "is not approved"},
		{"starting no subscription", once.Number, "2027-02-01", http.StatusConflict, "started no subscription."},
		{"its lines taken off", grew.Number, "2027-03-01", http.StatusConflict, "can no longer move."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := w.svc.MoveStart(t.Context(), w.as("sam"), tt.number, tt.on)
			e, ok := apierr.As(err)
			if !ok || e.Status != tt.status || !strings.Contains(e.Message, tt.says) {
				t.Fatalf("got %v, want %d saying %q", err, tt.status, tt.says)
			}
		})
	}

	// Once its first run is made, it has started.
	w.run(t, "2027-01-01")
	_, err := w.svc.MoveStart(t.Context(), w.as("sam"), q.Number, "2027-03-01")
	if e, ok := apierr.As(err); !ok || e.Status != http.StatusConflict ||
		e.Message != "The start of what "+q.Number+" started on Hosting can no longer move." {
		t.Fatalf("got %v, want it refused once started", err)
	}
}

// When the database fails as a start is moved, nothing moves, and the
// failure is the server's.
func TestWhenTheDatabaseFailsMovingAStart(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	care := w.subscription(t, c, "Website care", nil)
	grows := w.offered(t, c, func(in *quotes.Input) { in.MonthlyAs, in.Subscription = models.QuoteMonthlyAdd, care.ID })
	w.approve(t, grows.Number, yes)
	starts := w.offered(t, c, nil)
	w.approve(t, starts.Number, yes)
	tests := []struct {
		name  string
		quote models.Quote
		fault testsupport.Fault
		want  string
	}{
		{"finding the quote", grows, testsupport.Fault{Op: testsupport.Query, Table: "quotes"}, "find quote"},
		{"locking the subscription", grows, testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"},
			"find the subscription"},
		{"reading its lines", grows, testsupport.Fault{Op: testsupport.Query, Table: "subscription_lines"},
			"read the subscription's lines"},
		{"moving the lines", grows, testsupport.Fault{Op: testsupport.Update, Table: "subscription_lines"},
			"move the start of the quote's lines"},
		{"moving the subscription", starts, testsupport.Fault{Op: testsupport.Update, Table: "subscriptions"},
			"move the subscription's start"},
		{"recording it", grows, testsupport.Fault{Op: testsupport.Create, Table: "activity"}, "record"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, w.db, tt.fault)
			_, err := w.svc.MoveStart(t.Context(), w.as("sam"), tt.quote.Number, "2027-03-01")
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want the failure to %s", err, tt.want)
			}
			if _, ok := apierr.As(err); ok {
				t.Fatalf("got %v, want a failure of the server's", err)
			}
		})
	}
	var moved int64
	w.db.Model(&models.SubscriptionLine{}).Where("starts_on = ?", "2027-03-01").Count(&moved)
	if moved != 0 {
		t.Fatalf("%d lines moved, want none", moved)
	}
	// Moved, the page it answers with is read as it stands then.
	t.Run("reading the page", func(t *testing.T) {
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "quote_decisions"})
		if _, err := w.svc.MoveStart(t.Context(), w.as("sam"), grows.Number, "2027-03-01"); !errors.Is(err,
			testsupport.ErrInjected) {
			t.Fatalf("got %v, want the failure to read the page", err)
		}
	})
}
