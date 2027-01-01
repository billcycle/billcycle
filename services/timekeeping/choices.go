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
	"slices"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/staff"
)

// Choices are what Add time and Start timer offer: whose time it can be,
// and the projects it can be on.
type Choices struct {
	Today string
	// People are the members of staff who log time, by name.
	People []models.Staff
	// Projects are the projects under way, by name, each with its customer,
	// its tasks and a fixed price's milestones, in their order.
	Projects []Choice
}

// Choice is a project time can be logged on.
type Choice struct {
	Project    models.Project
	Customer   *models.Customer
	Tasks      []models.ProjectTask
	Milestones []models.ProjectMilestone
}

// Choices are the window's choices, as the team and the projects stand.
func (s *Service) Choices(ctx context.Context) (*Choices, error) {
	out := &Choices{Today: s.Today(), People: []models.Staff{}, Projects: []Choice{}}
	var logging []string
	for _, r := range staff.Roles {
		if slices.Contains(staff.RolePermissions(r), staff.LogTime) {
			logging = append(logging, r)
		}
	}
	q := s.db.WithContext(ctx)
	if err := q.Select("id", "name", "role").Where("role IN ? AND disabled = ?", logging, false).Order("name").
		Order("id").Find(&out.People).Error; err != nil {
		return nil, fmt.Errorf("list who logs time: %w", err)
	}
	var projects []models.Project
	if err := q.Where("status = ?", models.ProjectActive).Order("name").Order("id").Find(&projects).
		Error; err != nil {
		return nil, fmt.Errorf("list the projects under way: %w", err)
	}
	if len(projects) == 0 {
		return out, nil
	}
	want := newIDs()
	ids := make([]uint64, 0, len(projects))
	for _, p := range projects {
		want.projects[p.ID] = true
		ids = append(ids, p.ID)
	}
	n, err := s.names(ctx, want)
	if err != nil {
		return nil, err
	}
	var tasks []models.ProjectTask
	if err := q.Where("project_id IN ?", ids).Order("sort_no").Order("id").Find(&tasks).Error; err != nil {
		return nil, fmt.Errorf("list the projects' tasks: %w", err)
	}
	var milestones []models.ProjectMilestone
	if err := q.Where("project_id IN ?", ids).Order("sort_no").Order("id").Find(&milestones).Error; err != nil {
		return nil, fmt.Errorf("list the projects' milestones: %w", err)
	}
	for _, p := range projects {
		c := Choice{Project: p, Tasks: []models.ProjectTask{}, Milestones: []models.ProjectMilestone{}}
		_, c.Customer = projectOf(n, p.ID)
		for _, t := range tasks {
			if t.ProjectID == p.ID {
				c.Tasks = append(c.Tasks, t)
			}
		}
		for _, m := range milestones {
			if m.ProjectID == p.ID && p.Billing == models.ProjectFixed {
				c.Milestones = append(c.Milestones, m)
			}
		}
		out.Projects = append(out.Projects, c)
	}
	return out, nil
}
