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
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/testsupport"
)

// made is the snapshot with what runs and staff's actions make besides: the
// invoices, their lines, the sends waiting and the emails.
func (w *world) made(t *testing.T) string {
	t.Helper()
	counts := make([]int64, 4)
	for i, m := range []any{&models.Invoice{}, &models.InvoiceLine{}, &models.ScheduledSend{}, &models.Email{}} {
		if err := w.db.Model(m).Count(&counts[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	return fmt.Sprintf("%s\n%d invoices, %d lines, %d sends, %d emails", w.snapshot(t), counts[0], counts[1],
		counts[2], counts[3])
}

// Each statement a run sends, failed in turn, is an error that says what
// was being done, and leaves everything as it was: the run's invoice, its
// send and the subscription moved on are made together or not at all.
func TestARunThatFailsMakesNothing(t *testing.T) {
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	op := func(o testsupport.Op, table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: o, Table: table, After: after}
	}
	last := func(in *subscriptions.Input) { in.Ends, in.EndsAfterRuns = subscriptions.EndsAfter, 1 }
	tests := []struct {
		name  string
		fault testsupport.Fault
		edit  func(in *subscriptions.Input)
		says  string
	}{
		{"finding the pauses that end", q("subscriptions", 0), nil, "find the pauses that end"},
		{"finding the cancelled ones that end", q("subscriptions", 1), nil,
			"find the cancelled subscriptions that end"},
		{"finding those due", q("subscriptions", 2), nil, "find the subscriptions due to run"},
		{"locking it", q("subscriptions", 3), nil, "find the subscription"},
		{"its customer", q("customers", 0), nil, "find the subscription's customer"},
		{"its lines", q("subscription_lines", 0), nil, "read the subscription's lines"},
		{"its invoice", op(testsupport.Create, "invoices", 0), nil, "make the run's invoice"},
		{"its invoice's lines", op(testsupport.Create, "invoice_lines", 0), nil, "write the draft's lines"},
		{"its invoice's trail", op(testsupport.Create, "activity", 0), nil, "record invoices.draft_made"},
		{"the number it is written for", q("counters", 0), nil, "read the counts"},
		{"its send", op(testsupport.Create, "scheduled_sends", 0), nil, "schedule the run's invoice to be sent"},
		{"moving it on", op(testsupport.Update, "subscriptions", 0), nil, "move the subscription on"},
		{"its start in its history", op(testsupport.Create, "subscription_changes", 0), nil,
			"write the subscription's history"},
		{"its end in its history", op(testsupport.Create, "subscription_changes", 1), last,
			"write the subscription's history"},
		{"its end", op(testsupport.Create, "activity", 1), last, "record subscriptions.ended"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			edits := []func(*subscriptions.Input){}
			if tt.edit != nil {
				edits = append(edits, tt.edit)
			}
			w.due(t, edits...)
			before := w.made(t)

			// The fault holds for the subtest alone, so that what is there
			// afterwards can be read.
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				pass, err := w.svc.RunDue(t.Context(), today)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
				if pass != (subscriptions.Pass{}) {
					t.Errorf("the pass says it made %+v", pass)
				}
			})
			if after := w.made(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// lastOf is the newest activity entry for action, failing the test when
// there is none.
func (w *world) lastOf(t *testing.T, action string) entry {
	t.Helper()
	var a models.Activity
	if err := w.db.Where("action = ?", action).Order("id DESC").Take(&a).Error; err != nil {
		t.Fatalf("read the last %s: %v", action, err)
	}
	e := entry{Actor: a.ActorName, Action: a.Action, Customer: a.CustomerID, Kind: a.SubjectKind, Subject: a.SubjectID}
	if err := json.Unmarshal([]byte(a.Details), &e.Details); err != nil {
		t.Fatalf("read the entry's details: %v", err)
	}
	return e
}

// What a pass made before a run met trouble is kept and sent, the run log
// says so, and the trouble names the subscription; the run that failed is
// made at the next pass.
func TestAPassKeepsWhatItMade(t *testing.T) {
	w := newWorld(t)
	first := w.due(t)
	in := care(w.customer(t, "Kestrel Law"))
	in.StartsOn = today
	second := w.make(t, in)
	t.Run("failing", func(t *testing.T) {
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "subscription_lines", After: 1})
		pass, err := w.svc.RunDue(t.Context(), today)
		if !errors.Is(err, testsupport.ErrInjected) || pass != (subscriptions.Pass{Made: 1, Sent: 1}) {
			t.Fatalf("pass %+v, %v; want the first made, then the failure", pass, err)
		}
		if want := fmt.Sprintf("run subscription %d: ", second.Subscription.ID); !strings.HasPrefix(err.Error(), want) {
			t.Errorf("the failure says %q, want it to begin %q", err, want)
		}
	})
	if n := len(w.invoicesOf(t, first.Subscription.ID)); n != 1 {
		t.Fatalf("the first run made %d", n)
	}
	if e := w.lastOf(t, subscriptions.ActionRan); e.Details["invoices"] != 1.0 {
		t.Fatalf("the run log: %+v", e)
	}
	if got := w.emails(t); len(got) != 1 {
		t.Fatalf("emails %v, want the first run's, sent with its pass", got)
	}
	if pass := w.runDue(t, today); pass != (subscriptions.Pass{Made: 1, Sent: 1}) {
		t.Fatalf("the next pass made %+v, want the second", pass)
	}
	if n := len(w.invoicesOf(t, second.Subscription.ID)); n != 1 {
		t.Fatalf("the second run made %d", n)
	}
	if got := w.emails(t); len(got) != 2 {
		t.Errorf("emails %v, want both runs'", got)
	}
}

// A run that cannot be made at any pass stops no other: each pass makes and
// sends the rest, and reports the trouble, naming the subscription, whose
// next run stays where it was, to be tried again.
func TestARunThatCannotBeMadeStopsNoOther(t *testing.T) {
	w := newWorld(t)
	stuck := w.due(t)
	in := care(w.customer(t, "Kestrel Law"))
	in.StartsOn = today
	other := w.make(t, in)
	// More than an invoice may come to, which no editor would save.
	if err := w.db.Model(&models.SubscriptionLine{}).
		Where("subscription_id = ? AND line_no = 1", stuck.Subscription.ID).
		Update("unit_price", int64(2_000_000_000_000)).Error; err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("run subscription %d: ", stuck.Subscription.ID)
	for i, made := range []subscriptions.Pass{{Made: 1, Sent: 1}, {}} {
		pass, err := w.svc.RunDue(t.Context(), today)
		if err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Fatalf("pass %d: %v, want the trouble, beginning %q", i+1, err, want)
		}
		if pass != made {
			t.Fatalf("pass %d made %+v, want %+v", i+1, pass, made)
		}
	}
	if invs := w.invoicesOf(t, stuck.Subscription.ID); len(invs) != 0 {
		t.Errorf("the run that cannot be made made %d", len(invs))
	}
	if sub := w.sub(t, stuck.Subscription.ID); day(sub.NextRunOn) != today || sub.Runs != 0 {
		t.Errorf("it moved on to %s after %d runs", day(sub.NextRunOn), sub.Runs)
	}
	if invs := w.invoicesOf(t, other.Subscription.ID); len(invs) != 1 || invs[0].Status != models.InvoiceDue {
		t.Errorf("the other's invoices %+v, want its run's, sent", invs)
	}
	if got := w.emails(t); len(got) != 1 {
		t.Errorf("emails %v, want the other's", got)
	}
}

// A pass whose sending meets trouble keeps its runs, each send waiting for
// the scheduled sends' next look; one whose run log cannot be written is
// logged, and goes on.
func TestAPassThatCannotSendOrLog(t *testing.T) {
	t.Run("sending", func(t *testing.T) {
		w := newWorld(t)
		one := w.due(t)
		t.Run("failing", func(t *testing.T) {
			testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "scheduled_sends"})
			pass, err := w.svc.RunDue(t.Context(), today)
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "read the scheduled sends") ||
				pass != (subscriptions.Pass{Made: 1, Sent: 1}) {
				t.Fatalf("pass %+v, %v; want the run made, then the failure", pass, err)
			}
		})
		invs := w.invoicesOf(t, one.Subscription.ID)
		if len(invs) != 1 || invs[0].Status != models.InvoiceDraft {
			t.Fatalf("invoices %+v, want the run's draft, its send waiting", invs)
		}
		if n, err := w.invoices.SendDue(t.Context()); err != nil || n != 1 {
			t.Fatalf("the scheduled sends sent %d, %v", n, err)
		}
		if got := w.emails(t); len(got) != 1 || got[0] != "Your December invoice" {
			t.Errorf("emails %v, want the run's", got)
		}
	})
	t.Run("logging", func(t *testing.T) {
		w := newWorld(t)
		one := w.due(t, func(in *subscriptions.Input) { in.SendItself = false })
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Create, Table: "activity", After: 1})
		if pass := w.runDue(t, today); pass != (subscriptions.Pass{Made: 1}) {
			t.Fatalf("pass %+v", pass)
		}
		if n := len(w.invoicesOf(t, one.Subscription.ID)); n != 1 {
			t.Fatalf("made %d", n)
		}
	})
}
