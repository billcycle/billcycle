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
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/subscriptions"
)

// upcoming is Home's next n days of runs as a test reads them: the day, how
// many invoices, what they come to in each currency, and how many autopay
// charges.
func (w *world) upcoming(t *testing.T, n int) []string {
	t.Helper()
	days, err := w.svc.Upcoming(t.Context(), n)
	if err != nil {
		t.Fatalf("read the days to come: %v", err)
	}
	if days == nil {
		t.Fatal("the days to come are nil, not none")
	}
	out := []string{}
	for _, d := range days {
		sums := []string{}
		for _, s := range d.Amounts {
			sums = append(sums, fmt.Sprintf("%s %d", s.Currency, s.Amount))
		}
		out = append(out, fmt.Sprintf("%s: %d, %s, %d charged", d.On, d.Count, strings.Join(sums, " + "), d.Charged))
	}
	return out
}

// autopayOn and autopayPaused are a customer's autopay as the payments
// service would have left it, on or waiting for another method.
func autopayOn(c *models.Customer)     { c.Autopay = models.AutopayOn }
func autopayPaused(c *models.Customer) { c.Autopay = models.AutopayPaused }

// inEuros bills a customer in euros.
func inEuros(c *models.Customer) { c.Currency = "EUR" }

// typed has a subscription's lines typed rather than filled in from the
// price list, whose prices are in dollars.
func typed(in *subscriptions.Input) { in.Lines[0].Product = "" }

// Home's next runs are the next days any subscription runs on, each with
// every run on it: a scheduled one's first, an active one's, a paused one's
// from the day it runs again, a draft's, and today's that the worker has yet
// to make; at what each bills before tax, the business's currency first; and
// how many autopay charges as things stand: not a draft's, nor one whose
// customer's autopay waits for another method. A run that waits for an
// archived customer or one that pays in another currency now, a paused one
// with no day to run again from, and one ended are none of them.
func TestUpcomingAreTheNextDaysSubscriptionsRunOn(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	harbor := w.subscribeFor(t, w.customer(t, "Harbor & Pine Dental", autopayOn), from("2026-12-15"))
	w.set(t, harbor, "charge_itself", true)
	w.subscribe(t, "Juniper Ridge Veterinary", from("2026-12-15"))
	w.subscribe(t, "Copperline Logistics", every(1, models.EveryWeeks), from(today))
	drafts := w.subscribeFor(t, w.customer(t, "Driftwood Marine Supply", autopayOn), from("2026-12-10"),
		func(in *subscriptions.Input) { in.SendItself = false })
	w.set(t, drafts, "charge_itself", true)
	waiting := w.subscribeFor(t, w.customer(t, "Beacon Hill Tutoring", autopayPaused), from("2026-12-10"))
	w.set(t, waiting, "charge_itself", true)
	w.subscribeFor(t, w.customer(t, "Atelier Lumen", inEuros), from("2026-12-15"), typed)
	paused := w.subscribe(t, "Larkspur Design Studio", every(1, models.EveryWeeks), from(today))
	w.set(t, paused, "status", models.SubscriptionPaused)
	w.set(t, paused, "paused_until", "2026-12-16")
	held := w.subscribe(t, "Maple Street Yoga", from("2026-12-10"))
	w.set(t, held, "status", models.SubscriptionPaused)
	late := w.subscribe(t, "Osprey Charters", from(today))
	w.set(t, late, "status", models.SubscriptionActive)
	w.set(t, late, "next_run_on", "2026-12-01")
	fox := w.subscribe(t, "Fox Hollow Farm", from("2026-12-10"))
	florist := w.subscribe(t, "Wildflower Florist", from("2026-12-10"))
	ended := w.subscribe(t, "Atlas Fabrication", from("2026-12-10"))
	w.set(t, ended, "status", models.SubscriptionEnded)
	if err := w.db.Model(&models.Customer{}).Where("id = ?", fox.CustomerID).Update("archived_at", now).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&models.Customer{}).Where("id = ?", florist.CustomerID).Update("currency", "EUR").Error; err != nil {
		t.Fatal(err)
	}

	// Osprey's run of December 1 goes with today's; Larkspur's of the 15th
	// falls in its pause.
	want := []string{
		"2026-12-08: 2, USD 190000, 0 charged",
		"2026-12-10: 2, USD 190000, 0 charged",
		"2026-12-15: 4, USD 285000 + EUR 95000, 1 charged",
		"2026-12-22: 2, USD 190000, 0 charged",
	}
	if got := w.upcoming(t, 4); !slices.Equal(got, want) {
		t.Fatalf("the days to come:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := w.upcoming(t, 2); !slices.Equal(got, want[:2]) {
		t.Fatalf("the next two days: %v", got)
	}
}

// A subscription that runs every day, caught up from a month gone by, puts
// every run it has yet to make with today's, and runs on each day after.
// One that ends after so many invoices runs on no more days than it has
// left; and with nothing to run there are no days.
func TestUpcomingLooksPastTheRunsToCatchUp(t *testing.T) {
	tests := []struct {
		name string
		make func(t *testing.T, w *world)
		want []string
	}{
		{"caught up", func(t *testing.T, w *world) {
			sub := w.subscribe(t, "Harbor & Pine Dental", every(1, models.EveryDays), from(today))
			w.set(t, sub, "status", models.SubscriptionActive)
			w.set(t, sub, "next_run_on", "2026-11-01")
		}, []string{
			"2026-12-08: 38, USD 3610000, 0 charged", "2026-12-09: 1, USD 95000, 0 charged",
			"2026-12-10: 1, USD 95000, 0 charged", "2026-12-11: 1, USD 95000, 0 charged",
		}},
		{"ending", func(t *testing.T, w *world) {
			w.subscribe(t, "Harbor & Pine Dental", every(1, models.EveryWeeks), from(today),
				func(in *subscriptions.Input) { in.Ends, in.EndsAfterRuns = subscriptions.EndsAfter, 2 })
		}, []string{"2026-12-08: 1, USD 95000, 0 charged", "2026-12-15: 1, USD 95000, 0 charged"}},
		{"nothing", func(*testing.T, *world) {}, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.product(t, "web-care", "Website care", 90000)
			tt.make(t, w)
			if got := w.upcoming(t, 4); !slices.Equal(got, tt.want) {
				t.Fatalf("the days to come:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

// Home lists the subscriptions their customers cancelled that are yet to
// end, the soonest to end first, each with its customer and the newest
// invoice it leaves to pay, named by the day of the run that made it, of two
// the later; none for one whose every invoice is paid. One ended, and one
// not cancelled, are not among them.
func TestEndingsAreTheCancelledYetToEnd(t *testing.T) {
	w := newWorld(t)
	if endings, err := w.svc.Endings(t.Context()); err != nil || endings == nil || len(endings) != 0 {
		t.Fatalf("with none cancelled: %v, %v", endings, err)
	}
	harbor, _ := w.cancelled(t)
	florist := w.subscribe(t, "Wildflower Florist", every(1, models.EveryWeeks), from(today))
	juniper := w.subscribe(t, "Juniper Ridge Veterinary", from(today))
	w.subscribe(t, "Copperline Logistics", from(today))
	gone := w.subscribe(t, "Atlas Fabrication", from(today))
	w.runDue(t, today)
	w.paid(t, w.invoicesOf(t, florist.ID)[0], "PAY-2026-0001")
	florist, _ = w.cancelledFrom(t, w.sub(t, florist.ID), w.customerOf(t, florist))
	// Juniper's January invoice is made early, and both are still to pay.
	if err := w.svc.RunNow(t.Context(), sam, juniper.ID); err != nil {
		t.Fatal(err)
	}
	w.cancelledFrom(t, w.sub(t, juniper.ID), w.customerOf(t, juniper))
	gone, _ = w.cancelledFrom(t, w.sub(t, gone.ID), w.customerOf(t, gone))
	w.set(t, gone, "status", models.SubscriptionEnded)

	endings, err := w.svc.Endings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, e := range endings {
		owed := "nothing owed"
		if e.Owed != nil {
			owed = fmt.Sprintf("%s %d of the run of %s", e.Owed.Number, e.Owed.Payable, e.Owed.RunOn)
		}
		got = append(got, fmt.Sprintf("%s: %s ends %s, %s", e.Customer.Name, e.Subscription.Name,
			day(e.Subscription.CancelEndsOn), owed))
	}
	want := []string{
		"Wildflower Florist: Managed IT & website care ends 2026-12-14, nothing owed",
		"Harbor & Pine Dental: Managed IT & website care ends 2026-12-31, INV-2026-0001 95000 of the run of 2026-12-08",
		"Juniper Ridge Veterinary: Managed IT & website care ends 2027-02-07, INV-2026-0006 95000 of the run of 2027-01-08",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("the endings:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if endings[1].Subscription.ID != harbor.ID || endings[0].Subscription.ID != florist.ID {
		t.Errorf("the endings are of %d and %d", endings[0].Subscription.ID, endings[1].Subscription.ID)
	}
}
