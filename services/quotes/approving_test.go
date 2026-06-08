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

package quotes_test

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/testsupport"
)

// A quote keeps what approving it does: with what it bills once, a deposit
// invoice for a share of its one-time total, worked out on the total as it
// is saved; an invoice for all of it, which is where a quote starts; nothing
// yet; or the subscription's first invoice, for a quote that has one. And
// with what it bills every month, a subscription of the customer's it is
// added to, or one of its own; a quote billing nothing every month is kept
// as starting one of its own, which it never does, and invoices what it
// bills once all at once.
func TestWhatApprovingAQuoteDoes(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	shop := w.subscription(t, c, "Website & online store", nil)
	tests := []struct {
		name string
		edit func(*quotes.Input)
		want string
	}{
		{"as a quote starts", func(*quotes.Input) {}, "invoice 0% = 0, own <nil>"},
		{"a deposit of a quarter", func(in *quotes.Input) { in.OneTimeAs, in.DepositPercent = "deposit", 25 },
			"deposit 25% = 97504, own <nil>"},
		{"nothing yet, a deposit typed and not asked",
			func(in *quotes.Input) { in.OneTimeAs, in.DepositPercent = "later", 25 }, "later 0% = 0, own <nil>"},
		{"added to their subscription", func(in *quotes.Input) { in.MonthlyAs, in.Subscription = "add", shop.ID },
			"invoice 0% = 0, add " + shop.Name},
		{"nothing billed every month", func(in *quotes.Input) {
			in.Lines = in.Lines[:2]
			in.MonthlyAs, in.Subscription = "add", shop.ID
		}, "invoice 0% = 0, own <nil>"},
		{"billed with the subscription", func(in *quotes.Input) { in.OneTimeAs = "subscription" },
			"subscription 0% = 0, own <nil>"},
		{"billed with the next invoice of theirs", func(in *quotes.Input) {
			in.OneTimeAs, in.MonthlyAs, in.Subscription = "subscription", "add", shop.ID
		}, "subscription 0% = 0, add " + shop.Name},
		// With nothing billed every month there is no subscription to bill
		// it with, and it is invoiced at once.
		{"billed with no subscription", func(in *quotes.Input) {
			in.Lines = in.Lines[:2]
			in.OneTimeAs = "subscription"
		}, "invoice 0% = 0, own <nil>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := store(c)
			tt.edit(&in)
			o := w.create(t, w.as("sam"), in)
			if got := approves(w, t, o.Quote); got != tt.want {
				t.Errorf("approving does %q, want %q", got, tt.want)
			}
			page, err := w.svc.Page(t.Context(), o.Quote.Number)
			if err != nil {
				t.Fatal(err)
			}
			if joins := page.Joins != nil; joins != (o.Quote.SubscriptionID != nil) ||
				joins && page.Joins.Subscription.Name != shop.Name {
				t.Errorf("the page has the subscription %+v, want it while one is added to", page.Joins)
			}
		})
	}
}

// approves is what approving q does, as "invoice 25% = 97504, add Website".
func approves(w *world, t *testing.T, q models.Quote) string {
	t.Helper()
	joins := "<nil>"
	if q.SubscriptionID != nil {
		var sub models.Subscription
		if err := w.db.Take(&sub, *q.SubscriptionID).Error; err != nil {
			t.Fatal(err)
		}
		joins = sub.Name
	}
	return fmt.Sprintf("%s %d%% = %d, %s %s", q.OneTimeAs, q.DepositPercent, q.Deposit, q.MonthlyAs, joins)
}

// What approving does is refused under the choice that is wrong: a deposit
// of none or of all of it, a choice nobody offers, and a subscription that
// is not the customer's or cannot take a monthly line.
func TestWhatApprovingDoesRefused(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	other := w.customer(t, "Redtail Outfitters", "Woodstock", "USD")
	theirs := w.subscription(t, other, "Store hosting", nil)
	ended := w.subscription(t, c, "Old hosting", func(s *models.Subscription) {
		s.Status, s.NextRunOn = models.SubscriptionEnded, nil
	})
	yearly := w.subscription(t, c, "Domain renewal", func(s *models.Subscription) { s.EveryUnit = models.EveryYears })
	until := "2027-01-31"
	cancelled := w.subscription(t, c, "Backups", func(s *models.Subscription) {
		s.CancelledAt, s.CancelledBy, s.CancelEndsOn = &now, "Gerald Park", &until
	})
	euros := w.subscription(t, c, "EU hosting", func(s *models.Subscription) { s.Currency = "EUR" })
	// Paused by autopay with no day to run again from, after the day it
	// ends: it makes no invoice again, though it has not ended yet.
	done := w.subscription(t, c, "Launch support", func(s *models.Subscription) {
		ends := "2026-12-01"
		s.Status, s.EndsOn = models.SubscriptionPaused, &ends
	})
	tests := []struct {
		name  string
		edit  func(*quotes.Input)
		field string
		says  string
	}{
		{"a deposit of nothing", func(in *quotes.Input) { in.OneTimeAs = "deposit" }, "deposit_percent",
			"A deposit is 1% to 99% of the one-time total."},
		{"a deposit of all of it", func(in *quotes.Input) { in.OneTimeAs, in.DepositPercent = "deposit", 100 },
			"deposit_percent", "1% to 99%"},
		{"another way with what is billed once", func(in *quotes.Input) { in.OneTimeAs = "half" }, "one_time_as",
			"Approving sends a deposit invoice, invoices all of it, bills it with the subscription, or leaves it to you."},
		{"another way with what is billed every month", func(in *quotes.Input) { in.MonthlyAs = "replace" },
			"monthly_as", "Approving adds it to a subscription, or starts one of its own."},
		{"added to no subscription", func(in *quotes.Input) { in.MonthlyAs = "add" }, "subscription",
			"Choose the subscription it is added to."},
		{"added to none there is", func(in *quotes.Input) { in.MonthlyAs, in.Subscription = "add", 9999 },
			"subscription", "There is no subscription 9999."},
		{"added to another customer's", func(in *quotes.Input) { in.MonthlyAs, in.Subscription = "add", theirs.ID },
			"subscription", "Store hosting is not a subscription of Northwind Cycles's."},
		{"added to one ended", func(in *quotes.Input) { in.MonthlyAs, in.Subscription = "add", ended.ID },
			"subscription", "Old hosting has ended."},
		{"added to one billed yearly", func(in *quotes.Input) { in.MonthlyAs, in.Subscription = "add", yearly.ID },
			"subscription", "Domain renewal is not billed every month, so a monthly line cannot join it."},
		{"added to one cancelled", func(in *quotes.Input) { in.MonthlyAs, in.Subscription = "add", cancelled.ID },
			"subscription", "Backups was cancelled, and ends after January 31, 2027."},
		{"added to one in euros", func(in *quotes.Input) { in.MonthlyAs, in.Subscription = "add", euros.ID },
			"subscription", "EU hosting bills in EUR, and the quote is in USD."},
		{"added to one with no run to come", func(in *quotes.Input) { in.MonthlyAs, in.Subscription = "add", done.ID },
			"subscription", "Launch support makes no more invoices."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := store(c)
			tt.edit(&in)
			_, err := w.svc.Create(t.Context(), w.as("sam"), in)
			e, ok := apierr.As(err)
			if !ok || e.Status != http.StatusUnprocessableEntity || e.Details["field"] != tt.field ||
				!strings.Contains(e.Message, tt.says) {
				t.Fatalf("Create = %v, want it refused on %s, saying %q", err, tt.field, tt.says)
			}
		})
	}
}

// A draft whose deposit alone changes is saved again, its deposit worked out
// anew; sending a quote again works its deposit out on its total as sent,
// and refuses it while the subscription it joins can no longer take it.
func TestChangingWhatApprovingDoes(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	shop := w.subscription(t, c, "Website & online store", nil)
	in := store(c)
	in.MonthlyAs, in.Subscription = "add", shop.ID
	o := w.create(t, w.as("sam"), in)
	in.OneTimeAs, in.DepositPercent = "deposit", 50
	changed, err := w.svc.Change(t.Context(), w.as("sam"), o.Quote.Number, in)
	if err != nil {
		t.Fatal(err)
	}
	if got := approves(w, t, changed.Quote); got != "deposit 50% = 195008, add Website & online store" {
		t.Errorf("changed, approving does %q", got)
	}
	if trail := w.trail(t); len(trail) != 2 || trail[1] != "quotes.draft_changed "+o.Quote.Number {
		t.Errorf("trail = %v, want the deposit's change in it", trail)
	}
	if err := w.db.Model(&shop).Update("status", models.SubscriptionEnded).Error; err != nil {
		t.Fatal(err)
	}
	_, err = w.svc.Send(t.Context(), w.as("sam"), o.Quote.Number, quotes.SendInput{
		To: []string{"owner@example.com"}, Subject: "Your quote", Message: "Here it is.",
	})
	if e, ok := apierr.As(err); !ok || e.Details["field"] != "subscription" {
		t.Errorf("sent while its subscription has ended: %v", err)
	}
}

// The subscription a quote joins that cannot be read is the server's
// failure, as saving the quote and as its page.
func TestWhenTheDatabaseFailsOnWhatApprovingDoes(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	shop := w.subscription(t, c, "Website & online store", nil)
	in := store(c)
	in.MonthlyAs, in.Subscription = "add", shop.ID
	o := w.create(t, w.as("sam"), in)
	tests := []struct {
		name string
		do   func() error
	}{
		{"saving the quote", func() error {
			_, err := w.svc.Create(t.Context(), w.as("sam"), in)
			return err
		}},
		{"its page", func() error {
			_, err := w.svc.Page(t.Context(), o.Quote.Number)
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"})
			err := tt.do()
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "find the subscription") {
				t.Fatalf("got %v, want the failure", err)
			}
			if _, ok := apierr.As(err); ok {
				t.Errorf("the failure %v reads as the client's fault", err)
			}
		})
	}
}
