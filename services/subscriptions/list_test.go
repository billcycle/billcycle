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
	"slices"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/subscriptions"
)

// listed is the world the list tests read: six subscriptions for four
// customers, in each status, two in euros. Harbor & Pine's autopay is on and
// Alpine's paused, and three of theirs charge themselves.
type listed struct {
	*world
	names map[uint64]string
}

func newListed(t *testing.T) *listed {
	t.Helper()
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	l := &listed{world: w, names: map[uint64]string{}}
	harbor := w.customer(t, "Harbor & Pine Dental")
	copperline := w.customer(t, "Copperline Logistics")
	juniper := w.customer(t, "Juniper Ridge Veterinary")
	alpine := w.customer(t, "Alpine Hosting GmbH", func(c *models.Customer) { c.Currency = "EUR" })
	add := func(c *models.Customer, name, starts string, price int64, every int, status string) models.Subscription {
		in := care(c)
		in.Name, in.StartsOn, in.EveryCount = name, starts, every
		in.Lines = in.Lines[1:2]
		in.Lines[0].UnitPrice = price
		one := w.make(t, in)
		if status != models.SubscriptionScheduled {
			w.set(t, one.Subscription, "status", status)
		}
		if status == models.SubscriptionEnded {
			w.set(t, one.Subscription, "next_run_on", nil)
		}
		l.names[one.Subscription.ID] = name
		return one.Subscription
	}
	managed := add(harbor, "Managed IT", "2027-01-01", 95000, 1, models.SubscriptionActive)
	add(copperline, "Fleet dashboard hosting", "2026-12-15", 145000, 1, models.SubscriptionActive)
	add(juniper, "Website hosting", "2026-12-10", 4500, 1, models.SubscriptionScheduled)
	add(harbor, "Old hosting", "2026-12-09", 99000, 1, models.SubscriptionEnded)
	hosting := add(alpine, "Hosting", "2026-12-10", 30000, 3, models.SubscriptionActive)
	backups := add(alpine, "Backups", "2027-02-01", 12000, 1, models.SubscriptionPaused)
	// Autopay charges Harbor & Pine's Managed IT but not the hosting that
	// ended before they turned it on; Alpine's waits for another method.
	w.autopay(t, harbor, models.AutopayOn)
	w.autopay(t, alpine, models.AutopayPaused)
	for _, sub := range []models.Subscription{managed, hosting, backups} {
		w.set(t, sub, "charge_itself", true)
	}
	return l
}

func (l *listed) list(t *testing.T, o subscriptions.ListOptions) ([]string, int64) {
	t.Helper()
	if o.Limit == 0 {
		o.Limit = 50
	}
	found, total, err := l.svc.List(t.Context(), o)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range found {
		if f.Customer.ID != f.Subscription.CustomerID {
			t.Errorf("%s listed with customer %d", f.Subscription.Name, f.Customer.ID)
		}
		names = append(names, f.Subscription.Name)
	}
	return names, total
}

// A list follows its status, customer and search, in the order chosen, ended
// ones last, a page at a time; the tabs' counts follow the customer and the
// search but not the status.
func TestList(t *testing.T) {
	l := newListed(t)
	tests := []struct {
		name  string
		o     subscriptions.ListOptions
		want  []string
		total int64
	}{
		{"every one, the next to run first", subscriptions.ListOptions{},
			[]string{"Hosting", "Website hosting", "Fleet dashboard hosting", "Managed IT", "Backups", "Old hosting"}, 6},
		{"the largest first", subscriptions.ListOptions{Sort: subscriptions.SortLargest},
			[]string{"Fleet dashboard hosting", "Managed IT", "Backups", "Hosting", "Website hosting", "Old hosting"}, 6},
		{"by customer", subscriptions.ListOptions{Sort: subscriptions.SortCustomer},
			[]string{"Backups", "Hosting", "Fleet dashboard hosting", "Managed IT", "Website hosting", "Old hosting"}, 6},
		{"active", subscriptions.ListOptions{Status: models.SubscriptionActive},
			[]string{"Hosting", "Fleet dashboard hosting", "Managed IT"}, 3},
		{"ended", subscriptions.ListOptions{Status: models.SubscriptionEnded}, []string{"Old hosting"}, 1},
		{"a customer's", subscriptions.ListOptions{Customer: "harbor-and-pine-dental"},
			[]string{"Managed IT", "Old hosting"}, 2},
		{"found by name or customer, whatever its case", subscriptions.ListOptions{Query: "HOSTING"},
			[]string{"Hosting", "Website hosting", "Fleet dashboard hosting", "Backups", "Old hosting"}, 5},
		{"found by customer", subscriptions.ListOptions{Query: "juniper"}, []string{"Website hosting"}, 1},
		{"a page", subscriptions.ListOptions{Limit: 2, Offset: 2}, []string{"Fleet dashboard hosting", "Managed IT"}, 6},
		{"nothing found", subscriptions.ListOptions{Query: "nothing like it"}, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, total := l.list(t, tt.o)
			if !slices.Equal(got, tt.want) || total != tt.total {
				t.Errorf("listed %q of %d, want %q of %d", got, total, tt.want, tt.total)
			}
		})
	}

	counts, err := l.svc.Counts(t.Context(), subscriptions.ListOptions{Status: models.SubscriptionEnded})
	if err != nil {
		t.Fatal(err)
	}
	if counts != (subscriptions.Counts{All: 6, Active: 3, Scheduled: 1, Paused: 1, Ended: 1}) {
		t.Errorf("counts %+v", counts)
	}
	counts, err = l.svc.Counts(t.Context(), subscriptions.ListOptions{Customer: "harbor-and-pine-dental", Query: "IT"})
	if err != nil {
		t.Fatal(err)
	}
	if counts != (subscriptions.Counts{All: 1, Active: 1}) {
		t.Errorf("counts %+v", counts)
	}
}

// Each listed says how many invoices its runs issued this year where the
// business is: one sent today counts, one issued last year and a draft do
// not.
func TestListCountsEachOnesInvoicesThisYear(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	c := w.customer(t, "Harbor & Pine Dental")
	sent := w.make(t, care(c)).Subscription
	drafted := care(c)
	drafted.Name, drafted.SendItself = "Backups", false
	draft := w.make(t, drafted).Subscription
	for _, id := range []uint64{sent.ID, draft.ID} {
		if err := w.svc.RunNow(t.Context(), sam, id); err != nil {
			t.Fatal(err)
		}
	}
	counted := func() map[string]int64 {
		t.Helper()
		found, _, err := w.svc.List(t.Context(), subscriptions.ListOptions{Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]int64{}
		for _, l := range found {
			out[l.Subscription.Name] = l.ThisYear
		}
		return out
	}
	if got := counted(); got["Managed IT & website care"] != 1 || got["Backups"] != 0 {
		t.Errorf("this year %v, want the one sent today counted, and not the draft", got)
	}
	if err := w.db.Model(&models.Invoice{}).Where("subscription_id = ?", sent.ID).
		Update("issued_on", "2025-12-31").Error; err != nil {
		t.Fatal(err)
	}
	if got := counted(); got["Managed IT & website care"] != 0 {
		t.Errorf("this year %v, want last year's left out", got)
	}
}

// A list is of a status there is, in an order there is, filtered by autopay
// as it can be.
func TestListRefuses(t *testing.T) {
	l := newListed(t)
	for _, tt := range []struct {
		o     subscriptions.ListOptions
		field string
		says  string
	}{
		{subscriptions.ListOptions{Status: "retired"}, "status",
			`There is no status "retired": it is active, scheduled, paused, ended or cancelled, or left out for every ` +
				`subscription.`},
		{subscriptions.ListOptions{Sort: "oldest"}, "sort", `There is no order "oldest": it is next, largest or customer.`},
		{subscriptions.ListOptions{Autopay: "sometimes"}, "autopay",
			`There is no autopay filter "sometimes": it is charged or emailed, or left out for both.`},
	} {
		_, _, err := l.svc.List(t.Context(), tt.o)
		e, field := refusal(t, err)
		if e.Code != apierr.CodeValidation || field != tt.field || e.Message != tt.says {
			t.Errorf("refused %q (%s), want %q (%s)", e.Message, field, tt.says, tt.field)
		}
	}
}

// Monthly recurring adds up the active subscriptions' monthly shares in the
// business's currency, the others' apart, and so does the share of it
// autopay is set to collect, from those that charge themselves; the next run is the first day a
// scheduled or active one runs, with how many run then and what they bill in
// each currency, the business's first.
func TestFigures(t *testing.T) {
	l := newListed(t)
	got, err := l.svc.Figures(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := `{"Currency":"USD","Monthly":240000,"Active":3,"Others":[{"Currency":"EUR","Amount":10000}],` +
		`"AutopayCount":2,"AutopayMonthly":95000,"AutopayOthers":[{"Currency":"EUR","Amount":10000}],` +
		`"Cancelled":0,"CancelledEnds":null,"Next":{"On":"2026-12-10","Count":2,"Amounts":[{"Currency":"USD","Amount":4500},{"Currency":"EUR","Amount":30000}]},` +
		`"Failing":0,"Soonest":null,"SoonestCustomer":""}`
	if said(t, got) != want {
		t.Errorf("figures %s\nwant %s", said(t, got), want)
	}

	w := newWorld(t)
	got, err = w.svc.Figures(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if said(t, got) != `{"Currency":"USD","Monthly":0,"Active":0,"Others":[],"AutopayCount":0,"AutopayMonthly":0,`+
		`"AutopayOthers":[],"Cancelled":0,"CancelledEnds":null,"Next":null,"Failing":0,"Soonest":null,"SoonestCustomer":""}` {
		t.Errorf("figures with none %s", said(t, got))
	}
}
