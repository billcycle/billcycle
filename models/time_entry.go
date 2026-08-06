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

package models

import "time"

// MaxEntryMinutes is the most one entry may hold: a whole day, which is as
// long as anybody works on one day.
const MaxEntryMinutes = 24 * 60

// TimeEntry is time somebody worked on a day, logged by the week, by the day
// or with a timer: on a project, and one of its tasks or, on a fixed price,
// one of its milestones; or on no project at all. Time is kept in whole
// minutes, and a start and end typed in its place are not kept: only the
// minutes between them.
//
// No table declares a foreign key: the service keeps the member of staff,
// the project, the task and the milestone it names, and refuses to take
// away a task or a milestone time is logged against.
type TimeEntry struct {
	ID uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	// StaffID is who worked: the member of staff whose time it is, who is
	// not always who logged it (CreatedByID).
	StaffID uint64 `gorm:"column:staff_id;not null;index:idx_time_entries_staff_id"`
	// ProjectID is the project it was worked on, or nil for time on no
	// project, such as customers' calls.
	ProjectID *uint64 `gorm:"column:project_id;index:idx_time_entries_project_id"`
	// TaskID is the task of the project it was worked on, or nil; a fixed
	// price's time is logged against one of its milestones (MilestoneID).
	TaskID      *uint64 `gorm:"column:task_id"`
	MilestoneID *uint64 `gorm:"column:milestone_id"`
	// WorkedOn is the day it was worked, where the business is, as
	// 2006-01-02.
	WorkedOn string `gorm:"column:worked_on;size:10;not null;index:idx_time_entries_worked_on"`
	// Minutes is how long, never less than one nor more than a day.
	Minutes int `gorm:"column:minutes;not null"`
	// Note is what was done, in a few words, or blank.
	Note string `gorm:"column:note;size:500;not null"`
	// Billable is whether it counts as billable, which its project sets: time
	// by the hour is, unless it was switched off; a fixed price's is, in the
	// price; internal time and time on no project never is.
	Billable bool `gorm:"column:billable;not null"`
	// CreatedByID is the member of staff who logged it: who worked, or
	// somebody who may add time for anyone.
	CreatedByID uint64    `gorm:"column:created_by_id;not null"`
	CreatedAt   time.Time `gorm:"column:created_at;not null"`
	// UpdatedAt is when somebody last changed it, by the service's clock
	// rather than GORM's.
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`
}

// TableName is the time_entries table.
func (TimeEntry) TableName() string { return "time_entries" }

// Timer is somebody's timer while it runs: one a person, kept on the server
// so that it runs on whichever device they look at it from. Stopping it
// makes a TimeEntry of the minutes it ran, and takes it away.
type Timer struct {
	ID uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	// StaffID is whose timer it is: each member of staff runs one at most.
	StaffID uint64 `gorm:"column:staff_id;not null;uniqueIndex:idx_timers_staff_id"`
	// ProjectID, TaskID, MilestoneID, Note and Billable are what the entry
	// it makes will say, as a TimeEntry says them.
	ProjectID   *uint64   `gorm:"column:project_id"`
	TaskID      *uint64   `gorm:"column:task_id"`
	MilestoneID *uint64   `gorm:"column:milestone_id"`
	Note        string    `gorm:"column:note;size:500;not null"`
	Billable    bool      `gorm:"column:billable;not null"`
	StartedAt   time.Time `gorm:"column:started_at;not null"`
}

// TableName is the timers table.
func (Timer) TableName() string { return "timers" }

// Minutes is how long the timer has run at at, to the nearest minute, as the
// entry stopping it then makes keeps it: never less than one, as a timer
// stopped at once still logged something, and never more than a day, which
// is as much as one entry holds.
func (t *Timer) Minutes(at time.Time) int {
	ran := at.Sub(t.StartedAt).Round(time.Minute)
	switch {
	case ran < time.Minute:
		return 1
	case ran > MaxEntryMinutes*time.Minute:
		return MaxEntryMinutes
	}
	return int(ran / time.Minute)
}
