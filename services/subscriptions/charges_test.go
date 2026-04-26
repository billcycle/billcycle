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
	"maps"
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

// autopay sets c's autopay to status as the payments service would have
// left it: on, it charges a Visa ••4242 they saved in the portal; paused, it
// waits for them to choose another; off, it charges nothing. Each customer's
// autopay is set once.
func (w *world) autopay(t *testing.T, c *models.Customer, status string) {
	t.Helper()
	c.Autopay, c.AutopayMethodID = status, nil
	if status == models.AutopayOn {
		m := models.PaymentMethod{
			CustomerID: c.ID, Provider: "stripe", ProviderMethod: "pm_" + c.Slug, ProviderCustomer: "cus_" + c.Slug,
			Kind: models.MethodCard, CardBrand: "visa", Last4: "4242", ExpMonth: 8, ExpYear: 2028, SavedBy: c.Name,
			CreatedAt: w.clock,
		}
		if err := w.db.Create(&m).Error; err != nil {
			t.Fatal(err)
		}
		c.AutopayMethodID = &m.ID
	}
	if err := w.db.Model(&models.Customer{}).Where("id = ?", c.ID).
		Updates(map[string]any{"autopay": c.Autopay, "autopay_method_id": c.AutopayMethodID}).Error; err != nil {
		t.Fatal(err)
	}
}

// charged is how autopay pays a subscription's invoices as a test reads it:
// its customer's autopay, the method it charges and the day, with whether
// Settings fixes that day; or that each is emailed to pay.
func charged(ch *subscriptions.Charges) string {
	if ch == nil {
		return "emailed to pay"
	}
	method := "no method"
	if ch.Method != nil {
		method = ch.Method.CardBrand + " ••" + ch.Method.Last4
	}
	out := fmt.Sprintf("%s, %s, %s", ch.Status, method, ch.ChargeOn)
	if ch.Fixed {
		out += ", fixed"
	}
	return out
}

// A subscription charges itself only while its customer's autopay is on, or
// paused waiting for another method. While it is off, the editor's switch is
// refused, naming the field, and nothing is saved. One that charges itself
// is read back with how autopay pays it; one emailed to pay, without.
func TestChargeItselfOnlyWhileAutopayIs(t *testing.T) {
	tests := []struct {
		autopay string
		charge  bool
		want    string
	}{
		{models.AutopayOff, false, "emailed to pay"},
		{models.AutopayOff, true, "refused"},
		{models.AutopayOn, true, "on, visa ••4242, issued"},
		{models.AutopayOn, false, "emailed to pay"},
		{models.AutopayPaused, true, "paused, no method, issued"},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s, charging %v", tt.autopay, tt.charge), func(t *testing.T) {
			w := newWorld(t)
			w.product(t, "web-care", "Website care", 90000)
			harbor := w.customer(t, "Harbor & Pine Dental")
			w.autopay(t, harbor, tt.autopay)
			in := care(harbor)
			in.ChargeItself = tt.charge
			one, err := w.svc.Make(t.Context(), sam, in)
			if tt.want == "refused" {
				e, field := refusal(t, err)
				says := "Autopay is off for Harbor & Pine Dental: each invoice is emailed for them to pay until they turn it on."
				if e.Code != apierr.CodeAutopayOff || e.Status != http.StatusConflict || field != "charge_itself" ||
					e.Message != says {
					t.Errorf("refused %s %d %q (%s)", e.Code, e.Status, e.Message, field)
				}
				if n := w.entries(t); n != 0 {
					t.Errorf("%d entries after a refusal", n)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if one.Subscription.ChargeItself != tt.charge || charged(one.Charges) != tt.want {
				t.Errorf("made charging itself %v: %s, want %v: %s", one.Subscription.ChargeItself,
					charged(one.Charges), tt.charge, tt.want)
			}
			got, err := w.svc.Get(t.Context(), one.Subscription.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Subscription.ChargeItself != tt.charge || charged(got.Charges) != tt.want {
				t.Errorf("read back charging itself %v: %s, want %v: %s", got.Subscription.ChargeItself,
					charged(got.Charges), tt.charge, tt.want)
			}
		})
	}
}

// Staff take one subscription off autopay with the editor, and put it back
// on. Each is kept with the change, as it decides whether autopay charges
// the next invoice; a change that leaves it as it was says nothing of it.
// Once the customer's autopay is off, putting it back on is refused.
func TestChangeTurnsChargeItselfOnAndOff(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	harbor := w.customer(t, "Harbor & Pine Dental")
	w.autopay(t, harbor, models.AutopayOn)
	in := care(harbor)
	in.ChargeItself = true
	one := w.make(t, in)

	for _, tt := range []struct {
		name   string
		charge bool
		bills  string
		want   string
		said   any
	}{
		{"off", false, "Managed IT & website care", "emailed to pay", false},
		{"left off", false, "Website care", "emailed to pay", nil},
		{"on again", true, "Website care", "on, visa ••4242, issued", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			in.ChargeItself, in.Name = tt.charge, tt.bills
			got, err := w.svc.Change(t.Context(), sam, one.Subscription.ID, in)
			if err != nil {
				t.Fatal(err)
			}
			if got.Subscription.ChargeItself != tt.charge || charged(got.Charges) != tt.want {
				t.Errorf("changed to charging itself %v: %s, want %v: %s", got.Subscription.ChargeItself,
					charged(got.Charges), tt.charge, tt.want)
			}
			e := w.last(t)
			if e.Action != subscriptions.ActionChanged || e.Details["charge_itself"] != tt.said {
				t.Errorf("recorded %s with charge_itself %v, want %v", e.Action, e.Details["charge_itself"], tt.said)
			}
		})
	}

	// A change to nothing is read back with how autopay pays it, too.
	same, err := w.svc.Change(t.Context(), sam, one.Subscription.ID, in)
	if err != nil || charged(same.Charges) != "on, visa ••4242, issued" {
		t.Errorf("changed to nothing: %v, %v", same, err)
	}

	w.autopay(t, harbor, models.AutopayOff)
	_, err = w.svc.Change(t.Context(), sam, one.Subscription.ID, in)
	if e, field := refusal(t, err); e.Code != apierr.CodeAutopayOff || field != "charge_itself" {
		t.Errorf("refused %s (%s)", e.Code, field)
	}
}

// Autopay charges each invoice on the day its customer chose, the issue date
// or the due date, unless Settings › Autopay fixes one day for everyone. A
// method autopay names but can no longer find is no method.
func TestChargesFollowTheirDay(t *testing.T) {
	tests := []struct {
		name  string
		chose string
		fixed string
		lost  bool
		want  string
	}{
		{"their issue date", models.ChargeOnIssued, "customer", false, "on, visa ••4242, issued"},
		{"their due date", models.ChargeOnDue, "customer", false, "on, visa ••4242, due"},
		{"fixed on the issue date", models.ChargeOnDue, "issued", false, "on, visa ••4242, issued, fixed"},
		{"fixed on the due date", models.ChargeOnIssued, "due", false, "on, visa ••4242, due, fixed"},
		{"a method lost", models.ChargeOnIssued, "customer", true, "on, no method, issued"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.product(t, "web-care", "Website care", 90000)
			harbor := w.customer(t, "Harbor & Pine Dental", func(c *models.Customer) { c.AutopayChargeOn = tt.chose })
			w.autopay(t, harbor, models.AutopayOn)
			in := care(harbor)
			in.ChargeItself = true
			one := w.make(t, in)
			w.rules.v.Autopay.ChargeOn = tt.fixed
			if tt.lost {
				if err := w.db.Where("id = ?", *harbor.AutopayMethodID).Delete(&models.PaymentMethod{}).Error; err != nil {
					t.Fatal(err)
				}
			}
			got, err := w.svc.Get(t.Context(), one.Subscription.ID)
			if err != nil {
				t.Fatal(err)
			}
			if charged(got.Charges) != tt.want {
				t.Errorf("charged %s, want %s", charged(got.Charges), tt.want)
			}
		})
	}
}

// The list is filtered to the subscriptions that charge themselves, or to
// those emailed to pay, and its tabs count them so. Each that charges itself
// while its customer's autopay is on or paused comes with how autopay pays
// it; the rest are emailed to pay.
func TestListedByAutopay(t *testing.T) {
	l := newListed(t)
	for _, tt := range []struct {
		autopay string
		want    []string
		counts  subscriptions.Counts
	}{
		{subscriptions.AutopayCharged, []string{"Hosting", "Managed IT", "Backups"},
			subscriptions.Counts{All: 3, Active: 2, Paused: 1}},
		{subscriptions.AutopayEmailed, []string{"Website hosting", "Fleet dashboard hosting", "Old hosting"},
			subscriptions.Counts{All: 3, Active: 1, Scheduled: 1, Ended: 1}},
	} {
		t.Run(tt.autopay, func(t *testing.T) {
			got, total := l.list(t, subscriptions.ListOptions{Autopay: tt.autopay})
			if !slices.Equal(got, tt.want) || total != int64(len(tt.want)) {
				t.Errorf("listed %q of %d, want %q", got, total, tt.want)
			}
			counts, err := l.svc.Counts(t.Context(), subscriptions.ListOptions{Autopay: tt.autopay})
			if err != nil {
				t.Fatal(err)
			}
			if counts != tt.counts {
				t.Errorf("counts %+v, want %+v", counts, tt.counts)
			}
		})
	}

	found, _, err := l.svc.List(t.Context(), subscriptions.ListOptions{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range found {
		got[f.Subscription.Name] = charged(f.Charges)
	}
	want := map[string]string{
		"Hosting": "paused, no method, issued", "Website hosting": "emailed to pay",
		"Fleet dashboard hosting": "emailed to pay", "Managed IT": "on, visa ••4242, issued",
		"Backups": "paused, no method, issued", "Old hosting": "emailed to pay",
	}
	if !maps.Equal(got, want) {
		t.Errorf("charged %v\nwant %v", got, want)
	}
}

// The subscriptions autopay may pay are the customer's that have not ended,
// in the portal's order, each with the invoice its next run will make.
func TestBilling(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	harbor := w.customer(t, "Harbor & Pine Dental")
	backups := w.subscribeFor(t, harbor, from(today), named("Backups"))
	w.subscribeFor(t, harbor, from(today))
	support := w.subscribeFor(t, harbor, from("2027-01-01"), named("Support"))
	w.subscribeFor(t, harbor, from("2027-02-01"), named("Website hosting"))
	w.subscribe(t, "Juniper Ridge Veterinary", from(today))
	w.set(t, backups, "status", models.SubscriptionEnded)
	w.set(t, backups, "next_run_on", nil)
	w.runDue(t, today)
	w.set(t, support, "status", models.SubscriptionPaused)
	w.set(t, support, "paused_until", "2027-03-15")

	got, err := w.svc.Billing(t.Context(), *harbor)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Managed IT & website care (active), next 2027-01-08: Website care, January 2027, 95000 due 2027-02-07; " +
			"paid 0 for 0",
		"Website hosting (scheduled), next 2027-02-01: Website care, February 2027, 95000 due 2027-03-03; paid 0 for 0",
		"Support (paused), next 2027-04-01: Website care, April 2027, 95000 due 2027-05-01; paid 0 for 0",
	}
	if said := shown(got); !slices.Equal(said, want) {
		t.Fatalf("autopay may pay:\n%s\nwant\n%s", strings.Join(said, "\n"), strings.Join(want, "\n"))
	}
}

// Reading the method autopay charges, failed, is an error that says so, and
// leaves the subscriptions and the trail as they were: a save that reads it
// back is all written or none of it. So is reading the subscriptions autopay
// may pay.
func TestReadingWhatAutopayChargesThatFails(t *testing.T) {
	type call func(t *testing.T, w *world, one *subscriptions.One) error
	charging := func(c *models.Customer) subscriptions.Input {
		in := care(c)
		in.ChargeItself = true
		return in
	}
	makeOne := func(t *testing.T, w *world, one *subscriptions.One) error {
		_, err := w.svc.Make(t.Context(), sam, charging(&one.Customer))
		return err
	}
	change := func(t *testing.T, w *world, one *subscriptions.One) error {
		in := charging(&one.Customer)
		in.Name = "Website care"
		_, err := w.svc.Change(t.Context(), sam, one.Subscription.ID, in)
		return err
	}
	same := func(t *testing.T, w *world, one *subscriptions.One) error {
		_, err := w.svc.Change(t.Context(), sam, one.Subscription.ID, charging(&one.Customer))
		return err
	}
	get := func(t *testing.T, w *world, one *subscriptions.One) error {
		_, err := w.svc.Get(t.Context(), one.Subscription.ID)
		return err
	}
	list := func(t *testing.T, w *world, _ *subscriptions.One) error {
		_, _, err := w.svc.List(t.Context(), subscriptions.ListOptions{Limit: 10})
		return err
	}
	billing := func(t *testing.T, w *world, one *subscriptions.One) error {
		_, err := w.svc.Billing(t.Context(), one.Customer)
		return err
	}
	methods := testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    call
		says  string
	}{
		{"make", methods, makeOne, "read the methods autopay charges"},
		{"change", methods, change, "read the methods autopay charges"},
		{"change to nothing", methods, same, "read the methods autopay charges"},
		{"get", methods, get, "read the methods autopay charges"},
		{"list", methods, list, "read the methods autopay charges"},
		{"billing", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"}, billing,
			"list the customer's subscriptions"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.product(t, "web-care", "Website care", 90000)
			harbor := w.customer(t, "Harbor & Pine Dental")
			w.autopay(t, harbor, models.AutopayOn)
			one := w.make(t, charging(harbor))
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
			})
			if after := w.snapshot(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}
