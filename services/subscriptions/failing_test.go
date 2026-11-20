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
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/testsupport"
)

// named is the subscription called name.
func (l *listed) named(t *testing.T, name string) models.Subscription {
	t.Helper()
	var sub models.Subscription
	if err := l.db.Where("name = ?", name).Take(&sub).Error; err != nil {
		t.Fatal(err)
	}
	return sub
}

// declined writes down an invoice of sub's, numbered number, issued on
// issued, that autopay is retrying after tries declined, the first that day
// and the last on last.
func (w *world) declined(t *testing.T, sub models.Subscription, number, issued string, tries int, last string) {
	t.Helper()
	inv := models.Invoice{
		Number: &number, CustomerID: sub.CustomerID, Status: models.InvoiceDue, IssuedOn: issued, DueOn: issued,
		Currency: sub.Currency, SubscriptionID: &sub.ID, RunOn: &issued, AutopayState: models.AutopayRetrying,
		AutopayTries: tries, AutopayOn: issued, AutopayFirstOn: issued, AutopayLastOn: last,
		CreatedAt: w.clock, UpdatedAt: w.clock,
	}
	if err := w.db.Create(&inv).Error; err != nil {
		t.Fatal(err)
	}
}

// A subscription is failing while autopay is retrying an invoice it made:
// the Failing tab lists those that run again, whatever their status, and its
// count follows the search; each says the invoice, how many tries were
// declined, and the days of the next try and the one after, worked out from
// the retry days set now. The Failing figure counts them, whatever the
// filters, and names whose is tried next; a subscription with two such
// invoices is failing once, for the one tried next. The rail's count is the
// same. One cancelled, or ended, is none of them, though its last invoice is
// still tried: it makes no more for autopay to fail at, and its row says it
// is cancelled.
func TestFailingSubscriptions(t *testing.T) {
	l := newListed(t)
	l.rules.v.Autopay.RetryDays = "3,7,14"
	managed, hosting := l.named(t, "Managed IT"), l.named(t, "Hosting")
	alpine := l.customerOf(t, hosting)
	l.autopay(t, &alpine, models.AutopayOn)
	l.declined(t, managed, "INV-2026-0412", "2026-12-01", 2, "2026-12-04")
	l.declined(t, hosting, "INV-2026-0420", "2026-12-02", 1, "2026-12-02")
	l.declined(t, hosting, "INV-2026-0399", "2026-11-02", 3, "2026-11-09")
	fleet, old := l.named(t, "Fleet dashboard hosting"), l.named(t, "Old hosting")
	fleet, _ = l.cancelledFrom(t, fleet, l.customerOf(t, fleet))
	l.declined(t, fleet, "INV-2026-0430", "2026-11-15", 1, "2026-11-15")
	l.declined(t, old, "INV-2026-0388", "2026-11-09", 1, "2026-11-30")

	names, total := l.list(t, subscriptions.ListOptions{Failing: true})
	if !slices.Equal(names, []string{"Hosting", "Managed IT"}) || total != 2 {
		t.Errorf("failing: %v, %d", names, total)
	}
	found, _, err := l.svc.List(t.Context(), subscriptions.ListOptions{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]*subscriptions.Retrying{}
	for _, f := range found {
		by[f.Subscription.Name] = f.Retrying
	}
	want := subscriptions.Retrying{
		Invoice: "INV-2026-0412", IssuedOn: "2026-12-01", CustomerID: managed.CustomerID, Tries: 2, Next: "2026-12-08",
		Then: "2026-12-15",
	}
	if got := by["Managed IT"]; got == nil || *got != want {
		t.Errorf("Managed IT is retrying %+v, want %+v", got, want)
	}
	if got := by["Hosting"]; got == nil || got.Invoice != "INV-2026-0399" || got.Next != "2026-11-16" ||
		got.Then != "" {
		t.Errorf("Hosting is retrying %+v", got)
	}
	for _, name := range []string{"Website hosting", "Fleet dashboard hosting", "Old hosting"} {
		if got := by[name]; got != nil {
			t.Errorf("%s is retrying %+v", name, got)
		}
	}
	for _, sub := range []models.Subscription{fleet, old} {
		if got, err := l.svc.RetryingOf(t.Context(), sub.ID); err != nil || got != nil {
			t.Errorf("%s's page says it is retrying %+v, %v", sub.Name, got, err)
		}
	}

	counts, err := l.svc.Counts(t.Context(), subscriptions.ListOptions{})
	if err != nil || counts.Failing != 2 {
		t.Errorf("counts %+v, %v", counts, err)
	}
	counts, err = l.svc.Counts(t.Context(), subscriptions.ListOptions{Query: "managed"})
	if err != nil || counts.Failing != 1 {
		t.Errorf("counts searched %+v, %v", counts, err)
	}
	figures, err := l.svc.Figures(t.Context())
	if err != nil || figures.Failing != 2 || figures.Soonest == nil || figures.Soonest.Invoice != "INV-2026-0399" ||
		figures.SoonestCustomer != "Alpine Hosting GmbH" {
		t.Errorf("figures %+v, %v", figures, err)
	}
	if n, err := l.svc.Failing(t.Context()); err != nil || n != 2 {
		t.Errorf("the rail counts %d, %v", n, err)
	}

	// The last try made, by the retry days set now, leaves no next try,
	// which is tried after every one with a day.
	l.rules.v.Autopay.RetryDays = "3"
	figures, err = l.svc.Figures(t.Context())
	if err != nil || figures.Soonest == nil || figures.Soonest.Invoice != "INV-2026-0420" ||
		figures.Soonest.Then != "" {
		t.Errorf("figures cut short %+v, %v", figures.Soonest, err)
	}

	// A subscription's page says the next try of each invoice autopay is
	// retrying, by the days set now: "" for one they leave none for.
	issued, err := l.svc.Issued(t.Context(), hosting, 6)
	if err != nil {
		t.Fatal(err)
	}
	next := map[string]string{}
	for _, inv := range issued.Latest {
		if day, ok := issued.NextTries[inv.ID]; ok {
			next[*inv.Number] = day
		}
	}
	if want := map[string]string{"INV-2026-0420": "2026-12-05", "INV-2026-0399": ""}; !maps.Equal(next, want) {
		t.Errorf("hosting's next tries %v, want %v", next, want)
	}
}

// With no subscription failing, the Failing tab lists none and nothing is
// counted.
func TestNoFailingSubscriptions(t *testing.T) {
	l := newListed(t)
	names, total := l.list(t, subscriptions.ListOptions{Failing: true})
	if len(names) != 0 || total != 0 {
		t.Errorf("failing: %v, %d", names, total)
	}
	if n, err := l.svc.Failing(t.Context()); err != nil || n != 0 {
		t.Errorf("the rail counts %d, %v", n, err)
	}
}

// Each statement reading which subscriptions are failing that fails says
// what it was doing.
func TestFailingSubscriptionsThatFail(t *testing.T) {
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	read := map[string]func(*listed) error{
		"list": func(l *listed) error {
			_, _, err := l.svc.List(t.Context(), subscriptions.ListOptions{Limit: 50})
			return err
		},
		"counts": func(l *listed) error {
			_, err := l.svc.Counts(t.Context(), subscriptions.ListOptions{})
			return err
		},
		"figures": func(l *listed) error {
			_, err := l.svc.Figures(t.Context())
			return err
		},
		"rail": func(l *listed) error {
			_, err := l.svc.Failing(t.Context())
			return err
		},
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		read  string
		says  string
	}{
		{"list: the invoices retried", q("invoices", 0), "list", "find the invoices autopay is retrying"},
		{"counts: the invoices retried", q("invoices", 0), "counts", "find the invoices autopay is retrying"},
		{"counts: counting", q("subscriptions", 2), "counts", "count the subscriptions autopay is failing for"},
		{"figures: the invoices retried", q("invoices", 0), "figures", "find the invoices autopay is retrying"},
		{"figures: whose", q("customers", 1), "figures", "find whose subscription autopay is failing for"},
		{"rail", q("invoices", 0), "rail", "find the invoices autopay is retrying"},
		{"rail: what autopay charges", q("payment_methods", 0), "rail", "find the method autopay charges"},
		{"rail: what was taken off autopay", q("subscriptions", 0), "rail", "find the subscriptions taken off autopay"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newListed(t)
			l.rules.v.Autopay.RetryDays = "3,7,14"
			l.declined(t, l.named(t, "Managed IT"), "INV-2026-0412", "2026-12-01", 2, "2026-12-04")
			testsupport.Fail(t, l.db, tt.fault)
			if err := read[tt.read](l); err == nil || !strings.Contains(err.Error(), tt.says) {
				t.Errorf("got %v, want it to say %q", err, tt.says)
			}
		})
	}
}
