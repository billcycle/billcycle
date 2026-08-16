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

package subscriptions_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/testsupport"
)

// history is the subscription with id's history as a test compares it, a
// change a line, oldest first: the day, the kind, what it added before and
// after, in which currency, and a cancellation's or a pause's last day.
func (w *world) history(t *testing.T, id uint64) []string {
	t.Helper()
	var rows []models.SubscriptionChange
	if err := w.db.Where("subscription_id = ?", id).Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, r := range rows {
		line := fmt.Sprintf("%s %s %d>%d %s", r.HappenedOn, r.Kind, r.MonthlyBefore, r.MonthlyAfter, r.Currency)
		if r.EndsOn != nil {
			line += " to " + *r.EndsOn
		}
		if r.SubscriptionID != id {
			line += " of another"
		}
		out = append(out, line)
	}
	return out
}

// changesCount is how many changes the history keeps, of every
// subscription.
func (w *world) changesCount(t *testing.T) int64 {
	t.Helper()
	var n int64
	if err := w.db.Model(&models.SubscriptionChange{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// A subscription's history keeps each change to what it adds to monthly
// recurring, on the day it happened where the business is, in its own
// transaction: its start, on the day of its first run; a new amount while it
// runs; a pause, until its day, and its end, by hand or by itself; a
// cancellation, running to its last day, which keeping it takes back; and
// its end the morning after that day. A change while it adds nothing, of
// words alone or while it is paused, is none.
func TestEachChangeIsKeptInTheHistory(t *testing.T) {
	w := newWorld(t)
	w.staffToTell(t)
	one := w.due(t)
	id := one.Subscription.ID
	c := &one.Customer
	dearer := care(c)
	dearer.StartsOn, dearer.Lines[1].UnitPrice = today, 30000
	started := "2026-12-08 started 0>95000 USD"
	dearest := "2026-12-08 changed 95000>114000 USD"
	paused := "2026-12-09 paused 114000>0 USD to 2027-02-15"
	resumed := "2026-12-12 resumed 0>95000 USD"
	again := "2026-12-12 paused 95000>0 USD to 2027-01-05"
	over := "2027-01-05 resumed 0>95000 USD"
	steps := []struct {
		name string
		do   func(ctx context.Context) error
		want []string
	}{
		{"made, adding nothing until it starts", func(context.Context) error { return nil }, nil},
		{"its first run starts it", func(ctx context.Context) error {
			_, err := w.svc.RunDue(ctx, today)
			return err
		}, []string{started}},
		{"a new amount", func(ctx context.Context) error {
			_, err := w.svc.Change(ctx, sam, id, dearer)
			return err
		}, []string{started, dearest}},
		{"new words alone", func(ctx context.Context) error {
			in := dearer
			in.Name = "Website care"
			_, err := w.svc.Change(ctx, sam, id, in)
			return err
		}, []string{started, dearest}},
		// Ten in the evening of December 9 where the business is, which is
		// December 10 in UTC.
		{"paused late in the evening", func(ctx context.Context) error {
			w.clock = time.Date(2026, 12, 10, 3, 0, 0, 0, time.UTC)
			return w.svc.Pause(ctx, sam, id, "2027-02-15")
		}, []string{started, dearest, paused}},
		{"its amount put back while paused", func(ctx context.Context) error {
			in := care(c)
			in.StartsOn = today
			_, err := w.svc.Change(ctx, sam, id, in)
			return err
		}, []string{started, dearest, paused}},
		{"resumed by hand", func(ctx context.Context) error {
			w.on("2026-12-12")
			return w.svc.Resume(ctx, sam, id)
		}, []string{started, dearest, paused, resumed}},
		{"paused again", func(ctx context.Context) error {
			return w.svc.Pause(ctx, sam, id, "2027-01-05")
		}, []string{started, dearest, paused, resumed, again}},
		{"its pause over by itself", func(ctx context.Context) error {
			w.on("2027-01-05")
			_, err := w.svc.RunDue(ctx, "2027-01-05")
			return err
		}, []string{started, dearest, paused, resumed, again, over}},
		{"cancelled by its customer", func(ctx context.Context) error {
			return w.svc.Cancel(ctx, audit.Contact(*c), *c, id, "")
		}, []string{started, dearest, paused, resumed, again, over, "2027-01-05 cancelled 95000>95000 USD to 2027-01-31"}},
		{"kept, which takes the cancellation back", func(ctx context.Context) error {
			return w.svc.Keep(ctx, audit.Contact(*c), *c, id)
		}, []string{started, dearest, paused, resumed, again, over}},
		{"cancelled again", func(ctx context.Context) error {
			w.on("2027-01-06")
			return w.svc.Cancel(ctx, audit.Contact(*c), *c, id, "")
		}, []string{started, dearest, paused, resumed, again, over, "2027-01-06 cancelled 95000>95000 USD to 2027-01-31"}},
		{"its last day over, the morning after", func(ctx context.Context) error {
			w.on("2027-02-01")
			_, err := w.svc.RunDue(ctx, "2027-02-01")
			return err
		}, []string{
			started, dearest, paused, resumed, again, over, "2027-01-06 cancelled 95000>95000 USD to 2027-01-31",
			"2027-02-01 ended 95000>0 USD",
		}},
	}
	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			if err := step.do(t.Context()); err != nil {
				t.Fatal(err)
			}
			if got := w.history(t, id); !slices.Equal(got, step.want) {
				t.Fatalf("history:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(step.want, "\n"))
			}
		})
	}
}

// A subscription's end is kept with what it added until then: all of it,
// running, and nothing, paused, whether its last run ended it, staff did, a
// change, or the end of its pause; its start too when its first run was its
// last. One that ended before it started added nothing, and keeps no
// history.
func TestEachEndIsKeptInTheHistory(t *testing.T) {
	endsOn := func(d string) func(*subscriptions.Input) {
		return func(in *subscriptions.Input) { in.Ends, in.EndsOnDay = subscriptions.EndsOn, d }
	}
	pause := func(until string) func(t *testing.T, w *world, id uint64) {
		return func(t *testing.T, w *world, id uint64) {
			if err := w.svc.Pause(t.Context(), sam, id, until); err != nil {
				t.Fatal(err)
			}
		}
	}
	// change saves care for the subscription's customer, ending today, with
	// each edit.
	change := func(edits ...func(*subscriptions.Input)) func(t *testing.T, w *world, id uint64) error {
		return func(t *testing.T, w *world, id uint64) error {
			in := care(&models.Customer{Slug: "harbor-and-pine-dental"})
			in.StartsOn, in.Ends, in.EndsOnDay = today, subscriptions.EndsOn, today
			for _, edit := range edits {
				edit(&in)
			}
			_, err := w.svc.Change(t.Context(), sam, id, in)
			return err
		}
	}
	endNow := func(t *testing.T, w *world, id uint64) error {
		return w.svc.End(t.Context(), sam, id, subscriptions.EndNow, "", false)
	}
	tests := []struct {
		name   string
		start  bool
		edits  []func(*subscriptions.Input)
		before func(t *testing.T, w *world, id uint64)
		end    func(t *testing.T, w *world, id uint64) error
		want   []string
	}{
		{"by its first run, its last", false, []func(*subscriptions.Input){func(in *subscriptions.Input) {
			in.Ends, in.EndsAfterRuns = subscriptions.EndsAfter, 1
		}}, nil, func(t *testing.T, w *world, _ uint64) error {
			_, err := w.svc.RunDue(t.Context(), today)
			return err
		}, []string{"2026-12-08 started 0>95000 USD", "2026-12-08 ended 95000>0 USD"}},
		{"by staff, running", true, nil, nil, endNow,
			[]string{"2026-12-08 started 0>95000 USD", "2026-12-08 ended 95000>0 USD"}},
		{"by staff, paused", true, nil, pause("2027-02-15"), endNow, []string{
			"2026-12-08 started 0>95000 USD", "2026-12-08 paused 95000>0 USD to 2027-02-15",
			"2026-12-08 ended 0>0 USD",
		}},
		{"by staff, before it started", false, nil, nil, endNow, nil},
		{"by a change, running, with a new amount", true, nil, nil,
			change(func(in *subscriptions.Input) { in.Lines[1].UnitPrice = 30000 }), []string{
				"2026-12-08 started 0>95000 USD", "2026-12-08 changed 95000>114000 USD", "2026-12-08 ended 114000>0 USD",
			}},
		{"by a change, paused", true, nil, pause("2027-02-15"), change(), []string{
			"2026-12-08 started 0>95000 USD", "2026-12-08 paused 95000>0 USD to 2027-02-15",
			"2026-12-08 ended 0>0 USD",
		}},
		{"by the end of its pause", true, []func(*subscriptions.Input){endsOn("2027-02-15")}, pause("2027-02-01"),
			func(t *testing.T, w *world, id uint64) error {
				w.on("2027-02-10")
				return w.svc.Resume(t.Context(), sam, id)
			}, []string{
				"2026-12-08 started 0>95000 USD", "2026-12-08 paused 95000>0 USD to 2027-02-01",
				"2027-02-10 ended 0>0 USD",
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			one := w.due(t, tt.edits...)
			id := one.Subscription.ID
			if tt.start {
				w.runDue(t, today)
			}
			if tt.before != nil {
				tt.before(t, w, id)
			}
			if err := tt.end(t, w, id); err != nil {
				t.Fatal(err)
			}
			if sub := w.sub(t, id); sub.Status != models.SubscriptionEnded {
				t.Fatalf("it is %s, want ended", sub.Status)
			}
			if got := w.history(t, id); !slices.Equal(got, tt.want) {
				t.Errorf("history:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

// A running subscription whose customer pays in another currency now, saved
// in it, takes what it adds from the old currency's monthly recurring and
// adds it to the new's; a new price, or a quote's lines joining it, is a new
// amount; and one that adds nothing yet, changed, keeps no history.
func TestAChangeWhileItRunsIsKept(t *testing.T) {
	t.Run("in another currency", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t)
		if err := w.db.Model(&models.Customer{}).Where("id = ?", sub.CustomerID).Update("currency", "CAD").Error; err != nil {
			t.Fatal(err)
		}
		in := care(&models.Customer{Slug: "harbor-and-pine-dental"})
		in.StartsOn = today
		typed(&in)
		if _, err := w.svc.Change(t.Context(), sam, sub.ID, in); err != nil {
			t.Fatal(err)
		}
		want := []string{
			"2026-12-08 started 0>95000 USD", "2026-12-08 changed 95000>0 USD", "2026-12-08 changed 0>95000 CAD",
		}
		if got := w.history(t, sub.ID); !slices.Equal(got, want) {
			t.Errorf("history:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})
	t.Run("a new price", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t)
		if err := w.priceCare(t, 100000, w.svc.Repricer(sam)); err != nil {
			t.Fatal(err)
		}
		want := []string{"2026-12-08 started 0>95000 USD", "2026-12-08 changed 95000>104500 USD"}
		if got := w.history(t, sub.ID); !slices.Equal(got, want) {
			t.Errorf("history:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})
	t.Run("a quote's lines joining it", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t)
		c := w.customerOf(t, sub)
		q := w.quote(t, &c, "QUO-2026-0090")
		if err := w.db.Transaction(func(tx *gorm.DB) error {
			_, err := w.svc.Grow(t.Context(), tx, sam, sub.ID, c, q, monthlyLines(), nil)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		want := []string{"2026-12-08 started 0>95000 USD", "2026-12-08 changed 95000>134000 USD"}
		if got := w.history(t, sub.ID); !slices.Equal(got, want) {
			t.Errorf("history:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})
	t.Run("before it started", func(t *testing.T) {
		w := newWorld(t)
		w.product(t, "web-care", "Website care", 90000)
		c := w.customer(t, "Harbor & Pine Dental")
		sub := w.make(t, care(c)).Subscription
		in := care(c)
		in.Lines[1].UnitPrice = 30000
		if _, err := w.svc.Change(t.Context(), sam, sub.ID, in); err != nil {
			t.Fatal(err)
		}
		if err := w.priceCare(t, 100000, w.svc.Repricer(sam)); err != nil {
			t.Fatal(err)
		}
		if got := w.history(t, sub.ID); len(got) != 0 {
			t.Errorf("history %v, want none", got)
		}
	})
}

// monthlyLines are what a quote bills every month, as its approval adds
// them to a subscription: $390.00 for a second office.
func monthlyLines() []models.QuoteLine {
	return []models.QuoteLine{{
		LineNo: 1, Kind: models.LineItem, Description: "Second office", Quantity: 1000, UnitPrice: 39000, Amount: 39000,
		Monthly: true,
	}}
}

// What the history adds up to, in each currency, is monthly recurring as
// the subscriptions say it is now.
func TestTheHistoryAddsUpToMonthlyRecurring(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	made := func(name string, edits ...func(*models.Customer)) models.Subscription {
		in := care(w.customer(t, name, edits...))
		in.StartsOn = today
		return w.make(t, in).Subscription
	}
	running := made("Harbor & Pine Dental")
	paused := made("Kestrel Law")
	ended := made("Moss Bakery")
	cancelled := made("Quiet Quarry")
	in := care(w.customer(t, "Alpine Hosting GmbH", inEuros))
	in.StartsOn = today
	typed(&in)
	euros := w.make(t, in).Subscription
	made("Gone Gallery")
	w.runDue(t, today)
	steps := []error{
		w.svc.Pause(t.Context(), sam, paused.ID, "2027-02-15"),
		w.svc.End(t.Context(), sam, ended.ID, subscriptions.EndNow, "", false),
		w.svc.Cancel(t.Context(), audit.Contact(w.customerOf(t, cancelled)), w.customerOf(t, cancelled), cancelled.ID, ""),
		w.svc.RunNow(t.Context(), sam, running.ID),
		w.svc.RunNow(t.Context(), sam, euros.ID),
	}
	if err := errors.Join(steps...); err != nil {
		t.Fatal(err)
	}
	var sums []struct {
		Currency string
		Amount   int64
	}
	if err := w.db.Model(&models.SubscriptionChange{}).
		Select("currency, SUM(monthly_after - monthly_before) AS amount").Group("currency").Order("currency").
		Scan(&sums).Error; err != nil {
		t.Fatal(err)
	}
	f, err := w.svc.Figures(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got := fmt.Sprint(sums)
	if want := fmt.Sprintf("[{EUR %d} {USD %d}]", f.Others[0].Amount, f.Monthly); got != want || f.Monthly != 3*95000 {
		t.Errorf("the history adds up to %s, want %s", got, want)
	}
}

// Each statement the history sends, failed in turn, is an error that says
// so, and leaves everything as it was: a change and its history are written
// together or not at all.
func TestAChangeWhoseHistoryFailsChangesNothing(t *testing.T) {
	failing := testsupport.Fault{Op: testsupport.Create, Table: "subscription_changes"}
	tests := []struct {
		name  string
		setup func(t *testing.T, w *world, sub models.Subscription)
		do    func(t *testing.T, w *world, sub models.Subscription) error
	}{
		{"a quote's lines joining it", nil, func(t *testing.T, w *world, sub models.Subscription) error {
			c := w.customerOf(t, sub)
			q := w.quote(t, &c, "QUO-2026-0090")
			return w.db.Transaction(func(tx *gorm.DB) error {
				_, err := w.svc.Grow(t.Context(), tx, sam, sub.ID, c, q, monthlyLines(), nil)
				return err
			})
		}},
		{"a currency taken from", nil, func(t *testing.T, w *world, sub models.Subscription) error {
			if err := w.db.Model(&models.Customer{}).Where("id = ?", sub.CustomerID).
				Update("currency", "CAD").Error; err != nil {
				t.Fatal(err)
			}
			in := care(&models.Customer{Slug: "harbor-and-pine-dental"})
			in.StartsOn = today
			typed(&in)
			_, err := w.svc.Change(t.Context(), sam, sub.ID, in)
			return err
		}},
		{"an end by a change", nil, func(t *testing.T, w *world, sub models.Subscription) error {
			in := care(&models.Customer{Slug: "harbor-and-pine-dental"})
			in.StartsOn, in.Ends, in.EndsOnDay = today, subscriptions.EndsOn, today
			_, err := w.svc.Change(t.Context(), sam, sub.ID, in)
			return err
		}},
		{"an end by the end of its pause", func(t *testing.T, w *world, sub models.Subscription) {
			if err := w.svc.Pause(t.Context(), sam, sub.ID, "2027-02-15"); err != nil {
				t.Fatal(err)
			}
			w.set(t, sub, "ends_on", "2027-02-20")
			w.on("2027-02-21")
		}, func(t *testing.T, w *world, sub models.Subscription) error {
			return w.svc.Resume(t.Context(), sam, sub.ID)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			sub := w.active(t)
			if tt.setup != nil {
				tt.setup(t, w, sub)
			}
			before := w.made(t)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, failing)
				err := tt.do(t, w, sub)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "the subscription's history") {
					t.Fatalf("got %v, want the failure, saying so", err)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.made(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}
