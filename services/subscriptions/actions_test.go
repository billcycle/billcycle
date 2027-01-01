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
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/testsupport"
)

// active is care for a new customer, started today and its first run made:
// it is active, and its next run is January 1.
func (w *world) active(t *testing.T, edits ...func(*subscriptions.Input)) models.Subscription {
	t.Helper()
	one := w.due(t, edits...)
	w.runDue(t, today)
	sub := w.sub(t, one.Subscription.ID)
	if sub.Status != models.SubscriptionActive || day(sub.NextRunOn) != "2027-01-01" {
		t.Fatalf("the subscription is %s, next %s", sub.Status, day(sub.NextRunOn))
	}
	return sub
}

// mailed are the addresses and subjects of the emails queued after the first
// skip of them, oldest first. They are skipped here rather than by the query,
// since MySQL takes an offset only with a limit.
func (w *world) mailed(t *testing.T, skip int) []string {
	t.Helper()
	var rows []models.Email
	if err := w.db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, e := range rows[min(skip, len(rows)):] {
		out = append(out, e.ToAddress+": "+e.Subject)
	}
	return out
}

// on moves the tests' clock to ten in the morning, where the business is,
// on the day d.
func (w *world) on(d string) {
	at, _ := time.Parse(time.DateOnly, d)
	w.clock = at.Add(15 * time.Hour)
}

// pausedUntil is how sub's pause reads: the day and who, or "none".
func pausedUntil(sub models.Subscription) string {
	if sub.PausedUntil == nil {
		return "none"
	}
	return *sub.PausedUntil + " by " + sub.PausedBy
}

const harbor = "harbor-and-pine-dental@example.com"

// Run now makes an active subscription's next run today, billing that run's
// month, sends it as its runs are sent, and moves the schedule on as though
// the day had come; Start now makes a scheduled one's first run today, which
// starts it.
func TestRunNowMakesTheNextRunToday(t *testing.T) {
	t.Run("an active one's next run", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t)
		if err := w.svc.RunNow(t.Context(), sam, sub.ID); err != nil {
			t.Fatal(err)
		}
		made := w.invoicesOf(t, sub.ID)
		if len(made) != 2 || day(made[1].RunOn) != "2027-01-01" || made[1].IssuedOn != today ||
			made[1].Status != models.InvoiceDue {
			t.Fatalf("the invoices: %+v", made)
		}
		if got := w.mailed(t, 1); len(got) != 1 || got[0] != harbor+": Your January invoice" {
			t.Fatalf("emails %v, want January's, sent at once", got)
		}
		after := w.sub(t, sub.ID)
		if after.Status != models.SubscriptionActive || day(after.NextRunOn) != "2027-02-01" || after.Runs != 2 ||
			after.StartsOn != today {
			t.Fatalf("the subscription: %s, next %s, %d runs, from %s", after.Status, day(after.NextRunOn),
				after.Runs, after.StartsOn)
		}
		if e := w.lastOf(t, subscriptions.ActionRanNow); e.Actor != "Sam Ortiz" ||
			e.Details["run_on"] != "2027-01-01" || e.Details["name"] != "Managed IT & website care" {
			t.Fatalf("the trail: %+v", e)
		}
	})

	t.Run("a scheduled one's first run, starting it", func(t *testing.T) {
		w := newWorld(t)
		w.product(t, "web-care", "Website care", 90000)
		one := w.make(t, care(w.customer(t, "Harbor & Pine Dental")))
		if err := w.svc.RunNow(t.Context(), sam, one.Subscription.ID); err != nil {
			t.Fatal(err)
		}
		made := w.invoicesOf(t, one.Subscription.ID)
		if len(made) != 1 || day(made[0].RunOn) != today {
			t.Fatalf("the invoices: %+v", made)
		}
		if got := w.emails(t); len(got) != 1 || got[0] != "Your December invoice" {
			t.Fatalf("emails %v, want December's", got)
		}
		after := w.sub(t, one.Subscription.ID)
		if after.Status != models.SubscriptionActive || after.StartsOn != today ||
			day(after.NextRunOn) != "2027-01-01" || after.Runs != 1 {
			t.Fatalf("the subscription: %s from %s, next %s, %d runs", after.Status, after.StartsOn,
				day(after.NextRunOn), after.Runs)
		}
		if e := w.lastOf(t, subscriptions.ActionStartedNow); e.Actor != "Sam Ortiz" || e.Details["run_on"] != today {
			t.Fatalf("the trail: %+v", e)
		}
	})

	t.Run("its last run, which ends it", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t, func(in *subscriptions.Input) { in.Ends, in.EndsAfterRuns = subscriptions.EndsAfter, 2 })
		if err := w.svc.RunNow(t.Context(), sam, sub.ID); err != nil {
			t.Fatal(err)
		}
		after := w.sub(t, sub.ID)
		if after.Status != models.SubscriptionEnded || after.NextRunOn != nil || after.Runs != 2 {
			t.Fatalf("the subscription: %s, next %s, %d runs", after.Status, day(after.NextRunOn), after.Runs)
		}
		got := strings.Join(w.actions(t), " ")
		if !strings.HasSuffix(got, " invoices.draft_made subscriptions.ended subscriptions.ran_now invoices.sent") {
			t.Fatalf("the trail %s, want the run, the end by BillCycle, the run by hand, then the send", got)
		}
		if e := w.lastOf(t, subscriptions.ActionEnded); e.Actor != "BillCycle" || e.Details["runs"] != 2.0 {
			t.Fatalf("the end: %+v", e)
		}
	})

	t.Run("kept as a draft", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t, func(in *subscriptions.Input) { in.SendItself = false })
		if err := w.svc.RunNow(t.Context(), sam, sub.ID); err != nil {
			t.Fatal(err)
		}
		made := w.invoicesOf(t, sub.ID)
		if len(made) != 2 || made[1].Status != models.InvoiceDraft {
			t.Fatalf("the invoices: %+v", made)
		}
		if got := w.emails(t); len(got) != 0 {
			t.Fatalf("emails %v, want none", got)
		}
	})

	t.Run("its send failing, the run kept for the scheduled sends", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t)
		t.Run("failing", func(t *testing.T) {
			testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "scheduled_sends"})
			if err := w.svc.RunNow(t.Context(), sam, sub.ID); err != nil {
				t.Fatalf("got %v, want the run made though its send waits", err)
			}
		})
		made := w.invoicesOf(t, sub.ID)
		if len(made) != 2 || made[1].Status != models.InvoiceDraft {
			t.Fatalf("the invoices: %+v", made)
		}
		var waiting int64
		if err := w.db.Model(&models.ScheduledSend{}).Count(&waiting).Error; err != nil || waiting != 1 {
			t.Fatalf("%d sends waiting (%v), want the run's", waiting, err)
		}
	})
}

// Run now refuses what a run would not make: a paused or ended
// subscription, and one whose customer is archived or pays in another
// currency now; and an id that names none.
func TestRunNowRefuses(t *testing.T) {
	tests := []struct {
		name   string
		change func(t *testing.T, w *world, sub models.Subscription)
		status int
		says   string
	}{
		{"paused", func(t *testing.T, w *world, sub models.Subscription) {
			w.set(t, sub, "status", models.SubscriptionPaused)
		}, http.StatusConflict, "It is paused"},
		{"ended", func(t *testing.T, w *world, sub models.Subscription) {
			w.set(t, sub, "status", models.SubscriptionEnded)
		}, http.StatusConflict, "has ended"},
		{"its customer archived", func(t *testing.T, w *world, sub models.Subscription) {
			if err := w.db.Model(&models.Customer{}).Where("id = ?", sub.CustomerID).
				Update("archived_at", w.clock).Error; err != nil {
				t.Fatal(err)
			}
		}, http.StatusConflict, "Harbor & Pine Dental is archived"},
		{"another currency", func(t *testing.T, w *world, sub models.Subscription) {
			if err := w.db.Model(&models.Customer{}).Where("id = ?", sub.CustomerID).
				Update("currency", "EUR").Error; err != nil {
				t.Fatal(err)
			}
		}, http.StatusConflict, "pays in EUR now, and it bills in USD"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			sub := w.active(t)
			tt.change(t, w, sub)
			before := w.made(t)
			e, _ := refusal(t, w.svc.RunNow(t.Context(), sam, sub.ID))
			if e.Status != tt.status || !strings.Contains(e.Message, tt.says) {
				t.Fatalf("refused %d %q, want %d saying %q", e.Status, e.Message, tt.status, tt.says)
			}
			if after := w.made(t); after != before {
				t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
	t.Run("none", func(t *testing.T) {
		w := newWorld(t)
		if e, _ := refusal(t, w.svc.RunNow(t.Context(), sam, 99)); e.Code != apierr.CodeNotFound {
			t.Fatalf("refused %s, want not found", e.Code)
		}
	})
}

// A pause leaves the runs before its day unmade, and is over by itself on
// that day, when the first run on or after it is made, or by hand sooner,
// from the first run on or after today.
func TestAPauseLeavesItsRunsUnmade(t *testing.T) {
	t.Run("over by itself", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t)
		if err := w.svc.Pause(t.Context(), sam, sub.ID, " 2027-02-15 "); err != nil {
			t.Fatal(err)
		}
		paused := w.sub(t, sub.ID)
		if paused.Status != models.SubscriptionPaused || pausedUntil(paused) != "2027-02-15 by Sam Ortiz" ||
			day(paused.NextRunOn) != "2027-01-01" {
			t.Fatalf("paused: %s, %s, next %s", paused.Status, pausedUntil(paused), day(paused.NextRunOn))
		}
		if e := w.last(t); e.Action != subscriptions.ActionPaused || e.Details["until"] != "2027-02-15" {
			t.Fatalf("the trail: %+v", e)
		}
		if next := subscriptions.Next(paused, 2); said(t, next) !=
			`[{"On":"2027-03-01","DueOn":"2027-03-31"},{"On":"2027-04-01","DueOn":"2027-05-01"}]` {
			t.Fatalf("its next runs: %s, want from the first after its pause", said(t, next))
		}
		for _, through := range []string{"2027-01-01", "2027-02-01", "2027-02-14"} {
			if pass := w.runDue(t, through); pass != (subscriptions.Pass{}) {
				t.Fatalf("through %s it made %+v", through, pass)
			}
		}
		if pass := w.runDue(t, "2027-02-15"); pass != (subscriptions.Pass{}) {
			t.Fatalf("the pause's day made %+v, want only the pause over", pass)
		}
		resumed := w.sub(t, sub.ID)
		if resumed.Status != models.SubscriptionActive || pausedUntil(resumed) != "none" ||
			day(resumed.NextRunOn) != "2027-03-01" {
			t.Fatalf("resumed: %s, %s, next %s", resumed.Status, pausedUntil(resumed), day(resumed.NextRunOn))
		}
		if e := w.last(t); e.Action != subscriptions.ActionResumed || e.Actor != "BillCycle" ||
			e.Details["next_run_on"] != "2027-03-01" {
			t.Fatalf("the trail: %+v", e)
		}
		if pass := w.runDue(t, "2027-03-01"); pass != (subscriptions.Pass{Made: 1, Sent: 1}) {
			t.Fatalf("March made %+v", pass)
		}
		made := w.invoicesOf(t, sub.ID)
		if len(made) != 2 || day(made[1].RunOn) != "2027-03-01" {
			t.Fatalf("the invoices: %+v", made)
		}
	})

	t.Run("over on a run's day, which is made in the same pass", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t)
		if err := w.svc.Pause(t.Context(), sam, sub.ID, "2027-02-01"); err != nil {
			t.Fatal(err)
		}
		if pass := w.runDue(t, "2027-02-01"); pass != (subscriptions.Pass{Made: 1, Sent: 1}) {
			t.Fatalf("the pause's day made %+v, want its run", pass)
		}
		made := w.invoicesOf(t, sub.ID)
		if len(made) != 2 || day(made[1].RunOn) != "2027-02-01" {
			t.Fatalf("the invoices: %+v, want January's left unmade", made)
		}
	})

	t.Run("resumed by hand", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t)
		if err := w.svc.Pause(t.Context(), sam, sub.ID, "2027-03-15"); err != nil {
			t.Fatal(err)
		}
		w.on("2027-02-10")
		if err := w.svc.Resume(t.Context(), sam, sub.ID); err != nil {
			t.Fatal(err)
		}
		resumed := w.sub(t, sub.ID)
		if resumed.Status != models.SubscriptionActive || day(resumed.NextRunOn) != "2027-03-01" {
			t.Fatalf("resumed: %s, next %s", resumed.Status, day(resumed.NextRunOn))
		}
		if e := w.last(t); e.Action != subscriptions.ActionResumed || e.Actor != "Sam Ortiz" {
			t.Fatalf("the trail: %+v", e)
		}
	})

	t.Run("its end come in the pause, which ends it", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t, func(in *subscriptions.Input) { in.Ends, in.EndsOnDay = subscriptions.EndsOn, "2027-02-15" })
		if err := w.svc.Pause(t.Context(), sam, sub.ID, "2027-02-01"); err != nil {
			t.Fatal(err)
		}
		w.on("2027-02-10")
		if err := w.svc.Resume(t.Context(), sam, sub.ID); err != nil {
			t.Fatal(err)
		}
		ended := w.sub(t, sub.ID)
		if ended.Status != models.SubscriptionEnded || ended.NextRunOn != nil || pausedUntil(ended) != "none" {
			t.Fatalf("ended: %s, next %s, %s", ended.Status, day(ended.NextRunOn), pausedUntil(ended))
		}
		if e := w.last(t); e.Action != subscriptions.ActionEnded || e.Details["runs"] != 1.0 {
			t.Fatalf("the trail: %+v", e)
		}
	})

	t.Run("one resumed already, which a pass leaves", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t)
		made := w.entries(t)
		if err := w.svc.ResumeOne(t.Context(), sub.ID, "2027-06-01"); err != nil {
			t.Fatal(err)
		}
		if after := w.sub(t, sub.ID); after.Status != models.SubscriptionActive || w.entries(t) != made {
			t.Fatalf("a subscription not paused was resumed: %s", after.Status)
		}
	})
}

// A paused subscription changed in the editor stays paused until its day;
// one whose change ends it before the run it resumes with ends now, its
// pause over.
func TestAPauseOutlastsAChange(t *testing.T) {
	w := newWorld(t)
	sub := w.active(t)
	if err := w.svc.Pause(t.Context(), sam, sub.ID, "2027-02-15"); err != nil {
		t.Fatal(err)
	}
	in := care(&models.Customer{Slug: "harbor-and-pine-dental"})
	in.StartsOn, in.Lines[0].UnitPrice = today, 95000
	if _, err := w.svc.Change(t.Context(), sam, sub.ID, in); err != nil {
		t.Fatal(err)
	}
	if after := w.sub(t, sub.ID); after.Status != models.SubscriptionPaused ||
		pausedUntil(after) != "2027-02-15 by Sam Ortiz" {
		t.Fatalf("changed: %s, %s", after.Status, pausedUntil(after))
	}
	in.Ends, in.EndsOnDay = subscriptions.EndsOn, "2027-02-20"
	if _, err := w.svc.Change(t.Context(), sam, sub.ID, in); err != nil {
		t.Fatal(err)
	}
	if after := w.sub(t, sub.ID); after.Status != models.SubscriptionEnded || pausedUntil(after) != "none" {
		t.Fatalf("ending in its pause: %s, %s", after.Status, pausedUntil(after))
	}
}

// A pause is refused for a day that is not after today, for one not active,
// and for one with no run left after it; Resume, for one not paused.
func TestAPauseRefuses(t *testing.T) {
	tests := []struct {
		name   string
		until  string
		change func(t *testing.T, w *world, sub models.Subscription)
		field  string
		says   string
	}{
		{"no day", "", nil, "until", "Choose the day"},
		{"not a day", "2027-02-30", nil, "until", "Choose the day"},
		{"today", today, nil, "until", "a day after today"},
		{"scheduled", "2027-02-01", func(t *testing.T, w *world, sub models.Subscription) {
			w.set(t, sub, "status", models.SubscriptionScheduled)
		}, "", "Only an active subscription"},
		{"no run after it", "2027-02-01", func(t *testing.T, w *world, sub models.Subscription) {
			w.set(t, sub, "ends_on", "2027-01-15")
		}, "until", "end it instead"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			sub := w.active(t)
			if tt.change != nil {
				tt.change(t, w, sub)
			}
			before := w.snapshot(t)
			e, field := refusal(t, w.svc.Pause(t.Context(), sam, sub.ID, tt.until))
			if field != tt.field || !strings.Contains(e.Message, tt.says) {
				t.Fatalf("refused %q on %q, want %q on %q", e.Message, field, tt.says, tt.field)
			}
			if after := w.snapshot(t); after != before {
				t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
	t.Run("resuming one not paused", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t)
		if e, _ := refusal(t, w.svc.Resume(t.Context(), sam, sub.ID)); e.Code != apierr.CodeConflict {
			t.Fatalf("refused %s, want a conflict", e.Code)
		}
	})
	t.Run("none", func(t *testing.T) {
		w := newWorld(t)
		for name, err := range map[string]error{
			"pause":  w.svc.Pause(t.Context(), sam, 99, "2027-02-01"),
			"resume": w.svc.Resume(t.Context(), sam, 99),
			"skip":   w.svc.Skip(t.Context(), sam, 99, false, ""),
			"end":    w.svc.End(t.Context(), sam, 99, subscriptions.EndNow, "", false),
		} {
			if e, _ := refusal(t, err); e.Code != apierr.CodeNotFound {
				t.Errorf("%s refused %s, want not found", name, e.Code)
			}
		}
	})
}

// A pause that cannot be over is kept, for the next pass, and stops no other
// pause or run; the trouble names the subscription.
func TestAPauseThatCannotEndStopsNoOther(t *testing.T) {
	w := newWorld(t)
	first := w.active(t)
	in := care(w.customer(t, "Kestrel Law"))
	in.StartsOn = "2027-01-01"
	second := w.make(t, in).Subscription
	w.runDue(t, "2027-01-01")
	for _, sub := range []models.Subscription{first, second} {
		if err := w.svc.Pause(t.Context(), sam, sub.ID, "2027-02-15"); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("failing", func(t *testing.T) {
		// The first pause over is the first update; the second's fails.
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Update, Table: "subscriptions", After: 1})
		_, err := w.svc.RunDue(t.Context(), "2027-02-15")
		if !errors.Is(err, testsupport.ErrInjected) || !strings.HasPrefix(err.Error(), "resume subscription ") {
			t.Fatalf("got %v, want the trouble resuming one", err)
		}
	})
	if a, b := w.sub(t, first.ID), w.sub(t, second.ID); a.Status != models.SubscriptionActive ||
		b.Status != models.SubscriptionPaused {
		t.Fatalf("after the pass: %s and %s, want the first resumed and the second still paused", a.Status, b.Status)
	}
	w.runDue(t, "2027-02-15")
	if b := w.sub(t, second.ID); b.Status != models.SubscriptionActive || day(b.NextRunOn) != "2027-03-01" {
		t.Fatalf("at the next pass: %s, next %s", b.Status, day(b.NextRunOn))
	}
}

// Skip moves the next run on to the one after, makes nothing for it, and,
// when asked, tells the customer which month is skipped; why it was skipped
// is kept on its trail alone.
func TestSkipLeavesTheNextRunUnmade(t *testing.T) {
	t.Run("telling the customer", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t)
		why := "  Closed for renovations in January.  "
		if err := w.svc.Skip(t.Context(), sam, sub.ID, true, why); err != nil {
			t.Fatal(err)
		}
		after := w.sub(t, sub.ID)
		if after.Status != models.SubscriptionActive || day(after.NextRunOn) != "2027-02-01" || after.Runs != 1 {
			t.Fatalf("after: %s, next %s, %d runs", after.Status, day(after.NextRunOn), after.Runs)
		}
		e := w.last(t)
		if e.Action != subscriptions.ActionSkipped || e.Actor != "Sam Ortiz" || e.Details["skipped"] != "2027-01-01" ||
			e.Details["next_run_on"] != "2027-02-01" || e.Details["why"] != strings.TrimSpace(why) ||
			e.Details["told"] != true {
			t.Fatalf("the trail: %+v", e)
		}
		if got := w.mailed(t, 1); len(got) != 1 || got[0] != harbor+": Your January invoice is skipped" {
			t.Fatalf("emails %v, want the customer told", got)
		}
		if pass := w.runDue(t, "2027-01-01"); pass != (subscriptions.Pass{}) {
			t.Fatalf("January made %+v", pass)
		}
		if pass := w.runDue(t, "2027-02-01"); pass != (subscriptions.Pass{Made: 1, Sent: 1}) {
			t.Fatalf("February made %+v", pass)
		}
	})

	t.Run("quietly, why cut to its length", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t)
		if err := w.svc.Skip(t.Context(), sam, sub.ID, false, strings.Repeat("é", 300)); err != nil {
			t.Fatal(err)
		}
		if e := w.last(t); e.Details["why"] != strings.Repeat("é", 250) || e.Details["told"] != false {
			t.Fatalf("the trail: %+v", e)
		}
		if got := w.mailed(t, 1); len(got) != 0 {
			t.Fatalf("emails %v, want none", got)
		}
	})

	t.Run("none counted towards an end after so many", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t, func(in *subscriptions.Input) { in.Ends, in.EndsAfterRuns = subscriptions.EndsAfter, 2 })
		if err := w.svc.Skip(t.Context(), sam, sub.ID, false, ""); err != nil {
			t.Fatal(err)
		}
		if pass := w.runDue(t, "2027-02-01"); pass != (subscriptions.Pass{Made: 1, Sent: 1}) {
			t.Fatalf("February made %+v, want the second invoice", pass)
		}
		if after := w.sub(t, sub.ID); after.Status != models.SubscriptionEnded || after.Runs != 2 {
			t.Fatalf("after: %s, %d runs", after.Status, after.Runs)
		}
	})

	t.Run("without a mailer, telling nobody", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t)
		svc := subscriptions.New(w.db, w.rules, w.invoices,
			subscriptions.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
		if err := svc.Skip(t.Context(), sam, sub.ID, true, ""); err != nil {
			t.Fatal(err)
		}
		if got := w.mailed(t, 1); len(got) != 0 {
			t.Fatalf("emails %v, want none", got)
		}
	})
}

// Skip is refused for a subscription not active, and for its last run.
func TestSkipRefuses(t *testing.T) {
	tests := []struct {
		name   string
		change func(t *testing.T, w *world, sub models.Subscription)
		says   string
	}{
		{"paused", func(t *testing.T, w *world, sub models.Subscription) {
			w.set(t, sub, "status", models.SubscriptionPaused)
		}, "Only an active subscription's next run"},
		{"its last run", func(t *testing.T, w *world, sub models.Subscription) {
			w.set(t, sub, "ends_on", "2027-01-15")
		}, "The Jan 1 run is its last: end it instead."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			sub := w.active(t)
			tt.change(t, w, sub)
			before := w.snapshot(t)
			e, _ := refusal(t, w.svc.Skip(t.Context(), sam, sub.ID, true, ""))
			if e.Code != apierr.CodeConflict || !strings.Contains(e.Message, tt.says) {
				t.Fatalf("refused %s %q, want a conflict saying %q", e.Code, e.Message, tt.says)
			}
			if after := w.snapshot(t); after != before {
				t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// End ends a subscription now, or sets its end for later: after its next
// run, or on a day, its runs until then made as ever; and, when asked, tells
// the customer.
func TestEnd(t *testing.T) {
	t.Run("now", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t)
		if err := w.svc.End(t.Context(), sam, sub.ID, subscriptions.EndNow, "", true); err != nil {
			t.Fatal(err)
		}
		after := w.sub(t, sub.ID)
		if after.Status != models.SubscriptionEnded || after.NextRunOn != nil {
			t.Fatalf("after: %s, next %s", after.Status, day(after.NextRunOn))
		}
		if e := w.last(t); e.Action != subscriptions.ActionEnded || e.Actor != "Sam Ortiz" || e.Details["runs"] != 1.0 {
			t.Fatalf("the trail: %+v", e)
		}
		if got := w.mailed(t, 1); len(got) != 1 || got[0] != harbor+": Your subscription has ended" {
			t.Fatalf("emails %v", got)
		}
		if pass := w.runDue(t, "2027-03-01"); pass != (subscriptions.Pass{}) {
			t.Fatalf("an ended subscription made %+v", pass)
		}
	})

	t.Run("after its next run", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t, func(in *subscriptions.Input) { in.Ends, in.EndsAfterRuns = subscriptions.EndsAfter, 12 })
		if err := w.svc.End(t.Context(), sam, sub.ID, subscriptions.EndAfterNext, "", true); err != nil {
			t.Fatal(err)
		}
		after := w.sub(t, sub.ID)
		if after.Status != models.SubscriptionActive || day(after.EndsOn) != "2027-01-01" || after.EndsAfter != nil {
			t.Fatalf("after: %s, ends %s, after %v", after.Status, day(after.EndsOn), after.EndsAfter)
		}
		if e := w.last(t); e.Action != subscriptions.ActionEndSet || e.Details["ends_on"] != "2027-01-01" {
			t.Fatalf("the trail: %+v", e)
		}
		if got := w.mailed(t, 1); len(got) != 1 || got[0] != harbor+": Your subscription is ending" {
			t.Fatalf("emails %v", got)
		}
		if pass := w.runDue(t, "2027-01-01"); pass != (subscriptions.Pass{Made: 1, Sent: 1}) {
			t.Fatalf("January made %+v", pass)
		}
		if ended := w.sub(t, sub.ID); ended.Status != models.SubscriptionEnded {
			t.Fatalf("after its last run: %s", ended.Status)
		}
	})

	t.Run("on a day, quietly", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t)
		if err := w.svc.End(t.Context(), sam, sub.ID, subscriptions.EndOn, " 2027-03-15 ", false); err != nil {
			t.Fatal(err)
		}
		after := w.sub(t, sub.ID)
		if after.Status != models.SubscriptionActive || day(after.EndsOn) != "2027-03-15" {
			t.Fatalf("after: %s, ends %s", after.Status, day(after.EndsOn))
		}
		if got := w.mailed(t, 1); len(got) != 0 {
			t.Fatalf("emails %v, want none", got)
		}
		if pass := w.runDue(t, "2027-04-01"); pass != (subscriptions.Pass{Made: 3, Sent: 3}) {
			t.Fatalf("to April it made %+v, want January to March", pass)
		}
	})

	t.Run("on a day before its next run, which ends it now", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t)
		if err := w.svc.End(t.Context(), sam, sub.ID, subscriptions.EndOn, today, false); err != nil {
			t.Fatal(err)
		}
		if after := w.sub(t, sub.ID); after.Status != models.SubscriptionEnded || day(after.EndsOn) != today {
			t.Fatalf("after: %s, ends %s", after.Status, day(after.EndsOn))
		}
		if e := w.last(t); e.Action != subscriptions.ActionEnded {
			t.Fatalf("the trail: %+v", e)
		}
	})

	t.Run("paused, after the run it resumes with", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t)
		if err := w.svc.Pause(t.Context(), sam, sub.ID, "2027-02-15"); err != nil {
			t.Fatal(err)
		}
		if err := w.svc.End(t.Context(), sam, sub.ID, subscriptions.EndAfterNext, "", false); err != nil {
			t.Fatal(err)
		}
		if after := w.sub(t, sub.ID); after.Status != models.SubscriptionPaused || day(after.EndsOn) != "2027-03-01" {
			t.Fatalf("after: %s, ends %s", after.Status, day(after.EndsOn))
		}
	})

	t.Run("paused, now, which is over", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t)
		if err := w.svc.Pause(t.Context(), sam, sub.ID, "2027-02-15"); err != nil {
			t.Fatal(err)
		}
		if err := w.svc.End(t.Context(), sam, sub.ID, subscriptions.EndNow, "", false); err != nil {
			t.Fatal(err)
		}
		if after := w.sub(t, sub.ID); after.Status != models.SubscriptionEnded || pausedUntil(after) != "none" {
			t.Fatalf("after: %s, %s", after.Status, pausedUntil(after))
		}
	})

	t.Run("scheduled, on a day before its start", func(t *testing.T) {
		w := newWorld(t)
		w.product(t, "web-care", "Website care", 90000)
		one := w.make(t, care(w.customer(t, "Harbor & Pine Dental")))
		if err := w.svc.End(t.Context(), sam, one.Subscription.ID, subscriptions.EndOn, "2026-12-20", true); err != nil {
			t.Fatal(err)
		}
		if after := w.sub(t, one.Subscription.ID); after.Status != models.SubscriptionEnded || after.Runs != 0 {
			t.Fatalf("after: %s, %d runs", after.Status, after.Runs)
		}
		if got := w.mailed(t, 0); len(got) != 1 || got[0] != harbor+": Your subscription has ended" {
			t.Fatalf("emails %v", got)
		}
	})
}

// End is refused when it does not say when, or on what day, for a day
// before today, for one ended already, and after a next run there is not.
func TestEndRefuses(t *testing.T) {
	tests := []struct {
		name   string
		when   string
		on     string
		change func(t *testing.T, w *world, sub models.Subscription)
		field  string
		says   string
	}{
		{"no when", "", "", nil, "when", "Say when it ends"},
		{"no day", subscriptions.EndOn, "", nil, "on", "Choose the last day"},
		{"yesterday", subscriptions.EndOn, "2026-12-07", nil, "on", "today or later"},
		{"ended", subscriptions.EndNow, "", func(t *testing.T, w *world, sub models.Subscription) {
			w.set(t, sub, "status", models.SubscriptionEnded)
		}, "", "has ended already"},
		{"no next run", subscriptions.EndAfterNext, "", func(t *testing.T, w *world, sub models.Subscription) {
			w.set(t, sub, "next_run_on", nil)
		}, "", "no next run to end after"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			sub := w.active(t)
			if tt.change != nil {
				tt.change(t, w, sub)
			}
			before := w.snapshot(t)
			e, field := refusal(t, w.svc.End(t.Context(), sam, sub.ID, tt.when, tt.on, true))
			if field != tt.field || !strings.Contains(e.Message, tt.says) {
				t.Fatalf("refused %q on %q, want %q on %q", e.Message, field, tt.says, tt.field)
			}
			if after := w.snapshot(t); after != before {
				t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// Each statement an action sends, failed in turn, is an error that says what
// was being done, and leaves everything as it was: an action, its trail and
// the email it sends are made together or not at all.
func TestAnActionThatFailsChangesNothing(t *testing.T) {
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	op := func(o testsupport.Op, table string) testsupport.Fault {
		return testsupport.Fault{Op: o, Table: table}
	}
	type action func(ctx context.Context, w *world, id uint64) error
	runNow := func(ctx context.Context, w *world, id uint64) error { return w.svc.RunNow(ctx, sam, id) }
	pause := func(ctx context.Context, w *world, id uint64) error { return w.svc.Pause(ctx, sam, id, "2027-02-15") }
	skip := func(ctx context.Context, w *world, id uint64) error { return w.svc.Skip(ctx, sam, id, true, "") }
	end := func(when string) action {
		return func(ctx context.Context, w *world, id uint64) error { return w.svc.End(ctx, sam, id, when, "", true) }
	}
	tests := []struct {
		name  string
		do    action
		fault testsupport.Fault
		says  string
	}{
		{"running: finding it", runNow, q("subscriptions", 0), "find the subscription"},
		{"running: its customer", runNow, q("customers", 0), "find the subscription's customer"},
		{"running: its invoice", runNow, op(testsupport.Create, "invoices"), "make the run's invoice"},
		{"running: moving it on", runNow, op(testsupport.Update, "subscriptions"), "move the subscription on"},
		{"running: its trail", runNow, op(testsupport.Create, "activity"), "record invoices.draft_made"},
		{"pausing: finding it", pause, q("subscriptions", 0), "find the subscription"},
		{"pausing: saving it", pause, op(testsupport.Update, "subscriptions"), "pause the subscription"},
		{"pausing: its history", pause, op(testsupport.Create, "subscription_changes"),
			"write the subscription's history"},
		{"pausing: its trail", pause, op(testsupport.Create, "activity"), "record subscriptions.paused"},
		{"skipping: finding it", skip, q("subscriptions", 0), "find the subscription"},
		{"skipping: saving it", skip, op(testsupport.Update, "subscriptions"), "skip the run"},
		{"skipping: its trail", skip, op(testsupport.Create, "activity"), "record subscriptions.skipped"},
		{"skipping: its customer", skip, q("customers", 0), "find the subscription's customer"},
		{"skipping: the email", skip, op(testsupport.Create, "emails"), "subscription_skipped"},
		{"ending: finding it", end(subscriptions.EndNow), q("subscriptions", 0), "find the subscription"},
		{"ending: saving it", end(subscriptions.EndNow), op(testsupport.Update, "subscriptions"),
			"end the subscription"},
		{"ending: its history", end(subscriptions.EndNow), op(testsupport.Create, "subscription_changes"),
			"write the subscription's history"},
		{"ending: its trail", end(subscriptions.EndAfterNext), op(testsupport.Create, "activity"),
			"record subscriptions.end_set"},
		{"ending: its customer", end(subscriptions.EndNow), q("customers", 0), "find the subscription's customer"},
		{"ending: the email", end(subscriptions.EndAfterNext), op(testsupport.Create, "emails"),
			"subscription_ended"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			sub := w.active(t)
			before := w.made(t)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(t.Context(), w, sub.ID)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.made(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// A pause over by hand or by BillCycle, failing, says so and changes
// nothing.
func TestAResumeThatFailsChangesNothing(t *testing.T) {
	byHand := func(ctx context.Context, w *world, id uint64) error { return w.svc.Resume(ctx, sam, id) }
	tests := []struct {
		name   string
		resume func(ctx context.Context, w *world, id uint64) error
		fault  testsupport.Fault
		says   string
	}{
		{"by hand: finding it", byHand, testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"},
			"find the subscription"},
		{"by hand: saving it", byHand, testsupport.Fault{Op: testsupport.Update, Table: "subscriptions"},
			"resume the subscription"},
		{"by hand: its history", byHand, testsupport.Fault{Op: testsupport.Create, Table: "subscription_changes"},
			"write the subscription's history"},
		{"by hand: its trail", byHand, testsupport.Fault{Op: testsupport.Create, Table: "activity"},
			"record subscriptions.resumed"},
		{"its day come: finding it", func(ctx context.Context, w *world, id uint64) error {
			return w.svc.ResumeOne(ctx, id, "2027-02-15")
		}, testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"}, "find the subscription"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			sub := w.active(t)
			if err := w.svc.Pause(t.Context(), sam, sub.ID, "2027-02-15"); err != nil {
				t.Fatal(err)
			}
			before := w.made(t)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.resume(t.Context(), w, sub.ID)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
			})
			if after := w.made(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}
