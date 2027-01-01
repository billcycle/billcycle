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
	"maps"
	"slices"
	"testing"

	"github.com/billcycle/billcycle/services/timekeeping"
)

// This week's time, for the Projects page's figure: everybody's, on a
// project or on none, from the first day of the week as the business
// starts one, and none of the week before. The timers running are not
// time logged until they stop.
func TestThisWeeksTime(t *testing.T) {
	tests := []struct {
		name              string
		start             string
		from, to          string
		minutes, billable int
	}{
		// Monday, November 30, to Sunday, December 6: the sample's week,
		// and Priya's quarter of an hour on the Sunday.
		{"from Monday", "monday", "2026-11-30", "2026-12-06", 1050, 810},
		// Sunday, December 6, is the first day of a week that starts on
		// one, so this week holds that quarter of an hour alone.
		{"from Sunday", "sunday", "2026-12-06", "2026-12-12", 15, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.rules.v.General.WeekStart = tt.start
			w.sample(t)
			w.at(t, "priya", "2026-12-06", 15, func(in *timekeeping.Input) {
				in.Project, in.Task = &w.internal.ID, w.task("Data import")
			})
			got, err := w.svc.ThisWeek(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			want := timekeeping.Totals{Start: tt.from, End: tt.to, Minutes: tt.minutes, Billable: tt.billable}
			if *got != want {
				t.Errorf("this week %+v, want %+v", *got, want)
			}
		})
	}
}

// Each project's time, all of it, for the lists: a project with none is
// left out, and asking of no project reads nothing.
func TestTheProjectsTime(t *testing.T) {
	w := newWorld(t)
	w.sample(t)
	got, err := w.svc.Logged(t.Context(), []uint64{w.hourly.ID, w.fixed.ID, w.internal.ID, w.done.ID})
	if err != nil {
		t.Fatal(err)
	}
	want := map[uint64]int{w.hourly.ID: 405, w.fixed.ID: 450, w.internal.ID: 60}
	if !maps.Equal(got, want) {
		t.Errorf("logged %v, want %v", got, want)
	}
	if got, err := w.svc.Logged(t.Context(), nil); err != nil || got == nil || len(got) != 0 {
		t.Errorf("of no project %v (%v), want none", got, err)
	}
}

// A project's time, for its page: every entry on it, the latest first and
// of a day the last logged first, with whose each is and what it is on;
// and this week, as the business starts one.
func TestAProjectsTime(t *testing.T) {
	w := newWorld(t)
	w.sample(t)
	got, err := w.svc.OnProject(t.Context(), w.hourly.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Start != "2026-11-30" || got.End != "2026-12-06" {
		t.Errorf("this week %s to %s", got.Start, got.End)
	}
	var lines []string
	for _, e := range got.Entries {
		line := e.WorkedOn + " " + e.Staff.Name + " " + e.On.Project.Name
		if e.On.Task != nil {
			line += " / " + e.On.Task.Name
		}
		if e.Note != "" {
			line += " (" + e.Note + ")"
		}
		lines = append(lines, line)
	}
	want := []string{
		"2026-12-04 Sam Ortiz Office move, network and phones / Cabling plan and order",
		"2026-12-01 Priya Nair Office move, network and phones / Survey new office (Photos)",
		"2026-12-01 Priya Nair Office move, network and phones / Survey new office",
		"2026-11-30 Priya Nair Office move, network and phones / Survey new office",
	}
	if !slices.Equal(lines, want) {
		t.Errorf("the entries\n%q\nwant\n%q", lines, want)
	}
	if got.Entries[0].Staff.ID != w.team["sam"].ID || got.Entries[0].On.Customer == nil ||
		got.Entries[0].On.Customer.Name != "Kestrel Law" {
		t.Errorf("the latest %+v", got.Entries[0])
	}

	none, err := w.svc.OnProject(t.Context(), w.done.ID)
	if err != nil || none.Entries == nil || len(none.Entries) != 0 {
		t.Errorf("a project with no time %+v (%v), want no entries", none, err)
	}
}
