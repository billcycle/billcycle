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

package reports_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/reports"
	"github.com/billcycle/billcycle/testsupport"
)

// subscription adds c's subscription called name, adding monthly to
// monthly recurring while it runs, in status, as edits change it.
func (w *world) subscription(t *testing.T, c models.Customer, name, status string, monthly int64,
	edits ...func(*models.Subscription),
) models.Subscription {
	t.Helper()
	next := "2027-01-01"
	sub := models.Subscription{
		CustomerID: c.ID, Name: name, Status: status, Currency: c.Currency, EveryCount: 1,
		EveryUnit: models.EveryMonths, OnDay: 1, StartsOn: "2025-01-01", NextRunOn: &next, TermsDays: 30,
		SendItself: true, Amount: monthly, Monthly: monthly, CreatedBy: "Sam Ortiz", CreatedAt: now, UpdatedAt: now,
	}
	for _, edit := range edits {
		edit(&sub)
	}
	if err := w.db.Create(&sub).Error; err != nil {
		t.Fatal(err)
	}
	return sub
}

// changed keeps a change of kind to sub on the day on, from adding before to
// monthly recurring to adding after, as the subscriptions' service would
// have written it; ends is a cancellation's last day or a pause's end, or
// "".
func (w *world) changed(t *testing.T, sub models.Subscription, on, kind string, before, after int64, ends string) {
	t.Helper()
	var last *string
	if ends != "" {
		last = &ends
	}
	row := sub.Change(kind, on, before, after, last, now)
	if err := w.db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
}

// recurringWorld is two years of subscriptions in US dollars, and one in
// euros.
//
// Harbor & Pine's website care started last June, grew in July and was
// cancelled on December 4, running to the 31st, and charges itself.
// Kestrel's backups started last November, and were paused in March until
// June 1, when they resumed. Moss's hosting started in January and ended in
// August. Quiet Quarry's SEO started on December 10, and charges itself.
// Fernhill's design retainer ran from January to September last year.
// Nordlicht's shop, in euros, started in February.
func recurringWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	cancelled := time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)
	ends := "2026-12-31"
	care := w.subscription(t, w.customer(t, "Harbor & Pine Dental", "USD"), "Website care",
		models.SubscriptionActive, 100000, func(s *models.Subscription) {
			s.ChargeItself, s.CancelledAt, s.CancelEndsOn, s.NextRunOn = true, &cancelled, &ends, nil
		})
	backups := w.subscription(t, w.customer(t, "Kestrel Law", "USD"), "Backups", models.SubscriptionActive, 20000)
	hosting := w.subscription(t, w.customer(t, "Moss Bakery", "USD"), "Hosting", models.SubscriptionEnded, 30000)
	seo := w.subscription(t, w.customer(t, "Quiet Quarry", "USD"), "SEO", models.SubscriptionActive, 40000,
		func(s *models.Subscription) { s.ChargeItself = true })
	retainer := w.subscription(t, w.customer(t, "Fernhill Studio", "USD"), "Design retainer",
		models.SubscriptionEnded, 10000)
	shop := w.subscription(t, w.customer(t, "Nordlicht GmbH", "EUR"), "Shop", models.SubscriptionActive, 50000)

	w.changed(t, retainer, "2025-01-10", models.RecurringStarted, 0, 10000, "")
	w.changed(t, care, "2025-06-01", models.RecurringStarted, 0, 95000, "")
	w.changed(t, retainer, "2025-09-30", models.RecurringEnded, 10000, 0, "")
	w.changed(t, backups, "2025-11-01", models.RecurringStarted, 0, 20000, "")
	w.changed(t, hosting, "2026-01-15", models.RecurringStarted, 0, 30000, "")
	w.changed(t, shop, "2026-02-01", models.RecurringStarted, 0, 50000, "")
	w.changed(t, backups, "2026-03-03", models.RecurringPaused, 20000, 0, "2026-06-01")
	w.changed(t, backups, "2026-06-01", models.RecurringResumed, 0, 20000, "")
	w.changed(t, care, "2026-07-31", models.RecurringChanged, 95000, 100000, "")
	w.changed(t, hosting, "2026-08-20", models.RecurringEnded, 30000, 0, "")
	w.changed(t, care, "2026-12-04", models.RecurringCancelled, 100000, 100000, "2026-12-31")
	w.changed(t, seo, "2026-12-10", models.RecurringStarted, 0, 40000, "")
	return w
}

// recurringMonths is each month's figure, subscriptions, gained and lost,
// as text, a month to come as a dash.
func recurringMonths(ms []reports.RecurringMonth) string {
	var out []string
	for _, m := range ms {
		if m.Monthly == nil {
			out = append(out, m.Month+" -")
			continue
		}
		out = append(out, fmt.Sprintf("%s %d/%d +%d -%d", m.Month, *m.Monthly, *m.Subscriptions, m.Gained, m.Lost))
	}
	return strings.Join(out, ", ")
}

// recurringChanges are the changes listed, as text.
func recurringChanges(cs []reports.RecurringChange) string {
	var out []string
	for _, c := range cs {
		line := fmt.Sprintf("%s %s %+d %s (%s, %s)", c.On, c.Kind, c.Amount, c.Name, c.Status, c.Customer)
		if c.EndsOn != nil {
			line += " to " + *c.EndsOn
		}
		out = append(out, line)
	}
	return strings.Join(out, "; ")
}

// Monthly recurring at the end of each month is what the subscriptions
// running then added; each month gained what started, resumed or grew, and
// lost what was paused, ended or shrank. A cancellation is lost once it
// ends: until then it is one more that ends. Churn is what the period lost
// of monthly recurring the day before it began. Each currency is reported
// apart; how many charge themselves only today can say.
func TestRecurring(t *testing.T) {
	w := recurringWorld(t)
	sum := func(amount int64, count int) reports.Sum { return reports.Sum{Amount: amount, Count: count} }
	tenth := func(f float64) *float64 { return &f }
	day := "2026-12-31"
	tests := []struct {
		name, period, currency string
		monthly                int64
		subscriptions          int
		autopay                string
		gained, lost, base     reports.Sum
		ending                 int
		endsBy                 *string
		churn                  *float64
		months, changes        string
	}{
		{
			"this year", "", "", 160000, 3, "2", sum(95000, 4), sum(50000, 2), sum(115000, 2), 1, &day, tenth(43.5),
			"2026-01 145000/3 +30000 -0, 2026-02 145000/3 +0 -0, 2026-03 125000/2 +0 -20000, " +
				"2026-04 125000/2 +0 -0, 2026-05 125000/2 +0 -0, 2026-06 145000/3 +20000 -0, " +
				"2026-07 150000/3 +5000 -0, 2026-08 120000/2 +0 -30000, 2026-09 120000/2 +0 -0, " +
				"2026-10 120000/2 +0 -0, 2026-11 120000/2 +0 -0, 2026-12 160000/3 +40000 -0",
			"2026-01-15 started +30000 Hosting (ended, Moss Bakery); " +
				"2026-03-03 paused -20000 Backups (active, Kestrel Law) to 2026-06-01; " +
				"2026-06-01 resumed +20000 Backups (active, Kestrel Law); " +
				"2026-07-31 changed +5000 Website care (cancelled, Harbor & Pine Dental); " +
				"2026-08-20 ended -30000 Hosting (ended, Moss Bakery); " +
				"2026-12-04 cancelled -100000 Website care (cancelled, Harbor & Pine Dental) to 2026-12-31; " +
				"2026-12-10 started +40000 SEO (active, Quiet Quarry)",
		},
		{
			"this quarter", "this-quarter", "", 160000, 3, "2", sum(40000, 1), sum(0, 0), sum(120000, 2), 1, &day,
			tenth(0), "2026-10 120000/2 +0 -0, 2026-11 120000/2 +0 -0, 2026-12 160000/3 +40000 -0",
			"2026-12-04 cancelled -100000 Website care (cancelled, Harbor & Pine Dental) to 2026-12-31; " +
				"2026-12-10 started +40000 SEO (active, Quiet Quarry)",
		},
		{
			"last year, before any of it", "last-year", "", 115000, 2, "none", sum(125000, 3), sum(10000, 1),
			sum(0, 0), 0, nil, nil,
			"2025-01 10000/1 +10000 -0, 2025-02 10000/1 +0 -0, 2025-03 10000/1 +0 -0, 2025-04 10000/1 +0 -0, " +
				"2025-05 10000/1 +0 -0, 2025-06 105000/2 +95000 -0, 2025-07 105000/2 +0 -0, " +
				"2025-08 105000/2 +0 -0, 2025-09 95000/1 +0 -10000, 2025-10 95000/1 +0 -0, " +
				"2025-11 115000/2 +20000 -0, 2025-12 115000/2 +0 -0",
			"2025-01-10 started +10000 Design retainer (ended, Fernhill Studio); " +
				"2025-06-01 started +95000 Website care (cancelled, Harbor & Pine Dental); " +
				"2025-09-30 ended -10000 Design retainer (ended, Fernhill Studio); " +
				"2025-11-01 started +20000 Backups (active, Kestrel Law)",
		},
		{
			"in euros", "", "EUR", 50000, 1, "0", sum(50000, 1), sum(0, 0), sum(0, 0), 0, nil, nil,
			"2026-01 0/0 +0 -0, 2026-02 50000/1 +50000 -0, 2026-03 50000/1 +0 -0, 2026-04 50000/1 +0 -0, " +
				"2026-05 50000/1 +0 -0, 2026-06 50000/1 +0 -0, 2026-07 50000/1 +0 -0, 2026-08 50000/1 +0 -0, " +
				"2026-09 50000/1 +0 -0, 2026-10 50000/1 +0 -0, 2026-11 50000/1 +0 -0, 2026-12 50000/1 +0 -0",
			"2026-02-01 started +50000 Shop (active, Nordlicht GmbH)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := w.svc.Recurring(t.Context(), tt.period, tt.currency)
			if err != nil {
				t.Fatal(err)
			}
			autopay := "none"
			if r.Autopay != nil {
				autopay = fmt.Sprint(*r.Autopay)
			}
			if r.Monthly != tt.monthly || r.Subscriptions != tt.subscriptions || autopay != tt.autopay {
				t.Errorf("monthly %d from %d, %s on autopay; want %d from %d, %s", r.Monthly, r.Subscriptions,
					autopay, tt.monthly, tt.subscriptions, tt.autopay)
			}
			if r.Gained != tt.gained || r.Lost != tt.lost || r.Base != tt.base {
				t.Errorf("gained %+v, lost %+v, base %+v; want %+v, %+v, %+v", r.Gained, r.Lost, r.Base, tt.gained,
					tt.lost, tt.base)
			}
			if r.Ending != tt.ending || fmt.Sprint(deref(r.EndsBy)) != fmt.Sprint(deref(tt.endsBy)) ||
				fmt.Sprint(deref(r.Churn)) != fmt.Sprint(deref(tt.churn)) {
				t.Errorf("%d ending by %v, churn %v; want %d by %v, %v", r.Ending, deref(r.EndsBy), deref(r.Churn),
					tt.ending, deref(tt.endsBy), deref(tt.churn))
			}
			if got := recurringMonths(r.Months); got != tt.months {
				t.Errorf("months:\n%s\nwant:\n%s", got, tt.months)
			}
			if got := recurringChanges(r.Changes); got != tt.changes {
				t.Errorf("changes:\n%s\nwant:\n%s", got, tt.changes)
			}
		})
	}
}

// deref is what p points to, or nil.
func deref[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

// Before the year's last month has begun, it has no figures, and what has
// not happened yet is in none of them: a period's figures stop at today.
func TestRecurringStopsAtToday(t *testing.T) {
	w := recurringWorld(t)
	w.clock = time.Date(2026, 11, 15, 15, 0, 0, 0, time.UTC)
	r, err := w.svc.Recurring(t.Context(), "this-quarter", "")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := recurringMonths(r.Months), "2026-10 120000/2 +0 -0, 2026-11 120000/2 +0 -0, 2026-12 -"; got != want {
		t.Errorf("months %s, want %s", got, want)
	}
	if r.Monthly != 120000 || r.Ending != 0 || r.EndsBy != nil || len(r.Changes) != 0 || r.Autopay == nil {
		t.Errorf("monthly %d, %d ending by %v, changes %v, autopay %v", r.Monthly, r.Ending, r.EndsBy, r.Changes,
			r.Autopay)
	}
}

// Of several cancelled and running, the report says how many, and the last
// day the last of them runs to; none is counted once it has ended.
func TestRecurringEnding(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Harbor & Pine Dental", "USD")
	for _, s := range []struct {
		name, ends string
		ended      bool
	}{{"Care", "2027-01-31", false}, {"Backups", "2026-12-31", false}, {"Hosting", "2026-12-15", true}} {
		sub := w.subscription(t, c, s.name, models.SubscriptionActive, 1000)
		w.changed(t, sub, "2026-01-05", models.RecurringStarted, 0, 1000, "")
		w.changed(t, sub, "2026-12-01", models.RecurringCancelled, 1000, 1000, s.ends)
		if s.ended {
			w.changed(t, sub, "2026-12-16", models.RecurringEnded, 1000, 0, "")
		}
	}
	r, err := w.svc.Recurring(t.Context(), "", "")
	if err != nil || r.Ending != 2 || deref(r.EndsBy) != "2027-01-31" || r.Lost != (reports.Sum{Amount: 1000, Count: 1}) {
		t.Fatalf("%d ending by %v, lost %+v, %v", r.Ending, deref(r.EndsBy), r.Lost, err)
	}
}

// A period or a currency that is none is refused, and each read that fails
// says what it was reading.
func TestRecurringThatCannotBeRead(t *testing.T) {
	w := newWorld(t)
	_, err := w.svc.Recurring(t.Context(), "this-decade", "")
	refused(t, err, "period")

	tests := []struct {
		name  string
		fault testsupport.Fault
		want  string
	}{
		{"the history", testsupport.Fault{Op: testsupport.Query, Table: "subscription_changes"},
			"read the subscriptions' history"},
		{"those on autopay", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"},
			"count the subscriptions on autopay"},
		{"the subscriptions", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions", After: 1},
			"find the subscriptions that changed"},
		{"their customers", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1},
			"find the customers of the subscriptions that changed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := recurringWorld(t)
			testsupport.Fail(t, w.db, tt.fault)
			if _, err := w.svc.Recurring(t.Context(), "", ""); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}
