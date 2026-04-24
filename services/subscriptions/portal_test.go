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

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/testsupport"
)

// named names a subscription.
func named(name string) func(*subscriptions.Input) {
	return func(in *subscriptions.Input) { in.Name = name }
}

// shown is the portal's list as a test reads it: each subscription's name
// and status, its next run with its invoice's first line, total and due
// day, and what its invoices paid this year.
func shown(ps []subscriptions.Portal) []string {
	out := []string{}
	for _, p := range ps {
		next := "no next invoice"
		if p.Next != nil {
			next = fmt.Sprintf("next %s: %s, %d due %s", p.Next.Run.On, p.Next.Sheet.Lines[0].Description,
				p.Next.Sheet.Invoice.Total, p.Next.Sheet.Invoice.DueOn)
		}
		out = append(out, fmt.Sprintf("%s (%s), %s; paid %d for %d", p.Subscription.Name, p.Subscription.Status, next,
			p.PaidTotal, p.PaidCount))
	}
	return out
}

// A customer's subscriptions in the portal are theirs alone: those that bill
// first, then one paused, then one ended. Each has the invoice its next run
// will make, its words filled in for that run's month, and what its invoices
// paid this year; one paused runs next from the day it runs again from, and
// one ended runs no more.
func TestTheirSubscriptionsInThePortal(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	harbor := w.customer(t, "Harbor & Pine Dental")
	backups := w.subscribeFor(t, harbor, from(today), named("Backups"))
	care := w.subscribeFor(t, harbor, from(today))
	support := w.subscribeFor(t, harbor, from("2027-01-01"), named("Support"))
	w.subscribeFor(t, harbor, from("2027-02-01"), named("Website hosting"))
	w.subscribe(t, "Juniper Ridge Veterinary", from(today))
	w.set(t, backups, "status", models.SubscriptionEnded)
	w.set(t, backups, "next_run_on", nil)
	w.runDue(t, today)
	w.set(t, support, "status", models.SubscriptionPaused)
	w.set(t, support, "paused_until", "2027-03-15")
	w.paid(t, w.invoicesOf(t, care.ID)[0], "PAY-2026-0001")

	got, err := w.svc.Portal(t.Context(), *harbor)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Managed IT & website care (active), next 2027-01-08: Website care, January 2027, 95000 due 2027-02-07; " +
			"paid 95000 for 1",
		"Website hosting (scheduled), next 2027-02-01: Website care, February 2027, 95000 due 2027-03-03; paid 0 for 0",
		"Support (paused), next 2027-04-01: Website care, April 2027, 95000 due 2027-05-01; paid 0 for 0",
		"Backups (ended), no next invoice; paid 0 for 0",
	}
	if said := shown(got); !slices.Equal(said, want) {
		t.Fatalf("the portal lists:\n%s\nwant\n%s", strings.Join(said, "\n"), strings.Join(want, "\n"))
	}

	// Nothing is billed while the customer pays in another currency than the
	// subscriptions bill in, or once they are archived.
	euros := *harbor
	euros.Currency = "EUR"
	archived := *harbor
	archived.ArchivedAt = &now
	for _, c := range []models.Customer{euros, archived} {
		got, err := w.svc.Portal(t.Context(), c)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range got {
			if p.Next != nil {
				t.Errorf("%s has a next invoice, on %s", p.Subscription.Name, p.Next.Run.On)
			}
		}
	}

	// A customer with none has an empty list.
	none, err := w.svc.Portal(t.Context(), *w.customer(t, "Fox Hollow Farm"))
	if err != nil || none == nil || len(none) != 0 {
		t.Errorf("got %v, %v, want an empty list", none, err)
	}
}

// One subscription's page lists the latest six invoices it sent, the newest
// run first, without the drafts staff keep or a void one, with the payment
// that paid each that is paid, and how many it sent this year. Another
// customer's subscription is not found, as one that does not exist.
func TestASubscriptionInThePortal(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	harbor := w.customer(t, "Harbor & Pine Dental")
	daily := w.subscribeFor(t, harbor, every(1, models.EveryDays), from(today))
	w.set(t, daily, "next_run_on", "2026-11-30")
	w.runDue(t, today)
	invs := w.invoicesOf(t, daily.ID)
	if len(invs) != 9 {
		t.Fatalf("%d invoices made, want 9", len(invs))
	}
	w.set(t, daily, "status", models.SubscriptionActive)
	if err := w.db.Model(&invs[8]).Update("status", models.InvoiceVoid).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&invs[7]).Update("status", models.InvoiceDraft).Error; err != nil {
		t.Fatal(err)
	}
	w.paid(t, invs[1], "PAY-2026-0001")

	one, err := w.svc.PortalOne(t.Context(), *harbor, daily.ID)
	if err != nil {
		t.Fatal(err)
	}
	runs := []string{}
	for _, inv := range one.Latest {
		runs = append(runs, day(inv.RunOn))
	}
	if want := []string{"2026-12-06", "2026-12-05", "2026-12-04", "2026-12-03", "2026-12-02", "2026-12-01"}; !slices.Equal(
		runs, want) || one.ThisYear != 7 {
		t.Fatalf("latest %v, %d this year; want %v, 7", runs, one.ThisYear, want)
	}
	if p, ok := one.PaidWith[invs[1].ID]; len(one.PaidWith) != 1 || !ok || p.Payment.Number != "PAY-2026-0001" {
		t.Errorf("paid with %+v", one.PaidWith)
	}
	if one.Subscription.ID != daily.ID || one.PaidCount != 1 || one.PaidTotal != invs[1].Total || one.Next == nil ||
		one.Next.Run.On != "2026-12-09" {
		t.Errorf("the subscription: %+v", one.Portal)
	}

	juniper := w.subscribe(t, "Juniper Ridge Veterinary", from(today))
	for _, id := range []uint64{juniper.ID, 999} {
		_, err := w.svc.PortalOne(t.Context(), *harbor, id)
		if e, _ := refusal(t, err); e.Status != http.StatusNotFound {
			t.Errorf("subscription %d: %v, want it not found", id, err)
		}
	}
}

// Each read that fails is an error that says what was being read, never the
// client's fault.
func TestTheirSubscriptionsCannotBeRead(t *testing.T) {
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		one   bool
		says  string
	}{
		{"the subscriptions", q("subscriptions", 0), false, "list the customer's subscriptions"},
		{"their lines", q("subscription_lines", 0), false, "read the subscriptions' lines"},
		{"what they paid", q("invoices", 0), false, "add up what the subscriptions' invoices paid this year"},
		{"the next invoice's tax rates", q("tax_regions", 0), false, "find the tax rates"},
		{"the subscription", q("subscriptions", 0), true, "find the subscription"},
		{"its lines", q("subscription_lines", 0), true, "read the subscriptions' lines"},
		{"its invoices", q("invoices", 1), true, "read the subscription's invoices"},
		{"what paid them", q("payment_allocations", 0), true, ""},
		{"how many this year", q("invoices", 2), true, "count the subscription's invoices this year"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.product(t, "web-care", "Website care", 90000)
			harbor := w.customer(t, "Harbor & Pine Dental")
			sub := w.subscribeFor(t, harbor, from(today))
			w.runDue(t, today)
			w.paid(t, w.invoicesOf(t, sub.ID)[0], "PAY-2026-0001")
			testsupport.Fail(t, w.db, tt.fault)
			var err error
			if tt.one {
				_, err = w.svc.PortalOne(t.Context(), *harbor, sub.ID)
			} else {
				_, err = w.svc.Portal(t.Context(), *harbor)
			}
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
			}
		})
	}
}
