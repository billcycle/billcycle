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
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/testsupport"
)

// due makes care for a new customer, to start today, as each edit changes
// it.
func (w *world) due(t *testing.T, edits ...func(*subscriptions.Input)) *subscriptions.One {
	t.Helper()
	w.product(t, "web-care", "Website care", 90000)
	in := care(w.customer(t, "Harbor & Pine Dental"))
	in.StartsOn = today
	for _, edit := range edits {
		edit(&in)
	}
	return w.make(t, in)
}

// sub is the subscription with id as it is kept now.
func (w *world) sub(t *testing.T, id uint64) models.Subscription {
	t.Helper()
	var sub models.Subscription
	if err := w.db.Take(&sub, id).Error; err != nil {
		t.Fatal(err)
	}
	return sub
}

// invoicesOf are the invoices the subscription with id made, oldest run
// first.
func (w *world) invoicesOf(t *testing.T, id uint64) []models.Invoice {
	t.Helper()
	var out []models.Invoice
	if err := w.db.Where("subscription_id = ?", id).Order("run_on").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// emails are the subjects of the emails queued, oldest first.
func (w *world) emails(t *testing.T) []string {
	t.Helper()
	var out []string
	if err := w.db.Model(&models.Email{}).Order("id").Pluck("subject", &out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// actions are the actions of the activity entries, oldest first.
func (w *world) actions(t *testing.T) []string {
	t.Helper()
	var out []string
	if err := w.db.Model(&models.Activity{}).Order("id").Pluck("action", &out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

func (w *world) runDue(t *testing.T, through string) subscriptions.Pass {
	t.Helper()
	pass, err := w.svc.RunDue(t.Context(), through)
	if err != nil {
		t.Fatalf("run the subscriptions due: %v", err)
	}
	return pass
}

func day(d *string) string {
	if d == nil {
		return "none"
	}
	return *d
}

// A run makes the invoice its subscription bills, issued today and due on
// its terms, its words filled in for the run's month; sends it by itself,
// numbered, to every address the customer's invoices go to, with the run's
// month in the subject; and moves the subscription on to its next run.
func TestARunMakesItsInvoiceAndSendsIt(t *testing.T) {
	w := newWorld(t)
	one := w.due(t)
	made := w.entries(t)

	if pass := w.runDue(t, today); pass != (subscriptions.Pass{Made: 1, Sent: 1}) {
		t.Fatalf("pass %+v, want one made and sent", pass)
	}
	invs := w.invoicesOf(t, one.Subscription.ID)
	if len(invs) != 1 {
		t.Fatalf("%d invoices, want 1", len(invs))
	}
	inv := invs[0]
	if inv.Status != models.InvoiceDue || inv.Number == nil || *inv.Number != "INV-2026-0001" ||
		inv.Title != "Managed IT & website care" || inv.IssuedOn != today || inv.DueOn != "2027-01-07" ||
		inv.TermsDays != 30 || day(inv.RunOn) != today || inv.Total != 95000 || inv.CreatedBy != "BillCycle" ||
		inv.SentBy != "BillCycle" || strings.Join(inv.SendTo, ",") != "harbor-and-pine-dental@example.com" {
		t.Fatalf("the invoice: %+v", inv)
	}
	var lines []models.InvoiceLine
	if err := w.db.Where("invoice_id = ?", inv.ID).Order("line_no").Find(&lines).Error; err != nil {
		t.Fatal(err)
	}
	if len(lines) != 3 || lines[0].Description != "Website care, December 2026" || lines[0].ProductID == nil ||
		lines[1].Details != "An hour a month." || lines[2].Kind != models.LineDiscount || lines[2].Amount != -5000 {
		t.Fatalf("its lines: %+v", lines)
	}
	if got := w.emails(t); len(got) != 1 || got[0] != "Your December invoice" {
		t.Fatalf("emails %v, want the run's", got)
	}
	sub := w.sub(t, one.Subscription.ID)
	if sub.Status != models.SubscriptionActive || day(sub.NextRunOn) != "2027-01-01" || sub.Runs != 1 {
		t.Fatalf("the subscription: %s, next %s, %d runs", sub.Status, day(sub.NextRunOn), sub.Runs)
	}
	got := w.actions(t)[made:]
	want := []string{invoices.ActionDraftMade, subscriptions.ActionRan, invoices.ActionSent}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("the trail: %v, want %v", got, want)
	}
	var sent models.Activity
	if err := w.db.Where("action = ?", invoices.ActionSent).Take(&sent).Error; err != nil {
		t.Fatal(err)
	}
	if sent.ActorName != "BillCycle" || strings.Contains(sent.Details, "scheduled_by") {
		t.Errorf("the send was recorded as %s, %s", sent.ActorName, sent.Details)
	}
	var ran models.Activity
	if err := w.db.Where("action = ?", subscriptions.ActionRan).Take(&ran).Error; err != nil {
		t.Fatal(err)
	}
	if ran.SubjectKind != "" || ran.Details != `{"drafts":0,"invoices":1,"on":"2026-12-08","sent":1}` {
		t.Errorf("the run log: %s %s", ran.SubjectKind, ran.Details)
	}

	// Run again, nothing is due: the next run is January's.
	if pass := w.runDue(t, today); pass != (subscriptions.Pass{}) {
		t.Fatalf("a second pass made %+v", pass)
	}
	if n := w.entries(t); n != made+3 {
		t.Errorf("a pass that made nothing logged %d entries", n-made-3)
	}
}

// Its note is kept as an invoice keeps one, and is under the lines of the
// invoice its next run would make, as the portal shows it, and of each
// invoice it makes.
func TestItsNoteIsOnEachInvoice(t *testing.T) {
	w := newWorld(t)
	one := w.due(t, func(in *subscriptions.Input) {
		in.Note = "  Thank you for being with us.  \r\n\r\nQuestions: hello@fjordworks.example\n "
	})
	const note = "Thank you for being with us.\n\nQuestions: hello@fjordworks.example"
	if got := w.sub(t, one.Subscription.ID).Note; got != note {
		t.Fatalf("kept %q", got)
	}
	shown, err := w.svc.Portal(t.Context(), one.Customer)
	if err != nil || len(shown) != 1 || shown[0].Next == nil || shown[0].Next.Sheet.Invoice.Note != note {
		t.Fatalf("the portal's next invoice: %+v (%v)", shown, err)
	}
	w.runDue(t, today)
	if invs := w.invoicesOf(t, one.Subscription.ID); len(invs) != 1 || invs[0].Note != note {
		t.Fatalf("the invoices made: %+v", invs)
	}
}

// One that does not send itself makes a draft, numbered only when staff
// send it, and emails nobody.
func TestARunKeptAsADraft(t *testing.T) {
	w := newWorld(t)
	one := w.due(t, func(in *subscriptions.Input) { in.SendItself = false })
	if pass := w.runDue(t, today); pass != (subscriptions.Pass{Made: 1}) {
		t.Fatalf("pass %+v, want one made", pass)
	}
	invs := w.invoicesOf(t, one.Subscription.ID)
	if len(invs) != 1 || invs[0].Status != models.InvoiceDraft || invs[0].Number != nil {
		t.Fatalf("invoices %+v, want a draft", invs)
	}
	var waiting int64
	if err := w.db.Model(&models.ScheduledSend{}).Count(&waiting).Error; err != nil {
		t.Fatal(err)
	}
	if waiting != 0 || len(w.emails(t)) != 0 {
		t.Errorf("%d sends scheduled, emails %v", waiting, w.emails(t))
	}
}

// The days a run was missed, the server down, are caught up when it comes
// back, each invoice made today and naming its own run's month, and the
// schedule moves on past today.
func TestMissedRunsAreCaughtUp(t *testing.T) {
	w := newWorld(t)
	one := w.due(t, func(in *subscriptions.Input) {
		in.EveryCount, in.EveryUnit, in.OnDay = 1, models.EveryDays, 0
		in.Lines[0].Description = "Website care, {month} {year}"
	})
	w.set(t, one.Subscription, "next_run_on", "2026-11-29")
	if pass := w.runDue(t, today); pass != (subscriptions.Pass{Made: 10, Sent: 10}) {
		t.Fatalf("pass %+v, want ten made and sent", pass)
	}
	invs := w.invoicesOf(t, one.Subscription.ID)
	if len(invs) != 10 || day(invs[0].RunOn) != "2026-11-29" || day(invs[9].RunOn) != today {
		t.Fatalf("%d invoices, from %s", len(invs), day(invs[0].RunOn))
	}
	for _, inv := range invs {
		if inv.IssuedOn != today || inv.Status != models.InvoiceDue {
			t.Errorf("the %s run's invoice is %s, issued %s", day(inv.RunOn), inv.Status, inv.IssuedOn)
		}
	}
	var first models.InvoiceLine
	if err := w.db.Where("invoice_id = ? AND line_no = 1", invs[0].ID).Take(&first).Error; err != nil {
		t.Fatal(err)
	}
	if first.Description != "Website care, November 2026" {
		t.Errorf("November's run says %q", first.Description)
	}
	if sub := w.sub(t, one.Subscription.ID); day(sub.NextRunOn) != "2026-12-09" || sub.Runs != 10 {
		t.Errorf("next %s after %d runs", day(sub.NextRunOn), sub.Runs)
	}
}

// Runs caught up for more than one subscription are made a day at a time,
// so that their invoices are numbered in the order of the days they are for.
func TestCaughtUpRunsGoInTheirDaysOrder(t *testing.T) {
	w := newWorld(t)
	daily := func(in *subscriptions.Input) { in.EveryCount, in.EveryUnit, in.OnDay = 1, models.EveryDays, 0 }
	first := w.due(t, daily)
	in := care(w.customer(t, "Kestrel Law"))
	in.StartsOn = today
	daily(&in)
	second := w.make(t, in)
	w.set(t, first.Subscription, "next_run_on", "2026-12-05")
	w.set(t, second.Subscription, "next_run_on", "2026-12-06")
	if pass := w.runDue(t, today); pass != (subscriptions.Pass{Made: 7, Sent: 7}) {
		t.Fatalf("pass %+v, want seven made and sent", pass)
	}
	var invs []models.Invoice
	if err := w.db.Where("subscription_id IS NOT NULL").Order("number").Find(&invs).Error; err != nil {
		t.Fatal(err)
	}
	which := map[uint64]string{first.Subscription.ID: "first", second.Subscription.ID: "second"}
	var got []string
	for _, inv := range invs {
		got = append(got, day(inv.RunOn)+" "+which[*inv.SubscriptionID])
	}
	want := []string{
		"2026-12-05 first", "2026-12-06 first", "2026-12-06 second", "2026-12-07 first", "2026-12-07 second",
		today + " first", today + " second",
	}
	if strings.Join(got, ", ") != strings.Join(want, ", ") {
		t.Errorf("by number:\n got %v\nwant %v", got, want)
	}
}

// What is not due, or may not run, is left as it is: a run to come, one
// paused or ended, and one whose customer was archived or now pays in
// another currency, which waits, its page saying why.
func TestWhatDoesNotRun(t *testing.T) {
	tests := []struct {
		name  string
		set   func(t *testing.T, w *world, one *subscriptions.One)
		waits string
	}{
		{"its run is tomorrow", func(t *testing.T, w *world, one *subscriptions.One) {
			w.set(t, one.Subscription, "next_run_on", "2026-12-09")
		}, ""},
		{"paused", func(t *testing.T, w *world, one *subscriptions.One) {
			w.set(t, one.Subscription, "status", models.SubscriptionPaused)
		}, ""},
		{"ended", func(t *testing.T, w *world, one *subscriptions.One) {
			w.set(t, one.Subscription, "status", models.SubscriptionEnded)
		}, ""},
		{"its customer archived", func(t *testing.T, w *world, one *subscriptions.One) {
			if err := w.db.Model(&one.Customer).Update("archived_at", now).Error; err != nil {
				t.Fatal(err)
			}
		}, subscriptions.WaitsArchived},
		{"its customer in another currency", func(t *testing.T, w *world, one *subscriptions.One) {
			if err := w.db.Model(&one.Customer).Update("currency", "EUR").Error; err != nil {
				t.Fatal(err)
			}
		}, subscriptions.WaitsCurrency},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			one := w.due(t)
			tt.set(t, w, one)
			if pass := w.runDue(t, today); pass != (subscriptions.Pass{}) {
				t.Fatalf("pass %+v, want nothing made", pass)
			}
			// Nor is it made by a pass that found it due a moment before.
			if _, made, err := w.svc.RunOne(t.Context(), one.Subscription.ID, today); err != nil || made {
				t.Fatalf("found due before: made %v, %v", made, err)
			}
			got, err := w.svc.Get(t.Context(), one.Subscription.ID)
			if err != nil {
				t.Fatal(err)
			}
			if waits := subscriptions.Waits(got); waits != tt.waits {
				t.Errorf("waits %q, want %q", waits, tt.waits)
			}
		})
	}
}

// Two servers can each find a run due before either has made it: the one
// that locks it second finds it moved on, and makes nothing. Were it found
// due again all the same, the run's invoice could not be made twice.
func TestARunIsMadeOnce(t *testing.T) {
	w := newWorld(t)
	one := w.due(t)
	for i, want := range []bool{true, false} {
		if _, made, err := w.svc.RunOne(t.Context(), one.Subscription.ID, today); err != nil || made != want {
			t.Fatalf("server %d: made %v, %v; want %v", i+1, made, err, want)
		}
	}
	w.set(t, one.Subscription, "next_run_on", today)
	if _, _, err := w.svc.RunOne(t.Context(), one.Subscription.ID, today); !errors.Is(err, gorm.ErrDuplicatedKey) {
		t.Fatalf("making it again: %v, want the run's invoice refused", err)
	}
	if n := len(w.invoicesOf(t, one.Subscription.ID)); n != 1 {
		t.Fatalf("%d invoices, want the run's one", n)
	}
	if sub := w.sub(t, one.Subscription.ID); sub.Runs != 1 || day(sub.NextRunOn) != today {
		t.Errorf("the refused run moved it on: %d runs, next %s", sub.Runs, day(sub.NextRunOn))
	}
}

// An end after so many invoices, or on a day, ends the subscription with
// the run that leaves it none to come, which its history says.
func TestTheLastRunEndsIt(t *testing.T) {
	tests := []struct {
		name string
		edit func(in *subscriptions.Input)
		runs int
	}{
		{"after two invoices", func(in *subscriptions.Input) {
			in.EveryCount, in.EveryUnit, in.OnDay = 1, models.EveryDays, 0
			in.Ends, in.EndsAfterRuns = subscriptions.EndsAfter, 2
		}, 2},
		{"on a day before the next", func(in *subscriptions.Input) {
			in.Ends, in.EndsOnDay = subscriptions.EndsOn, "2026-12-20"
		}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			one := w.due(t, tt.edit)
			w.set(t, one.Subscription, "next_run_on", "2026-12-07")
			if one.Subscription.EveryUnit != models.EveryDays {
				w.set(t, one.Subscription, "next_run_on", today)
			}
			if pass := w.runDue(t, today); pass.Made != tt.runs {
				t.Fatalf("made %d, want %d", pass.Made, tt.runs)
			}
			sub := w.sub(t, one.Subscription.ID)
			if sub.Status != models.SubscriptionEnded || sub.NextRunOn != nil || sub.Runs != tt.runs {
				t.Fatalf("the subscription: %s, next %s, %d runs", sub.Status, day(sub.NextRunOn), sub.Runs)
			}
			var ended models.Activity
			if err := w.db.Where("action = ?", subscriptions.ActionEnded).Take(&ended).Error; err != nil {
				t.Fatal(err)
			}
			if ended.ActorName != "BillCycle" || ended.SubjectID == nil || *ended.SubjectID != sub.ID {
				t.Errorf("its end was recorded as %+v", ended)
			}
		})
	}
}

// A line's words filled in for the run are kept within what an invoice's
// line keeps, cut at a character's start.
func TestFilledInWordsKeepWithinALine(t *testing.T) {
	w := newWorld(t)
	// 255 bytes, as many as a line keeps, which December's name makes one
	// more, cutting the last é in two.
	long := "{month}" + strings.Repeat("é", 124)
	one := w.due(t, func(in *subscriptions.Input) { in.Lines[0].Description = long })
	w.runDue(t, today)
	invs := w.invoicesOf(t, one.Subscription.ID)
	var first models.InvoiceLine
	if err := w.db.Where("invoice_id = ? AND line_no = 1", invs[0].ID).Take(&first).Error; err != nil {
		t.Fatal(err)
	}
	if first.Description != "December"+strings.Repeat("é", 123) {
		t.Errorf("%d bytes: %q", len(first.Description), first.Description)
	}
}

// The page lists the invoices the runs made, the latest first, with the
// payment that paid each one paid, and counts those issued this year, drafts
// and void ones left out.
func TestTheInvoicesItIssued(t *testing.T) {
	w := newWorld(t)
	one := w.due(t, func(in *subscriptions.Input) { in.EveryCount, in.EveryUnit, in.OnDay = 1, models.EveryDays, 0 })
	w.set(t, one.Subscription, "next_run_on", "2026-12-05")
	w.runDue(t, today)
	invs := w.invoicesOf(t, one.Subscription.ID)
	if err := w.db.Model(&invs[0]).Updates(map[string]any{"status": models.InvoiceVoid}).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&invs[1]).Updates(map[string]any{"status": models.InvoiceDraft}).Error; err != nil {
		t.Fatal(err)
	}
	w.paid(t, invs[3], "PAY-2026-0001")
	issued, err := w.svc.Issued(t.Context(), w.sub(t, one.Subscription.ID), 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(issued.Latest) != 3 || day(issued.Latest[0].RunOn) != today || day(issued.Latest[2].RunOn) != "2026-12-06" ||
		issued.Count != 2 || issued.Total != 190000 || issued.Currency != "USD" {
		t.Fatalf("issued: %d latest, from %s; %d this year, %d", len(issued.Latest), day(issued.Latest[0].RunOn),
			issued.Count, issued.Total)
	}
	if p, ok := issued.PaidWith[invs[3].ID]; len(issued.PaidWith) != 1 || !ok || p.Payment.Number != "PAY-2026-0001" ||
		p.Payment.Method != models.MethodCheck {
		t.Errorf("paid with %+v", issued.PaidWith)
	}

	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "payment_allocations"})
	if _, err := w.svc.Issued(t.Context(), w.sub(t, one.Subscription.ID), 3); !errors.Is(err, testsupport.ErrInjected) {
		t.Errorf("reading what paid them: %v, want the failure", err)
	}
}

// paid has inv paid in full by a check numbered number, as the payments
// service would have kept it.
func (w *world) paid(t *testing.T, inv models.Invoice, number string) {
	t.Helper()
	p := models.Payment{
		Number: number, CustomerID: inv.CustomerID, Status: models.PaymentSucceeded, Method: models.MethodCheck,
		Reference: "3134", Amount: inv.Total, Currency: inv.Currency, ReceivedOn: today, RecordedBy: "Sam Ortiz",
		CreatedAt: w.clock, UpdatedAt: w.clock,
	}
	if err := w.db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Create(&models.PaymentAllocation{PaymentID: p.ID, InvoiceID: inv.ID, Amount: inv.Total}).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&inv).Updates(map[string]any{
		"status": models.InvoicePaid, "amount_paid": inv.Total, "paid_on": today,
	}).Error; err != nil {
		t.Fatal(err)
	}
}

// A change that leaves no run to come ends a subscription that has run,
// and its history says so after the change.
func TestAChangeThatLeavesNoRunEndsIt(t *testing.T) {
	w := newWorld(t)
	one := w.due(t)
	w.runDue(t, today)
	in := care(&one.Customer)
	in.StartsOn, in.Ends, in.EndsAfterRuns = today, subscriptions.EndsAfter, 1
	got, err := w.svc.Change(t.Context(), sam, one.Subscription.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	if s := got.Subscription; s.Status != models.SubscriptionEnded || s.NextRunOn != nil || s.Runs != 1 {
		t.Fatalf("the subscription: %s, next %s, %d runs", s.Status, day(s.NextRunOn), s.Runs)
	}
	if e := w.last(t); e.Action != subscriptions.ActionEnded || e.Actor != "Sam Ortiz" {
		t.Errorf("the last entry: %+v", e)
	}
}

// Working out one that has run counts the invoices it made against an end
// after so many.
func TestWorkingOutCountsWhatItMade(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Harbor & Pine Dental")
	w.product(t, "web-care", "Website care", 90000)
	in := care(c)
	in.Ends, in.EndsAfterRuns, in.Made = subscriptions.EndsAfter, 3, 2
	worked, err := w.svc.WorkOut(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	if len(worked.Next) != 1 || worked.Next[0].On != "2027-01-01" {
		t.Errorf("next %+v, want January's alone", worked.Next)
	}
}

// The worker makes the day's runs from their time where the business is, six
// until another is set; before it, only those of a day gone by. It records
// the day's pass once a day, whatever happens to that time since, and any
// pass that made invoices.
func TestTheWorker(t *testing.T) {
	at := func(hour, minute int) time.Time {
		ny, err := time.LoadLocation("America/New_York")
		if err != nil {
			t.Fatal(err)
		}
		return time.Date(2026, 12, 8, hour, minute, 0, 0, ny)
	}
	last := func(t *testing.T, w *world) (models.JobRun, bool) {
		t.Helper()
		r, ok, err := w.jobs.Last(t.Context(), jobs.Subscriptions)
		if err != nil {
			t.Fatal(err)
		}
		return r, ok
	}

	t.Run("before six, only a day gone by", func(t *testing.T) {
		w := newWorld(t)
		one := w.due(t)
		w.clock = at(5, 59)
		w.svc.Look(t.Context())
		if n := len(w.invoicesOf(t, one.Subscription.ID)); n != 0 {
			t.Fatalf("today's run was made before six: %d", n)
		}
		if _, ok := last(t, w); ok {
			t.Fatal("a pass that made nothing before six was recorded")
		}
		w.set(t, one.Subscription, "next_run_on", "2026-12-07")
		w.svc.Look(t.Context())
		if n := len(w.invoicesOf(t, one.Subscription.ID)); n != 1 {
			t.Fatalf("yesterday's run made %d", n)
		}
		if r, ok := last(t, w); !ok || r.LastCount != 1 {
			t.Fatalf("the pass recorded %+v", r)
		}
	})

	t.Run("from six, today's, and the morning recorded once", func(t *testing.T) {
		w := newWorld(t)
		w.clock = at(6, 0)
		w.svc.Look(t.Context())
		r, ok := last(t, w)
		if !ok || r.LastCount != 0 || !r.LastRunAt.Equal(at(6, 0)) {
			t.Fatalf("the morning's pass recorded %+v", r)
		}
		w.clock = at(6, 1)
		w.svc.Look(t.Context())
		if r, _ := last(t, w); !r.LastRunAt.Equal(at(6, 0)) {
			t.Fatalf("a later pass that made nothing was recorded at %v", r.LastRunAt)
		}
		one := w.due(t)
		w.clock = at(9, 30)
		w.svc.Look(t.Context())
		if n := len(w.invoicesOf(t, one.Subscription.ID)); n != 1 {
			t.Fatalf("today's run made %d", n)
		}
		if r, _ := last(t, w); r.LastCount != 1 || !r.LastRunAt.Equal(at(9, 30)) {
			t.Fatalf("the pass that made one recorded %+v", r)
		}
	})

	t.Run("at midnight, as Settings has it", func(t *testing.T) {
		w := newWorld(t)
		w.rules.v.Server.SubscriptionsAt = "00:00"
		one := w.due(t)
		w.clock = at(0, 0).Add(-time.Minute)
		w.svc.Look(t.Context())
		if n := len(w.invoicesOf(t, one.Subscription.ID)); n != 0 {
			t.Fatalf("the run was made the day before its own: %d", n)
		}
		w.clock = at(0, 0)
		w.svc.Look(t.Context())
		if got := w.invoicesOf(t, one.Subscription.ID); len(got) != 1 || got[0].IssuedOn != "2026-12-08" {
			t.Fatalf("as the day began, made %+v", got)
		}
		if r, _ := last(t, w); r.DoneThrough != "2026-12-08" || r.LastCount != 1 {
			t.Fatalf("the pass recorded %+v", r)
		}
	})

	t.Run("its time moved to later once the day's went, then to before now", func(t *testing.T) {
		w := newWorld(t)
		w.clock = at(6, 0)
		w.svc.Look(t.Context())
		w.rules.v.Server.SubscriptionsAt = "18:30"
		one := w.due(t)
		w.clock = at(12, 0)
		w.svc.Look(t.Context())
		if n := len(w.invoicesOf(t, one.Subscription.ID)); n != 0 {
			t.Fatalf("a run of today was made before the time: %d", n)
		}
		w.rules.v.Server.SubscriptionsAt = "11:30"
		w.clock = at(12, 1)
		w.svc.Look(t.Context())
		if n := len(w.invoicesOf(t, one.Subscription.ID)); n != 1 {
			t.Fatalf("its time gone by, the run made %d", n)
		}
		w.rules.v.Server.SubscriptionsAt = "18:30"
		w.clock = at(18, 30)
		w.svc.Look(t.Context())
		if r, _ := last(t, w); r.DoneThrough != "2026-12-08" || !r.LastRunAt.Equal(at(12, 1)) {
			t.Fatalf("a day done already was recorded again: %+v", r)
		}
	})

	t.Run("trouble is recorded, and nothing else", func(t *testing.T) {
		w := newWorld(t)
		w.clock = at(6, 0)
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "subscriptions", After: 2})
		w.svc.Look(t.Context())
		if r, ok := last(t, w); !ok || r.FailingSince == nil || !strings.Contains(r.Problem, "find the subscriptions due") {
			t.Fatalf("the trouble recorded %+v", r)
		}
	})

	t.Run("without a record of runs, and stopped", func(t *testing.T) {
		w := newWorld(t)
		one := w.due(t)
		w.clock = at(6, 0)
		svc := subscriptions.New(w.db, w.rules, w.invoices, subscriptions.Options{Now: func() time.Time { return w.clock }},
			testsupport.Logger())
		svc.Look(t.Context())
		if n := len(w.invoicesOf(t, one.Subscription.ID)); n != 1 {
			t.Fatalf("made %d", n)
		}
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"})
		svc.Look(t.Context())
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		w.svc.Look(ctx)
		svc.Run(ctx)
		if _, ok := last(t, w); ok {
			t.Fatal("a stopped look was recorded")
		}
	})
}
