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
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/timekeeping"
)

// at is time logged by hand on the day given.
func (w *world) at(t *testing.T, username, day string, minutes int, edit func(in *timekeeping.Input)) {
	t.Helper()
	in := timekeeping.Input{WorkedOn: day, Minutes: minutes}
	if edit != nil {
		edit(&in)
	}
	w.log(t, username, in)
}

// sample is the week of November 30 as the team logged it, with a day the
// week before, and the timers running on Sunday, December 6: Priya's on the
// office move's survey, and Sam's on the move to BillCycle's data import.
func (w *world) sample(t *testing.T) {
	t.Helper()
	survey := func(in *timekeeping.Input) {
		in.Project, in.Task, in.Billable = &w.hourly.ID, w.task("Survey new office"), true
	}
	templates := func(in *timekeeping.Input) { in.Project, in.Task = &w.internal.ID, w.task("Templates and branding") }
	build := func(in *timekeeping.Input) { in.Project, in.Milestone = &w.fixed.ID, w.milestone("Build") }
	w.at(t, "priya", "2026-11-30", 180, survey)
	w.at(t, "priya", "2026-12-01", 150, survey)
	w.at(t, "priya", "2026-12-01", 30, func(in *timekeeping.Input) { survey(in); in.Note = "Photos" })
	w.at(t, "priya", "2026-11-30", 60, templates)
	w.at(t, "alex", "2026-11-30", 240, build)
	w.at(t, "alex", "2026-12-02", 210, build)
	w.at(t, "sam", "2026-12-01", 30, func(in *timekeeping.Input) { in.Note = "Customer calls" })
	w.at(t, "sam", "2026-12-03", 30, func(in *timekeeping.Input) { in.Note = "Customer calls" })
	w.at(t, "sam", "2026-12-04", 60, func(in *timekeeping.Input) { in.Note = "Billing questions" })
	w.at(t, "sam", "2026-12-04", 45, func(in *timekeeping.Input) {
		in.Project, in.Task = &w.hourly.ID, w.task("Cabling plan and order")
	})
	w.at(t, "sam", "2026-11-29", 120, func(in *timekeeping.Input) { in.Note = "Month end" })
	w.start(t, "priya", timekeeping.TimerInput{Project: &w.hourly.ID, Task: w.task("Survey new office"), Billable: true,
		Note: "Insurance card upload"})
	w.start(t, "sam", timekeeping.TimerInput{Project: &w.internal.ID, Task: w.task("Data import")})
}

// line is a row of the week as text: its project, its second line, whether
// it is billable, its minutes by day and all of them, and "running" when a
// timer is.
func line(r timekeeping.Row) string {
	project := "No project"
	if r.Project != nil {
		project = r.Project.Name
	}
	second := r.Note
	switch {
	case r.Task != nil:
		second = r.Task.Name
	case r.Milestone != nil:
		second = r.Milestone.Name
	}
	s := fmt.Sprintf("%s / %s %v %v %d", project, second, r.Billable, r.Days, r.Minutes)
	if r.Running != nil {
		s += " running"
	}
	return s
}

// The week reads across: each person, by name, with their rows, the
// billable first and no project last, their minutes by day, and totals by
// person, day and week; a timer running shows in its row, made for it when
// there is none; and the projects are by their minutes, the most first.
func TestTheWeek(t *testing.T) {
	w := newWorld(t)
	w.sample(t)
	got, err := w.svc.Week(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Start != "2026-11-30" || got.End != "2026-12-06" || got.Today != "2026-12-06" || got.This != "2026-11-30" ||
		got.First != "2026-11-23" || len(got.Days) != 7 || got.Days[6] != "2026-12-06" {
		t.Errorf("the week %s to %s, today %s, this %s, first %s, days %v", got.Start, got.End, got.Today, got.This,
			got.First, got.Days)
	}
	type person struct {
		name              string
		minutes, billable int
		rows              []string
	}
	want := []person{
		{"Alex Rivera", 450, 450, []string{"Fleet dashboard, version 2 / Build true [240 0 210 0 0 0 0] 450"}},
		{"Priya Nair", 420, 360, []string{
			"Office move, network and phones / Survey new office true [180 180 0 0 0 0 0] 360 running",
			"Moving billing to BillCycle / Templates and branding false [60 0 0 0 0 0 0] 60",
		}},
		{"Sam Ortiz", 165, 0, []string{
			"Moving billing to BillCycle / Data import false [0 0 0 0 0 0 0] 0 running",
			"Office move, network and phones / Cabling plan and order false [0 0 0 0 45 0 0] 45",
			"No project / Billing questions false [0 0 0 0 60 0 0] 60",
			"No project / Customer calls false [0 30 0 30 0 0 0] 60",
		}},
	}
	if len(got.People) != len(want) {
		t.Fatalf("people = %+v", got.People)
	}
	for i, p := range want {
		g := got.People[i]
		var rows []string
		for _, r := range g.Rows {
			rows = append(rows, line(r))
		}
		if g.Staff.Name != p.name || g.Minutes != p.minutes || g.Billable != p.billable || !slices.Equal(rows, p.rows) {
			t.Errorf("person %d = %s %d %d\n%s\nwant %+v", i, g.Staff.Name, g.Minutes, g.Billable,
				strings.Join(rows, "\n"), p)
		}
	}
	if !slices.Equal(got.ByDay, []int{480, 210, 210, 30, 105, 0, 0}) || got.Minutes != 1035 || got.Billable != 810 {
		t.Errorf("by day %v, %d minutes, %d billable", got.ByDay, got.Minutes, got.Billable)
	}
	var bars []string
	for _, b := range got.Projects {
		name := "No project"
		if b.Project != nil {
			name = b.Project.Name
		}
		bars = append(bars, fmt.Sprintf("%s %d %v", name, b.Minutes, b.Billable))
	}
	wantBars := []string{
		"Fleet dashboard, version 2 450 true", "Office move, network and phones 405 true", "No project 120 false",
		"Moving billing to BillCycle 60 false",
	}
	if !slices.Equal(bars, wantBars) {
		t.Errorf("bars = %v, want %v", bars, wantBars)
	}
	if len(got.Running) != 2 || got.Running[0].Staff.Name != "Priya Nair" || got.Running[1].Staff.Name != "Sam Ortiz" {
		t.Errorf("running = %+v", got.Running)
	}
}

// Another week is the week its day is in, from the day Settings › General
// starts a week on; a timer running shows in this week alone; and nothing
// logged is a week of nobody, which Last week goes no further back than.
func TestOtherWeeks(t *testing.T) {
	tests := []struct {
		name         string
		start        string
		empty        bool
		day          string
		from, to     string
		this, first  string
		people, rows int
		minutes      int
	}{
		{"the week before", "monday", false, "2026-11-25", "2026-11-23", "2026-11-29", "2026-11-30", "2026-11-23", 1, 1, 120},
		{"from Sunday", "sunday", false, "2026-12-06", "2026-12-06", "2026-12-12", "2026-12-06", "2026-11-29", 2, 2, 0},
		{"the week before, from Sunday", "sunday", false, "2026-12-01", "2026-11-29", "2026-12-05", "2026-12-06", "2026-11-29", 3, 7, 1155},
		{"nothing logged", "monday", true, "2026-12-03", "2026-11-30", "2026-12-06", "2026-11-30", "2026-11-30", 0, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.rules.v.General.WeekStart = tt.start
			if !tt.empty {
				w.sample(t)
			}
			got, err := w.svc.Week(t.Context(), tt.day)
			if err != nil {
				t.Fatal(err)
			}
			rows := 0
			for _, p := range got.People {
				rows += len(p.Rows)
			}
			if got.Start != tt.from || got.End != tt.to || got.This != tt.this || got.First != tt.first ||
				len(got.People) != tt.people || rows != tt.rows || got.Minutes != tt.minutes {
				t.Errorf("week %s to %s, this %s, first %s, %d people, %d rows, %d minutes", got.Start, got.End,
					got.This, got.First, len(got.People), rows, got.Minutes)
			}
		})
	}
}

// This week is the one today is in where the business is: late on Sunday
// evening in Vermont, it is still the week of November 30.
func TestThisWeekIsWhereTheBusinessIs(t *testing.T) {
	w := newWorld(t)
	w.clock = time.Date(2026, 12, 7, 3, 0, 0, 0, time.UTC)
	got, err := w.svc.Week(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Today != "2026-12-06" || got.Start != "2026-11-30" {
		t.Errorf("today %s, the week of %s; want December 6, in the week of November 30", got.Today, got.Start)
	}
}

// A week or a day asked for by what is not a day is refused.
func TestAWeekOrADayThatIsNotOne(t *testing.T) {
	w := newWorld(t)
	_, err := w.svc.Week(t.Context(), "last week")
	refused(t, err, apierr.CodeValidation, "week", "That is not a day: give one as 2006-01-02.")
	_, err = w.svc.Day(t.Context(), "1999-12-31")
	refused(t, err, apierr.CodeValidation, "day", "That is not a day: give one as 2006-01-02.")
}

// The day is everybody's time on it, by whose it is, with its week.
func TestTheDay(t *testing.T) {
	w := newWorld(t)
	w.sample(t)
	got, err := w.svc.Day(t.Context(), "2026-12-01")
	if err != nil {
		t.Fatal(err)
	}
	var entries []string
	for _, e := range got.Entries {
		project := "No project"
		if e.Project != nil {
			project = e.Project.Name
		}
		entries = append(entries, fmt.Sprintf("%s %s %d", e.Staff.Name, project, e.Minutes))
	}
	want := []string{
		"Priya Nair Office move, network and phones 150", "Priya Nair Office move, network and phones 30",
		"Sam Ortiz No project 30",
	}
	if got.Day != "2026-12-01" || got.Start != "2026-11-30" || got.End != "2026-12-06" || got.Today != "2026-12-06" ||
		len(got.Days) != 7 || !slices.Equal(entries, want) || got.Minutes != 210 || got.Billable != 180 {
		t.Errorf("day %s, week %s to %s, today %s, %d minutes, %d billable:\n%s", got.Day, got.Start, got.End,
			got.Today, got.Minutes, got.Billable, strings.Join(entries, "\n"))
	}
	if got, err := w.svc.Day(t.Context(), ""); err != nil || got.Day != "2026-12-06" || len(got.Entries) != 0 {
		t.Errorf("today: %+v, %v", got, err)
	}
}

// Ready to invoice is each project by the hour with billable time, done or
// not, at its rate, as a line of all of it would come to, by name; then
// each fixed price's next milestone with a day, from today.
func TestReadyToInvoice(t *testing.T) {
	w := newWorld(t)
	if got, err := w.svc.Ready(t.Context()); err != nil || len(got) != 1 {
		t.Fatalf("Ready() = %+v, %v; want the dashboard's design alone", got, err)
	}
	w.sample(t)
	if err := w.db.Create(&models.TimeEntry{
		StaffID: w.team["priya"].ID, ProjectID: &w.done.ID, WorkedOn: "2026-11-20", Minutes: 25, Billable: true,
		CreatedByID: w.team["priya"].ID, CreatedAt: now, UpdatedAt: now,
	}).Error; err != nil {
		t.Fatal(err)
	}
	w.clock = time.Date(2026, 12, 16, 15, 0, 0, 0, time.UTC)
	got, err := w.svc.Ready(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, r := range got {
		customer := ""
		if r.Customer != nil {
			customer = r.Customer.Name
		}
		milestone := ""
		if r.Milestone != nil {
			milestone = r.Milestone.Name + " " + r.Milestone.DueOn
		}
		lines = append(lines, fmt.Sprintf("%s · %s · %d · %s · %d", r.Project.Name, customer, r.Minutes, milestone, r.Amount))
		if r.Draft != nil {
			t.Errorf("%s is on a draft", r.Project.Name)
		}
	}
	want := []string{
		"Office move, network and phones · Kestrel Law · 360 ·  · 75000",
		"Patient portal integration · Harbor & Pine Dental · 25 ·  · 6255",
		"Fleet dashboard, version 2 · Copperline Logistics · 0 · Build 2027-01-15 · 600000",
	}
	if !slices.Equal(lines, want) {
		t.Errorf("ready:\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
}

// Add time and Start timer offer the members of staff who log time, by
// name, and the projects under way, by name, each with its tasks, and a
// fixed price with its milestones.
func TestTheWindowsChoices(t *testing.T) {
	w := newWorld(t)
	got, err := w.svc.Choices(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var people []string
	for _, m := range got.People {
		people = append(people, m.Name+" "+m.Role)
	}
	if want := []string{"Alex Rivera admin", "Priya Nair staff", "Sam Ortiz billing"}; !slices.Equal(people, want) {
		t.Errorf("people = %v, want %v", people, want)
	}
	var projects []string
	for _, c := range got.Projects {
		s := c.Project.Name
		if c.Customer != nil {
			s += " · " + c.Customer.Name
		}
		for _, task := range c.Tasks {
			s += " / " + task.Name
		}
		for _, m := range c.Milestones {
			s += " | " + m.Name
		}
		projects = append(projects, s)
	}
	want := []string{
		"Fleet dashboard, version 2 · Copperline Logistics | Design | Build | Launch",
		"Moving billing to BillCycle / Data import / Templates and branding",
		"Office move, network and phones · Kestrel Law / Survey new office / Cabling plan and order / Move day: network and phones",
	}
	if got.Today != "2026-12-06" || !slices.Equal(projects, want) {
		t.Errorf("today %s, projects:\n%s", got.Today, strings.Join(projects, "\n"))
	}
	t.Run("with no project under way", func(t *testing.T) {
		w := newWorld(t)
		if err := w.db.Exec("UPDATE projects SET status = ?", "done").Error; err != nil {
			t.Fatal(err)
		}
		got, err := w.svc.Choices(t.Context())
		if err != nil || len(got.Projects) != 0 || len(got.People) != 3 {
			t.Errorf("Choices() = %+v, %v; want the team, and no project", got, err)
		}
	})
}
