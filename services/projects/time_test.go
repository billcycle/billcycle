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

package projects_test

import (
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/projects"
)

// logged keeps time Priya logged on the project with the ID, on the task or
// milestone given, billable or not, as the time service would have.
func (w *world) logged(t *testing.T, projectID uint64, taskID, milestoneID *uint64, billable bool) models.TimeEntry {
	t.Helper()
	e := models.TimeEntry{
		StaffID: w.team["priya"].ID, ProjectID: &projectID, TaskID: taskID, MilestoneID: milestoneID,
		WorkedOn: "2026-12-04", Minutes: 90, Billable: billable, CreatedByID: w.team["priya"].ID, CreatedAt: now,
		UpdatedAt: now,
	}
	if err := w.db.Create(&e).Error; err != nil {
		t.Fatal(err)
	}
	return e
}

// running keeps Sam's timer running on the project with the ID, on the task
// or milestone given, billable or not, as the time service would have.
func (w *world) running(t *testing.T, projectID uint64, taskID, milestoneID *uint64, billable bool) models.Timer {
	t.Helper()
	tm := models.Timer{
		StaffID: w.team["sam"].ID, ProjectID: &projectID, TaskID: taskID, MilestoneID: milestoneID, Billable: billable,
		StartedAt: now,
	}
	if err := w.db.Create(&tm).Error; err != nil {
		t.Fatal(err)
	}
	return tm
}

// time is the time logged and the timers running, the first first.
func (w *world) time(t *testing.T) ([]models.TimeEntry, []models.Timer) {
	t.Helper()
	var entries []models.TimeEntry
	var timers []models.Timer
	if err := w.db.Order("id").Find(&entries).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Order("id").Find(&timers).Error; err != nil {
		t.Fatal(err)
	}
	return entries, timers
}

// A task with time logged on it, or a timer running on it, stays, so that
// the time says what it was for; one with none is removed.
func TestATaskWithTimeStays(t *testing.T) {
	tests := []struct {
		name string
		on   func(t *testing.T, w *world, p *models.Project, task *uint64)
		kept bool
	}{
		{"time logged", func(t *testing.T, w *world, p *models.Project, task *uint64) {
			w.logged(t, p.ID, task, nil, true)
		}, true},
		{"a timer running", func(t *testing.T, w *world, p *models.Project, task *uint64) {
			w.running(t, p.ID, task, nil, true)
		}, true},
		{"time on another task", func(t *testing.T, w *world, p *models.Project, _ *uint64) {
			other, err := w.svc.AddTask(t.Context(), p.ID, "Cabling plan and order")
			if err != nil {
				t.Fatal(err)
			}
			w.logged(t, p.ID, &other.ID, nil, true)
			w.running(t, p.ID, &other.ID, nil, true)
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			p := w.add(t, w.hourly(w.customer(t, "Kestrel Law")))
			task, err := w.svc.AddTask(t.Context(), p.ID, "Survey new office")
			if err != nil {
				t.Fatal(err)
			}
			tt.on(t, w, p, &task.ID)
			before := w.snapshot(t)
			err = w.svc.RemoveTask(t.Context(), p.ID, task.ID)
			if !tt.kept {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			refused(t, err, apierr.CodeInUse, "", "Time is logged on Survey new office, so it stays: tick it off instead.")
			if after := w.snapshot(t); after != before {
				t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// A milestone removed leaves the time logged against it, and a timer
// running on it, on the project.
func TestTimeOnAMilestoneRemovedStays(t *testing.T) {
	w := newWorld(t)
	copperline := w.customer(t, "Copperline Logistics")
	p := w.add(t, w.fixed(copperline))
	ms := w.get(t, p.ID).Milestones
	design := w.logged(t, p.ID, nil, &ms[0].ID, true)
	build := w.logged(t, p.ID, nil, &ms[1].ID, true)
	timer := w.running(t, p.ID, nil, &ms[1].ID, true)
	in := w.fixed(copperline)
	in.Milestones = []projects.MilestoneInput{{ID: ms[0].ID, Name: "Design", Amount: 300000, DueOn: "2026-12-15"}}
	if _, err := w.svc.Change(t.Context(), w.as("alex"), p.ID, in); err != nil {
		t.Fatal(err)
	}
	entries, timers := w.time(t)
	if len(entries) != 2 || entries[0].ID != design.ID || *entries[0].MilestoneID != ms[0].ID ||
		entries[1].ID != build.ID || entries[1].MilestoneID != nil || *entries[1].ProjectID != p.ID {
		t.Errorf("time = %+v", entries)
	}
	if len(timers) != 1 || timers[0].ID != timer.ID || timers[0].MilestoneID != nil || *timers[0].ProjectID != p.ID {
		t.Errorf("timers = %+v", timers)
	}
}

// Billed another way, a project's time and timers are billable as it now
// says: by the hour or at a fixed price, all of it; internal, none. Changed
// in any other way, time switched off stays off.
func TestRebilledTime(t *testing.T) {
	tests := []struct {
		name     string
		from     func(w *world, c *models.Customer) projects.Input
		to       func(w *world, c *models.Customer) projects.Input
		billable bool
	}{
		{"by the hour, made internal", func(w *world, c *models.Customer) projects.Input { return w.hourly(c) },
			func(w *world, _ *models.Customer) projects.Input { return w.internal() }, false},
		{"internal, billed by the hour", func(w *world, _ *models.Customer) projects.Input { return w.internal() },
			func(w *world, c *models.Customer) projects.Input { return w.hourly(c) }, true},
		{"a fixed price, billed by the hour", func(w *world, c *models.Customer) projects.Input { return w.fixed(c) },
			func(w *world, c *models.Customer) projects.Input { return w.hourly(c) }, true},
		{"by the hour, renamed", func(w *world, c *models.Customer) projects.Input { return w.hourly(c) },
			func(w *world, c *models.Customer) projects.Input {
				in := w.hourly(c)
				in.Name = "Office move"
				return in
			}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Kestrel Law")
			p := w.add(t, tt.from(w, c))
			w.logged(t, p.ID, nil, nil, false)
			w.running(t, p.ID, nil, nil, false)
			if _, err := w.svc.Change(t.Context(), w.as("alex"), p.ID, tt.to(w, c)); err != nil {
				t.Fatal(err)
			}
			entries, timers := w.time(t)
			if entries[0].Billable != tt.billable || timers[0].Billable != tt.billable {
				t.Errorf("time billable %v, timer billable %v; want %v", entries[0].Billable, timers[0].Billable,
					tt.billable)
			}
		})
	}
}
