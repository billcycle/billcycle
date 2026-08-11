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

// Ready is something ready to invoice, as the Time page lists it: a
// project by the hour with billable time not invoiced, its minutes and what
// they come to at its rate; or a fixed price's next dated milestone, and
// its amount.
type Ready struct {
	Project   models.Project
	Customer  *models.Customer
	Minutes   int
	Milestone *models.ProjectMilestone
	Amount    int64
}

// Ready is what there is to invoice: each project by the hour with billable
// time, by name, then each fixed price's next milestone with a day, from
// today, by its day.
func (s *Service) Ready(ctx context.Context) ([]Ready, error) {
	q := s.db.WithContext(ctx)
	var sums []struct {
		ProjectID uint64
		Minutes   int
	}
	if err := q.Model(&models.TimeEntry{}).
		Select("time_entries.project_id AS project_id, SUM(time_entries.minutes) AS minutes").
		Joins("JOIN projects ON projects.id = time_entries.project_id").
		Where("projects.billing = ? AND time_entries.billable = ?", models.ProjectHourly, true).
		Group("time_entries.project_id").Scan(&sums).Error; err != nil {
		return nil, fmt.Errorf("add up the time to invoice: %w", err)
	}
	var next []models.ProjectMilestone
	if err := q.Model(&models.ProjectMilestone{}).Select("project_milestones.*").
		Joins("JOIN projects ON projects.id = project_milestones.project_id").
		Where("projects.billing = ? AND project_milestones.due_on >= ?", models.ProjectFixed, s.Today()).
		Order("project_milestones.due_on").Order("project_milestones.sort_no").Order("project_milestones.id").
		Find(&next).Error; err != nil {
		return nil, fmt.Errorf("find the milestones to invoice: %w", err)
	}
	want := newIDs()
	for _, sum := range sums {
		want.projects[sum.ProjectID] = true
	}
	for _, m := range next {
		want.projects[m.ProjectID] = true
	}
	n, err := s.names(ctx, want)
	if err != nil {
		return nil, err
	}
	out := make([]Ready, 0, len(sums)+len(next))
	for _, sum := range sums {
		r := Ready{Minutes: sum.Minutes}
		r.Project, r.Customer = projectOf(n, sum.ProjectID)
		r.Amount = (int64(sum.Minutes)*r.Project.Rate + 30) / 60
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b Ready) int {
		return cmp.Or(strings.Compare(a.Project.Name, b.Project.Name), cmp.Compare(a.Project.ID, b.Project.ID))
	})
	seen := map[uint64]bool{}
	for _, m := range next {
		if seen[m.ProjectID] {
			continue
		}
		seen[m.ProjectID] = true
		r := Ready{Milestone: &m, Amount: m.Amount}
		r.Project, r.Customer = projectOf(n, m.ProjectID)
		out = append(out, r)
	}
	return out, nil
}

// projectOf is the project with the ID that n names, and its customer.
func projectOf(n *names, id uint64) (models.Project, *models.Customer) {
	on := n.on(&id, nil, nil)
	return *on.Project, on.Customer
}
