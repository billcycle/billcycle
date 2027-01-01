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

package timekeeping

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/billcycle/billcycle/models"
)

// Week is the team's week, as the Time page shows it: everybody who logs
// time sees everybody's.
type Week struct {
	// Start and End are its first and last days, and Days all seven.
	Start, End string
	Days       []string
	// Today is the day it is where the business is, and This the first day
	// of this week. Next week goes no further than this week.
	Today, This string
	// First is the first day of the earliest week with time logged, or of
	// this week when none is: as far as Last week goes back.
	First string
	// People are everybody with time logged in the week, or a timer running
	// in it, by name.
	People []Person
	// ByDay are the minutes logged on each of its days; Minutes are all of
	// them, and Billable those billable.
	ByDay             []int
	Minutes, Billable int
	// Projects are the minutes logged on each project in the week, the most
	// first, with those on no project as one with no project.
	Projects []Bar
	// Running are the timers running, the longest running first.
	Running []Running
}

// Person is one member of staff's week: their rows, and their minutes, all
// of them and those billable. A timer running counts in neither until it is
// stopped.
type Person struct {
	Staff             models.Staff
	Minutes, Billable int
	Rows              []Row
}

// Row is one row of the week: the time a member of staff logged on one
// project and one of its tasks or milestones, or on none, billable or not,
// by day. Time with neither a task nor a milestone has a row for each note.
type Row struct {
	On
	Note     string
	Billable bool
	// Days are its minutes on each day of the week, and Minutes all of them.
	Days    []int
	Minutes int
	// Running is the timer running on what the row is, shown in today's
	// cell, or nil.
	Running *models.Timer
}

// Bar is a project's minutes in the week, or those on no project when
// Project is nil, and whether any of them are billable.
type Bar struct {
	Project  *models.Project
	Minutes  int
	Billable bool
}

// key is what tells one row from another.
type key struct {
	staff, project, task, milestone uint64
	note                            string
	billable                        bool
}

// keyOf is the row time with these is in.
func keyOf(staffID uint64, projectID, taskID, milestoneID *uint64, note string, billable bool) key {
	id := func(p *uint64) uint64 {
		if p == nil {
			return 0
		}
		return *p
	}
	k := key{staff: staffID, project: id(projectID), task: id(taskID), milestone: id(milestoneID), billable: billable}
	if taskID == nil && milestoneID == nil {
		k.note = note
	}
	return k
}

// weekOf is the first day of the week day is in, as Settings › General
// starts a week: on a Sunday, or on a Monday, as it does unless it says
// otherwise. day is a day as 2006-01-02 that parses.
func (s *Service) weekOf(day string) string {
	d, _ := time.Parse(time.DateOnly, day)
	back := (int(d.Weekday()) + 6) % 7
	if s.settings.Current().General.WeekStart == "sunday" {
		back = int(d.Weekday())
	}
	return d.AddDate(0, 0, -back).Format(time.DateOnly)
}

// days are the seven days of the week that starts on first.
func days(first string) []string {
	d, _ := time.Parse(time.DateOnly, first)
	out := make([]string, 7)
	for i := range out {
		out[i] = d.AddDate(0, 0, i).Format(time.DateOnly)
	}
	return out
}

// day is a day typed in the field named, as 2006-01-02, or today for none.
func (s *Service) day(field, typed string) (string, error) {
	if typed == "" {
		return s.Today(), nil
	}
	d, err := time.Parse(time.DateOnly, typed)
	if err != nil || d.Year() < 2000 {
		return "", invalid(field, "That is not a day: give one as 2006-01-02.")
	}
	return typed, nil
}

// Week is the week the day is in, this week for none: everybody's time in
// it by person, project and task, and by project, with the timers running,
// which show in today's cell of this week.
func (s *Service) Week(ctx context.Context, day string) (*Week, error) {
	d, err := s.day("week", day)
	if err != nil {
		return nil, err
	}
	w := &Week{Today: s.Today(), ByDay: make([]int, 7), People: []Person{}, Projects: []Bar{}}
	w.Start, w.This = s.weekOf(d), s.weekOf(w.Today)
	w.Days = days(w.Start)
	w.End = w.Days[6]
	q := s.db.WithContext(ctx)
	var entries []models.TimeEntry
	if err := q.Where("worked_on BETWEEN ? AND ?", w.Start, w.End).Order("worked_on").Order("id").Find(&entries).
		Error; err != nil {
		return nil, fmt.Errorf("read the week's time: %w", err)
	}
	var first []string
	if err := q.Model(&models.TimeEntry{}).Order("worked_on").Limit(1).Pluck("worked_on", &first).Error; err != nil {
		return nil, fmt.Errorf("find the first time logged: %w", err)
	}
	w.First = w.This
	if len(first) > 0 && first[0] < w.This {
		w.First = s.weekOf(first[0])
	}
	if w.Running, err = s.Timers(ctx); err != nil {
		return nil, err
	}
	want := newIDs()
	for _, e := range entries {
		want.add(e.StaffID, e.ProjectID, e.TaskID, e.MilestoneID)
	}
	n, err := s.names(ctx, want)
	if err != nil {
		return nil, err
	}
	rows := map[key]*Row{}
	people := map[uint64]*Person{}
	bars := map[uint64]*Bar{}
	for _, e := range entries {
		i := slices.Index(w.Days, e.WorkedOn)
		k := keyOf(e.StaffID, e.ProjectID, e.TaskID, e.MilestoneID, e.Note, e.Billable)
		r := rows[k]
		if r == nil {
			r = &Row{On: n.on(e.ProjectID, e.TaskID, e.MilestoneID), Note: k.note, Billable: e.Billable,
				Days: make([]int, 7)}
			rows[k] = r
		}
		r.Days[i] += e.Minutes
		r.Minutes += e.Minutes
		p := person(people, n.staff[e.StaffID], e.StaffID)
		p.Minutes += e.Minutes
		w.ByDay[i] += e.Minutes
		w.Minutes += e.Minutes
		if e.Billable {
			p.Billable += e.Minutes
			w.Billable += e.Minutes
		}
		b := bars[k.project]
		if b == nil {
			b = &Bar{Project: r.Project}
			bars[k.project] = b
		}
		b.Minutes += e.Minutes
		b.Billable = b.Billable || e.Billable
	}
	// A timer running shows in today's cell of the row it would add to,
	// which it makes when there is none yet: it is this week's alone.
	if w.Start <= w.Today && w.Today <= w.End {
		for i := range w.Running {
			t := &w.Running[i]
			k := keyOf(t.Timer.StaffID, t.Timer.ProjectID, t.Timer.TaskID, t.Timer.MilestoneID, t.Timer.Note,
				t.Timer.Billable)
			r := rows[k]
			if r == nil {
				r = &Row{On: t.On, Note: k.note, Billable: t.Timer.Billable, Days: make([]int, 7)}
				rows[k] = r
				person(people, t.Staff, t.Timer.StaffID)
			}
			r.Running = &t.Timer
		}
	}
	for k, r := range rows {
		p := people[k.staff]
		p.Rows = append(p.Rows, *r)
	}
	for _, p := range people {
		slices.SortFunc(p.Rows, rowOrder)
		w.People = append(w.People, *p)
	}
	slices.SortFunc(w.People, func(a, b Person) int {
		return cmp.Or(strings.Compare(a.Staff.Name, b.Staff.Name), cmp.Compare(a.Staff.ID, b.Staff.ID))
	})
	for _, b := range bars {
		w.Projects = append(w.Projects, *b)
	}
	slices.SortFunc(w.Projects, func(a, b Bar) int {
		return cmp.Or(cmp.Compare(b.Minutes, a.Minutes), strings.Compare(barName(a), barName(b)))
	})
	return w, nil
}

// person is the person in people with the ID, added as m when they are not
// there yet.
func person(people map[uint64]*Person, m models.Staff, id uint64) *Person {
	p := people[id]
	if p == nil {
		m.ID = id
		p = &Person{Staff: m}
		people[id] = p
	}
	return p
}

// rowOrder is the order of a person's rows: the billable first, then by
// project, with no project last, then by task, milestone and note.
func rowOrder(a, b Row) int {
	if a.Billable != b.Billable {
		if a.Billable {
			return -1
		}
		return 1
	}
	if (a.Project == nil) != (b.Project == nil) {
		if a.Project == nil {
			return 1
		}
		return -1
	}
	return cmp.Or(strings.Compare(projectName(a.Project), projectName(b.Project)),
		cmp.Compare(projectID(a.Project), projectID(b.Project)), strings.Compare(label(a), label(b)))
}

// label is a row's second line: its task, its milestone, or its note.
func label(r Row) string {
	switch {
	case r.Task != nil:
		return r.Task.Name
	case r.Milestone != nil:
		return r.Milestone.Name
	}
	return r.Note
}

// barName is the name a bar is ordered by, nothing for no project.
func barName(b Bar) string { return projectName(b.Project) }

// projectName is a project's name, nothing for none.
func projectName(p *models.Project) string {
	if p == nil {
		return ""
	}
	return p.Name
}

// projectID is a project's ID, 0 for none.
func projectID(p *models.Project) uint64 {
	if p == nil {
		return 0
	}
	return p.ID
}
