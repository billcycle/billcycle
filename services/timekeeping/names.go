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

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
)

// names are what time names, by ID, read at once for everything a page
// shows: whose it is, its projects and their customers, and their tasks and
// milestones. A task or milestone removed since is not there, and time
// on it shows its project alone.
type names struct {
	staff      map[uint64]models.Staff
	projects   map[uint64]models.Project
	customers  map[uint64]models.Customer
	tasks      map[uint64]models.ProjectTask
	milestones map[uint64]models.ProjectMilestone
}

// ids are the IDs a page's time names, each once.
type ids struct {
	staff, projects, tasks, milestones map[uint64]bool
}

func newIDs() *ids {
	return &ids{staff: map[uint64]bool{}, projects: map[uint64]bool{}, tasks: map[uint64]bool{},
		milestones: map[uint64]bool{}}
}

// add adds what a time entry or a timer names.
func (i *ids) add(staffID uint64, projectID, taskID, milestoneID *uint64) {
	i.staff[staffID] = true
	for _, id := range []struct {
		to map[uint64]bool
		id *uint64
	}{{i.projects, projectID}, {i.tasks, taskID}, {i.milestones, milestoneID}} {
		if id.id != nil {
			id.to[*id.id] = true
		}
	}
}

// names reads what want names.
func (s *Service) names(ctx context.Context, want *ids) (*names, error) {
	out := &names{
		staff: map[uint64]models.Staff{}, projects: map[uint64]models.Project{},
		customers: map[uint64]models.Customer{}, tasks: map[uint64]models.ProjectTask{},
		milestones: map[uint64]models.ProjectMilestone{},
	}
	q := s.db.WithContext(ctx)
	if err := byID(q.Select("id", "name"), want.staff, out.staff, func(m models.Staff) uint64 { return m.ID },
		"read the team"); err != nil {
		return nil, err
	}
	if err := byID(q, want.projects, out.projects, func(p models.Project) uint64 { return p.ID },
		"read the projects"); err != nil {
		return nil, err
	}
	customers := map[uint64]bool{}
	for _, p := range out.projects {
		if p.CustomerID != nil {
			customers[*p.CustomerID] = true
		}
	}
	if err := byID(q.Select("id", "slug", "name"), customers, out.customers,
		func(c models.Customer) uint64 { return c.ID }, "read the projects' customers"); err != nil {
		return nil, err
	}
	if err := byID(q, want.tasks, out.tasks, func(t models.ProjectTask) uint64 { return t.ID },
		"read the tasks"); err != nil {
		return nil, err
	}
	if err := byID(q, want.milestones, out.milestones, func(m models.ProjectMilestone) uint64 { return m.ID },
		"read the milestones"); err != nil {
		return nil, err
	}
	return out, nil
}

// byID reads the rows of T with the IDs in want into out, by the ID key
// gives, through q, saying doing when it cannot.
func byID[T any](q *gorm.DB, want map[uint64]bool, out map[uint64]T, key func(T) uint64, doing string) error {
	if len(want) == 0 {
		return nil
	}
	list := make([]uint64, 0, len(want))
	for id := range want {
		list = append(list, id)
	}
	var rows []T
	if err := q.Where("id IN ?", list).Find(&rows).Error; err != nil {
		return fmt.Errorf("%s: %w", doing, err)
	}
	for _, r := range rows {
		out[key(r)] = r
	}
	return nil
}

// On is what time is on, as a page names it: its project, with its
// customer, and its task and milestone, each nil for none or one removed
// since.
type On struct {
	Project   *models.Project
	Customer  *models.Customer
	Task      *models.ProjectTask
	Milestone *models.ProjectMilestone
}

// on is what the IDs name.
func (n *names) on(projectID, taskID, milestoneID *uint64) On {
	var out On
	if projectID != nil {
		if p, ok := n.projects[*projectID]; ok {
			out.Project = &p
			if p.CustomerID != nil {
				if c, ok := n.customers[*p.CustomerID]; ok {
					out.Customer = &c
				}
			}
		}
	}
	if taskID != nil {
		if t, ok := n.tasks[*taskID]; ok {
			out.Task = &t
		}
	}
	if milestoneID != nil {
		if m, ok := n.milestones[*milestoneID]; ok {
			out.Milestone = &m
		}
	}
	return out
}
