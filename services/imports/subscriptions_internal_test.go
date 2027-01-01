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

package imports

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/reports"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/testsupport"
)

// subOf is the subscription of f with id.
func subOf(t *testing.T, f *importfile.File, id string) *importfile.Subscription {
	t.Helper()
	for i := range f.Subscriptions {
		if f.Subscriptions[i].ID == id {
			return &f.Subscriptions[i]
		}
	}
	t.Fatalf("the file has no subscription %s", id)
	return nil
}

// unran makes the invoices of the runs of the subscription with id, or of
// every subscription for "", invoices made by hand.
func unran(f *importfile.File, id string) {
	for i := range f.Invoices {
		if inv := &f.Invoices[i]; id == "" || inv.Subscription == id {
			inv.Subscription, inv.RunOn = "", ""
		}
	}
}

// subsOf are the subscriptions w wrote, read through tx, by their ids in
// the file.
func subsOf(t *testing.T, tx *gorm.DB, w *work) map[string]models.Subscription {
	t.Helper()
	out := map[string]models.Subscription{}
	for id, row := range w.ids["subscriptions"] {
		var s models.Subscription
		if err := tx.Take(&s, row).Error; err != nil {
			t.Fatal(err)
		}
		out[id] = s
	}
	return out
}

// historyOf is the history behind monthly recurring of sub, read through
// tx, the oldest first, each change as "kind on before→after", with "to"
// the day it ends on for a cancellation or a pause.
func historyOf(t *testing.T, tx *gorm.DB, sub models.Subscription) []string {
	t.Helper()
	var cs []models.SubscriptionChange
	if err := tx.Where("subscription_id = ?", sub.ID).Order("id").Find(&cs).Error; err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, c := range cs {
		s := fmt.Sprintf("%s %s %d→%d", c.Kind, c.HappenedOn, c.MonthlyBefore, c.MonthlyAfter)
		if c.EndsOn != nil {
			s += " to " + *c.EndsOn
		}
		if c.CustomerID != sub.CustomerID || c.Currency != sub.Currency || !c.CreatedAt.Equal(testNow) {
			t.Errorf("%s's history: %+v", sub.Name, c)
		}
		out = append(out, s)
	}
	return out
}

// orNil is s, or "" for nil.
func orNil(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// retotal sets f's totals of the subscriptions and of the quotes to what
// its records come to, once a test has changed them.
func retotal(t *testing.T, f *importfile.File) {
	t.Helper()
	subs, quoted := map[string]int64{}, map[string]int64{}
	for _, s := range f.Subscriptions {
		n, ok := s.Amount.Minor(s.Currency)
		if !ok {
			t.Fatalf("%s's amount %s", s.ID, s.Amount)
		}
		subs[s.Currency] += n
	}
	for _, q := range f.Quotes {
		if q.Status == models.QuoteDraft {
			continue
		}
		n, _ := q.Total.Minor(q.Currency)
		quoted[q.Currency] += n
	}
	f.Manifest.Totals.Subscriptions = map[string]importfile.SubscriptionTotals{}
	for cur, n := range subs {
		f.Manifest.Totals.Subscriptions[cur] = importfile.SubscriptionTotals{Amount: importfile.MoneyOf(n, cur)}
	}
	f.Manifest.Totals.Quotes = map[string]importfile.QuoteTotals{}
	for cur, n := range quoted {
		f.Manifest.Totals.Quotes[cur] = importfile.QuoteTotals{Total: importfile.MoneyOf(n, cur)}
	}
}

// Each subscription is written as the file has it, standing where the
// morning's pass would leave it on the day of the import, with the history
// behind monthly recurring that brought it there; charging nothing itself,
// as autopay is off for its customer; and the quote that started one, and
// its lines, name it.
func TestWriteTheSamplesSubscriptions(t *testing.T) {
	l := newLab(t)
	w := l.workOut(t, Sample(), Choices{}, func(tx *gorm.DB, w *work) {
		subs := subsOf(t, tx, w)
		if len(subs) != 9 {
			t.Fatalf("%d subscriptions", len(subs))
		}
		for _, tc := range []struct {
			id, status, starts, next, until, by string
			amount, monthly                     int64
			runs                                int
			history                             []string
		}{
			{"sub-harbor-it", models.SubscriptionActive, "2023-05-01", "2027-01-01", "", "", 95000, 95000, 44,
				[]string{"started 2023-05-01 0→95000"}},
			{"sub-copperline-fleet", models.SubscriptionActive, "2024-02-15", "2026-12-15", "", "", 145000, 145000, 34,
				[]string{"started 2024-02-15 0→145000"}},
			{"sub-copperline-it", models.SubscriptionScheduled, "2027-01-01", "2027-01-01", "", "", 117000, 117000, 0,
				[]string{}},
			{"sub-juniper-hosting", models.SubscriptionActive, "2025-04-10", "2026-12-10", "", "", 4500, 4500, 20,
				[]string{"started 2025-04-10 0→4500"}},
			{"sub-kestrel-it", models.SubscriptionActive, "2022-10-01", "2027-01-01", "", "", 180000, 180000, 51,
				[]string{"started 2022-10-01 0→180000"}},
			// Its run of Dec 1 was the system's it came from to make.
			{"sub-bluebird-web", models.SubscriptionActive, "2024-07-01", "2027-01-01", "", "", 65000, 65000, 29,
				[]string{"started 2024-07-01 0→65000"}},
			// Paused by sortiz, who is not on Team.
			{"sub-summit-site", models.SubscriptionPaused, "2023-02-01", "2026-11-01", "2027-01-01", "Alex Rivera",
				12000, 12000, 45, []string{"started 2023-02-01 0→12000", "paused 2026-10-20 12000→0 to 2027-01-01"}},
			// A year's run adds a twelfth of it a month.
			{"sub-mapleton-site", models.SubscriptionActive, "2023-10-01", "2027-10-01", "", "", 24000, 2000, 4,
				[]string{"started 2023-10-01 0→2000"}},
			{"sub-highline-it", models.SubscriptionEnded, "2024-04-01", "", "", "", 65000, 65000, 28, []string{
				"started 2024-04-01 0→65000", "cancelled 2026-07-08 65000→65000 to 2026-07-31",
				"ended 2026-08-01 65000→0",
			}},
		} {
			s := subs[tc.id]
			if s.Status != tc.status || s.StartsOn != tc.starts || orNil(s.NextRunOn) != tc.next ||
				orNil(s.PausedUntil) != tc.until || s.PausedBy != tc.by || s.Amount != tc.amount ||
				s.Monthly != tc.monthly || s.Runs != tc.runs || s.ChargeItself || !s.SendItself ||
				s.Currency != "USD" || s.CustomerID != w.ids["customers"][subOf(t, w.file, tc.id).Customer] ||
				!s.CreatedAt.Before(testNow) || !s.UpdatedAt.Equal(testNow) {
				t.Errorf("%s: %+v", tc.id, s)
			}
			if got := historyOf(t, tx, s); !slices.Equal(got, tc.history) {
				t.Errorf("%s's history: %q, want %q", tc.id, got, tc.history)
			}
		}
		highline := subs["sub-highline-it"]
		if highline.CancelledAt == nil ||
			!highline.CancelledAt.Equal(time.Date(2026, 7, 8, 22, 25, 0, 0, time.UTC)) ||
			highline.CancelledBy != "Derek Owens" || highline.CancelReason != "We have hired someone in-house for IT." ||
			orNil(highline.CancelEndsOn) != "2026-07-31" {
			t.Errorf("Highline's cancellation: %+v", highline)
		}
		if bluebird := subs["sub-bluebird-web"]; bluebird.Note == "" || bluebird.CreatedBy != "Alex Rivera" ||
			bluebird.TermsDays != 15 || bluebird.OnDay != 1 || bluebird.EveryUnit != models.EveryMonths {
			t.Errorf("Bluebird's: %+v", bluebird)
		}
		// The quote that started Copperline's managed IT, and its lines:
		// the seats billed each month, and the onboarding billed by its
		// first run alone.
		it := subs["sub-copperline-it"]
		quote := w.ids["quotes"]["q-copperline-it"]
		if it.QuoteID == nil || *it.QuoteID != quote || it.CreatedBy != "Alex Rivera" {
			t.Errorf("Copperline's managed IT: %+v", it)
		}
		var lines []models.SubscriptionLine
		if err := tx.Where("subscription_id = ?", it.ID).Order("line_no").Find(&lines).Error; err != nil {
			t.Fatal(err)
		}
		seat := w.ids["products"]["prd-mit-seat"]
		if len(lines) != 2 || lines[0].ProductID == nil || *lines[0].ProductID != seat || lines[0].Once ||
			lines[0].Amount != 117000 || lines[0].Quantity != 18000 || lines[0].QuoteID == nil ||
			*lines[0].QuoteID != quote || lines[1].ProductID != nil || !lines[1].Once || lines[1].Amount != 54000 ||
			lines[1].QuoteID == nil || *lines[1].QuoteID != quote || lines[0].StartsOn != nil || lines[1].LineNo != 2 {
			t.Errorf("its lines: %+v", lines)
		}
		var rest int64
		if err := tx.Model(&models.SubscriptionLine{}).Where("quote_id IS NOT NULL OR product_id IS NOT NULL").
			Count(&rest).Error; err != nil || rest != 2 {
			t.Errorf("%d lines name a quote or a product (%v)", rest, err)
		}
		for id, s := range subs {
			if id != "sub-copperline-it" && s.QuoteID != nil {
				t.Errorf("%s names quote %d", id, *s.QuoteID)
			}
		}
	})
	x := warning(w, WarnSubscriptions)
	if x == nil || x.Count != 9 || !maps.Equal(x.Values, map[string]string{"monthly": "8", "yearly": "1", "moved": "1"}) ||
		!reflect.DeepEqual(x.Examples, []map[string]string{
			{"customer": "Bluebird Bakery", "from": "2026-12-01", "to": "2027-01-01"},
		}) || x.More != 0 {
		t.Errorf("subscriptions: %+v", x)
	}
	if x := warning(w, WarnSubscriptionsEnded); x != nil {
		t.Errorf("ended: %+v", x)
	}
	if x := warning(w, WarnAutopayOff); x == nil || x.Count != 8 ||
		!maps.Equal(x.Values, map[string]string{"subscriptions": "9"}) {
		t.Errorf("autopay: %+v", x)
	}
}

// A file without subscriptions writes none, and says nothing of them; the
// customers' autopay is off all the same.
func TestAFileWithoutSubscriptions(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	f.Subscriptions, f.Manifest.Totals.Subscriptions = nil, nil
	unran(f, "")
	w := l.workOut(t, fileOf(t, f), Choices{}, func(tx *gorm.DB, _ *work) {
		var n, runs int64
		if err := tx.Model(&models.Subscription{}).Count(&n).Error; err != nil || n != 0 {
			t.Errorf("%d subscriptions (%v)", n, err)
		}
		if err := tx.Model(&models.Invoice{}).Where("subscription_id IS NOT NULL OR run_on IS NOT NULL").
			Count(&runs).Error; err != nil || runs != 0 {
			t.Errorf("%d runs (%v)", runs, err)
		}
	})
	if x := warning(w, WarnSubscriptions); x != nil {
		t.Errorf("subscriptions: %+v", x)
	}
	if x := warning(w, WarnAutopayOff); x == nil || x.Values != nil {
		t.Errorf("autopay: %+v", x)
	}
}

// What Reports › Monthly recurring adds up from the history the import
// writes: each subscription from the day it started, less what was paused
// and what ended.
func TestTheHistoryBehindMonthlyRecurring(t *testing.T) {
	l := newLab(t)
	l.imported(t)
	r := reports.New(l.db, l.rules, nil, nil, nil, nil, nil, nil, nil,
		reports.Options{Now: func() time.Time { return testNow }})
	got, err := r.Recurring(context.Background(), reports.ThisYear, "USD")
	if err != nil {
		t.Fatal(err)
	}
	// Eight had started by the year's start; Highline Fitness's ended in
	// August, and Summit Peak HOA's paused in October.
	if got.Base != (reports.Sum{Amount: 568500, Count: 8}) || got.Monthly != 491500 || got.Subscriptions != 6 ||
		got.Lost != (reports.Sum{Amount: 77000, Count: 2}) || got.Gained != (reports.Sum{}) ||
		got.Ending != 0 || got.Autopay == nil || *got.Autopay != 0 {
		t.Errorf("monthly recurring: %+v", got)
	}
	var kinds []string
	for _, c := range got.Changes {
		kinds = append(kinds, c.On+" "+c.Kind+" "+c.Customer)
	}
	if want := []string{
		"2026-07-08 cancelled Highline Fitness", "2026-08-01 ended Highline Fitness",
		"2026-10-20 paused Summit Peak HOA",
	}; !slices.Equal(kinds, want) {
		t.Errorf("the year's changes: %q, want %q", kinds, want)
	}
}

// madeRuns stands for the invoices the subscriptions' runs make, keeping
// each run asked for.
type madeRuns struct {
	subscriptions.Invoices
	runs []invoices.Run
}

func (m *madeRuns) MakeRun(_ context.Context, _ *gorm.DB, _ models.Customer, run invoices.Run) (*models.Invoice,
	error,
) {
	m.runs = append(m.runs, run)
	return &models.Invoice{}, nil
}

func (m *madeRuns) SendDue(context.Context) (int, error) { return 0, nil }

// The morning's pass after the import makes no run, resumes no pause and
// ends no cancellation: those that passed were the system's it came from
// to make. A run whose day comes after the import is made on its day.
func TestTheMorningsAfterImportedSubscriptions(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	// A cancellation whose last day is the day of the import ends the
	// morning after, as any does once its last day has passed.
	kestrel := subOf(t, f, "sub-kestrel-it")
	kestrel.NextRunOn, kestrel.CancelledAt, kestrel.CancelledBy, kestrel.CancelEndsOn =
		"", "2026-11-20T09:00:00-05:00", "Priya Nair", "2026-12-08"
	l.importedFrom(t, fileOf(t, f))
	type stands struct {
		Status    string
		NextRunOn *string
		Runs      int
	}
	read := func() map[uint64]stands {
		var subs []models.Subscription
		if err := l.db.Order("id").Find(&subs).Error; err != nil {
			t.Fatal(err)
		}
		out := map[uint64]stands{}
		for _, s := range subs {
			out[s.ID] = stands{s.Status, s.NextRunOn, s.Runs}
		}
		return out
	}
	was, changes := read(), l.rows(t, "subscription_changes")
	for _, tc := range []struct {
		name, through string
		made          []string
	}{
		{"the day of the import", "2026-12-08", nil},
		{"the morning after", "2026-12-09", nil},
		{"Juniper Ridge's day", "2026-12-10", []string{"Website hosting 2026-12-10"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bills := &madeRuns{}
			subs := subscriptions.New(l.db, l.rules, bills, subscriptions.Options{
				Now: func() time.Time { return testNow },
			}, testsupport.Logger())
			pass, err := subs.RunDue(context.Background(), tc.through)
			var made []string
			for _, r := range bills.runs {
				made = append(made, r.Name+" "+r.On)
			}
			if err != nil || pass.Made != len(tc.made) || !slices.Equal(made, tc.made) {
				t.Errorf("the pass made %+v (%v): %q", pass, err, made)
			}
			if tc.made != nil {
				return
			}
			now := read()
			for id, s := range was {
				// Kestrel Law's ends the morning after its last day.
				if !reflect.DeepEqual(now[id], s) && (tc.through == "2026-12-08" || now[id].Status != "ended") {
					t.Errorf("subscription %d was %+v, and is %+v", id, s, now[id])
				}
			}
		})
	}
	// The pass of the morning after ended Kestrel Law's alone, the day after
	// its last.
	if n := l.rows(t, "subscription_changes"); n != changes+1 {
		t.Errorf("%d changes, and %d before", n, changes)
	}
}

func TestSubscriptionsThatStopTheImport(t *testing.T) {
	cancel := func(s *importfile.Subscription) {
		s.CancelledAt, s.CancelledBy, s.CancelEndsOn = "2026-11-20T09:00:00-05:00", "Lena Fields", "2026-12-31"
	}
	for _, tc := range []struct {
		name   string
		change func(f *importfile.File)
		says   string
	}{
		{"another currency than its customer's", func(f *importfile.File) {
			subOf(t, f, "sub-harbor-it").Currency = "CAD"
		}, "subscriptions.jsonl, line 1, sub-harbor-it: currency is CAD, and Harbor & Pine Dental is billed in USD."},
		{"every 0 months", func(f *importfile.File) { subOf(t, f, "sub-harbor-it").EveryCount = 0 },
			"every_count is 0: a subscription runs every 1 to 99 months."},
		{"every 100 days", func(f *importfile.File) {
			s := subOf(t, f, "sub-harbor-it")
			s.EveryCount, s.EveryUnit, s.OnDay = 100, models.EveryDays, 0
		}, "every_count is 100: a subscription runs every 1 to 99 days."},
		{"months on no day", func(f *importfile.File) { subOf(t, f, "sub-harbor-it").OnDay = 0 },
			"on_day is missing: a schedule in months or years runs on a day of the month."},
		{"a day past the 31st", func(f *importfile.File) { subOf(t, f, "sub-harbor-it").OnDay = 32 },
			"on_day is 32: a day of the month is 1 to 31."},
		{"weeks on a day of the month", func(f *importfile.File) {
			subOf(t, f, "sub-harbor-it").EveryUnit = models.EveryWeeks
		}, "on_day is given, and only a schedule in months or years runs on a day of the month."},
		{"terms of more than a year", func(f *importfile.File) { subOf(t, f, "sub-harbor-it").TermsDays = 366 },
			"terms_days is 366, and terms are from 0 days to 365."},
		{"an end on a day and after so many", func(f *importfile.File) {
			s := subOf(t, f, "sub-harbor-it")
			s.EndsOn, s.EndsAfter = "2027-06-30", 60
		}, "ends_on and ends_after are both given: a subscription ends on a day or after so many invoices, or neither."},
		{"an end after a thousand", func(f *importfile.File) { subOf(t, f, "sub-harbor-it").EndsAfter = 1000 },
			"ends_after is 1000: a subscription ends after 1 to 999 invoices."},
		{"an end before its start", func(f *importfile.File) { subOf(t, f, "sub-highline-it").EndsOn = "2024-03-31" },
			"ends_on is before starts_on: a subscription cannot end before it starts."},
		{"runs below 0", func(f *importfile.File) { subOf(t, f, "sub-harbor-it").Runs = -1 }, "runs is below 0."},
		{"lines that do not come to its amount", func(f *importfile.File) {
			subOf(t, f, "sub-harbor-it").Amount = "900.00"
			retotal(t, f)
		}, "its lines billed at each run come to 950.00, not its amount of 900.00."},
		{"an amount below 0", func(f *importfile.File) {
			subOf(t, f, "sub-harbor-it").Amount = "-950.00"
			retotal(t, f)
		}, "amount is below 0: what a run bills never is."},
		{"an amount with too many places", func(f *importfile.File) {
			subOf(t, f, "sub-harbor-it").Amount = "950.001"
		}, "amount has more places than USD has."},
		{"a line with too many places", func(f *importfile.File) {
			subOf(t, f, "sub-harbor-it").Lines[0].UnitPrice = "950.001"
		}, "lines[1].unit_price has more places than USD has."},
		{"a scheduled one's next run that is not its first", func(f *importfile.File) {
			subOf(t, f, "sub-copperline-it").NextRunOn = "2027-02-01"
		}, "next_run_on is not starts_on: a scheduled subscription's next run is its first."},
		{"a scheduled one that ran", func(f *importfile.File) { subOf(t, f, "sub-copperline-it").Runs = 2 },
			"runs is 2, and a scheduled subscription has made no invoice yet."},
		{"a next run on its start", func(f *importfile.File) {
			subOf(t, f, "sub-harbor-it").NextRunOn = "2023-05-01"
		}, "next_run_on is not after starts_on, and a subscription that started runs on from its first run."},
		{"no next run", func(f *importfile.File) { subOf(t, f, "sub-harbor-it").NextRunOn = "" },
			"next_run_on is missing: a subscription that has not ended has its next run."},
		{"an ended one's next run", func(f *importfile.File) {
			subOf(t, f, "sub-highline-it").NextRunOn = "2026-09-01"
		}, "next_run_on is given, and an ended subscription has no next run."},
		{"a cancelled one's next run", func(f *importfile.File) { cancel(subOf(t, f, "sub-harbor-it")) },
			"next_run_on is given, and a cancelled subscription has no next run: it runs to cancel_ends_on."},
		{"a cancellation without its last day", func(f *importfile.File) {
			subOf(t, f, "sub-highline-it").CancelEndsOn = ""
		}, "cancelled_at, cancelled_by and cancel_ends_on are given together: a subscription its customer cancelled " +
			"says when, who cancelled it, and the last day it runs to."},
		{"a reason alone", func(f *importfile.File) {
			subOf(t, f, "sub-harbor-it").CancelReason = "Moving away."
		}, "cancelled_at, cancelled_by and cancel_ends_on are given together"},
		{"a paused one cancelled", func(f *importfile.File) {
			s := subOf(t, f, "sub-summit-site")
			cancel(s)
			s.NextRunOn = ""
		}, "cancelled_at is given, and only a subscription that ran is cancelled: one active, or one ended."},
		{"a cancellation before its start", func(f *importfile.File) {
			subOf(t, f, "sub-highline-it").CancelledAt = "2024-03-01T10:00:00-05:00"
		}, "cancelled_at is before starts_on: a subscription is cancelled once it has started."},
		{"an end before its cancellation", func(f *importfile.File) {
			subOf(t, f, "sub-highline-it").EndedOn = "2026-07-01"
		}, "ended_on is before cancelled_at: a cancelled subscription ends once it is cancelled, or later."},
		{"an ended one without its day", func(f *importfile.File) { subOf(t, f, "sub-highline-it").EndedOn = "" },
			"ended_on is missing: an ended subscription says the day it ended."},
		{"an end on one that runs", func(f *importfile.File) {
			subOf(t, f, "sub-harbor-it").EndedOn = "2026-08-01"
		}, "ended_on is given, and only an ended subscription has one."},
		{"a start to come of one that started", func(f *importfile.File) {
			s := subOf(t, f, "sub-harbor-it")
			s.StartsOn, s.NextRunOn = "2026-12-20", "2027-01-20"
		}, "starts_on is after the day of the import, and a subscription that started did so by then."},
		{"a pause from a day to come", func(f *importfile.File) {
			subOf(t, f, "sub-summit-site").PausedOn = "2026-12-10"
		}, "paused_on is after the day of the import: a pause began on a day that has come."},
		{"an end on a day to come", func(f *importfile.File) {
			subOf(t, f, "sub-highline-it").EndedOn = "2026-12-20"
		}, "ended_on is after the day of the import: an ended subscription ended on a day that has come."},
		{"a next run after its end", func(f *importfile.File) {
			subOf(t, f, "sub-harbor-it").EndsOn = "2026-12-31"
		}, "next_run_on is after ends_on: a subscription makes no run after the day it ends."},
		{"its last invoice made", func(f *importfile.File) { subOf(t, f, "sub-harbor-it").EndsAfter = 44 },
			"runs is 44, and it ends after 44 invoices: it has made the last of them, so it has ended."},
		{"a pause of one active", func(f *importfile.File) {
			subOf(t, f, "sub-harbor-it").PausedBy = "alex"
		}, "paused_by is given, and only a paused subscription has one."},
		{"a paused one without its first day", func(f *importfile.File) {
			subOf(t, f, "sub-summit-site").PausedOn = ""
		}, "paused_on is missing: a paused subscription says the day it was paused."},
		{"a pause before its start", func(f *importfile.File) {
			subOf(t, f, "sub-summit-site").PausedOn = "2023-01-15"
		}, "paused_on is before starts_on: a subscription is paused once it has started."},
		{"a pause without its end", func(f *importfile.File) {
			subOf(t, f, "sub-summit-site").PausedUntil = ""
		}, "paused_until is missing: a paused subscription says the day it runs again from."},
		{"a pause that ends as it begins", func(f *importfile.File) {
			subOf(t, f, "sub-summit-site").PausedUntil = "2026-10-20"
		}, "paused_until is not after paused_on: a pause lasts until a later day."},
		{"a quote to another customer", func(f *importfile.File) {
			subOf(t, f, "sub-harbor-it").Quote = "q-copperline-it"
		}, "quote is QUO-2026-0004, a quote to Copperline Logistics: a subscription bills its own customer's quotes."},
		{"a quote not approved", func(f *importfile.File) {
			subOf(t, f, "sub-harbor-it").Quote = "q-harbor-refresh"
		}, "quote is QUO-2026-0007, which is pending: only an approved quote starts or grows a subscription."},
		{"a quote that bills nothing each month", func(f *importfile.File) {
			subOf(t, f, "sub-juniper-hosting").Quote = "q-juniper-cabling"
		}, "quote is QUO-2026-0005, which bills nothing every month: a quote starts or grows a subscription with " +
			"what it bills every month."},
		{"a quote two subscriptions name", func(f *importfile.File) {
			subOf(t, f, "sub-copperline-fleet").Quote = "q-copperline-it"
		}, "subscriptions.jsonl, line 3, sub-copperline-it: quote is QUO-2026-0004, which sub-copperline-fleet names " +
			"already: a quote's approval starts or grows one subscription."},
		{"a quote that adds to another", func(f *importfile.File) {
			quoteOf(t, f, "q-copperline-it").MonthlyAs = models.QuoteMonthlyAdd
		}, "quote is QUO-2026-0004, which adds what it bills every month to a subscription the customer has: one a " +
			"quote started is its own (monthly_as own)."},
		{"a line of a quote that started its own", func(f *importfile.File) {
			subOf(t, f, "sub-copperline-fleet").Lines[0].Quote = "q-copperline-it"
		}, "lines[1].quote is QUO-2026-0004, which starts a subscription of its own: a quote's lines join one it did " +
			"not start when it adds to one (monthly_as add)."},
		{"a line of a quote to another customer", func(f *importfile.File) {
			subOf(t, f, "sub-harbor-it").Lines[0].Quote = "q-copperline-it"
		}, "lines[1].quote is QUO-2026-0004, a quote to Copperline Logistics: a subscription bills its own " +
			"customer's quotes."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			f := sample(t)
			tc.change(f)
			w := l.workOut(t, fileOf(t, f), Choices{}, func(*gorm.DB, *work) { t.Error("written") })
			if got := said(w); !strings.Contains(got, tc.says) {
				t.Errorf("problems:\n%s\nwant %q", got, tc.says)
			}
		})
	}
}

// A quote added to one of its customer's subscriptions, approved, grows
// it: the lines it added name it, and it names the subscription.
func TestAQuoteThatGrewASubscription(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	more := *quoteOf(t, f, "q-copperline-it")
	more.ID, more.Number, more.MonthlyAs, more.OneTimeAs = "q-copperline-more", "QUO-2026-0009",
		models.QuoteMonthlyAdd, models.QuoteOnceInvoice
	f.Quotes = append(f.Quotes, more)
	fleet := subOf(t, f, "sub-copperline-fleet")
	added := subOf(t, f, "sub-copperline-it").Lines[0]
	added.Quote, added.StartsOn = "q-copperline-more", "2027-01-15"
	fleet.Lines = append(fleet.Lines, added)
	fleet.Amount = "2620.00"
	retotal(t, f)
	l.workOut(t, fileOf(t, f), Choices{}, func(tx *gorm.DB, w *work) {
		subs, qs := subsOf(t, tx, w), quotesOf(t, tx)
		grown := subs["sub-copperline-fleet"]
		if grown.QuoteID != nil || grown.Amount != 262000 || grown.Monthly != 262000 {
			t.Errorf("the grown subscription: %+v", grown)
		}
		if id := qs["QUO-2026-0009"].SubscriptionID; id == nil || *id != grown.ID {
			t.Errorf("the quote that grew it names %v", id)
		}
		var lines []models.SubscriptionLine
		if err := tx.Where("subscription_id = ?", grown.ID).Order("line_no").Find(&lines).Error; err != nil {
			t.Fatal(err)
		}
		if len(lines) != 2 || lines[0].QuoteID != nil || lines[1].QuoteID == nil ||
			*lines[1].QuoteID != qs["QUO-2026-0009"].ID || orNil(lines[1].StartsOn) != "2027-01-15" {
			t.Errorf("its lines: %+v", lines)
		}
	})
}

// What the import does with a subscription whose days passed before the
// day of the import: a run due moves to the first after it, along the
// schedule; a pause over resumes it; a cancellation whose last day passed
// ends it the day after; an end passed on the way ends it. Each is listed.
func TestTheRunsThatPassed(t *testing.T) {
	for _, tc := range []struct {
		name   string
		id     string
		change func(s *importfile.Subscription)
		// status, starts, next and history are the subscription's after.
		status, starts, next string
		history              []string
		// moved and ended are what the dry run lists of it.
		moved, ended map[string]string
	}{
		{"a run long passed", "sub-kestrel-it", func(s *importfile.Subscription) { s.NextRunOn = "2026-06-01" },
			models.SubscriptionActive, "2022-10-01", "2027-01-01", []string{"started 2022-10-01 0→180000"},
			map[string]string{"customer": "Kestrel Law", "from": "2026-06-01", "to": "2027-01-01"}, nil},
		{"a run on the day of the import", "sub-juniper-hosting", func(s *importfile.Subscription) {
			s.NextRunOn = "2026-12-08"
		}, models.SubscriptionActive, "2025-04-10", "2027-01-10", []string{"started 2025-04-10 0→4500"},
			map[string]string{"customer": "Juniper Ridge Veterinary", "from": "2026-12-08", "to": "2027-01-10"}, nil},
		{"every two weeks", "sub-juniper-hosting", func(s *importfile.Subscription) {
			s.EveryCount, s.EveryUnit, s.OnDay, s.NextRunOn = 2, models.EveryWeeks, 0, "2026-11-02"
		}, models.SubscriptionActive, "2025-04-10", "2026-12-14", []string{"started 2025-04-10 0→9750"},
			map[string]string{"customer": "Juniper Ridge Veterinary", "from": "2026-11-02", "to": "2026-12-14"}, nil},
		{"every ten days", "sub-juniper-hosting", func(s *importfile.Subscription) {
			s.EveryCount, s.EveryUnit, s.OnDay, s.NextRunOn = 10, models.EveryDays, 0, "2026-12-08"
		}, models.SubscriptionActive, "2025-04-10", "2026-12-18", []string{"started 2025-04-10 0→13688"},
			map[string]string{"customer": "Juniper Ridge Veterinary", "from": "2026-12-08", "to": "2026-12-18"}, nil},
		{"a start that passed", "sub-copperline-it", func(s *importfile.Subscription) {
			s.StartsOn, s.NextRunOn = "2026-12-01", "2026-12-01"
		}, models.SubscriptionScheduled, "2027-01-01", "2027-01-01", []string{},
			map[string]string{"customer": "Copperline Logistics", "from": "2026-12-01", "to": "2027-01-01"}, nil},
		{"a start to come", "sub-copperline-it", func(s *importfile.Subscription) {
			s.StartsOn, s.NextRunOn = "2026-12-09", "2026-12-09"
		}, models.SubscriptionScheduled, "2026-12-09", "2026-12-09", []string{}, nil, nil},
		{"a start whose end passed", "sub-copperline-it", func(s *importfile.Subscription) {
			s.StartsOn, s.NextRunOn, s.EndsOn = "2026-11-01", "2026-11-01", "2026-12-05"
		}, models.SubscriptionEnded, "2026-11-01", "", []string{}, nil,
			map[string]string{"customer": "Copperline Logistics", "name": "Managed IT, per seat", "last": "2026-12-05"}},
		{"an end that passed", "sub-bluebird-web", func(s *importfile.Subscription) {
			s.NextRunOn, s.EndsOn = "2026-12-01", "2026-12-05"
		},
			models.SubscriptionEnded, "2024-07-01", "",
			[]string{"started 2024-07-01 0→65000", "ended 2026-12-06 65000→0"}, nil,
			map[string]string{"customer": "Bluebird Bakery", "name": "Website & online ordering", "last": "2026-12-05"}},
		{"an end to come with no run before it", "sub-bluebird-web", func(s *importfile.Subscription) {
			s.NextRunOn, s.EndsOn = "2026-12-01", "2026-12-20"
		}, models.SubscriptionEnded, "2024-07-01", "",
			[]string{"started 2024-07-01 0→65000", "ended 2026-12-08 65000→0"}, nil,
			map[string]string{"customer": "Bluebird Bakery", "name": "Website & online ordering", "last": "2026-12-20"}},
		{"a pause over", "sub-summit-site", func(s *importfile.Subscription) { s.PausedUntil = "2026-12-01" },
			models.SubscriptionActive, "2023-02-01", "2027-01-01", []string{
				"started 2023-02-01 0→12000", "paused 2026-10-20 12000→0 to 2026-12-01", "resumed 2026-12-01 0→12000",
			}, map[string]string{"customer": "Summit Peak HOA", "from": "2026-12-01", "to": "2027-01-01"}, nil},
		{"a pause over before its next run", "sub-summit-site", func(s *importfile.Subscription) {
			s.NextRunOn, s.PausedUntil = "2027-01-01", "2026-12-01"
		}, models.SubscriptionActive, "2023-02-01", "2027-01-01", []string{
			"started 2023-02-01 0→12000", "paused 2026-10-20 12000→0 to 2026-12-01", "resumed 2026-12-01 0→12000",
		}, nil, nil},
		{"a pause over on the day of the import", "sub-summit-site", func(s *importfile.Subscription) {
			s.PausedUntil = "2026-12-08"
		}, models.SubscriptionActive, "2023-02-01", "2027-01-01", []string{
			"started 2023-02-01 0→12000", "paused 2026-10-20 12000→0 to 2026-12-08", "resumed 2026-12-08 0→12000",
		}, nil, nil},
		{"a pause over past its end", "sub-summit-site", func(s *importfile.Subscription) {
			s.PausedUntil, s.EndsOn = "2026-12-01", "2026-11-30"
		}, models.SubscriptionEnded, "2023-02-01", "", []string{
			"started 2023-02-01 0→12000", "paused 2026-10-20 12000→0 to 2026-12-01", "ended 2026-12-01 0→0",
		}, nil, map[string]string{"customer": "Summit Peak HOA", "name": "Community website", "last": "2026-11-30"}},
		{"a cancellation whose last day passed", "sub-harbor-it", func(s *importfile.Subscription) {
			s.NextRunOn, s.CancelledAt, s.CancelledBy, s.CancelEndsOn =
				"", "2026-11-10T09:00:00-05:00", "Lena Fields", "2026-11-30"
		}, models.SubscriptionEnded, "2023-05-01", "", []string{
			"started 2023-05-01 0→95000", "cancelled 2026-11-10 95000→95000 to 2026-11-30", "ended 2026-12-01 95000→0",
		}, nil, map[string]string{
			"customer": "Harbor & Pine Dental", "name": "Managed IT & website care", "last": "2026-11-30",
		}},
		{"a cancellation to the day of the import", "sub-harbor-it", func(s *importfile.Subscription) {
			s.NextRunOn, s.CancelledAt, s.CancelledBy, s.CancelEndsOn =
				"", "2026-11-10T09:00:00-05:00", "Lena Fields", "2026-12-08"
		}, models.SubscriptionActive, "2023-05-01", "", []string{
			"started 2023-05-01 0→95000", "cancelled 2026-11-10 95000→95000 to 2026-12-08",
		}, nil, nil},
		{"an ended one that never billed", "sub-highline-it", func(s *importfile.Subscription) {
			s.StartsOn, s.Runs, s.CancelledAt, s.CancelledBy, s.CancelReason, s.CancelEndsOn =
				"2026-08-01", 0, "", "", "", ""
		}, models.SubscriptionEnded, "2026-08-01", "", []string{}, nil, nil},
		{"an ended one that ran", "sub-highline-it", func(s *importfile.Subscription) {
			s.CancelledAt, s.CancelledBy, s.CancelReason, s.CancelEndsOn = "", "", "", ""
		}, models.SubscriptionEnded, "2024-04-01", "", []string{
			"started 2024-04-01 0→65000", "ended 2026-08-01 65000→0",
		}, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			f := sample(t)
			// Bluebird Bakery's run, which moves in the sample, moves no more;
			// and the invoices of the subscription's runs come as made by hand,
			// as what is looked at is the subscription's own days.
			subOf(t, f, "sub-bluebird-web").NextRunOn = "2027-01-01"
			tc.change(subOf(t, f, tc.id))
			unran(f, tc.id)
			w := l.workOut(t, fileOf(t, f), Choices{}, func(tx *gorm.DB, w *work) {
				s := subsOf(t, tx, w)[tc.id]
				if s.Status != tc.status || s.StartsOn != tc.starts || orNil(s.NextRunOn) != tc.next ||
					s.PausedUntil != nil && tc.status != models.SubscriptionPaused {
					t.Errorf("%+v", s)
				}
				if got := historyOf(t, tx, s); !slices.Equal(got, tc.history) {
					t.Errorf("history: %q, want %q", got, tc.history)
				}
			})
			if got := said(w); got != "" {
				t.Fatalf("problems:\n%s", got)
			}
			moved := warning(w, WarnSubscriptions)
			switch {
			case tc.moved == nil && (len(moved.Examples) > 0 || moved.Values["moved"] != "0"):
				t.Errorf("moved: %+v", moved)
			case tc.moved != nil && (!reflect.DeepEqual(moved.Examples, []map[string]string{tc.moved}) ||
				moved.Values["moved"] != "1"):
				t.Errorf("moved: %+v, want %v", moved, tc.moved)
			}
			ended := warning(w, WarnSubscriptionsEnded)
			switch {
			case tc.ended == nil && ended != nil:
				t.Errorf("ended: %+v", ended)
			case tc.ended != nil && (ended == nil || ended.Count != 1 ||
				!reflect.DeepEqual(ended.Examples, []map[string]string{tc.ended})):
				t.Errorf("ended: %+v, want %v", ended, tc.ended)
			}
		})
	}
}

// The dry run counts the subscriptions by how often they run, and lists
// ten of the runs that moved, with how many more did.
func TestSubscriptionsOnEverySchedule(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	bluebird := *subOf(t, f, "sub-bluebird-web")
	for i, every := range []struct {
		count int
		unit  string
		on    int
	}{
		{3, models.EveryMonths, 1}, {12, models.EveryMonths, 1}, {1, models.EveryWeeks, 0},
		{2, models.EveryWeeks, 0}, {1, models.EveryDays, 0}, {2, models.EveryMonths, 1},
		{1, models.EveryMonths, 1}, {1, models.EveryMonths, 1}, {1, models.EveryMonths, 1},
		{1, models.EveryMonths, 1}, {1, models.EveryMonths, 1},
	} {
		s := bluebird
		s.ID, s.EveryCount, s.EveryUnit, s.OnDay = fmt.Sprintf("sub-bluebird-%d", i+1), every.count, every.unit,
			every.on
		f.Subscriptions = append(f.Subscriptions, s)
	}
	retotal(t, f)
	w := l.workOut(t, fileOf(t, f), Choices{}, nil)
	x := warning(w, WarnSubscriptions)
	if x == nil || x.Count != 20 || !maps.Equal(x.Values, map[string]string{
		"monthly": "13", "quarterly": "1", "yearly": "2", "weekly": "1", "other": "3", "moved": "12",
	}) || len(x.Examples) != 10 || x.More != 2 {
		t.Errorf("subscriptions: %+v", x)
	}
}

// Each kind a subscription names may be left out: it comes without the
// products and the quotes its lines name, which the dry run counts; and
// left out, nothing names it.
func TestSubscriptionsLeftOut(t *testing.T) {
	for _, tc := range []struct {
		leave, link string
	}{
		{"products", "subscription_products"},
		{"quotes", "subscription_quotes"},
		{"subscriptions", ""},
	} {
		t.Run(tc.leave, func(t *testing.T) {
			l := newLab(t)
			w := l.workOut(t, Sample(), Choices{Leave: []string{tc.leave}}, func(tx *gorm.DB, w *work) {
				var products, quoted, subs, named int64
				for _, c := range []struct {
					model any
					where string
					n     *int64
				}{
					{&models.SubscriptionLine{}, "product_id IS NOT NULL", &products},
					{&models.SubscriptionLine{}, "quote_id IS NOT NULL", &quoted},
					{&models.Subscription{}, "quote_id IS NOT NULL", &subs},
					{&models.Quote{}, "subscription_id IS NOT NULL", &named},
				} {
					if err := tx.Model(c.model).Where(c.where).Count(c.n).Error; err != nil {
						t.Fatal(err)
					}
				}
				want := map[string][4]int64{"products": {0, 2, 1, 1}, "quotes": {1, 0, 0, 0}, "subscriptions": {}}
				if got := [4]int64{products, quoted, subs, named}; got != want[tc.leave] {
					t.Errorf("lines naming a product and a quote, subscriptions naming a quote, quotes naming one: "+
						"%v, want %v", got, want[tc.leave])
				}
			})
			if tc.link != "" && unlinked(w, tc.link) != 1 {
				t.Errorf("unlinked: %+v", w.warnings)
			}
		})
	}
}

func TestWritingSubscriptionsFails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fault testsupport.Fault
	}{
		{"a subscription", testsupport.Fault{Op: testsupport.Create, Table: "subscriptions"}},
		{"the lines", testsupport.Fault{Op: testsupport.Create, Table: "subscription_lines"}},
		{"the history", testsupport.Fault{Op: testsupport.Create, Table: "subscription_changes"}},
		{"reading the lines back", testsupport.Fault{Op: testsupport.Query, Table: "subscription_lines"}},
		{"reading the history back", testsupport.Fault{Op: testsupport.Query, Table: "subscription_changes"}},
		// After the four quotes sent have what they were sent as kept.
		{"naming it on its quote", testsupport.Fault{Op: testsupport.Update, Table: "quotes", After: 4}},
		{"adding them up", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			testsupport.Fail(t, l.db, tc.fault)
			if _, err := l.tryWorkOut(Sample(), Choices{}, nil); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("err = %v, want the injected failure", err)
			}
		})
	}
}
