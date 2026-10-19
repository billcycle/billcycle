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
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/testsupport"
)

// A list of customers shows one subscription for each customer who has any:
// the one billing them now, the larger of two alike; else one paused; else
// one still to start; and one that ended only when nothing else is left,
// with the day it ended, from its trail. It counts the others that have not
// ended.
func TestOfCustomers(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	harbor := w.customer(t, "Harbor & Pine Dental")
	atlas := w.customer(t, "Atlas Fabrication")
	larkspur := w.customer(t, "Larkspur Studio")
	juniper := w.customer(t, "Juniper Ridge Veterinary")

	// Harbor's care runs, its hosting is smaller, and its backups are still
	// to start: care is shown, with two more.
	main := w.make(t, care(harbor)).Subscription
	w.set(t, main, "status", models.SubscriptionActive)
	hosting := care(harbor)
	hosting.Name, hosting.Lines = "Hosting", hosting.Lines[1:2]
	small := w.make(t, hosting).Subscription
	w.set(t, small, "status", models.SubscriptionActive)
	backups := care(harbor)
	backups.Name = "Backups"
	w.make(t, backups)

	// Atlas's runs ended; its other is paused, and shown.
	ended := w.make(t, care(atlas)).Subscription
	if err := w.svc.End(t.Context(), sam, ended.ID, subscriptions.EndNow, "", false); err != nil {
		t.Fatal(err)
	}
	paused := w.make(t, care(atlas)).Subscription
	w.set(t, paused, "status", models.SubscriptionPaused)

	// Larkspur's one ended, a day after it was made.
	w.clock = now.AddDate(0, 0, 1)
	gone := w.make(t, care(larkspur)).Subscription
	if err := w.svc.End(t.Context(), sam, gone.ID, subscriptions.EndNow, "", false); err != nil {
		t.Fatal(err)
	}

	shown, err := w.svc.OfCustomers(t.Context(), []uint64{harbor.ID, atlas.ID, larkspur.ID, juniper.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name     string
		customer uint64
		want     uint64
		more     int
		endedOn  string
	}{
		{"the one billing now, the larger", harbor.ID, main.ID, 2, ""},
		{"one paused before one ended", atlas.ID, paused.ID, 0, ""},
		{"one ended, on the day it ended", larkspur.ID, gone.ID, 0, "2026-12-09"},
	} {
		got, ok := shown[tt.customer]
		if !ok || got.Subscription.ID != tt.want || got.More != tt.more || got.EndedOn != tt.endedOn {
			t.Errorf("%s: %+v (%v), want subscription %d, %d more, ended on %q", tt.name, got, ok, tt.want, tt.more,
				tt.endedOn)
		}
	}
	if _, ok := shown[juniper.ID]; ok || len(shown) != 3 {
		t.Errorf("OfCustomers = %d customers, Juniper among them %v, want three, without Juniper", len(shown), ok)
	}
	if none, err := w.svc.OfCustomers(t.Context(), nil); err != nil || len(none) != 0 {
		t.Errorf("OfCustomers of nobody = %+v, %v, want none", none, err)
	}
}

// A customer's next invoice is made by the first of their subscriptions to
// run next: a paused one from the day it runs again, and a run the worker has
// yet to make today. One that ended, or bills in another currency than they
// are billed in now, makes none, and nor does any of an archived customer's.
func TestNextInvoiceOn(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	harbor := w.customer(t, "Harbor & Pine Dental")
	soon := w.make(t, care(harbor)).Subscription
	later := w.make(t, care(harbor)).Subscription
	w.set(t, later, "next_run_on", "2027-03-01")
	next := func(t *testing.T, c models.Customer) string {
		t.Helper()
		on, err := w.svc.NextInvoiceOn(t.Context(), c)
		if err != nil {
			t.Fatal(err)
		}
		return on
	}

	for _, tc := range []struct {
		name   string
		column string
		value  any
		want   string
	}{
		{"the first to run", "", nil, "2027-01-01"},
		{"a run the worker has yet to make", "next_run_on", "2026-12-01", today},
		{"paused, from the day it runs again", "status", models.SubscriptionPaused, "2027-02-01"},
		{"ended", "status", models.SubscriptionEnded, "2027-03-01"},
		{"in another currency", "currency", "EUR", "2027-03-01"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			was := soon
			if tc.column != "" {
				w.set(t, soon, tc.column, tc.value)
				if tc.value == models.SubscriptionPaused {
					w.set(t, soon, "paused_until", "2027-01-15")
				}
				defer func() {
					if err := w.db.Model(&models.Subscription{}).Where("id = ?", soon.ID).Updates(map[string]any{
						"status": was.Status, "next_run_on": was.NextRunOn, "currency": was.Currency,
						"paused_until": nil,
					}).Error; err != nil {
						t.Fatal(err)
					}
				}()
			}
			if got := next(t, *harbor); got != tc.want {
				t.Errorf("next invoice on %q, want %q", got, tc.want)
			}
		})
	}

	nobody := w.customer(t, "Juniper Ridge Veterinary")
	if got := next(t, *nobody); got != "" {
		t.Errorf("with no subscriptions, next invoice on %q", got)
	}
	archived := *harbor
	archived.ArchivedAt = &now
	if got := next(t, archived); got != "" {
		t.Errorf("archived, next invoice on %q", got)
	}

	t.Run("failing", func(t *testing.T) {
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"})
		if _, err := w.svc.NextInvoiceOn(t.Context(), *harbor); !errors.Is(err, testsupport.ErrInjected) ||
			!strings.Contains(err.Error(), "find the customer's next invoice") {
			t.Fatalf("got %v", err)
		}
	})
}
