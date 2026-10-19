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
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/testsupport"
)

// snapshot is every subscription, its lines and how many entries the trail
// and the history have, for a test to tell whether anything changed.
func (w *world) snapshot(t *testing.T) string {
	t.Helper()
	var subs []models.Subscription
	var lines []models.SubscriptionLine
	if err := w.db.Order("id").Find(&subs).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Order("id").Find(&lines).Error; err != nil {
		t.Fatal(err)
	}
	for i := range subs {
		subs[i].CreatedAt, subs[i].UpdatedAt = subs[i].CreatedAt.UTC(), subs[i].UpdatedAt.UTC()
	}
	return said(t, map[string]any{
		"subscriptions": subs, "lines": lines, "entries": w.entries(t), "changes": w.changesCount(t),
	})
}

// Each statement the service sends, failed in turn, is an error that says
// what was being done, and leaves the subscriptions and the trail as they
// were: a save is all written or none of it.
func TestEveryStatementThatFailsChangesNothing(t *testing.T) {
	type call func(t *testing.T, w *world, one *subscriptions.One) error
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	row := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Row, Table: table, After: after}
	}
	op := func(o testsupport.Op, table string) testsupport.Fault { return testsupport.Fault{Op: o, Table: table} }
	workOut := func(t *testing.T, w *world, one *subscriptions.One) error {
		_, err := w.svc.WorkOut(t.Context(), care(&one.Customer))
		return err
	}
	makeOne := func(t *testing.T, w *world, one *subscriptions.One) error {
		_, err := w.svc.Make(t.Context(), sam, care(&one.Customer))
		return err
	}
	change := func(t *testing.T, w *world, one *subscriptions.One) error {
		in := care(&one.Customer)
		in.Name = "Website care"
		_, err := w.svc.Change(t.Context(), sam, one.Subscription.ID, in)
		return err
	}
	same := func(t *testing.T, w *world, one *subscriptions.One) error {
		_, err := w.svc.Change(t.Context(), sam, one.Subscription.ID, care(&one.Customer))
		return err
	}
	// reprice changes what each invoice bills, which its customer is told.
	reprice := func(t *testing.T, w *world, one *subscriptions.One) error {
		in := care(&one.Customer)
		in.Lines[1].UnitPrice = 30000
		_, err := w.svc.Change(t.Context(), sam, one.Subscription.ID, in)
		return err
	}
	get := func(t *testing.T, w *world, one *subscriptions.One) error {
		_, err := w.svc.Get(t.Context(), one.Subscription.ID)
		return err
	}
	history := func(t *testing.T, w *world, one *subscriptions.One) error {
		_, err := w.svc.History(t.Context(), one.Subscription, 10)
		return err
	}
	// endedHistory reads the history of the subscription as it would be once
	// it had ended, which first asks the trail when it did.
	endedHistory := func(t *testing.T, w *world, one *subscriptions.One) error {
		sub := one.Subscription
		sub.Status = models.SubscriptionEnded
		_, err := w.svc.History(t.Context(), sub, 10)
		return err
	}
	list := func(t *testing.T, w *world, _ *subscriptions.One) error {
		_, _, err := w.svc.List(t.Context(), subscriptions.ListOptions{Limit: 10})
		return err
	}
	counts := func(t *testing.T, w *world, _ *subscriptions.One) error {
		_, err := w.svc.Counts(t.Context(), subscriptions.ListOptions{})
		return err
	}
	figures := func(t *testing.T, w *world, _ *subscriptions.One) error {
		_, err := w.svc.Figures(t.Context())
		return err
	}
	ofCustomers := func(t *testing.T, w *world, one *subscriptions.One) error {
		_, err := w.svc.OfCustomers(t.Context(), []uint64{one.Customer.ID})
		return err
	}
	// ofTheEnded reads the customer's subscription as a list of customers
	// would once it had ended, which sends the list to its trail for the day,
	// and puts it back as it was, without touching when it last changed.
	ofTheEnded := func(t *testing.T, w *world, one *subscriptions.One) error {
		status := func(to string) {
			if err := w.db.Model(&models.Subscription{}).Where("id = ?", one.Subscription.ID).
				UpdateColumn("status", to).Error; err != nil {
				t.Fatal(err)
			}
		}
		status(models.SubscriptionEnded)
		defer status(models.SubscriptionActive)
		return ofCustomers(t, w, one)
	}
	upcoming := func(t *testing.T, w *world, _ *subscriptions.One) error {
		_, err := w.svc.Upcoming(t.Context(), 4)
		return err
	}
	endings := func(t *testing.T, w *world, _ *subscriptions.One) error {
		_, err := w.svc.Endings(t.Context())
		return err
	}
	// whileCancelled does do while the subscription reads as one its
	// customer cancelled, which sends the endings to its customer and to what
	// it leaves owed, and the last cancellation to its customer, and puts it
	// back as it was, without touching when it last changed.
	whileCancelled := func(do call) call {
		return func(t *testing.T, w *world, one *subscriptions.One) error {
			cancel := func(at, ends any) {
				if err := w.db.Model(&models.Subscription{}).Where("id = ?", one.Subscription.ID).
					UpdateColumns(map[string]any{"cancelled_at": at, "cancel_ends_on": ends}).Error; err != nil {
					t.Fatal(err)
				}
			}
			cancel(now, "2026-12-31")
			defer cancel(nil, nil)
			return do(t, w, one)
		}
	}
	endingsOfOne := whileCancelled(endings)
	lastCancelled := whileCancelled(func(t *testing.T, w *world, _ *subscriptions.One) error {
		_, err := w.svc.LastCancelled(t.Context())
		return err
	})
	thatBill := func(t *testing.T, w *world, _ *subscriptions.One) error {
		_, err := w.svc.ThatBill(t.Context(), models.Product{Price: 90000, Currency: "USD"})
		return err
	}
	// newPrice gives website care a new price, and the subscription that
	// bills it at its price with it.
	newPrice := func(t *testing.T, w *world, _ *subscriptions.One) error {
		return w.priceCare(t, 95000, w.svc.Repricer(sam))
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    call
		says  string
	}{
		{"work out: the products", q("products", 0), workOut, "find the products"},

		{"make: the customer", q("customers", 0), makeOne, "find the customer"},
		{"make: the products", q("products", 0), makeOne, "find the products"},
		{"make: the subscription", op(testsupport.Create, "subscriptions"), makeOne, "make the subscription"},
		{"make: its lines", op(testsupport.Create, "subscription_lines"), makeOne, "write the subscription's lines"},
		{"make: the trail", op(testsupport.Create, "activity"), makeOne, "record subscriptions.made"},

		{"change: the customer", q("customers", 0), change, "find the customer"},
		{"change: the products", q("products", 0), change, "find the products"},
		{"change: the subscription", q("subscriptions", 0), change, "find the subscription"},
		{"change: its lines as they were", q("subscription_lines", 0), change, "read the subscription's lines"},
		{"change: saving it", op(testsupport.Update, "subscriptions"), change, "save the subscription"},
		{"change: clearing its lines", op(testsupport.Delete, "subscription_lines"), change, "clear the subscription's lines"},
		{"change: its lines", op(testsupport.Create, "subscription_lines"), change, "write the subscription's lines"},
		{"change: the trail", op(testsupport.Create, "activity"), change, "record subscriptions.changed"},
		{"change: the history", op(testsupport.Create, "subscription_changes"), reprice,
			"write the subscription's history"},
		{"change: whom to tell of a new amount", q("customer_people", 0), reprice, "read the customers' people"},
		{"change: telling of a new amount", op(testsupport.Create, "emails"), reprice,
			"queue the subscription_amount email"},
		{"change to nothing: reading its lines back", q("subscription_lines", 1), same, "read the subscription's lines"},
		{"change to nothing: reading its customer back", q("customers", 1), same, "find the subscription's customer"},
		{"change to nothing: reading its products back", q("products", 1), same, "find the subscription's products"},

		{"get: the subscription", q("subscriptions", 0), get, "find the subscription"},
		{"get: its lines", q("subscription_lines", 0), get, "read the subscription's lines"},
		{"get: its customer", q("customers", 0), get, "find the subscription's customer"},
		{"get: its products", q("products", 0), get, "find the subscription's products"},
		{"history", q("activity", 0), history, "read the subscription's history"},
		{"history: when it ended", q("activity", 0), endedHistory, "read when the subscription ended"},
		{"history: once it ended", q("activity", 1), endedHistory, "read the subscription's history"},

		{"list: counting", q("subscriptions", 0), list, "count the subscriptions"},
		{"list: the page", q("subscriptions", 1), list, "list the subscriptions"},
		{"list: the customers", q("customers", 0), list, "find the subscriptions' customers"},
		{"list: their invoices this year", row("invoices", 0), list, "count the subscriptions' invoices this year"},
		{"counts", row("subscriptions", 0), counts, "count the subscriptions"},
		{"counts: the cancelled ones", q("subscriptions", 0), counts, "count the cancelled subscriptions"},
		{"figures: monthly recurring", row("subscriptions", 0), figures, "add up monthly recurring"},
		{"figures: what autopay collects", row("subscriptions", 1), figures, "add up what autopay collects"},
		{"figures: the cancelled ones", q("subscriptions", 0), figures, "find the cancelled subscriptions"},
		{"figures: the next run", q("subscriptions", 1), figures, "find the next run"},
		{"figures: what it bills", row("subscriptions", 2), figures, "add up the next run"},
		{"of customers", q("subscriptions", 0), ofCustomers, "find the customers' subscriptions"},
		{"of customers: when theirs ended", q("activity", 0), ofTheEnded, "find when the subscriptions ended"},
		{"upcoming: the subscriptions", q("subscriptions", 0), upcoming, "find the subscriptions that run"},
		{"upcoming: their customers", q("customers", 0), upcoming, "find the subscriptions' customers"},
		{"endings: the subscriptions", q("subscriptions", 0), endings, "find the cancelled subscriptions"},
		{"endings: their customers", q("customers", 0), endingsOfOne, "find the subscriptions' customers"},
		{"endings: what they leave owed", q("invoices", 0), endingsOfOne,
			"find what the cancelled subscriptions leave owed"},
		{"last cancelled", q("subscriptions", 0), lastCancelled, "find the last subscription cancelled"},
		{"last cancelled: its customer", q("customers", 0), lastCancelled, "find the cancelled subscription's customer"},
		{"that bill a product", q("subscriptions", 0), thatBill, "find the subscriptions that bill the product"},
		{"new price: those that bill it", q("subscriptions", 0), newPrice,
			"find the subscriptions that bill the product"},
		{"new price: each one", q("subscriptions", 1), newPrice, "find the subscription:"},
		// The first of each is the query that finds those that bill it, built
		// as a part of it.
		{"new price: its lines", q("subscription_lines", 0), newPrice, "read the subscription's lines"},
		{"new price: its customer", q("customers", 0), newPrice, "find the subscription's customer"},
		{"new price: what it bills", op(testsupport.Update, "subscriptions"), newPrice,
			"change what the subscription bills"},
		{"new price: its line", op(testsupport.Update, "subscription_lines"), newPrice,
			"change the subscription's lines"},
		{"new price: the history", op(testsupport.Create, "subscription_changes"), newPrice,
			"write the subscription's history"},
		{"new price: the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity", After: 1}, newPrice,
			"record subscriptions.changed"},
		{"new price: telling its customer", op(testsupport.Create, "emails"), newPrice,
			"queue the subscription_amount email"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.product(t, "web-care", "Website care", 90000)
			one := w.make(t, care(w.customer(t, "Harbor & Pine Dental")))
			w.set(t, one.Subscription, "status", models.SubscriptionActive)
			before := w.snapshot(t)
			w.clock = now.Add(time.Hour)

			// The fault holds for the subtest alone, so that what is there
			// afterwards can be read.
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(t, w, one)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.snapshot(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// The service keeps UTC's clock and day when it is given no clock, or a time
// zone this server does not know.
func TestTheDefaults(t *testing.T) {
	w := newWorld(t)
	w.rules.v.General.TimeZone = "Mars/Olympus_Mons"
	svc := subscriptions.New(w.db, w.rules, nil, subscriptions.Options{}, testsupport.Logger())
	if got, want := svc.Today(), time.Now().UTC().Format(time.DateOnly); got != want {
		t.Errorf("today %s, want %s", got, want)
	}
}
