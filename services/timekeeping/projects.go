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
	"context"
	"fmt"

	"github.com/billcycle/billcycle/models"
)

// Totals is the team's time in a week where the business is: its first and
// last days, and its minutes, all of them and those billable.
type Totals struct {
	Start, End        string
	Minutes, Billable int
}

// ThisWeek is the team's time this week, as the Projects page's figure
// counts it.
func (s *Service) ThisWeek(ctx context.Context) (*Totals, error) {
	out := &Totals{Start: s.weekOf(s.Today())}
	out.End = days(out.Start)[6]
	// A team's week is a few hundred entries at most, so they are added up
	// here rather than by a sum that would read a boolean column the way
	// each engine stores it.
	var rows []models.TimeEntry
	if err := s.db.WithContext(ctx).Select("minutes", "billable").
		Where("worked_on BETWEEN ? AND ?", out.Start, out.End).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read this week's time: %w", err)
	}
	for _, e := range rows {
		out.Minutes += e.Minutes
		if e.Billable {
			out.Billable += e.Minutes
		}
	}
	return out, nil
}

// Logged is the minutes logged on each of the projects, by its ID. A
// project with none is left out.
func (s *Service) Logged(ctx context.Context, ids []uint64) (map[uint64]int, error) {
	out := map[uint64]int{}
	if len(ids) == 0 {
		return out, nil
	}
	var sums []struct {
		ProjectID uint64
		Minutes   int
	}
	if err := s.db.WithContext(ctx).Model(&models.TimeEntry{}).
		Select("project_id, SUM(minutes) AS minutes").Where("project_id IN ?", ids).
		Group("project_id").Scan(&sums).Error; err != nil {
		return nil, fmt.Errorf("add up the projects' time: %w", err)
	}
	for _, sum := range sums {
		out[sum.ProjectID] = sum.Minutes
	}
	return out, nil
}

// ProjectTime is the time on a project, as its page shows it: every entry,
// the latest first, with whose each is and what it is on; and the first
// and last days of this week where the business is, whose entries a fixed
// price's page and an internal project's list.
type ProjectTime struct {
	Start, End string
	Entries    []Entry
}

// OnProject is the time on the project with the ID.
func (s *Service) OnProject(ctx context.Context, id uint64) (*ProjectTime, error) {
	out := &ProjectTime{Start: s.weekOf(s.Today())}
	out.End = days(out.Start)[6]
	var rows []models.TimeEntry
	if err := s.db.WithContext(ctx).Where("project_id = ?", id).Order("worked_on DESC").Order("id DESC").
		Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read the project's time: %w", err)
	}
	var err error
	if out.Entries, err = s.entries(ctx, rows); err != nil {
		return nil, err
	}
	return out, nil
}
