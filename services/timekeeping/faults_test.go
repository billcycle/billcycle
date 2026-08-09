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
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/timekeeping"
	"github.com/billcycle/billcycle/testsupport"
)

// fixture is what each failure is tried on: Priya's time on the office
// move's survey, and Alex's on the dashboard's build; and their timers,
// running on the same.
type fixture struct {
	priya, alex *models.TimeEntry
	timer       *models.Timer
}

func (w *world) fixture(t *testing.T) fixture {
	t.Helper()
	var f fixture
	in := w.on(w.hourly, 60)
	in.Task = w.task("Survey new office")
	f.priya = w.log(t, "priya", in)
	in = w.on(w.fixed, 120)
	in.Milestone = w.milestone("Build")
	f.alex = w.log(t, "alex", in)
	w.start(t, "alex", timekeeping.TimerInput{Project: &w.fixed.ID, Milestone: w.milestone("Build")})
	f.timer = w.start(t, "priya", timekeeping.TimerInput{Project: &w.hourly.ID, Task: w.task("Survey new office")})
	return f
}

// Each statement the service sends, failed in turn, is an error that says
// what was being done, and leaves the time, the timers, the projects, the
// emails and the trail as they were: a change is all written or none of it.
func TestEveryStatementThatFailsChangesNothing(t *testing.T) {
	type call func(t *testing.T, w *world, f fixture) error
	fault := func(op testsupport.Op, table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: op, Table: table, After: after}
	}
	// logTask logs Sam's time on the office move's cabling, for Priya.
	logTask := func(t *testing.T, w *world, _ fixture) error {
		in := w.on(w.hourly, 30)
		in.Staff, in.Task = w.id("priya"), w.task("Cabling plan and order")
		_, err := w.svc.Log(t.Context(), w.who("sam"), in)
		return err
	}
	logMilestone := func(t *testing.T, w *world, _ fixture) error {
		in := w.on(w.fixed, 30)
		in.Milestone = w.milestone("Design")
		_, err := w.svc.Log(t.Context(), w.who("alex"), in)
		return err
	}
	change := func(t *testing.T, w *world, f fixture) error {
		in := w.on(w.internal, 45)
		_, err := w.svc.Change(t.Context(), w.who("sam"), f.priya.ID, in)
		return err
	}
	// logPast logs Sam's own time on the office move, past 80% of its
	// budget, which tells him as its lead.
	logPast := func(t *testing.T, w *world, _ fixture) error {
		_, err := w.svc.Log(t.Context(), w.who("sam"), w.on(w.hourly, 1100))
		return err
	}
	remove := func(t *testing.T, w *world, f fixture) error {
		return w.svc.Remove(t.Context(), w.who("sam"), f.priya.ID)
	}
	timers := func(t *testing.T, w *world, _ fixture) error {
		_, err := w.svc.Timers(t.Context())
		return err
	}
	start := func(t *testing.T, w *world, _ fixture) error {
		_, err := w.svc.Start(t.Context(), w.who("sam"), timekeeping.TimerInput{Project: &w.hourly.ID})
		return err
	}
	stop := func(t *testing.T, w *world, f fixture) error {
		_, err := w.svc.Stop(t.Context(), w.who("sam"), f.timer.ID)
		return err
	}
	week := func(t *testing.T, w *world, _ fixture) error {
		_, err := w.svc.Week(t.Context(), "")
		return err
	}
	day := func(t *testing.T, w *world, _ fixture) error {
		_, err := w.svc.Day(t.Context(), "")
		return err
	}
	ready := func(t *testing.T, w *world, _ fixture) error {
		_, err := w.svc.Ready(t.Context())
		return err
	}
	choices := func(t *testing.T, w *world, _ fixture) error {
		_, err := w.svc.Choices(t.Context())
		return err
	}
	thisWeek := func(t *testing.T, w *world, _ fixture) error {
		_, err := w.svc.ThisWeek(t.Context())
		return err
	}
	logged := func(t *testing.T, w *world, _ fixture) error {
		_, err := w.svc.Logged(t.Context(), []uint64{w.hourly.ID})
		return err
	}
	onProject := func(t *testing.T, w *world, _ fixture) error {
		_, err := w.svc.OnProject(t.Context(), w.hourly.ID)
		return err
	}
	q, create := testsupport.Query, testsupport.Create
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    call
		says  string
	}{
		{"log: whose", fault(q, "staff", 0), logTask, "read whose time it is"},
		{"log: the project", fault(q, "projects", 0), logTask, "read the project"},
		{"log: the task", fault(q, "project_tasks", 0), logTask, "read the task"},
		{"log: the milestone", fault(q, "project_milestones", 0), logMilestone, "read the milestone"},
		{"log: the time", fault(create, "time_entries", 0), logTask, "log the time"},
		{"log: the trail", fault(create, "activity", 0), logTask, "record time.logged"},
		{"log: adding up the project's time", fault(testsupport.Row, "time_entries", 0), logPast, "add up the project's time"},
		{"log: the lead", fault(q, "staff", 1), logPast, "read who leads the project"},
		{"log: the customer", fault(q, "customers", 0), logPast, "read the project's customer"},
		{"log: the email", fault(create, "emails", 0), logPast, "queue the project_budget email"},
		{"log: noting the email", fault(testsupport.Update, "projects", 0), logPast, "note that the project's lead was told"},

		{"change: the time", fault(q, "time_entries", 0), change, "read the time"},
		{"change: whose", fault(q, "staff", 0), change, "read whose time it is"},
		{"change: the project", fault(q, "projects", 0), change, "read the project"},
		{"change: saving it", fault(testsupport.Update, "time_entries", 0), change, "change the time"},
		{"change: the trail", fault(create, "activity", 0), change, "record time.changed"},

		{"remove: the time", fault(q, "time_entries", 0), remove, "read the time"},
		{"remove: whose", fault(q, "staff", 0), remove, "read whose time it is"},
		{"remove: the project", fault(q, "projects", 0), remove, "read the project"},
		{"remove: removing it", fault(testsupport.Delete, "time_entries", 0), remove, "remove the time"},
		{"remove: the trail", fault(create, "activity", 0), remove, "record time.removed"},

		{"timers: the timers", fault(q, "timers", 0), timers, "read the timers running"},
		{"timers: the team", fault(q, "staff", 0), timers, "read the team"},
		{"timers: the projects", fault(q, "projects", 0), timers, "read the projects"},
		{"timers: the customers", fault(q, "customers", 0), timers, "read the projects' customers"},
		{"timers: the tasks", fault(q, "project_tasks", 0), timers, "read the tasks"},
		{"timers: the milestones", fault(q, "project_milestones", 0), timers, "read the milestones"},
		{"start: the project", fault(q, "projects", 0), start, "read the project"},
		{"start: a timer running", fault(q, "timers", 0), start, "look for a timer running"},
		{"start: the timer", fault(create, "timers", 0), start, "start the timer"},
		{"stop: the timer", fault(q, "timers", 0), stop, "read the timer"},
		{"stop: whose", fault(q, "staff", 0), stop, "read whose timer it is"},
		{"stop: the project", fault(q, "projects", 0), stop, "read the project"},
		{"stop: stopping it", fault(testsupport.Delete, "timers", 0), stop, "stop the timer"},
		{"stop: the time", fault(create, "time_entries", 0), stop, "log the timer's time"},
		{"stop: the trail", fault(create, "activity", 0), stop, "record time.logged"},

		{"week: the time", fault(q, "time_entries", 0), week, "read the week's time"},
		{"week: the first", fault(q, "time_entries", 1), week, "find the first time logged"},
		{"week: the timers", fault(q, "timers", 0), week, "read the timers running"},
		{"week: the team", fault(q, "staff", 1), week, "read the team"},
		{"day: the time", fault(q, "time_entries", 0), day, "read the day's time"},
		{"day: the team", fault(q, "staff", 0), day, "read the team"},
		{"ready: the time", fault(testsupport.Row, "time_entries", 0), ready, "add up the time to invoice"},
		{"ready: the milestones", fault(q, "project_milestones", 0), ready, "find the milestones to invoice"},
		{"ready: the projects", fault(q, "projects", 0), ready, "read the projects"},
		{"choices: the team", fault(q, "staff", 0), choices, "list who logs time"},
		{"choices: the projects", fault(q, "projects", 0), choices, "list the projects under way"},
		{"choices: their names", fault(q, "projects", 1), choices, "read the projects"},
		{"choices: the tasks", fault(q, "project_tasks", 0), choices, "list the projects' tasks"},
		{"choices: the milestones", fault(q, "project_milestones", 0), choices, "list the projects' milestones"},
		{"this week: the time", fault(q, "time_entries", 0), thisWeek, "read this week's time"},
		{"logged: the time", fault(testsupport.Row, "time_entries", 0), logged, "add up the projects' time"},
		{"on a project: the time", fault(q, "time_entries", 0), onProject, "read the project's time"},
		{"on a project: the team", fault(q, "staff", 0), onProject, "read the team"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			f := w.fixture(t)
			before := w.snapshot(t)
			w.clock = now.Add(time.Hour)

			// The fault holds for the subtest alone, so that what is there
			// afterwards can be read.
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(t, w, f)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.snapshot(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}
