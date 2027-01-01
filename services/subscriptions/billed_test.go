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

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/testsupport"
)

// line is a line billing amount at each run, from the run on starts ("" for
// the next), or once.
func line(name string, amount int64, starts string, once bool) models.SubscriptionLine {
	l := models.SubscriptionLine{Kind: models.LineItem, Description: name, Quantity: 1000, UnitPrice: amount,
		Amount: amount, Once: once}
	if starts != "" {
		l.StartsOn = &starts
	}
	return l
}

// names are the descriptions of lines.
func names(lines []models.SubscriptionLine) []string {
	out := []string{}
	for _, l := range lines {
		out = append(out, l.Description)
	}
	return out
}

// A run bills each line from its start, and a line billed once only at the
// first run on or after its start, or the next run for one with none.
func TestWhatEachRunBills(t *testing.T) {
	lines := []models.SubscriptionLine{
		line("Care", 7900, "", false),
		line("Setup", 60000, "", true),
		line("Seats", 39000, "2027-02-01", false),
		line("Cabling", 50000, "2027-02-01", true),
	}
	tests := []struct {
		on, before string
		want       []string
	}{
		{"2027-01-01", "", []string{"Care", "Setup"}},
		{"2027-02-01", "2027-01-01", []string{"Care", "Seats", "Cabling"}},
		{"2027-03-01", "2027-02-01", []string{"Care", "Seats"}},
		// The next run, late: everything started bills, each once-line too.
		{"2027-03-01", "", []string{"Care", "Setup", "Seats", "Cabling"}},
	}
	for _, tt := range tests {
		t.Run(tt.on+" after "+tt.before, func(t *testing.T) {
			if got := names(subscriptions.BilledAt(lines, tt.on, tt.before)); !slices.Equal(got, tt.want) {
				t.Errorf("billed %v, want %v", got, tt.want)
			}
		})
	}

	runs := []subscriptions.Run{{On: "2027-01-01"}, {On: "2027-02-01"}, {On: "2027-03-01"}}
	got := subscriptions.Bills(runs, lines)
	want := []subscriptions.Billing{
		{Run: runs[0], Amount: 67900, Once: 60000},
		{Run: runs[1], Amount: 96900, Once: 50000},
		{Run: runs[2], Amount: 46900},
	}
	if !slices.Equal(got, want) {
		t.Errorf("bills %+v, want %+v", got, want)
	}
	if got := names(subscriptions.Recurring(lines)); !slices.Equal(got, []string{"Care", "Seats"}) {
		t.Errorf("recurring %v", got)
	}
}

// added adds lines to the subscription with id, after its own, as a quote's
// approval would.
func (w *world) added(t *testing.T, id uint64, lines ...models.SubscriptionLine) {
	t.Helper()
	var n int64
	if err := w.db.Model(&models.SubscriptionLine{}).Where("subscription_id = ?", id).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	for i := range lines {
		lines[i].SubscriptionID, lines[i].LineNo = id, int(n)+i+1
	}
	if err := w.db.Create(&lines).Error; err != nil {
		t.Fatal(err)
	}
}

// linesOf are the lines of the subscription with id, in their order.
func (w *world) linesOf(t *testing.T, id uint64) []models.SubscriptionLine {
	t.Helper()
	var out []models.SubscriptionLine
	if err := w.db.Where("subscription_id = ?", id).Order("line_no").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// billedLines are the descriptions and line numbers of an invoice's lines.
func (w *world) billedLines(t *testing.T, inv models.Invoice) []string {
	t.Helper()
	var lines []models.InvoiceLine
	if err := w.db.Where("invoice_id = ?", inv.ID).Order("line_no").Find(&lines).Error; err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, l := range lines {
		out = append(out, string(rune('0'+l.LineNo))+" "+l.Description)
	}
	return out
}

// The runs bill each line from its start, a setup billed once with the first
// and then taken off, numbering each invoice's lines afresh; what each run
// to come bills is told the same way.
func TestARunBillsEachLineFromItsStart(t *testing.T) {
	w := newWorld(t)
	one := w.due(t)
	id := one.Subscription.ID
	w.added(t, id, line("Website setup", 60000, "", true), line("Seats", 39000, "2027-01-01", false))

	next := subscriptions.Bills(subscriptions.Next(w.sub(t, id), 3), w.linesOf(t, id))
	if next[0].Amount != 155000 || next[0].Once != 60000 || next[1].Amount != 134000 || next[1].Once != 0 {
		t.Errorf("runs to come %+v", next)
	}

	w.runDue(t, today)
	invs := w.invoicesOf(t, id)
	if got := w.billedLines(t, invs[0]); !slices.Equal(got, []string{
		"1 Website care, December 2026", "2 Changes", "3 Loyalty discount", "4 Website setup",
	}) || invs[0].Subtotal != 155000 {
		t.Errorf("the first run billed %v, %d", got, invs[0].Subtotal)
	}
	if got := names(w.linesOf(t, id)); !slices.Equal(got, []string{
		"Website care, {month} {year}", "Changes", "Loyalty discount", "Seats",
	}) {
		t.Errorf("after it, the subscription bills %v", got)
	}

	w.clock = w.clock.AddDate(0, 0, 24)
	w.runDue(t, "2027-01-01")
	invs = w.invoicesOf(t, id)
	if got := w.billedLines(t, invs[1]); len(invs) != 2 || !slices.Equal(got, []string{
		"1 Website care, January 2027", "2 Changes", "3 Loyalty discount", "4 Seats",
	}) {
		t.Errorf("January's run billed %v", got)
	}
}

// A run on a day before every line starts has nothing to bill: the worker
// moves it on past it, as a skipped run, and Run now says why it cannot.
func TestARunWithNothingStarted(t *testing.T) {
	w := newWorld(t)
	one := w.due(t)
	id := one.Subscription.ID
	if err := w.db.Model(&models.SubscriptionLine{}).Where("subscription_id = ?", id).
		Update("starts_on", "2027-02-01").Error; err != nil {
		t.Fatal(err)
	}
	if err := w.svc.RunNow(t.Context(), sam, id); err == nil {
		t.Error("Run now made a run with nothing to bill")
	}
	if pass := w.runDue(t, today); pass != (subscriptions.Pass{}) {
		t.Errorf("the pass %+v, want nothing made", pass)
	}
	sub := w.sub(t, id)
	if day(sub.NextRunOn) != "2027-01-01" || sub.Runs != 0 || len(w.invoicesOf(t, id)) != 0 ||
		sub.Status != models.SubscriptionScheduled || sub.StartsOn != "2027-01-01" {
		t.Errorf("%s from %s, next %s after %d runs", sub.Status, sub.StartsOn, day(sub.NextRunOn), sub.Runs)
	}
	coming, err := w.svc.Coming(t.Context(), 40*24*time.Hour)
	if err != nil || len(coming) != 0 {
		t.Errorf("coming up %d, %v, want none before February", len(coming), err)
	}
}

// Saving a subscription in its editor keeps the lines it bills once, after
// the editor's, and each line's start, which the editor does not show.
func TestSavingKeepsWhatTheEditorDoesNotShow(t *testing.T) {
	w := newWorld(t)
	one := w.due(t)
	id := one.Subscription.ID
	w.added(t, id, line("Website setup", 60000, "", true), line("Seats", 39000, "2027-01-01", false))
	lines := w.linesOf(t, id)
	c := w.customerOf(t, one.Subscription)
	in := care(&c)
	in.StartsOn = today
	in.Lines = append(in.Lines[:1], invoices.LineInput{Description: "Seats", Quantity: 1000, UnitPrice: 39000})
	in.Kept = []uint64{lines[0].ID, lines[4].ID}
	got, err := w.svc.Change(t.Context(), sam, id, in)
	if err != nil {
		t.Fatal(err)
	}
	kept := w.linesOf(t, id)
	if !slices.Equal(names(kept), []string{"Website care, {month} {year}", "Seats", "Website setup"}) ||
		kept[1].StartsOn == nil || *kept[1].StartsOn != "2027-01-01" || !kept[2].Once || kept[2].LineNo != 3 ||
		got.Subscription.Amount != 129000 || len(got.Lines) != 3 {
		t.Errorf("kept %+v, amount %d", kept, got.Subscription.Amount)
	}
}

// Keeping the lines billed once through a save, and taking them off after
// the run that billed them, each fail as a whole when the database does.
func TestWhatIsBilledOnceWhenTheDatabaseFails(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    func(t *testing.T, w *world, one *subscriptions.One) error
		says  string
	}{
		{"saving", testsupport.Fault{Op: testsupport.Create, Table: "subscription_lines", After: 1},
			func(t *testing.T, w *world, one *subscriptions.One) error {
				in := care(&one.Customer)
				in.StartsOn, in.Name = today, "Website care"
				_, err := w.svc.Change(t.Context(), sam, one.Subscription.ID, in)
				return err
			}, "keep the lines the subscription bills once"},
		{"running", testsupport.Fault{Op: testsupport.Delete, Table: "subscription_lines"},
			func(t *testing.T, w *world, _ *subscriptions.One) error {
				_, err := w.svc.RunDue(t.Context(), today)
				return err
			}, "take off the lines the run billed once"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			one := w.due(t)
			w.added(t, one.Subscription.ID, line("Website setup", 60000, "", true))
			before := w.snapshot(t)
			// The fault holds for the subtest alone, so that what is there
			// afterwards can be read.
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(t, w, one)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("err %v, want the database's, saying %q", err, tt.says)
				}
			})
			if after := w.snapshot(t); after != before {
				t.Errorf("changed:\n%s\nwas:\n%s", after, before)
			}
		})
	}
}

// The runs a quote's start can move to are the later runs of the year to
// come, while no run has billed what it started: for a subscription of
// its own, while it is to start, and for lines it added to one, while
// they start no sooner than its next run. A quote that added nothing has
// none to move.
func TestTheRunsAStartCanMoveTo(t *testing.T) {
	jan, feb, quote, other := "2027-01-01", "2027-02-01", uint64(7), uint64(8)
	sub := func(status string, of *uint64) models.Subscription {
		return models.Subscription{
			Status: status, EveryCount: 1, EveryUnit: models.EveryMonths, OnDay: 1, StartsOn: jan, NextRunOn: &jan,
			QuoteID: of,
		}
	}
	added := func(starts string) []models.SubscriptionLine {
		l := line("Hosting", 15000, starts, false)
		l.QuoteID = &quote
		return []models.SubscriptionLine{line("Website care", 95000, "", false), l}
	}
	ended := sub(models.SubscriptionActive, nil)
	ended.NextRunOn = nil
	tests := []struct {
		name  string
		sub   models.Subscription
		lines []models.SubscriptionLine
		first string
		count int
	}{
		{"its own, to start", sub(models.SubscriptionScheduled, &quote), nil, "2027-02-01", 11},
		{"its own, started", sub(models.SubscriptionActive, &quote), nil, "", 0},
		{"lines starting with its next run", sub(models.SubscriptionActive, &other), added(jan), "2027-02-01", 11},
		{"lines from the next run", sub(models.SubscriptionActive, &other), added(""), "2027-02-01", 11},
		{"lines starting later", sub(models.SubscriptionActive, &other), added("2027-03-01"), "2027-04-01", 9},
		{"lines billed", sub(models.SubscriptionActive, &other), added("2026-12-01"), "", 0},
		{"no lines of the quote", sub(models.SubscriptionActive, &other), added(jan)[:1], "", 0},
		{"running no more", ended, added(feb), "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := subscriptions.Moves(tt.sub, tt.lines, quote)
			if len(got) != tt.count || tt.count > 0 && got[0] != tt.first {
				t.Fatalf("moves = %q, want %d from %s", got, tt.count, tt.first)
			}
		})
	}
}
