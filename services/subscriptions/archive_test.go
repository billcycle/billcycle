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
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/testsupport"
)

// biller is sam as the customers service is told of a role that bills, which
// ending a customer's subscriptions with the archive takes.
var biller = customers.Who{Actor: sam, Bills: true}

// archiving is the customers service as main builds it, which ends a
// customer's subscriptions as they are archived.
func (w *world) archiving() *customers.Service {
	people := customers.New(w.db, w.rules, customers.Options{Now: func() time.Time { return w.clock }},
		testsupport.Logger())
	people.ArchiveWith(w.svc)
	return people
}

// archived is the customer with slug archived, failing the test if they
// cannot be.
func (w *world) archived(t *testing.T, slug string) {
	t.Helper()
	if c, err := w.archiving().Archive(t.Context(), biller, slug); err != nil || c.ArchivedAt == nil {
		t.Fatalf("Archive = %+v, %v", c, err)
	}
}

// stored is the customer with id as it is kept now.
func (w *world) stored(t *testing.T, id uint64) *models.Customer {
	t.Helper()
	var c models.Customer
	if err := w.db.Take(&c, id).Error; err != nil {
		t.Fatal(err)
	}
	return &c
}

// Archiving a customer ends each of their subscriptions that has not ended,
// now, as End does, and tells them nothing: one scheduled, active, paused,
// or cancelled and running to its last day. Each end is on its history and
// on Activity, as done by whoever archived the customer, after the archive.
// Bringing them back starts none again, and no run is made for the months
// they were archived.
func TestArchivingACustomerEndsTheirSubscriptions(t *testing.T) {
	tests := []struct {
		name string
		// sub is the customer's subscription as it is when they are
		// archived.
		sub func(t *testing.T, w *world) models.Subscription
		// end is what its end adds to its history; none for one that
		// never started, as it added nothing.
		end string
	}{
		{"active", func(t *testing.T, w *world) models.Subscription { return w.active(t) },
			"2026-12-08 ended 95000>0 USD"},
		{"scheduled", func(t *testing.T, w *world) models.Subscription {
			w.product(t, "web-care", "Website care", 90000)
			return w.subscribe(t, "Harbor & Pine Dental")
		}, ""},
		{"paused", func(t *testing.T, w *world) models.Subscription {
			sub := w.active(t)
			if err := w.svc.Pause(t.Context(), sam, sub.ID, "2027-02-15"); err != nil {
				t.Fatal(err)
			}
			return w.sub(t, sub.ID)
		}, "2026-12-08 ended 0>0 USD"},
		{"cancelled, running to its last day", func(t *testing.T, w *world) models.Subscription {
			sub, _ := w.cancelled(t)
			return sub
		}, "2026-12-08 ended 95000>0 USD"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			sub := tt.sub(t, w)
			history, emails, made := w.history(t, sub.ID), w.emails(t), len(w.invoicesOf(t, sub.ID))
			w.clock = w.clock.Add(time.Hour)
			w.archived(t, "harbor-and-pine-dental")

			after := w.sub(t, sub.ID)
			if after.Status != models.SubscriptionEnded || after.NextRunOn != nil || pausedUntil(after) != "none" ||
				after.Runs != sub.Runs || !after.UpdatedAt.Equal(w.clock) {
				t.Fatalf("after: %s, next %s, %s, %d runs, at %v", after.Status, day(after.NextRunOn),
					pausedUntil(after), after.Runs, after.UpdatedAt)
			}
			if tt.end != "" {
				history = append(history, tt.end)
			}
			if got := w.history(t, sub.ID); !slices.Equal(got, history) {
				t.Errorf("history:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(history, "\n"))
			}
			actions := w.actions(t)
			if got := actions[len(actions)-2:]; !slices.Equal(got, []string{
				customers.ActionArchived, subscriptions.ActionEnded,
			}) {
				t.Fatalf("the trail ends %q", got)
			}
			e := w.last(t)
			if e.Actor != "Sam Ortiz" || e.Kind != models.SubjectSubscription || e.Subject == nil ||
				*e.Subject != sub.ID || e.Customer == nil || *e.Customer != sub.CustomerID ||
				said(t, e.Details) != said(t, map[string]any{"name": sub.Name, "runs": sub.Runs}) {
				t.Errorf("the end's entry %+v", e)
			}
			if got := w.emails(t); !slices.Equal(got, emails) {
				t.Errorf("emails %q, want %q, none new", got, emails)
			}

			if _, err := w.archiving().Restore(t.Context(), sam, "harbor-and-pine-dental"); err != nil {
				t.Fatal(err)
			}
			w.on("2027-03-01")
			if pass := w.runDue(t, "2027-03-01"); pass != (subscriptions.Pass{}) {
				t.Errorf("brought back, its customer's runs made %+v", pass)
			}
			if again := w.sub(t, sub.ID); again.Status != models.SubscriptionEnded || len(w.invoicesOf(t, sub.ID)) != made {
				t.Errorf("brought back: %s, %d invoices, want ended with %d", again.Status,
					len(w.invoicesOf(t, sub.ID)), made)
			}
		})
	}
}

// Archiving leaves a subscription that has ended as it ended, and another
// customer's as it is; a customer archived already is not archived again,
// and ends nothing more.
func TestArchivingEndsOnlyTheCustomersOwn(t *testing.T) {
	w := newWorld(t)
	gone := w.active(t)
	if err := w.svc.End(t.Context(), sam, gone.ID, subscriptions.EndNow, "", false); err != nil {
		t.Fatal(err)
	}
	ended := w.sub(t, gone.ID)
	other := w.subscribe(t, "Kestrel Law")
	running := w.subscribeFor(t, w.stored(t, gone.CustomerID), from(today))

	w.clock = w.clock.Add(time.Hour)
	w.archived(t, "harbor-and-pine-dental")
	if got := w.sub(t, gone.ID); !got.UpdatedAt.Equal(ended.UpdatedAt) || got.Status != models.SubscriptionEnded {
		t.Errorf("ended already, it is %s, changed at %v", got.Status, got.UpdatedAt)
	}
	if got := w.sub(t, other.ID); got.Status != models.SubscriptionScheduled || got.NextRunOn == nil {
		t.Errorf("Kestrel's is %s, next %s", got.Status, day(got.NextRunOn))
	}
	if got := w.sub(t, running.ID); got.Status != models.SubscriptionEnded {
		t.Errorf("Harbor's other one is %s", got.Status)
	}
	entries := w.entries(t)
	w.archived(t, "harbor-and-pine-dental")
	if got := w.entries(t); got != entries {
		t.Errorf("archived again, the trail went from %d entries to %d", entries, got)
	}
}

// Each statement the ends send, failed in turn, is an error that says what
// was being done, and leaves everything as it was: the customer on the
// lists, and their subscriptions as they were.
func TestArchivingThatFailsEndsNothing(t *testing.T) {
	for _, tt := range []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"finding them", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"},
			"find the customer's subscriptions to end"},
		{"ending one", testsupport.Fault{Op: testsupport.Update, Table: "subscriptions"}, "end the subscription"},
		{"its history", testsupport.Fault{Op: testsupport.Create, Table: "subscription_changes"},
			"write the subscription's history"},
		{"its trail", testsupport.Fault{Op: testsupport.Create, Table: "activity", After: 1},
			"record subscriptions.ended"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			sub := w.active(t)
			before := w.made(t)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				_, err := w.archiving().Archive(t.Context(), biller, "harbor-and-pine-dental")
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.made(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
			if c := w.stored(t, sub.CustomerID); c.ArchivedAt != nil {
				t.Errorf("the failure archived the customer at %v", c.ArchivedAt)
			}
		})
	}
}
