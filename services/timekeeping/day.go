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

	"github.com/billcycle/billcycle/models"
)

// Entry is time logged, as a page lists it: whose it is, and what it is on.
type Entry struct {
	models.TimeEntry
	Staff models.Staff
	On
}

// Day is one day's time, as the Time page's Day view shows it, with the
// week it is in.
type Day struct {
	Day, Today string
	// Start and End are the first and last days of its week, and Days all
	// seven.
	Start, End string
	Days       []string
	// Entries are everybody's time on the day, by whose it is, then as it
	// was logged; Minutes are all of it, and Billable what is billable.
	Entries           []Entry
	Minutes, Billable int
}

// Day is everybody's time on the day, today for none.
func (s *Service) Day(ctx context.Context, day string) (*Day, error) {
	d, err := s.day("day", day)
	if err != nil {
		return nil, err
	}
	out := &Day{Day: d, Today: s.Today(), Start: s.weekOf(d)}
	out.Days = days(out.Start)
	out.End = out.Days[6]
	var rows []models.TimeEntry
	if err := s.db.WithContext(ctx).Where("worked_on = ?", d).Order("id").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read the day's time: %w", err)
	}
	if out.Entries, err = s.entries(ctx, rows); err != nil {
		return nil, err
	}
	for _, e := range out.Entries {
		out.Minutes += e.Minutes
		if e.Billable {
			out.Billable += e.Minutes
		}
	}
	slices.SortStableFunc(out.Entries, func(a, b Entry) int {
		return cmp.Or(strings.Compare(a.Staff.Name, b.Staff.Name), cmp.Compare(a.StaffID, b.StaffID))
	})
	return out, nil
}

// entries are rows as a page lists them, with the names of what they are
// on, in their order.
func (s *Service) entries(ctx context.Context, rows []models.TimeEntry) ([]Entry, error) {
	want := newIDs()
	for _, e := range rows {
		want.add(e.StaffID, e.ProjectID, e.TaskID, e.MilestoneID)
	}
	n, err := s.names(ctx, want)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(rows))
	for _, e := range rows {
		m := n.staff[e.StaffID]
		m.ID = e.StaffID
		out = append(out, Entry{TimeEntry: e, Staff: m, On: n.on(e.ProjectID, e.TaskID, e.MilestoneID)})
	}
	return out, nil
}
