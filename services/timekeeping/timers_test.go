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

package timekeeping_test

import (
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/timekeeping"
	"github.com/billcycle/billcycle/testsupport"
)

// start starts the timer of the member of staff with username, failing the
// test if it cannot.
func (w *world) start(t *testing.T, username string, in timekeeping.TimerInput) *models.Timer {
	t.Helper()
	timer, err := w.svc.Start(t.Context(), w.who(username), in)
	if err != nil {
		t.Fatalf("start %+v as %s: %v", in, username, err)
	}
	return timer
}

// timers are the timers running, the first started first.
func (w *world) timers(t *testing.T) []models.Timer {
	t.Helper()
	var rows []models.Timer
	if err := w.db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

// A timer is started on what the window says, billable as its project says,
// and the trail is not told: its time is, once it is stopped.
func TestStartingATimer(t *testing.T) {
	tests := []struct {
		name     string
		in       func(w *world) timekeeping.TimerInput
		billable bool
	}{
		{"on an hourly project's task", func(w *world) timekeeping.TimerInput {
			return timekeeping.TimerInput{Project: &w.hourly.ID, Task: w.task("Survey new office"), Billable: true,
				Note: " Insurance card upload "}
		}, true},
		{"on an hourly project, switched off", func(w *world) timekeeping.TimerInput {
			return timekeeping.TimerInput{Project: &w.hourly.ID}
		}, false},
		{"on a fixed price's milestone", func(w *world) timekeeping.TimerInput {
			return timekeeping.TimerInput{Project: &w.fixed.ID, Milestone: w.milestone("Design")}
		}, true},
		{"on an internal project", func(w *world) timekeeping.TimerInput {
			return timekeeping.TimerInput{Project: &w.internal.ID, Billable: true}
		}, false},
		{"on no project", func(*world) timekeeping.TimerInput {
			return timekeeping.TimerInput{Note: "Customer calls", Billable: true}
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			in := tt.in(w)
			got := w.start(t, "priya", in)
			timers := w.timers(t)
			if len(timers) != 1 || timers[0].ID != got.ID {
				t.Fatalf("timers = %+v", timers)
			}
			tm := timers[0]
			if tm.StaffID != w.team["priya"].ID || tm.Billable != tt.billable || !tm.StartedAt.Equal(now) ||
				!same(tm.ProjectID, in.Project) || !same(tm.TaskID, in.Task) || !same(tm.MilestoneID, in.Milestone) ||
				tm.Note != strings.TrimSpace(in.Note) {
				t.Errorf("kept %+v", tm)
			}
			if trail := w.trail(t); len(trail) != 0 {
				t.Errorf("trail = %+v, want nothing yet", trail)
			}
		})
	}
}

// A timer is refused, and nothing is written, for somebody whose timer is
// running already, on a project marked done, and on what is not the
// project's.
func TestStartingRefuses(t *testing.T) {
	tests := []struct {
		name    string
		before  func(t *testing.T, w *world)
		in      func(w *world) timekeeping.TimerInput
		code    apierr.Code
		field   string
		message string
	}{
		{"a second timer", func(t *testing.T, w *world) { w.start(t, "priya", timekeeping.TimerInput{}) },
			func(w *world) timekeeping.TimerInput { return timekeeping.TimerInput{Project: &w.hourly.ID} },
			apierr.CodeConflict, "", "Your timer is running already: stop it to start another."},
		{"a second timer, started at once", func(t *testing.T, w *world) {
			testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Create, Table: "timers", Err: gorm.ErrDuplicatedKey})
		}, func(*world) timekeeping.TimerInput { return timekeeping.TimerInput{} },
			apierr.CodeConflict, "", "Your timer is running already: stop it to start another."},
		{"a project marked done", nil,
			func(w *world) timekeeping.TimerInput { return timekeeping.TimerInput{Project: &w.done.ID} },
			apierr.CodeValidation, "project", "Patient portal integration is done: reopen it to log time on it."},
		{"another project's task", nil, func(w *world) timekeeping.TimerInput {
			return timekeeping.TimerInput{Project: &w.fixed.ID, Task: w.task("Data import")}
		}, apierr.CodeValidation, "task", "That task is not one of Fleet dashboard, version 2's."},
		{"a note too long", nil, func(*world) timekeeping.TimerInput {
			return timekeeping.TimerInput{Note: strings.Repeat("a", 501)}
		}, apierr.CodeValidation, "note", "That note is too long: 500 characters at most."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			if tt.before != nil {
				tt.before(t, w)
			}
			before := w.snapshot(t)
			_, err := w.svc.Start(t.Context(), w.who("priya"), tt.in(w))
			refused(t, err, tt.code, tt.field, tt.message)
			if after := w.snapshot(t); after != before {
				t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// Stopped, a timer's time is logged on the day it started where the
// business is, to the nearest minute, a minute at least and a day at most,
// billable as its project says now, by whoever stopped it; the trail says a
// timer was stopped, and whose it was when it was somebody else's.
func TestStoppingATimer(t *testing.T) {
	tests := []struct {
		name     string
		by       string
		started  time.Time
		stopped  time.Time
		in       func(w *world) timekeeping.TimerInput
		then     func(w *world)
		day      string
		minutes  int
		billable bool
		person   string
	}{
		{
			name: "her own, an hour and 42 minutes", by: "priya",
			started: time.Date(2026, 12, 6, 12, 30, 0, 0, time.UTC), stopped: time.Date(2026, 12, 6, 14, 12, 16, 0, time.UTC),
			in: func(w *world) timekeeping.TimerInput {
				return timekeeping.TimerInput{Project: &w.hourly.ID, Task: w.task("Survey new office"), Billable: true}
			},
			day: "2026-12-06", minutes: 102, billable: true,
		},
		{
			name: "started late on Saturday evening, where the business is", by: "priya",
			started: time.Date(2026, 12, 6, 4, 30, 0, 0, time.UTC), stopped: time.Date(2026, 12, 6, 5, 0, 0, 0, time.UTC),
			in:  func(*world) timekeeping.TimerInput { return timekeeping.TimerInput{Note: "Customer calls"} },
			day: "2026-12-05", minutes: 30,
		},
		{
			name: "under a minute", by: "priya",
			started: now, stopped: now.Add(20 * time.Second),
			in:  func(*world) timekeeping.TimerInput { return timekeeping.TimerInput{} },
			day: "2026-12-06", minutes: 1,
		},
		{
			name: "left running for days", by: "priya",
			started: now.Add(-72 * time.Hour), stopped: now,
			in:  func(*world) timekeeping.TimerInput { return timekeeping.TimerInput{} },
			day: "2026-12-03", minutes: 24 * 60,
		},
		{
			name: "on a project made internal since", by: "priya",
			started: now, stopped: now.Add(time.Hour),
			in: func(w *world) timekeeping.TimerInput {
				return timekeeping.TimerInput{Project: &w.hourly.ID, Billable: true}
			},
			then: func(w *world) {
				w.db.Model(w.hourly).Updates(map[string]any{"billing": models.ProjectInternal, "customer_id": nil})
			},
			day: "2026-12-06", minutes: 60,
		},
		{
			name: "on a project marked done since", by: "priya",
			started: now, stopped: now.Add(time.Hour),
			in: func(w *world) timekeeping.TimerInput {
				return timekeeping.TimerInput{Project: &w.hourly.ID, Billable: true}
			},
			then: func(w *world) {
				w.db.Model(w.hourly).Updates(map[string]any{"status": models.ProjectDone, "done_at": now})
			},
			day: "2026-12-06", minutes: 60, billable: true,
		},
		{
			name: "somebody else's, by Billing", by: "sam",
			started: now, stopped: now.Add(45 * time.Minute),
			in: func(w *world) timekeeping.TimerInput {
				return timekeeping.TimerInput{Project: &w.fixed.ID, Milestone: w.milestone("Build")}
			},
			day: "2026-12-06", minutes: 45, billable: true, person: "Priya Nair",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.clock = tt.started
			in := tt.in(w)
			timer := w.start(t, "priya", in)
			if tt.then != nil {
				tt.then(w)
			}
			w.clock = tt.stopped
			e, err := w.svc.Stop(t.Context(), w.who(tt.by), timer.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got := w.timers(t); len(got) != 0 {
				t.Errorf("timers = %+v, want none", got)
			}
			got := w.entries(t)
			if len(got) != 1 || got[0].ID != e.ID {
				t.Fatalf("entries = %+v", got)
			}
			g := got[0]
			if g.StaffID != w.team["priya"].ID || g.CreatedByID != w.team[tt.by].ID || g.WorkedOn != tt.day ||
				g.Minutes != tt.minutes || g.Billable != tt.billable || g.Note != in.Note ||
				!same(g.ProjectID, in.Project) || !same(g.TaskID, in.Task) || !same(g.MilestoneID, in.Milestone) ||
				!g.CreatedAt.Equal(tt.stopped) {
				t.Errorf("logged %+v", g)
			}
			trail := w.trail(t)
			if len(trail) != 1 || trail[0].Action != timekeeping.ActionLogged || trail[0].ActorName != w.team[tt.by].Name {
				t.Fatalf("trail = %+v", trail)
			}
			d := details(t, trail[0])
			if d["timer"] != true || d["minutes"] != float64(tt.minutes) || d["worked_on"] != tt.day {
				t.Errorf("details = %v", d)
			}
			if got, _ := d["person"].(string); got != tt.person {
				t.Errorf("person = %q, want %q", got, tt.person)
			}
		})
	}
}

// A timer is stopped by whoever's it is, or by somebody who changes others'
// time; one that is not running is not there to stop.
func TestStoppingRefuses(t *testing.T) {
	w := newWorld(t)
	timer := w.start(t, "sam", timekeeping.TimerInput{})
	before := w.snapshot(t)
	_, err := w.svc.Stop(t.Context(), w.who("priya"), timer.ID)
	refused(t, err, apierr.CodeForbidden, "", "Only Admins and Billing can stop somebody else's timer.")
	_, err = w.svc.Stop(t.Context(), w.who("sam"), 999)
	refused(t, err, apierr.CodeNotFound, "", "There is no timer 999 running.")
	if after := w.snapshot(t); after != before {
		t.Errorf("the refusals changed what was there:\nbefore %s\nafter  %s", before, after)
	}
}

// A timer stopped past 80% of its project's budget tells the lead, as time
// logged by hand does.
func TestAStoppedTimerTellsTheLead(t *testing.T) {
	w := newWorld(t)
	w.log(t, "priya", w.on(w.hourly, 1100))
	timer := w.start(t, "priya", timekeeping.TimerInput{Project: &w.hourly.ID, Billable: true})
	w.clock = now.Add(time.Hour)
	if _, err := w.svc.Stop(t.Context(), w.who("priya"), timer.ID); err != nil {
		t.Fatal(err)
	}
	if got := w.emails(t); len(got) != 1 || got[0].Kept["percent"] != "80%" {
		t.Fatalf("emails = %+v, want the lead told", got)
	}
}

// The timers running are listed the longest running first, each with whose
// it is and what it is on, by name.
func TestTheTimersRunning(t *testing.T) {
	w := newWorld(t)
	if got, err := w.svc.Timers(t.Context()); err != nil || len(got) != 0 {
		t.Fatalf("Timers() = %+v, %v; want none", got, err)
	}
	w.clock = now.Add(-time.Hour)
	w.start(t, "alex", timekeeping.TimerInput{Project: &w.fixed.ID, Milestone: w.milestone("Build")})
	w.clock = now.Add(-2 * time.Hour)
	w.start(t, "priya", timekeeping.TimerInput{Project: &w.hourly.ID, Task: w.task("Survey new office"), Note: "Walk"})
	w.clock = now
	w.start(t, "sam", timekeeping.TimerInput{Note: "Customer calls"})
	got, err := w.svc.Timers(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	type line struct{ who, project, customer, task, milestone, note string }
	name := func(r timekeeping.Running) line {
		l := line{who: r.Staff.Name, note: r.Timer.Note}
		if r.Project != nil {
			l.project = r.Project.Name
		}
		if r.Customer != nil {
			l.customer = r.Customer.Name
		}
		if r.Task != nil {
			l.task = r.Task.Name
		}
		if r.Milestone != nil {
			l.milestone = r.Milestone.Name
		}
		return l
	}
	want := []line{
		{"Priya Nair", "Office move, network and phones", "Kestrel Law", "Survey new office", "", "Walk"},
		{"Alex Rivera", "Fleet dashboard, version 2", "Copperline Logistics", "", "Build", ""},
		{"Sam Ortiz", "", "", "", "", "Customer calls"},
	}
	if len(got) != len(want) {
		t.Fatalf("Timers() = %+v", got)
	}
	for i := range want {
		if name(got[i]) != want[i] {
			t.Errorf("timer %d = %+v, want %+v", i, name(got[i]), want[i])
		}
	}
}
