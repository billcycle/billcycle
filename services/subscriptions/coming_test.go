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
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/testsupport"
)

// within is how far ahead Emails' Coming up looks.
const within = 14 * 24 * time.Hour

// runHour is six in the morning where the business is, on the day d, as the
// tests' clock reads it.
func runHour(d string) time.Time {
	at, _ := time.Parse(time.DateOnly, d)
	return at.Add(11 * time.Hour)
}

// subscribe makes care for a new customer of the name given, as each edit
// changes it, the price list already holding its product.
func (w *world) subscribe(t *testing.T, name string, edits ...func(*subscriptions.Input)) models.Subscription {
	t.Helper()
	return w.subscribeFor(t, w.customer(t, name), edits...)
}

// subscribeFor makes care for c, as each edit changes it.
func (w *world) subscribeFor(t *testing.T, c *models.Customer, edits ...func(*subscriptions.Input)) models.Subscription {
	t.Helper()
	in := care(c)
	for _, edit := range edits {
		edit(&in)
	}
	return w.make(t, in).Subscription
}

// twoAddresses sends a customer's invoices to two addresses.
func twoAddresses(c *models.Customer) {
	c.SendTo = []string{"office@harborpine.example", "dana@harborpine.example"}
}

// from starts a subscription on the day d, as each schedule that takes a
// day of the month runs that day.
func from(d string) func(*subscriptions.Input) {
	return func(in *subscriptions.Input) {
		in.StartsOn = d
		if in.EveryUnit == models.EveryMonths || in.EveryUnit == models.EveryYears {
			on, _ := time.Parse(time.DateOnly, d)
			in.OnDay = on.Day()
		}
	}
}

// every runs a subscription every n units, on no day of the month.
func every(n int, unit string) func(*subscriptions.Input) {
	return func(in *subscriptions.Input) { in.EveryCount, in.EveryUnit, in.OnDay = n, unit, 0 }
}

// comingDays is Coming up's days as a test reads them: when each goes, the
// customer, day and total of each run, and how many emails go.
func comingDays(cs []subscriptions.Coming) []string {
	out := []string{}
	for _, c := range cs {
		runs := []string{}
		for _, r := range c.Runs {
			runs = append(runs, fmt.Sprintf("%s %s %d", r.Customer.Name, r.On, r.Invoice.Total))
		}
		out = append(out, fmt.Sprintf("%s: %s; %d emails", c.At.UTC().Format(time.RFC3339), strings.Join(runs, ", "),
			c.Emails))
	}
	return out
}

func (w *world) coming(t *testing.T) []subscriptions.Coming {
	t.Helper()
	cs, err := w.svc.Coming(t.Context(), within)
	if err != nil {
		t.Fatalf("list the runs coming: %v", err)
	}
	return cs
}

// Coming up lists the runs that will email their invoices in the next 14
// days, a row for each day at the run hour, each with what its invoice
// comes to and how many addresses it goes to: a scheduled subscription's
// first, an active one's, today's that the worker has yet to make (at the
// run hour gone by) and a paused one's from the day it runs again; but not a
// run kept as a draft, one that waits for an archived customer or one that
// pays in another currency now, one after the end, or one ended.
func TestComingUpListsTheRunsThatEmail(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	w.subscribeFor(t, w.customer(t, "Harbor & Pine Dental", twoAddresses), from("2026-12-15"))
	w.subscribe(t, "Juniper Ridge Veterinary", from("2026-12-15"))
	w.subscribe(t, "Copperline Logistics", every(1, models.EveryWeeks), from(today))
	w.subscribe(t, "Driftwood Marine Supply", from("2026-12-10"), func(in *subscriptions.Input) {
		in.SendItself = false
	})
	fox := w.subscribe(t, "Fox Hollow Farm", from("2026-12-12"))
	florist := w.subscribe(t, "Wildflower Florist", from("2026-12-12"))
	w.subscribe(t, "Beacon Hill Tutoring", from("2026-12-23"))
	paused := w.subscribe(t, "Larkspur Design Studio", every(1, models.EveryWeeks), from(today))
	ended := w.subscribe(t, "Atlas Fabrication", from("2026-12-11"))
	w.subscribe(t, "Sundial Solar", every(1, models.EveryWeeks), from("2026-12-10"), func(in *subscriptions.Input) {
		in.Ends, in.EndsAfterRuns = subscriptions.EndsAfter, 1
	})
	// Harbor's invoices go to two addresses; Fox Hollow was archived since,
	// and the florist pays in euros now.
	if err := w.db.Model(&models.Customer{}).Where("id = ?", fox.CustomerID).Update("archived_at", now).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&models.Customer{}).Where("id = ?", florist.CustomerID).Update("currency", "EUR").Error; err != nil {
		t.Fatal(err)
	}
	w.set(t, paused, "status", models.SubscriptionPaused)
	w.set(t, paused, "paused_until", "2026-12-16")
	w.set(t, ended, "status", models.SubscriptionEnded)

	want := []string{
		"2026-12-08T11:00:00Z: Copperline Logistics 2026-12-08 95000; 1 emails",
		"2026-12-10T11:00:00Z: Sundial Solar 2026-12-10 95000; 1 emails",
		"2026-12-15T11:00:00Z: Harbor & Pine Dental 2026-12-15 95000, Juniper Ridge Veterinary 2026-12-15 95000, " +
			"Copperline Logistics 2026-12-15 95000; 4 emails",
		"2026-12-22T11:00:00Z: Copperline Logistics 2026-12-22 95000, Larkspur Design Studio 2026-12-22 95000; 2 emails",
	}
	if got := comingDays(w.coming(t)); !slices.Equal(got, want) {
		t.Fatalf("coming up:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Before the run hour, today's runs go at it, later today; and the last day
// listed is the last whose run hour comes within the 14 days.
func TestComingUpBeforeTheRunHour(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	w.subscribe(t, "Harbor & Pine Dental", every(7, models.EveryDays), from(today))
	w.clock = runHour(today).Add(-time.Hour)

	got := comingDays(w.coming(t))
	want := []string{
		"2026-12-08T11:00:00Z: Harbor & Pine Dental 2026-12-08 95000; 1 emails",
		"2026-12-15T11:00:00Z: Harbor & Pine Dental 2026-12-15 95000; 1 emails",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("coming up:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// The 22nd's run hour is an hour before the 14 days end.
	w.clock = runHour(today).Add(time.Hour)
	if got := comingDays(w.coming(t)); len(got) != 3 || !strings.HasPrefix(got[2], "2026-12-22T11:00:00Z") {
		t.Fatalf("after the run hour, coming up is %v", got)
	}
	// Set to half past six in the evening, they go then, today's too.
	w.rules.v.Server.SubscriptionsAt = "18:30"
	got = comingDays(w.coming(t))
	want = []string{
		"2026-12-08T23:30:00Z: Harbor & Pine Dental 2026-12-08 95000; 1 emails",
		"2026-12-15T23:30:00Z: Harbor & Pine Dental 2026-12-15 95000; 1 emails",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("at the time set, coming up:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Days gone by that the worker has yet to catch up, as after a server was
// down, go with today's runs, each its own invoice and email.
func TestComingUpCatchesUpDaysGoneBy(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	sub := w.subscribe(t, "Harbor & Pine Dental", every(1, models.EveryDays), from(today))
	w.set(t, sub, "status", models.SubscriptionActive)
	w.set(t, sub, "next_run_on", "2026-11-01")

	cs := w.coming(t)
	// November's 30 days and December's first 8 today, then a day each to
	// the 22nd.
	if len(cs) != 15 {
		t.Fatalf("listed %d days, want 15: %v", len(cs), comingDays(cs))
	}
	first := cs[0]
	if !first.At.Equal(runHour(today)) || len(first.Runs) != 38 || first.Emails != 38 ||
		first.Runs[0].On != "2026-11-01" || first.Runs[37].On != today {
		t.Fatalf("today's are %s, %d runs from %s to %s, %d emails", first.At, len(first.Runs), first.Runs[0].On,
			first.Runs[len(first.Runs)-1].On, first.Emails)
	}
	if last := cs[14]; !last.At.Equal(runHour("2026-12-22")) || len(last.Runs) != 1 {
		t.Fatalf("the last day is %s with %d runs", last.At, len(last.Runs))
	}
}

// Nothing coming is an empty list, not none.
func TestComingUpWithNothingComing(t *testing.T) {
	w := newWorld(t)
	if cs := w.coming(t); cs == nil || len(cs) != 0 {
		t.Fatalf("coming up is %#v", cs)
	}
}

// A run Coming up lists opens the email it will send, as the run would write
// it now: to the first address the invoice goes to, with the run's subject,
// for the invoice as it would be made on its day, numbered as it would be
// now, and carrying the PDF when Settings attach it. Nothing is kept.
func TestTheEmailARunWillSend(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	sub := w.subscribeFor(t, w.customer(t, "Harbor & Pine Dental", twoAddresses), from("2026-12-15"))

	e, err := w.svc.ComingRun(t.Context(), sub.ID, "2026-12-15", within)
	if err != nil {
		t.Fatal(err)
	}
	got := fmt.Sprintf("%s %s %s to %s of %d; %s, %s, %s; issued %s due %s; %d; attached %t", e.At.UTC().Format(time.RFC3339),
		e.Message.Template, e.Message.Params["subject"], e.Message.To.Address, e.Addresses, e.Message.Params["number"],
		e.Message.Params["amount"], e.Message.Params["due"], e.Invoice.IssuedOn, e.Invoice.DueOn, e.Invoice.Total,
		e.Attached != nil)
	want := "2026-12-15T11:00:00Z invoice Your December invoice to office@harborpine.example of 2; INV-2026-0001, " +
		"$950.00, Jan 14, 2027; issued 2026-12-15 due 2027-01-14; 95000; attached false"
	if got != want {
		t.Fatalf("the email is\n%s\nwant\n%s", got, want)
	}

	w.rules.v.Invoicing.AttachPDF = true
	e, err = w.svc.ComingRun(t.Context(), sub.ID, "2026-12-15", within)
	if err != nil {
		t.Fatal(err)
	}
	if e.Attached == nil || !strings.HasPrefix(e.Attached.Name, "INV-2026-0001") || e.Attached.Pages != 1 {
		t.Fatalf("attached %+v", e.Attached)
	}
	for _, m := range []any{&models.Invoice{}, &models.Email{}, &models.ScheduledSend{}} {
		var n int64
		if err := w.db.Model(m).Count(&n).Error; err != nil || n != 0 {
			t.Fatalf("%T: %d kept (%v)", m, n, err)
		}
	}
}

// A run of a day gone by goes today, issued today, its subject naming the
// month it is for.
func TestTheEmailOfARunCaughtUp(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	sub := w.subscribe(t, "Harbor & Pine Dental", from(today))
	w.set(t, sub, "status", models.SubscriptionActive)
	w.set(t, sub, "next_run_on", "2026-11-08")

	e, err := w.svc.ComingRun(t.Context(), sub.ID, "2026-11-08", within)
	if err != nil {
		t.Fatal(err)
	}
	if !e.At.Equal(runHour(today)) || e.Invoice.IssuedOn != today || e.Message.Params["subject"] != "Your November invoice" {
		t.Fatalf("the email goes %s, issued %s, about %v", e.At, e.Invoice.IssuedOn, e.Message.Params["subject"])
	}
}

// A run Coming up does not list has no email to open.
func TestTheEmailOfARunNotComing(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	sub := w.subscribe(t, "Harbor & Pine Dental", from("2026-12-15"))
	drafts := w.subscribe(t, "Juniper Ridge Veterinary", from("2026-12-15"), func(in *subscriptions.Input) {
		in.SendItself = false
	})
	far := w.subscribe(t, "Copperline Logistics", from("2027-01-15"))
	tests := []struct {
		name string
		id   uint64
		on   string
	}{
		{"not its day", sub.ID, "2026-12-16"},
		{"kept as a draft", drafts.ID, "2026-12-15"},
		{"after the 14 days", far.ID, "2027-01-15"},
		{"no such subscription", 999, "2026-12-15"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := w.svc.ComingRun(t.Context(), tt.id, tt.on, within)
			var ae *apierr.Error
			if !errors.As(err, &ae) || ae.Status != http.StatusNotFound {
				t.Fatalf("got %v, want not found", err)
			}
		})
	}
}

// Each statement Coming up's runs read, failed, is an error that says what
// was being read.
func TestComingUpThatFailsSaysWhy(t *testing.T) {
	q := func(table string) testsupport.Fault { return testsupport.Fault{Op: testsupport.Query, Table: table} }
	tests := []struct {
		name  string
		fault testsupport.Fault
		email bool
		says  string
	}{
		{"the subscriptions", q("subscriptions"), false, "find the subscriptions that run"},
		{"their customers", q("customers"), false, "find the customers the subscriptions bill"},
		{"their lines", q("subscription_lines"), false, "read the subscriptions' lines"},
		{"the tax rates", q("tax_regions"), false, "find the tax rates"},
		{"the email's subscriptions", q("subscriptions"), true, "find the subscriptions that run"},
		{"the email's tax rates", testsupport.Fault{Op: testsupport.Query, Table: "tax_regions", After: 1}, true,
			"find the tax rates"},
		{"the email's number", q("counters"), true, "read the counts"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.product(t, "web-care", "Website care", 90000)
			sub := w.subscribe(t, "Harbor & Pine Dental", from("2026-12-15"))
			testsupport.Fail(t, w.db, tt.fault)
			var err error
			if tt.email {
				_, err = w.svc.ComingRun(t.Context(), sub.ID, "2026-12-15", within)
			} else {
				_, err = w.svc.Coming(t.Context(), within)
			}
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
			}
		})
	}
}
