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
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/timekeeping"
	"github.com/billcycle/billcycle/testsupport"
)

// Time is logged on the day, on a project and its task or milestone or on
// none, billable as its project says: an hourly project's as asked, a fixed
// price's always, and an internal project's, or none's, never. The trail
// says how long, on which project, and whose time it is when it is not the
// one logging it.
func TestLoggingTime(t *testing.T) {
	tests := []struct {
		name     string
		by       string
		in       func(w *world) timekeeping.Input
		whose    string
		billable bool
		details  map[string]any
	}{
		{
			name: "on an hourly project's task, billable", by: "priya",
			in: func(w *world) timekeeping.Input {
				in := w.on(w.hourly, 90)
				in.Task, in.Note = w.task("Move day: network and phones"), "  Confirmed the internet install date "
				return in
			},
			whose: "priya", billable: true,
			details: map[string]any{"minutes": 90.0, "worked_on": "2026-12-06", "name": "Office move, network and phones"},
		},
		{
			name: "on an hourly project, switched off", by: "priya",
			in: func(w *world) timekeeping.Input {
				in := w.on(w.hourly, 30)
				in.Billable = false
				return in
			},
			whose: "priya", billable: false,
			details: map[string]any{"minutes": 30.0, "worked_on": "2026-12-06", "name": "Office move, network and phones"},
		},
		{
			name: "on a fixed price's milestone, in the price whatever is asked", by: "alex",
			in: func(w *world) timekeeping.Input {
				in := w.on(w.fixed, 240)
				in.Milestone, in.Billable = w.milestone("Build"), false
				return in
			},
			whose: "alex", billable: true,
			details: map[string]any{"minutes": 240.0, "worked_on": "2026-12-06", "name": "Fleet dashboard, version 2"},
		},
		{
			name: "on an internal project, never billable", by: "alex",
			in: func(w *world) timekeeping.Input {
				in := w.on(w.internal, 60)
				in.Task = w.task("Data import")
				return in
			},
			whose: "alex", billable: false,
			details: map[string]any{"minutes": 60.0, "worked_on": "2026-12-06", "name": "Moving billing to BillCycle"},
		},
		{
			name: "on no project, never billable", by: "sam",
			in: func(*world) timekeeping.Input {
				return timekeeping.Input{WorkedOn: "2026-12-04", Minutes: 60, Note: "Customer calls", Billable: true}
			},
			whose: "sam", billable: false,
			details: map[string]any{"minutes": 60.0, "worked_on": "2026-12-04"},
		},
		{
			name: "for somebody else, by Billing", by: "sam",
			in: func(w *world) timekeeping.Input {
				in := w.on(w.hourly, 75)
				in.Staff, in.WorkedOn = w.id("priya"), "2026-11-30"
				return in
			},
			whose: "priya", billable: true,
			details: map[string]any{
				"minutes": 75.0, "worked_on": "2026-11-30", "name": "Office move, network and phones",
				"person": "Priya Nair",
			},
		},
		{
			name: "for themselves, named", by: "priya",
			in: func(w *world) timekeeping.Input {
				in := w.on(w.internal, 15)
				in.Staff = w.id("priya")
				return in
			},
			whose: "priya", billable: false,
			details: map[string]any{"minutes": 15.0, "worked_on": "2026-12-06", "name": "Moving billing to BillCycle"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			in := tt.in(w)
			e := w.log(t, tt.by, in)
			got := w.entries(t)
			if len(got) != 1 || got[0].ID != e.ID {
				t.Fatalf("entries = %+v, want the one logged", got)
			}
			g := got[0]
			if g.StaffID != w.team[tt.whose].ID || g.CreatedByID != w.team[tt.by].ID || g.Billable != tt.billable ||
				g.Minutes != in.Minutes || g.WorkedOn != in.WorkedOn || g.Note != strings.TrimSpace(in.Note) ||
				!g.CreatedAt.Equal(now) || !g.UpdatedAt.Equal(now) {
				t.Errorf("kept %+v", g)
			}
			if !same(g.ProjectID, in.Project) || !same(g.TaskID, in.Task) || !same(g.MilestoneID, in.Milestone) {
				t.Errorf("kept on project %v, task %v, milestone %v; want %v, %v, %v", g.ProjectID, g.TaskID,
					g.MilestoneID, in.Project, in.Task, in.Milestone)
			}
			trail := w.trail(t)
			if len(trail) != 1 || trail[0].Action != timekeeping.ActionLogged || trail[0].ActorName != w.team[tt.by].Name {
				t.Fatalf("trail = %+v", trail)
			}
			if got := details(t, trail[0]); !equal(got, tt.details) {
				t.Errorf("details = %v, want %v", got, tt.details)
			}
			wantKind, wantID := "", uint64(0)
			if in.Project != nil {
				wantKind, wantID = models.SubjectProject, *in.Project
			}
			if trail[0].SubjectKind != wantKind || (wantID != 0) != (trail[0].SubjectID != nil) ||
				(wantID != 0 && *trail[0].SubjectID != wantID) {
				t.Errorf("about %s %v, want %s %d", trail[0].SubjectKind, trail[0].SubjectID, wantKind, wantID)
			}
		})
	}
}

// What no time can be is refused, and nothing is written: somebody else's
// time logged by somebody who logs only their own, time for somebody who
// logs none, a day that is not one or not yet, no time or more than a day,
// a note too long, and a project, task or milestone that is not one, or a
// project marked done.
func TestLoggingRefuses(t *testing.T) {
	tests := []struct {
		name    string
		by      string
		edit    func(w *world, in *timekeeping.Input)
		code    apierr.Code
		field   string
		message string
	}{
		{"somebody else's, by Staff", "priya", func(w *world, in *timekeeping.Input) { in.Staff = w.id("sam") },
			apierr.CodeForbidden, "", "Only Admins and Billing can log time for somebody else."},
		{"a Viewer's", "alex", func(w *world, in *timekeeping.Input) { in.Staff = w.id("lee") },
			apierr.CodeValidation, "staff", "Lee Chen does not log time."},
		{"somebody turned off", "alex", func(w *world, in *timekeeping.Input) { in.Staff = w.id("ana") },
			apierr.CodeValidation, "staff", "Ana Ruiz does not log time."},
		{"nobody", "alex", func(_ *world, in *timekeeping.Input) { in.Staff = ptr(uint64(999)) },
			apierr.CodeValidation, "staff", "There is nobody on the team with the ID 999."},
		{"no day", "priya", func(_ *world, in *timekeeping.Input) { in.WorkedOn = "" },
			apierr.CodeValidation, "worked_on", "Choose the day it was worked."},
		{"a day that is not one", "priya", func(_ *world, in *timekeeping.Input) { in.WorkedOn = "2026-02-30" },
			apierr.CodeValidation, "worked_on", "Choose the day it was worked."},
		{"a day long ago", "priya", func(_ *world, in *timekeeping.Input) { in.WorkedOn = "1999-12-31" },
			apierr.CodeValidation, "worked_on", "Choose the day it was worked."},
		{"tomorrow", "priya", func(_ *world, in *timekeeping.Input) { in.WorkedOn = "2026-12-07" },
			apierr.CodeValidation, "worked_on", "Time is logged once it is worked: choose today or a day before."},
		{"no time", "priya", func(_ *world, in *timekeeping.Input) { in.Minutes = 0 },
			apierr.CodeValidation, "minutes", "Type how long it took: a minute at least."},
		{"more than a day", "priya", func(_ *world, in *timekeeping.Input) { in.Minutes = 24*60 + 1 },
			apierr.CodeValidation, "minutes", "A day holds 24 hours at most."},
		{"a note too long", "priya", func(_ *world, in *timekeeping.Input) { in.Note = strings.Repeat("é", 501) },
			apierr.CodeValidation, "note", "That note is too long: 500 characters at most."},
		{"no such project", "priya", func(_ *world, in *timekeeping.Input) { in.Project = ptr(uint64(999)) },
			apierr.CodeValidation, "project", "There is no project 999."},
		{"a project marked done", "priya", func(w *world, in *timekeeping.Input) { in.Project = &w.done.ID },
			apierr.CodeValidation, "project", "Patient portal integration is done: reopen it to log time on it."},
		{"another project's task", "priya", func(w *world, in *timekeeping.Input) { in.Task = w.task("Data import") },
			apierr.CodeValidation, "task", "That task is not one of Office move, network and phones's."},
		{"a task on no project", "priya", func(w *world, in *timekeeping.Input) {
			in.Project, in.Task = nil, w.task("Data import")
		}, apierr.CodeValidation, "task", "Time on no project has no task."},
		{"a milestone on no project", "priya", func(w *world, in *timekeeping.Input) {
			in.Project, in.Milestone = nil, w.milestone("Build")
		}, apierr.CodeValidation, "milestone", "Time on no project has no milestone."},
		{"a milestone by the hour", "priya", func(w *world, in *timekeeping.Input) { in.Milestone = w.milestone("Build") },
			apierr.CodeValidation, "milestone", "Only a fixed price's time is logged against a milestone."},
		{"no such milestone", "alex", func(w *world, in *timekeeping.Input) {
			in.Project, in.Milestone = &w.fixed.ID, ptr(uint64(999))
		}, apierr.CodeValidation, "milestone", "That milestone is not one of Fleet dashboard, version 2's."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			before := w.snapshot(t)
			in := w.on(w.hourly, 60)
			tt.edit(w, &in)
			_, err := w.svc.Log(t.Context(), w.who(tt.by), in)
			refused(t, err, tt.code, tt.field, tt.message)
			if after := w.snapshot(t); after != before {
				t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// Today is the day it is where the business is: late on Sunday evening in
// Vermont is Monday in UTC, which is not yet a day to log; and early on
// Monday in Auckland, it is.
func TestTodayIsWhereTheBusinessIs(t *testing.T) {
	tests := []struct {
		name string
		zone string
		at   time.Time
		day  string
		ok   bool
	}{
		{"Sunday evening in Vermont", "America/New_York", time.Date(2026, 12, 7, 3, 0, 0, 0, time.UTC), "2026-12-07", false},
		{"Sunday evening in Vermont, on Sunday", "America/New_York", time.Date(2026, 12, 7, 3, 0, 0, 0, time.UTC), "2026-12-06", true},
		{"Monday morning in Auckland", "Pacific/Auckland", now, "2026-12-07", true},
		{"a zone this server does not know is UTC", "Mars/Olympus_Mons", now, "2026-12-07", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.rules.v.General.TimeZone, w.clock = tt.zone, tt.at
			in := w.on(w.internal, 30)
			in.WorkedOn = tt.day
			_, err := w.svc.Log(t.Context(), w.who("priya"), in)
			if (err == nil) != tt.ok {
				t.Errorf("logging on %s: %v, want ok %v", tt.day, err, tt.ok)
			}
		})
	}
}

// Time is changed by whoever logged it, or by somebody who changes others'
// time, who may give it to somebody else who logs time. It stays on a
// project marked done since, and on whoever's it is after they stop logging
// time, but is not moved onto either. The trail names what changed; changed
// to what it is, nothing is written.
func TestChangingTime(t *testing.T) {
	tests := []struct {
		name   string
		by     string
		before func(w *world)
		edit   func(w *world, in *timekeeping.Input)
		check  func(t *testing.T, w *world, e models.TimeEntry)
		fields []string
		person string
	}{
		{
			name: "her own, every field", by: "priya",
			edit: func(w *world, in *timekeeping.Input) {
				in.WorkedOn, in.Minutes, in.Note, in.Task = "2026-12-03", 45, "Cable runs", w.task("Cabling plan and order")
				in.Billable = false
			},
			check: func(t *testing.T, w *world, e models.TimeEntry) {
				if e.WorkedOn != "2026-12-03" || e.Minutes != 45 || e.Note != "Cable runs" || e.Billable ||
					*e.TaskID != w.tasks["Cabling plan and order"].ID || !e.UpdatedAt.Equal(now.Add(time.Hour)) ||
					!e.CreatedAt.Equal(now) {
					t.Errorf("kept %+v", e)
				}
			},
			fields: []string{"worked_on", "task", "minutes", "note", "billable"},
		},
		{
			name: "moved to an internal project, which bills none of it", by: "priya",
			edit: func(w *world, in *timekeeping.Input) { in.Project, in.Task = &w.internal.ID, nil },
			check: func(t *testing.T, w *world, e models.TimeEntry) {
				if *e.ProjectID != w.internal.ID || e.TaskID != nil || e.Billable {
					t.Errorf("kept %+v", e)
				}
			},
			fields: []string{"project", "task", "billable"},
		},
		{
			name: "somebody else's, by Billing", by: "sam",
			edit: func(_ *world, in *timekeeping.Input) { in.Minutes = 120 },
			check: func(t *testing.T, w *world, e models.TimeEntry) {
				if e.Minutes != 120 || e.StaffID != w.team["priya"].ID || e.CreatedByID != w.team["priya"].ID {
					t.Errorf("kept %+v", e)
				}
			},
			fields: []string{"minutes"}, person: "Priya Nair",
		},
		{
			name: "given to somebody else, by an Admin", by: "alex",
			edit: func(w *world, in *timekeeping.Input) { in.Staff = w.id("sam") },
			check: func(t *testing.T, w *world, e models.TimeEntry) {
				if e.StaffID != w.team["sam"].ID {
					t.Errorf("kept %+v", e)
				}
			},
			fields: []string{"staff"}, person: "Sam Ortiz",
		},
		{
			name: "on a project marked done since", by: "priya",
			before: func(w *world) {
				w.db.Model(w.hourly).Updates(map[string]any{"status": models.ProjectDone, "done_at": now})
			},
			edit: func(_ *world, in *timekeeping.Input) { in.Minutes = 50 },
			check: func(t *testing.T, w *world, e models.TimeEntry) {
				if e.Minutes != 50 || *e.ProjectID != w.hourly.ID {
					t.Errorf("kept %+v", e)
				}
			},
			fields: []string{"minutes"},
		},
		{
			name: "of somebody who stopped logging time", by: "alex",
			before: func(w *world) {
				w.db.Model(&models.Staff{}).Where("id = ?", w.team["priya"].ID).Update("disabled", true)
			},
			edit: func(_ *world, in *timekeeping.Input) { in.Note = "Walked the new office" },
			check: func(t *testing.T, w *world, e models.TimeEntry) {
				if e.Note != "Walked the new office" || e.StaffID != w.team["priya"].ID {
					t.Errorf("kept %+v", e)
				}
			},
			fields: []string{"note"}, person: "Priya Nair",
		},
		{
			name: "to what it is", by: "priya",
			edit: func(*world, *timekeeping.Input) {},
			check: func(t *testing.T, _ *world, e models.TimeEntry) {
				if !e.UpdatedAt.Equal(now) {
					t.Errorf("kept %+v", e)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			in := w.on(w.hourly, 60)
			in.Task = w.task("Survey new office")
			e := w.log(t, "priya", in)
			if tt.before != nil {
				tt.before(w)
			}
			w.clock = now.Add(time.Hour)
			tt.edit(w, &in)
			if _, err := w.svc.Change(t.Context(), w.who(tt.by), e.ID, in); err != nil {
				t.Fatal(err)
			}
			got := w.entries(t)
			if len(got) != 1 {
				t.Fatalf("entries = %+v", got)
			}
			tt.check(t, w, got[0])
			trail := w.trail(t)
			if tt.fields == nil {
				if len(trail) != 1 {
					t.Errorf("trail = %+v, want nothing more", trail)
				}
				return
			}
			if len(trail) != 2 || trail[1].Action != timekeeping.ActionChanged || trail[1].ActorName != w.team[tt.by].Name {
				t.Fatalf("trail = %+v", trail)
			}
			d := details(t, trail[1])
			var fields []string
			for _, f := range d["fields"].([]any) {
				fields = append(fields, f.(string))
			}
			if !slices.Equal(fields, tt.fields) {
				t.Errorf("fields = %v, want %v", fields, tt.fields)
			}
			if got, _ := d["person"].(string); got != tt.person {
				t.Errorf("person = %q, want %q", got, tt.person)
			}
		})
	}
}

// A change is refused, and nothing is written, for time that is not there,
// somebody else's changed by somebody who changes only their own, or given
// to somebody else by them, and for a project marked done or what no time
// can be.
func TestChangingRefuses(t *testing.T) {
	tests := []struct {
		name    string
		by      string
		id      func(t *testing.T, w *world, e *models.TimeEntry) uint64
		edit    func(w *world, in *timekeeping.Input)
		code    apierr.Code
		field   string
		message string
	}{
		{"no such time", "priya", func(*testing.T, *world, *models.TimeEntry) uint64 { return 999 }, nil,
			apierr.CodeNotFound, "", "There is no time 999."},
		{"Sam's, by Staff", "priya", func(t *testing.T, w *world, _ *models.TimeEntry) uint64 {
			return w.log(t, "sam", w.on(w.hourly, 30)).ID
		}, nil, apierr.CodeForbidden, "", "Only Admins and Billing can change time somebody else logged."},
		{"given away, by Staff", "priya", nil, func(w *world, in *timekeeping.Input) { in.Staff = w.id("sam") },
			apierr.CodeForbidden, "", "Only Admins and Billing can log time for somebody else."},
		{"given to a Viewer", "alex", nil, func(w *world, in *timekeeping.Input) { in.Staff = w.id("lee") },
			apierr.CodeValidation, "staff", "Lee Chen does not log time."},
		{"moved onto a project marked done", "priya", nil, func(w *world, in *timekeeping.Input) {
			in.Project, in.Task = &w.done.ID, nil
		}, apierr.CodeValidation, "project", "Patient portal integration is done: reopen it to log time on it."},
		{"no time", "priya", nil, func(_ *world, in *timekeeping.Input) { in.Minutes = 0 },
			apierr.CodeValidation, "minutes", "Type how long it took: a minute at least."},
		{"a note too long", "priya", nil, func(_ *world, in *timekeeping.Input) { in.Note = strings.Repeat("a", 501) },
			apierr.CodeValidation, "note", "That note is too long: 500 characters at most."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			in := w.on(w.hourly, 60)
			e := w.log(t, "priya", in)
			id := e.ID
			if tt.id != nil {
				id = tt.id(t, w, e)
			}
			if tt.edit != nil {
				tt.edit(w, &in)
			}
			before := w.snapshot(t)
			_, err := w.svc.Change(t.Context(), w.who(tt.by), id, in)
			refused(t, err, tt.code, tt.field, tt.message)
			if after := w.snapshot(t); after != before {
				t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// Time is removed by whoever logged it, or by somebody who changes others'
// time, and the trail says how long it was and where.
func TestRemovingTime(t *testing.T) {
	tests := []struct {
		name    string
		by      string
		project func(w *world) *models.Project
		details map[string]any
	}{
		{"her own", "priya", func(w *world) *models.Project { return w.hourly },
			map[string]any{"minutes": 60.0, "worked_on": "2026-12-06", "name": "Office move, network and phones"}},
		{"on no project", "priya", func(*world) *models.Project { return nil },
			map[string]any{"minutes": 60.0, "worked_on": "2026-12-06"}},
		{"somebody else's, by an Admin", "alex", func(w *world) *models.Project { return w.internal },
			map[string]any{"minutes": 60.0, "worked_on": "2026-12-06", "name": "Moving billing to BillCycle",
				"person": "Priya Nair"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			p := tt.project(w)
			in := timekeeping.Input{WorkedOn: "2026-12-06", Minutes: 60}
			if p != nil {
				in.Project = &p.ID
			}
			e := w.log(t, "priya", in)
			if err := w.svc.Remove(t.Context(), w.who(tt.by), e.ID); err != nil {
				t.Fatal(err)
			}
			if got := w.entries(t); len(got) != 0 {
				t.Errorf("entries = %+v, want none", got)
			}
			trail := w.trail(t)
			if len(trail) != 2 || trail[1].Action != timekeeping.ActionRemoved {
				t.Fatalf("trail = %+v", trail)
			}
			if got := details(t, trail[1]); !equal(got, tt.details) {
				t.Errorf("details = %v, want %v", got, tt.details)
			}
		})
	}
	t.Run("somebody else's, by Staff", func(t *testing.T) {
		w := newWorld(t)
		e := w.log(t, "sam", w.on(w.hourly, 30))
		before := w.snapshot(t)
		refused(t, w.svc.Remove(t.Context(), w.who("priya"), e.ID), apierr.CodeForbidden, "",
			"Only Admins and Billing can remove time somebody else logged.")
		if after := w.snapshot(t); after != before {
			t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
		}
	})
	t.Run("no such time", func(t *testing.T) {
		w := newWorld(t)
		refused(t, w.svc.Remove(t.Context(), w.who("alex"), 999), apierr.CodeNotFound, "", "There is no time 999.")
	})
}

// same reports whether two IDs are one, nil being none.
func same(a, b *uint64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

// equal reports whether two sets of details say the same, as JSON reads them.
func equal(a, b map[string]any) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

// Without a clock of its own, the service tells the time in UTC, and today
// is the day it is where the business is.
func TestTheClockIsTheServers(t *testing.T) {
	w := newWorld(t)
	svc := timekeeping.New(w.db, w.rules, nil, timekeeping.Options{}, testsupport.Logger())
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	before := time.Now().In(ny).Format(time.DateOnly)
	got := svc.Today()
	after := time.Now().In(ny).Format(time.DateOnly)
	if got != before && got != after {
		t.Errorf("today = %s, want %s", got, before)
	}
}
