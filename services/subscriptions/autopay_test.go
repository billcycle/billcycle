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
	"slices"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/testsupport"
)

// charging makes c's subscription to Website care, which sends itself and
// charges itself, starting on starts; c's autopay must be on.
func (w *world) charging(t *testing.T, c *models.Customer, starts string) models.Subscription {
	t.Helper()
	in := care(c)
	in.StartsOn, in.ChargeItself = starts, true
	return w.make(t, in).Subscription
}

// pausedByAutopay pauses sub as autopay does after its last try at an
// invoice: with no day it runs again from.
func (w *world) pausedByAutopay(t *testing.T, sub models.Subscription) {
	t.Helper()
	if err := w.db.Model(&models.Subscription{}).Where("id = ?", sub.ID).Updates(map[string]any{
		"status": models.SubscriptionPaused, "paused_until": nil, "paused_by": "BillCycle",
	}).Error; err != nil {
		t.Fatal(err)
	}
}

// The runs to come whose invoices autopay charges on a day are each run on
// that day of a subscription that sends itself and charges itself, whose
// customer's autopay is on with a method, for a customer charged on the day
// an invoice is issued; and for one charged on the due date, each run its
// terms before that day. Each comes to what its invoice will. A subscription
// autopay does not charge, a customer whose autopay is off, or who is
// archived, and a subscription autopay paused are left out.
func TestAutopayComing(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	w.rules.v.Autopay.ChargeOn = "customer"
	harbor := w.customer(t, "Harbor & Pine Dental")
	w.autopay(t, harbor, models.AutopayOn)
	issued := w.charging(t, harbor, "2027-01-01")
	kestrel := w.customer(t, "Kestrel Law", func(c *models.Customer) { c.AutopayChargeOn = models.ChargeOnDue })
	w.autopay(t, kestrel, models.AutopayOn)
	due := w.charging(t, kestrel, "2026-12-15")
	byHand := care(harbor)
	w.make(t, byHand)
	for _, name := range []string{"Moss Bakery", "Gone Gallery", "Quiet Quarry"} {
		c := w.customer(t, name)
		w.autopay(t, c, models.AutopayOn)
		sub := w.charging(t, c, "2027-01-01")
		switch name {
		case "Moss Bakery":
			w.autopay(t, c, models.AutopayOff)
		case "Gone Gallery":
			if err := w.db.Model(c).Update("archived_at", now).Error; err != nil {
				t.Fatal(err)
			}
		default:
			w.pausedByAutopay(t, sub)
		}
	}

	tests := []struct {
		on   string
		want []payments.ComingCharge
	}{
		{"2027-01-01", []payments.ComingCharge{{
			CustomerID: harbor.ID, SubscriptionID: issued.ID, Name: issued.Name, RunOn: "2027-01-01",
			Month: "January", Amount: 95000, Currency: "USD", On: "2027-01-01",
		}}},
		{"2027-01-14", []payments.ComingCharge{{
			CustomerID: kestrel.ID, SubscriptionID: due.ID, Name: due.Name, RunOn: "2026-12-15",
			Month: "December", Amount: 95000, Currency: "USD", On: "2027-01-14",
		}}},
		{"2026-12-15", []payments.ComingCharge{}},
		{"2026-12-01", []payments.ComingCharge{}},
	}
	for _, tt := range tests {
		t.Run(tt.on, func(t *testing.T) {
			got, err := w.svc.AutopayComing(t.Context(), tt.on)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("got %+v, want %+v", got[i], tt.want[i])
				}
			}
		})
	}
}

// The runs to come whose invoices autopay charges from one day through
// another are those AutopayComing finds on each of the days, the soonest
// charged first: Kestrel Law's, whose runs are on December 15 and then on
// the first of each month, each charged on its due date, 30 days on; and
// Harbor & Pine Dental's, on the first of each month from January, each
// charged that day. From "" takes every day through the last.
func TestAutopayCharges(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	w.rules.v.Autopay.ChargeOn = "customer"
	kestrel := w.customer(t, "Kestrel Law", func(c *models.Customer) { c.AutopayChargeOn = models.ChargeOnDue })
	w.autopay(t, kestrel, models.AutopayOn)
	due := w.charging(t, kestrel, "2026-12-15")
	harbor := w.customer(t, "Harbor & Pine Dental")
	w.autopay(t, harbor, models.AutopayOn)
	issued := w.charging(t, harbor, "2027-01-01")
	charged := func(sub models.Subscription, runOn, on string) string {
		return fmt.Sprintf("%d %s %s", sub.ID, runOn, on)
	}
	tests := []struct {
		name          string
		from, through string
		want          []string
	}{
		{"a month", "2027-01-01", "2027-01-31", []string{
			charged(issued, "2027-01-01", "2027-01-01"), charged(due, "2026-12-15", "2027-01-14"),
			charged(due, "2027-01-01", "2027-01-31"),
		}},
		{"any day through the last", "", "2027-01-30", []string{
			charged(issued, "2027-01-01", "2027-01-01"), charged(due, "2026-12-15", "2027-01-14"),
		}},
		{"after the first", "2027-01-02", "2027-02-01", []string{
			charged(due, "2026-12-15", "2027-01-14"), charged(due, "2027-01-01", "2027-01-31"),
			charged(issued, "2027-02-01", "2027-02-01"),
		}},
		{"none", "", "2026-12-31", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := w.svc.AutopayCharges(t.Context(), tt.from, tt.through)
			if err != nil {
				t.Fatal(err)
			}
			var said []string
			for _, c := range got {
				said = append(said, charged(models.Subscription{ID: c.SubscriptionID}, c.RunOn, c.On))
			}
			if !slices.Equal(said, tt.want) {
				t.Errorf("got %v, want %v", said, tt.want)
			}
		})
	}
}

// Each statement of the runs to come autopay charges, failed in turn, fails
// them with what was being done.
func TestAutopayComingThatFails(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"the subscriptions", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"},
			"find the subscriptions autopay charges"},
		{"their customers", testsupport.Fault{Op: testsupport.Query, Table: "customers"},
			"find the customers the subscriptions bill"},
		{"their lines", testsupport.Fault{Op: testsupport.Query, Table: "subscription_lines"},
			"read the subscriptions' lines"},
		{"what autopay charges", testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"},
			"find the method autopay charges"},
		{"what a run comes to", testsupport.Fault{Op: testsupport.Query, Table: "tax_regions"}, "find the tax rates"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.product(t, "web-care", "Website care", 90000)
			harbor := w.customer(t, "Harbor & Pine Dental")
			w.autopay(t, harbor, models.AutopayOn)
			w.charging(t, harbor, "2027-01-01")
			testsupport.Fail(t, w.db, tt.fault)
			_, err := w.svc.AutopayComing(t.Context(), "2027-01-01")
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
			}
		})
	}
}

// A subscription autopay paused after its last try at an invoice has no day
// to run again from: it has no runs to come, and stays paused, its runs left
// unmade, until its customer's autopay is on again with a method, when the
// next pass resumes it, as BillCycle, from that day.
func TestAPauseAutopayMade(t *testing.T) {
	w := newWorld(t)
	sub := w.active(t)
	var c models.Customer
	if err := w.db.Take(&c, sub.CustomerID).Error; err != nil {
		t.Fatal(err)
	}
	w.autopay(t, &c, models.AutopayPaused)
	w.pausedByAutopay(t, sub)
	if runs := subscriptions.Next(w.sub(t, sub.ID), 3); len(runs) != 0 {
		t.Errorf("its next runs are %+v", runs)
	}
	if coming := w.coming(t); len(coming) != 0 {
		t.Errorf("coming up: %+v", coming)
	}

	w.on("2027-01-05")
	w.runDue(t, "2027-01-05")
	if got := w.sub(t, sub.ID); got.Status != models.SubscriptionPaused || day(got.NextRunOn) != "2027-01-01" {
		t.Fatalf("with autopay paused it is %s, next %s", got.Status, day(got.NextRunOn))
	}

	w.autopay(t, &c, models.AutopayOn)
	w.on("2027-01-20")
	w.runDue(t, "2027-01-20")
	got := w.sub(t, sub.ID)
	if got.Status != models.SubscriptionActive || day(got.NextRunOn) != "2027-02-01" || got.PausedBy != "" {
		t.Fatalf("with autopay on again it is %s, next %s, paused by %q", got.Status, day(got.NextRunOn), got.PausedBy)
	}
	var trail []models.Activity
	if err := w.db.Where("action = ?", subscriptions.ActionResumed).Find(&trail).Error; err != nil {
		t.Fatal(err)
	}
	if len(trail) != 1 || trail[0].ActorKind != models.ActorSystem {
		t.Errorf("the trail is %+v", trail)
	}
	var made int64
	if err := w.db.Model(&models.Invoice{}).Where("subscription_id = ? AND run_on = ?", sub.ID, "2027-01-01").
		Count(&made).Error; err != nil {
		t.Fatal(err)
	}
	if made != 0 {
		t.Errorf("the run of the pause was made")
	}
}

// A pause autopay made that staff resume, or whose customer turns autopay
// off, between the pass finding it and locking it, is left as it then is:
// resumed by staff, or paused still, and the pass resumes nothing.
func TestAPauseAutopayMadeChangedMeanwhile(t *testing.T) {
	tests := []struct {
		name      string
		meanwhile func(t *testing.T, w *world, sub models.Subscription, c *models.Customer)
		status    string
		// resumedBy are the kinds of whoever the trail says resumed it.
		resumedBy []string
	}{
		{"staff resumed it", func(t *testing.T, w *world, sub models.Subscription, _ *models.Customer) {
			if err := w.svc.Resume(t.Context(), sam, sub.ID); err != nil {
				t.Fatal(err)
			}
		}, models.SubscriptionActive, []string{models.ActorStaff}},
		{"its customer turned autopay off", func(t *testing.T, w *world, _ models.Subscription, c *models.Customer) {
			w.autopay(t, c, models.AutopayOff)
		}, models.SubscriptionPaused, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			sub := w.active(t)
			var c models.Customer
			if err := w.db.Take(&c, sub.CustomerID).Error; err != nil {
				t.Fatal(err)
			}
			w.autopay(t, &c, models.AutopayOn)
			w.pausedByAutopay(t, sub)
			w.on("2027-01-20")
			changed := false
			name := "test:changed once the pause was found"
			if err := w.db.Callback().Query().After("gorm:query").Register(name, func(tx *gorm.DB) {
				if changed || tx.Statement.Table != "subscriptions" {
					return
				}
				changed = true
				tt.meanwhile(t, w, sub, &c)
			}); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = w.db.Callback().Query().Remove(name) })

			w.runDue(t, "2027-01-20")
			if got := w.sub(t, sub.ID); !changed || got.Status != tt.status {
				t.Fatalf("changed meanwhile %v; the subscription is %s", changed, got.Status)
			}
			var trail []models.Activity
			if err := w.db.Where("action = ?", subscriptions.ActionResumed).Order("id").Find(&trail).Error; err != nil {
				t.Fatal(err)
			}
			var by []string
			for _, e := range trail {
				by = append(by, e.ActorKind)
			}
			if !slices.Equal(by, tt.resumedBy) {
				t.Errorf("resumed by %v, want %v", by, tt.resumedBy)
			}
		})
	}
}

// A pass that cannot find the pauses autopay made, or read a customer of
// one, says so, and leaves the subscription paused.
func TestAPauseAutopayMadeThatCannotEnd(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"the pauses", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"}, "find the pauses that end"},
		{"locking it", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions", After: 1}, "find the subscription"},
		{"the customer", testsupport.Fault{Op: testsupport.Query, Table: "customers"},
			"find the customer of subscription"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			sub := w.active(t)
			var c models.Customer
			if err := w.db.Take(&c, sub.CustomerID).Error; err != nil {
				t.Fatal(err)
			}
			w.autopay(t, &c, models.AutopayOn)
			w.pausedByAutopay(t, sub)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				_, err := w.svc.RunDue(t.Context(), today)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
			})
			if got := w.sub(t, sub.ID); got.Status != models.SubscriptionPaused {
				t.Errorf("the subscription is %s", got.Status)
			}
		})
	}
}

// A run of a subscription that charges itself, sent while its customer's
// autopay is on, waits for autopay to charge it: on the day it is issued, or
// on its due date for a customer charged then. A run of one autopay does not
// charge, and one sent while its customer's autopay is paused, are paid by
// hand.
func TestRunsAutopayCharges(t *testing.T) {
	tests := []struct {
		name, chargeOn string
		charges        bool
		autopay        string
		on, state      string
	}{
		{"charged when issued", models.ChargeOnIssued, true, models.AutopayOn, today, models.AutopayWaiting},
		{"charged when due", models.ChargeOnDue, true, models.AutopayOn, "2027-01-07", models.AutopayWaiting},
		{"not charged", models.ChargeOnIssued, false, models.AutopayOn, "", ""},
		{"autopay paused", models.ChargeOnIssued, true, models.AutopayPaused, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.product(t, "web-care", "Website care", 90000)
			w.rules.v.Autopay.ChargeOn = "customer"
			c := w.customer(t, "Harbor & Pine Dental", func(c *models.Customer) { c.AutopayChargeOn = tt.chargeOn })
			w.autopay(t, c, models.AutopayOn)
			in := care(c)
			in.StartsOn, in.ChargeItself = today, tt.charges
			one := w.make(t, in)
			if tt.autopay != models.AutopayOn {
				w.autopay(t, c, tt.autopay)
			}
			w.runDue(t, today)
			invs := w.invoicesOf(t, one.Subscription.ID)
			if len(invs) != 1 || invs[0].Status != models.InvoiceDue || invs[0].AutopayOn != tt.on ||
				invs[0].AutopayState != tt.state {
				t.Fatalf("the run made %+v", invs)
			}
		})
	}
}

// A run whose subscription cannot be read as it is sent is not put on
// autopay, and the pass says why.
func TestARunAutopayCannotReadFor(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	c := w.customer(t, "Harbor & Pine Dental")
	w.autopay(t, c, models.AutopayOn)
	in := care(c)
	in.StartsOn, in.ChargeItself = today, true
	w.make(t, in)
	// The pass reads the subscriptions four times before the send does.
	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "subscriptions", After: 4})
	_, err := w.svc.RunDue(t.Context(), today)
	if !errors.Is(err, testsupport.ErrInjected) ||
		!strings.Contains(err.Error(), "find the subscription that made the invoice") {
		t.Fatalf("got %v, want the failure reading the subscription", err)
	}
}

// The day autopay next charges a customer, which the email with the receipt
// of a payment it made names, is the soonest of the days it charges an
// invoice sent already that waits for its day, and of the next run of each
// subscription it charges that bills a line: the run's day for a customer
// charged on the day an invoice is issued, and its terms after for one
// charged on the due date, as they chose or as Settings fixes it for
// everyone. A subscription autopay does not charge, one that does not send
// itself, one paused or ended, and one in another currency are none of it,
// nor is a subscription whose lines start beyond the runs looked through.
func TestAutopayNext(t *testing.T) {
	type arrange = func(t *testing.T, w *world, c *models.Customer)
	lines := func(starts string) arrange {
		return func(t *testing.T, w *world, c *models.Customer) {
			sub := w.charging(t, c, "2027-01-01")
			if err := w.db.Model(&models.SubscriptionLine{}).Where("subscription_id = ?", sub.ID).
				Update("starts_on", starts).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	changed := func(column string, value any) arrange {
		return func(t *testing.T, w *world, c *models.Customer) {
			w.set(t, w.charging(t, c, "2027-01-01"), column, value)
		}
	}
	tests := []struct {
		name string
		make arrange
		want string
	}{
		{"nothing to charge", func(*testing.T, *world, *models.Customer) {}, ""},
		{"a run charged on the day it is issued", func(t *testing.T, w *world, c *models.Customer) {
			w.charging(t, c, "2027-01-01")
		}, "2027-01-01"},
		{"a run charged on its due date", func(t *testing.T, w *world, c *models.Customer) {
			c.AutopayChargeOn = models.ChargeOnDue
			w.charging(t, c, "2027-01-01")
		}, "2027-01-31"},
		{"Settings charging everyone on the due date", func(t *testing.T, w *world, c *models.Customer) {
			w.rules.v.Autopay.ChargeOn = models.ChargeOnDue
			w.charging(t, c, "2027-01-01")
		}, "2027-01-31"},
		{"the sooner of two", func(t *testing.T, w *world, c *models.Customer) {
			w.charging(t, c, "2027-02-01")
			w.charging(t, c, "2027-01-01")
		}, "2027-01-01"},
		{"an invoice waiting for its day", func(t *testing.T, w *world, c *models.Customer) {
			sub := w.charging(t, c, today)
			w.runDue(t, today)
			w.autopays(t, w.invoicesOf(t, sub.ID)[0], map[string]any{
				"autopay_state": models.AutopayWaiting, "autopay_on": "2026-12-20",
			})
		}, "2026-12-20"},
		{"an invoice autopay is trying again", func(t *testing.T, w *world, c *models.Customer) {
			sub := w.charging(t, c, today)
			w.runDue(t, today)
			w.autopays(t, w.invoicesOf(t, sub.ID)[0], map[string]any{
				"autopay_state": models.AutopayRetrying, "autopay_on": "2026-12-20",
			})
		}, "2027-01-01"},
		{"lines that start after the next run", lines("2027-03-10"), "2027-04-01"},
		{"lines that start beyond the runs looked through", lines("2029-01-01"), ""},
		{"a subscription autopay does not charge", func(t *testing.T, w *world, c *models.Customer) {
			w.make(t, care(c))
		}, ""},
		{"a subscription that does not send itself", changed("send_itself", false), ""},
		{"a paused subscription", changed("status", models.SubscriptionPaused), ""},
		{"a cancelled subscription, which runs no more", func(t *testing.T, w *world, c *models.Customer) {
			sub := w.charging(t, c, "2027-01-01")
			w.set(t, sub, "status", models.SubscriptionActive)
			if err := w.svc.Cancel(t.Context(), audit.Contact(*c), *c, sub.ID, "Moving on."); err != nil {
				t.Fatal(err)
			}
		}, ""},
		{"an ended subscription", changed("status", models.SubscriptionEnded), ""},
		{"a subscription in another currency", changed("currency", "CAD"), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.product(t, "web-care", "Website care", 90000)
			w.rules.v.Autopay.ChargeOn = "customer"
			c := w.customer(t, "Harbor & Pine Dental")
			w.autopay(t, c, models.AutopayOn)
			tt.make(t, w, c)
			got, err := w.svc.AutopayNext(t.Context(), w.db, *c)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// Each statement of the day autopay next charges, failed in turn, fails it
// with what was being done.
func TestAutopayNextThatFails(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"the invoices waiting", testsupport.Fault{Op: testsupport.Query, Table: "invoices"},
			"find the invoices autopay waits to charge"},
		{"the subscriptions", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"},
			"find the subscriptions autopay charges"},
		{"their lines", testsupport.Fault{Op: testsupport.Query, Table: "subscription_lines"},
			"read the subscriptions' lines"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.product(t, "web-care", "Website care", 90000)
			harbor := w.customer(t, "Harbor & Pine Dental")
			w.autopay(t, harbor, models.AutopayOn)
			w.charging(t, harbor, "2027-01-01")
			testsupport.Fail(t, w.db, tt.fault)
			_, err := w.svc.AutopayNext(t.Context(), w.db, *harbor)
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
			}
		})
	}
}

// The first charge of each subscription autopay charges is of its first run
// that bills a line, charged on the day it is issued, or on its due date, as
// its customer's autopay says, and for a subscription paused to a day, of
// the run on that day; the soonest first. A subscription autopay does not
// charge, one paused with no day to run again from, and one whose customer
// is archived, pays in another currency or has autopay off, is none of
// autopay's to come.
func TestAutopayFirst(t *testing.T) {
	type arrange = func(t *testing.T, w *world)
	// of is a customer named name, with autopay on, and the subscription
	// autopay charges starting on starts, changed as change says.
	of := func(name, starts string, change func(*testing.T, *world, *models.Customer, models.Subscription)) arrange {
		return func(t *testing.T, w *world) {
			c := w.customer(t, name)
			w.autopay(t, c, models.AutopayOn)
			sub := w.charging(t, c, starts)
			if change != nil {
				change(t, w, c, sub)
			}
		}
	}
	set := func(column string, value any) func(*testing.T, *world, *models.Customer, models.Subscription) {
		return func(t *testing.T, w *world, _ *models.Customer, sub models.Subscription) {
			w.set(t, sub, column, value)
		}
	}
	customer := func(column string, value any) func(*testing.T, *world, *models.Customer, models.Subscription) {
		return func(t *testing.T, w *world, c *models.Customer, _ models.Subscription) {
			if err := w.db.Model(c).Update(column, value).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	tests := []struct {
		name string
		make []arrange
		want []string
	}{
		{"nothing to charge", nil, nil},
		{"a run charged on the day it is issued", []arrange{of("Harbor & Pine Dental", "2027-01-01", nil)},
			[]string{"Harbor & Pine Dental's run of 2027-01-01, charged 2027-01-01"}},
		{"a run charged on its due date", []arrange{
			of("Kestrel Law", "2026-12-15", customer("autopay_charge_on", models.ChargeOnDue)),
		}, []string{"Kestrel Law's run of 2026-12-15, charged 2027-01-14"}},
		{"two customers' runs, the sooner first", []arrange{
			of("Harbor & Pine Dental", "2027-02-01", nil),
			of("Kestrel Law", "2026-12-15", customer("autopay_charge_on", models.ChargeOnDue)),
		}, []string{
			"Kestrel Law's run of 2026-12-15, charged 2027-01-14",
			"Harbor & Pine Dental's run of 2027-02-01, charged 2027-02-01",
		}},
		{"a run the worker has yet to catch up", []arrange{of("Harbor & Pine Dental", today,
			set("next_run_on", "2026-12-01"))}, []string{"Harbor & Pine Dental's run of 2026-12-01, charged 2026-12-01"}},
		{"the first run that bills a line", []arrange{of("Harbor & Pine Dental", "2027-01-01",
			func(t *testing.T, w *world, _ *models.Customer, sub models.Subscription) {
				if err := w.db.Model(&models.SubscriptionLine{}).Where("subscription_id = ?", sub.ID).
					Update("starts_on", "2027-03-10").Error; err != nil {
					t.Fatal(err)
				}
			})}, []string{"Harbor & Pine Dental's run of 2027-04-01, charged 2027-04-01"}},
		{"a subscription paused to a day", []arrange{of("Harbor & Pine Dental", "2027-01-01",
			func(t *testing.T, w *world, _ *models.Customer, sub models.Subscription) {
				w.set(t, sub, "status", models.SubscriptionPaused)
				w.set(t, sub, "paused_until", "2027-03-01")
			})}, []string{"Harbor & Pine Dental's run of 2027-03-01, charged 2027-03-01"}},
		{"a subscription paused with no day to run again from", []arrange{of("Harbor & Pine Dental", "2027-01-01",
			func(t *testing.T, w *world, _ *models.Customer, sub models.Subscription) { w.pausedByAutopay(t, sub) })}, nil},
		{"a subscription autopay does not charge", []arrange{of("Harbor & Pine Dental", "2027-01-01",
			set("charge_itself", false))}, nil},
		{"a subscription that does not send itself", []arrange{of("Harbor & Pine Dental", "2027-01-01",
			set("send_itself", false))}, nil},
		{"a subscription in another currency", []arrange{of("Harbor & Pine Dental", "2027-01-01",
			set("currency", "CAD"))}, nil},
		{"a customer whose autopay is off", []arrange{of("Harbor & Pine Dental", "2027-01-01",
			func(t *testing.T, w *world, c *models.Customer, _ models.Subscription) {
				w.autopay(t, c, models.AutopayOff)
			})},
			nil},
		{"a customer archived", []arrange{of("Harbor & Pine Dental", "2027-01-01", customer("archived_at", now))}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.product(t, "web-care", "Website care", 90000)
			w.rules.v.Autopay.ChargeOn = "customer"
			for _, make := range tt.make {
				make(t, w)
			}
			got, err := w.svc.AutopayFirst(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			var said []string
			for _, r := range got {
				var sub models.Subscription
				if err := w.db.Take(&sub, r.SubscriptionID).Error; err != nil {
					t.Fatal(err)
				}
				var c models.Customer
				if err := w.db.Take(&c, r.CustomerID).Error; err != nil {
					t.Fatal(err)
				}
				if sub.CustomerID != c.ID || r.Name != sub.Name || r.Currency != sub.Currency {
					t.Errorf("%+v is not of %s's %s in %s", r, c.Name, sub.Name, sub.Currency)
				}
				said = append(said, fmt.Sprintf("%s's run of %s, charged %s", c.Name, r.RunOn, r.On))
			}
			if !slices.Equal(said, tt.want) {
				t.Errorf("got %q, want %q", said, tt.want)
			}
		})
	}
}

// Each statement of the first charges of the runs to come, failed in turn,
// fails them with what was being done.
func TestAutopayFirstThatFails(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"the subscriptions", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"},
			"find the subscriptions autopay charges"},
		{"their customers", testsupport.Fault{Op: testsupport.Query, Table: "customers"},
			"find the customers the subscriptions bill"},
		{"their lines", testsupport.Fault{Op: testsupport.Query, Table: "subscription_lines"},
			"read the subscriptions' lines"},
		{"what autopay charges", testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"},
			"find the method autopay charges"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.product(t, "web-care", "Website care", 90000)
			harbor := w.customer(t, "Harbor & Pine Dental")
			w.autopay(t, harbor, models.AutopayOn)
			w.charging(t, harbor, "2027-01-01")
			testsupport.Fail(t, w.db, tt.fault)
			_, err := w.svc.AutopayFirst(t.Context())
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
			}
		})
	}
}
