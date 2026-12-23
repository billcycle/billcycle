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

package invoices

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// newYork is where these tests' business is.
var newYork = func() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic(err)
	}
	return loc
}()

// The steps that fall on a day are counted from it in days where the
// business is, across months, years and the change of the clocks alike; a
// day before the due date of none is no step, and no days after none.
func TestRemindersOn(t *testing.T) {
	tests := []struct {
		name  string
		rules settings.LateFees
		day   time.Time
		want  []reminder
	}{
		{"before and after", settings.LateFees{RemindBefore: true, RemindBeforeDays: 3, RemindAfter: "3,7,14"},
			time.Date(2026, 12, 9, 0, 0, 0, 0, newYork), []reminder{
				{StepBefore, 3, "2026-12-12"}, {StepAfter, 3, "2026-12-06"}, {StepAfter, 7, "2026-12-02"},
				{StepAfter, 14, "2026-11-25"},
			}},
		{"after alone, into last year", settings.LateFees{RemindBeforeDays: 3, RemindAfter: "3"},
			time.Date(2027, 1, 2, 0, 0, 0, 0, newYork), []reminder{{StepAfter, 3, "2026-12-30"}}},
		{"before alone, across the change of the clocks", settings.LateFees{RemindBefore: true, RemindBeforeDays: 7},
			time.Date(2026, 3, 7, 0, 0, 0, 0, newYork), []reminder{{StepBefore, 7, "2026-03-14"}}},
		{"a day before of none", settings.LateFees{RemindBefore: true}, time.Date(2026, 12, 9, 0, 0, 0, 0, newYork), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := remindersOn(tt.rules, tt.day); !slices.Equal(got, tt.want) {
				t.Fatalf("remindersOn = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// remindingInNewYork is a business in New York that reminds three days
// before an invoice is due, when remind says, but not while autopay is
// collecting an invoice or a bank payment towards it is clearing.
type remindingInNewYork struct {
	remind bool
	// at is the time the reminders go, "" for the one they do by default.
	at string
}

func (r remindingInNewYork) Current() settings.Values {
	return settings.Values{
		General: settings.General{TimeZone: "America/New_York"},
		LateFees: settings.LateFees{
			RemindBefore: r.remind, RemindBeforeDays: 3, SkipAutopay: true, SkipClearing: true,
		},
		Server: settings.Server{RemindersAt: r.at},
	}
}

// seenRuns record what each look recorded, and say the last run was last
// (found when it has a name), or fail with err.
type seenRuns struct {
	last models.JobRun
	err  error
	seen []string
}

func (r *seenRuns) Done(_ context.Context, name string) { r.seen = append(r.seen, "done "+name) }
func (r *seenRuns) Went(_ context.Context, name, day string, n int) {
	r.seen = append(r.seen, fmt.Sprintf("went %s %s: %d", name, day, n))
}
func (r *seenRuns) Failed(_ context.Context, name string, problem error) {
	r.seen = append(r.seen, "failed "+name+": "+problem.Error())
}
func (r *seenRuns) Last(context.Context, string) (models.JobRun, bool, error) {
	return r.last, r.last.Name != "", r.err
}

// at is the day and time given where the business is.
func at(day, clock string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", day+" "+clock, newYork)
	if err != nil {
		panic(err)
	}
	return t
}

// A look sends the day's reminders from their time where the business is,
// 7:00 until Settings › Server sets another, unless it knows they went today:
// this instance sent them, or the last run says that the day's are done, on
// whichever instance, and met no trouble since. A run that met
// trouble is tried again, and one that cannot learn how the last went is
// trouble too. What it says is the day the reminders are known to have
// gone. A look cut short as the server stops records nothing.
func TestLookingForReminders(t *testing.T) {
	failing := at("2026-12-09", "07:00")
	tests := []struct {
		name   string
		clock  time.Time
		done   string
		runs   *seenRuns
		remind bool
		fault  bool
		want   string
		seen   []string
		at     string
	}{
		{"before seven", at("2026-12-09", "06:59"), "", &seenRuns{}, false, false, "", nil, ""},
		{"known to have gone", at("2026-12-09", "08:00"), "2026-12-09", &seenRuns{}, false, false, "2026-12-09", nil, ""},
		{"gone on another instance", at("2026-12-09", "08:00"), "",
			&seenRuns{last: models.JobRun{Name: jobs.Reminders, LastRunAt: at("2026-12-09", "07:00"),
				DoneThrough: "2026-12-09"}}, false, false, "2026-12-09", nil, ""},
		{"never run", at("2026-12-09", "08:00"), "", &seenRuns{}, false, false, "2026-12-09",
			[]string{"went reminders 2026-12-09: 0"}, ""},
		{"gone yesterday", at("2026-12-09", "07:00"), "2026-12-08",
			&seenRuns{last: models.JobRun{Name: jobs.Reminders, LastRunAt: at("2026-12-08", "07:00"),
				DoneThrough: "2026-12-08"}}, false, false, "2026-12-09", []string{"went reminders 2026-12-09: 0"}, ""},
		{"at midnight, as Settings has it", at("2026-12-09", "00:00"), "2026-12-08", &seenRuns{}, false, false,
			"2026-12-09", []string{"went reminders 2026-12-09: 0"}, "00:00"},
		{"before the time Settings has", at("2026-12-09", "18:29"), "", &seenRuns{}, false, false, "", nil, "18:30"},
		{"gone before their time was moved to later", at("2026-12-09", "18:30"), "",
			&seenRuns{last: models.JobRun{Name: jobs.Reminders, LastRunAt: at("2026-12-09", "07:00"),
				DoneThrough: "2026-12-09"}}, false, false, "2026-12-09", nil, "18:30"},
		{"in trouble since seven", at("2026-12-09", "08:00"), "",
			&seenRuns{last: models.JobRun{Name: jobs.Reminders, LastRunAt: at("2026-12-09", "07:59"),
				DoneThrough: "2026-12-08", FailingSince: &failing}},
			false, false, "2026-12-09", []string{"went reminders 2026-12-09: 0"}, ""},
		{"the last run unread", at("2026-12-09", "08:00"), "", &seenRuns{err: errors.New("the database is down")},
			false, false, "", []string{"failed reminders: the database is down"}, ""},
		{"trouble sending", at("2026-12-09", "08:00"), "", &seenRuns{}, true, true, "",
			[]string{"failed reminders: find the invoices to remind: testsupport: injected failure"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, gdb := bare(t)
			svc.settings, svc.runs = remindingInNewYork{remind: tt.remind, at: tt.at}, tt.runs
			svc.now = func() time.Time { return tt.clock.UTC() }
			if tt.fault {
				testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: "invoices"})
			}
			if got := svc.lookForReminders(t.Context(), tt.done); got != tt.want {
				t.Errorf("lookForReminders = %q, want %q", got, tt.want)
			}
			if !slices.Equal(tt.runs.seen, tt.seen) {
				t.Errorf("recorded %q, want %q", tt.runs.seen, tt.seen)
			}
		})
	}

	t.Run("stopped", func(t *testing.T) {
		svc, _ := bare(t)
		runs := &seenRuns{}
		svc.settings, svc.runs = remindingInNewYork{remind: true}, runs
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if got := svc.lookForReminders(ctx, ""); got != "" || len(runs.seen) != 0 {
			t.Fatalf("lookForReminders = %q, recording %q; want nothing", got, runs.seen)
		}
	})

	t.Run("with no runs kept", func(t *testing.T) {
		svc, gdb := bare(t)
		svc.settings = remindingInNewYork{}
		if got := svc.lookForReminders(t.Context(), ""); got != "2026-12-09" {
			t.Fatalf("lookForReminders = %q, want the reminders gone", got)
		}
		svc.settings = remindingInNewYork{remind: true}
		testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: "invoices"})
		if got := svc.lookForReminders(t.Context(), "2026-12-08"); got != "2026-12-08" {
			t.Fatalf("lookForReminders = %q, want the day before still", got)
		}
	})
}

// A reminder found due is sent only if it is due still once its invoice is
// locked: one that was deleted, paid, voided, left out or its customer
// archived or left out since is left alone, as is one whose due date is not
// today's step; one sent today or never is not reminded yet; and one
// reminded today already, by another instance, counts as reminded and sends
// nothing more.
func TestARemindNoLongerDueIsLeftAlone(t *testing.T) {
	today := time.Date(2026, 12, 9, 0, 0, 0, 0, newYork)
	steps := map[string]reminder{"2026-12-12": {StepBefore, 3, "2026-12-12"}}
	yesterday := today.Add(-time.Hour)
	tests := []struct {
		name     string
		invoice  func(*models.Invoice)
		customer func(*models.Customer)
		entry    bool
		want     bool
	}{
		{"due another day", func(inv *models.Invoice) { inv.DueOn = "2026-12-13" }, nil, false, false},
		{"void", func(inv *models.Invoice) { inv.Status = models.InvoiceVoid }, nil, false, false},
		{"left out", func(inv *models.Invoice) { inv.RemindersOff = true }, nil, false, false},
		{"a bank payment clearing", func(inv *models.Invoice) { inv.AmountClearing = 100 }, nil, false, false},
		{"autopay collecting it", func(inv *models.Invoice) { inv.AutopayState = models.AutopayRetrying }, nil, false, false},
		{"uncollectible", func(inv *models.Invoice) { inv.AutopayState = models.AutopayUncollectible }, nil, false, false},
		{"sent today", func(inv *models.Invoice) { inv.SentAt = &eight }, nil, false, false},
		{"never sent", func(inv *models.Invoice) { inv.SentAt = nil }, nil, false, false},
		{"its customer archived", nil, func(c *models.Customer) { c.ArchivedAt = &yesterday }, false, false},
		{"its customer left out", nil, func(c *models.Customer) { c.RemindersOff = true }, false, false},
		{"reminded today already", nil, nil, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, gdb := bare(t)
			svc.settings = remindingInNewYork{remind: true}
			c := &models.Customer{
				Slug: "kestrel-law", Name: "Kestrel Law", NameKey: "kestrel law", Email: "billing@kestrel.example",
				EmailKey: "billing@kestrel.example", SendTo: []string{}, Country: "US", TermsDays: 30, Currency: "USD",
				Language: "en", Since: "2026-12-01", AddedBy: "Sam Ortiz", CreatedAt: eight, UpdatedAt: eight,
			}
			if tt.customer != nil {
				tt.customer(c)
			}
			keep(t, gdb, c)
			number := "INV-2026-0001"
			inv := draftFor(1)
			inv.CustomerID, inv.Status, inv.Number, inv.DueOn = c.ID, models.InvoiceDue, &number, "2026-12-12"
			inv.SendTo, inv.SentAt = []string{"billing@kestrel.example"}, &yesterday
			if tt.invoice != nil {
				tt.invoice(inv)
			}
			keep(t, gdb, inv)
			if tt.entry {
				keep(t, gdb, &models.Activity{
					OccurredAt: eight, ActorKind: models.ActorSystem, ActorName: "BillCycle", Action: ActionReminded,
					Details: "{}", CustomerID: &c.ID, SubjectKind: models.SubjectInvoice, SubjectID: &inv.ID,
				})
			}
			got, err := svc.remind(t.Context(), inv.ID, steps, today)
			if got != tt.want || err != nil {
				t.Fatalf("remind = %t, %v; want %t", got, err, tt.want)
			}
			var n int64
			if err := gdb.Model(&models.Activity{}).Count(&n).Error; err != nil {
				t.Fatal(err)
			}
			if want := map[bool]int64{true: 1, false: 0}[tt.entry]; n != want {
				t.Fatalf("%d entries, want %d", n, want)
			}
		})
	}

	t.Run("gone", func(t *testing.T) {
		svc, _ := bare(t)
		if got, err := svc.remind(t.Context(), 9999, steps, today); got || err != nil {
			t.Fatalf("remind = %t, %v; want it left alone", got, err)
		}
	})
}
