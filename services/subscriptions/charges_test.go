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
	"cmp"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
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
	if status == models.AutopayOn {
		w.autopayBy(t, c, models.PaymentMethod{
			Kind: models.MethodCard, CardBrand: "visa", Last4: "4242", ExpMonth: 8, ExpYear: 2028,
		})
		return
	}
	c.Autopay, c.AutopayMethodID = status, nil
	w.keepAutopay(t, c)
}

// autopayBy has c's autopay on, charging m, which they saved in the portal.
func (w *world) autopayBy(t *testing.T, c *models.Customer, m models.PaymentMethod) {
	t.Helper()
	m.CustomerID, m.Provider, m.ProviderMethod, m.ProviderCustomer = c.ID, "stripe", "pm_"+c.Slug, "cus_"+c.Slug
	m.SavedBy, m.CreatedAt = c.Name, w.clock
	if err := w.db.Create(&m).Error; err != nil {
		t.Fatal(err)
	}
	c.Autopay, c.AutopayMethodID = models.AutopayOn, &m.ID
	w.keepAutopay(t, c)
}

// keepAutopay writes down c's autopay as c has it.
func (w *world) keepAutopay(t *testing.T, c *models.Customer) {
	t.Helper()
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
		method = cmp.Or(ch.Method.CardBrand, ch.Method.BankName) + " ••" + ch.Method.Last4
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
// method autopay names but can no longer find is no method: it is paused,
// waiting for another.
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
		{"a method lost", models.ChargeOnIssued, "customer", true, "paused, no method, issued"},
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
		{"make", methods, makeOne, "find the method autopay charges"},
		{"change", methods, change, "find the method autopay charges"},
		{"change to nothing", methods, same, "find the method autopay charges"},
		{"get", methods, get, "find the method autopay charges"},
		{"list", methods, list, "find the method autopay charges"},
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

// banked is a customer whose autopay charges a bank account, with a monthly
// subscription it charges, which has made today's invoice: declined once, it
// is tried again in three days, unless Settings keeps autopay from it.
func banked(t *testing.T) (*world, *models.Customer, models.Subscription) {
	t.Helper()
	w := newWorld(t)
	w.rules.v.Autopay.BankAccounts, w.rules.v.Autopay.RetryDays = true, "3,7,14"
	w.product(t, "web-care", "Website care", 90000)
	harbor := w.customer(t, "Harbor & Pine Dental")
	w.autopayBy(t, harbor, models.PaymentMethod{Kind: models.MethodBankAccount, BankName: "Chase", Last4: "6789"})
	sub := w.charging(t, harbor, today)
	w.runDue(t, today)
	w.autopays(t, w.invoicesOf(t, sub.ID)[0], map[string]any{
		"autopay_state": models.AutopayRetrying, "autopay_tries": 1, "autopay_first_on": today, "autopay_last_on": today,
	})
	return w, harbor, w.sub(t, sub.ID)
}

// While Settings keeps autopay from the bank account a customer chose, their
// subscription reads as any whose customer's autopay is paused, waiting for
// another method: on its page and the list, with no method; Home's next runs
// count none of its runs as charged; no charge of its runs is to come, for
// the email before each, for Coming up or for Settings › Server; and the
// invoice it sent is the customer's to pay, on its page and in the portal,
// with no try to come, so the subscription is not failing. Once Settings lets
// autopay charge the account again, all of it is as it was.
func TestASubscriptionAutopayNoLongerCharges(t *testing.T) {
	charging := map[string]string{
		"its page": "on: on, Chase ••6789, issued", "the list": "on, Chase ••6789, issued",
		"next runs": "2027-01-01: 1, USD 95000, 1 charged", "before a charge": "1", "coming up": "1", "first": "1",
		"its invoice": "retrying, next 2026-12-11", "the portal": "to charge 2026-12-11", "failing": "1, on its page true",
	}
	left := map[string]string{
		"its page": "paused: paused, no method, issued", "the list": "paused, no method, issued",
		"next runs": "2027-01-01: 1, USD 95000, 0 charged", "before a charge": "0", "coming up": "0", "first": "0",
		"its invoice": "stopped, next ", "the portal": "nothing to charge", "failing": "0, on its page false",
	}
	tests := []struct {
		name string
		// banks are what Settings › Autopay says, one after another, of
		// charging bank accounts.
		banks []bool
		want  map[string]string
	}{
		{"the setting on", []bool{true}, charging},
		{"the setting off", []bool{false}, left},
		{"off and on again", []bool{false, true}, charging},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, harbor, sub := banked(t)
			for _, on := range tt.banks {
				w.rules.v.Autopay.BankAccounts = on
			}
			ok := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			got := map[string]string{"next runs": strings.Join(w.upcoming(t, 1), "; ")}

			one, err := w.svc.Get(t.Context(), sub.ID)
			ok(err)
			got["its page"] = one.Autopay + ": " + charged(one.Charges)
			listed, _, err := w.svc.List(t.Context(), subscriptions.ListOptions{Limit: 10})
			ok(err)
			got["the list"] = charged(listed[0].Charges)

			before, err := w.svc.AutopayComing(t.Context(), "2027-01-01")
			ok(err)
			coming, err := w.svc.AutopayCharges(t.Context(), today, "2027-01-31")
			ok(err)
			first, err := w.svc.AutopayFirst(t.Context())
			ok(err)
			got["before a charge"], got["coming up"], got["first"] =
				strconv.Itoa(len(before)), strconv.Itoa(len(coming)), strconv.Itoa(len(first))

			issued, err := w.svc.Issued(t.Context(), sub, 5)
			ok(err)
			got["its invoice"] = issued.Latest[0].AutopayState + ", next " + issued.NextTries[issued.Latest[0].ID]
			theirs, err := w.svc.PortalOne(t.Context(), *harbor, sub.ID)
			ok(err)
			got["the portal"] = "nothing to charge"
			if theirs.Pending != nil {
				got["the portal"] = "to charge " + theirs.Pending.On
			}
			failing, err := w.svc.Failing(t.Context())
			ok(err)
			retrying, err := w.svc.RetryingOf(t.Context(), sub.ID)
			ok(err)
			got["failing"] = fmt.Sprintf("%d, on its page %v", failing, retrying != nil)

			if !maps.Equal(got, tt.want) {
				t.Errorf("it reads\n%v\nwant\n%v", got, tt.want)
			}
			if kept := w.invoicesOf(t, sub.ID)[0].AutopayState; kept != models.AutopayRetrying {
				t.Errorf("its invoice is kept as %q", kept)
			}
		})
	}
}

// Without the payments, which say what autopay charges now, the invoices a
// subscription issued read as they are kept.
func TestItsInvoicesWithoutThePayments(t *testing.T) {
	w, _, sub := banked(t)
	svc := subscriptions.New(w.db, w.rules, w.invoices, subscriptions.Options{Now: func() time.Time { return w.clock }},
		testsupport.Logger())
	issued, err := svc.Issued(t.Context(), sub, 5)
	if err != nil {
		t.Fatal(err)
	}
	if got := issued.Latest[0].AutopayState; got != models.AutopayRetrying {
		t.Errorf("its invoice reads %q, want %q, as it is kept", got, models.AutopayRetrying)
	}
}

// Each reading of a subscription that goes by what autopay charges now fails
// when that cannot be read, saying so.
func TestWhatAutopayChargesCannotBeRead(t *testing.T) {
	reads := map[string]func(w *world, c models.Customer, sub models.Subscription) error{
		"next runs": func(w *world, _ models.Customer, _ models.Subscription) error {
			_, err := w.svc.Upcoming(t.Context(), 4)
			return err
		},
		"its invoices": func(w *world, _ models.Customer, sub models.Subscription) error {
			_, err := w.svc.Issued(t.Context(), sub, 5)
			return err
		},
		"the portal": func(w *world, c models.Customer, sub models.Subscription) error {
			_, err := w.svc.PortalOne(t.Context(), c, sub.ID)
			return err
		},
	}
	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			w, harbor, sub := banked(t)
			testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"})
			if err := read(w, *harbor, sub); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), "find the method autopay charges") {
				t.Errorf("got %v, want the failure", err)
			}
		})
	}
}
