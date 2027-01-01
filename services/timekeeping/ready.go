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
// project by the hour's billable time on no invoice, its minutes and what
// they come to at its rate; its time on a draft, its minutes, and the
// drafts' totals, Draft being the newest of them, which the row opens; or a
// fixed price's next dated milestone on no invoice, and its amount.
type Ready struct {
	Project   models.Project
	Customer  *models.Customer
	Minutes   int
	Draft     *uint64
	Milestone *models.ProjectMilestone
	Amount    int64
}

// Ready is what there is to invoice, none of it on a sent invoice: each
// project by the hour with billable time on no invoice, by name, then each
// with time on a draft, by name, then each fixed price's next milestone
// with a day, from today, on no invoice yet, by its day. A project with
// time of both is listed twice, once for each.
func (s *Service) Ready(ctx context.Context) ([]Ready, error) {
	q := s.db.WithContext(ctx)
	var sums []timeSum
	if err := q.Model(&models.TimeEntry{}).
		Select("time_entries.project_id AS project_id, "+
			"CASE WHEN time_entries.invoice_id IS NULL THEN 0 ELSE 1 END AS on_draft, "+
			"SUM(time_entries.minutes) AS minutes").
		Joins("JOIN projects ON projects.id = time_entries.project_id").
		Joins("LEFT JOIN invoices ON invoices.id = time_entries.invoice_id").
		Where("projects.billing = ? AND time_entries.billable = ?", models.ProjectHourly, true).
		Where("time_entries.invoice_id IS NULL OR invoices.status = ?", models.InvoiceDraft).
		Group("time_entries.project_id, CASE WHEN time_entries.invoice_id IS NULL THEN 0 ELSE 1 END").
		Scan(&sums).Error; err != nil {
		return nil, fmt.Errorf("add up the time to invoice: %w", err)
	}
	drafts, err := s.drafts(ctx, sums)
	if err != nil {
		return nil, err
	}
	var next []models.ProjectMilestone
	if err := q.Model(&models.ProjectMilestone{}).Select("project_milestones.*").
		Joins("JOIN projects ON projects.id = project_milestones.project_id").
		Where("projects.billing = ? AND project_milestones.due_on >= ?", models.ProjectFixed, s.Today()).
		Where("project_milestones.invoice_id IS NULL").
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
		r.Amount = models.TimeAmount(sum.Minutes, r.Project.Rate)
		if sum.OnDraft == 1 {
			d := drafts[sum.ProjectID]
			r.Draft, r.Amount = &d.newest, d.total
		}
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b Ready) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), strings.Compare(a.Project.Name, b.Project.Name),
			cmp.Compare(a.Project.ID, b.Project.ID))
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

// timeSum is a project's billable time to invoice: on a draft, OnDraft
// being 1, or on no invoice, 0.
type timeSum struct {
	ProjectID uint64
	OnDraft   int
	Minutes   int
}

// rank puts time on no invoice before time on a draft.
func rank(r Ready) int {
	if r.Draft == nil {
		return 0
	}
	return 1
}

// drafted is the drafts billing a project's time: what they come to, and
// the newest of them.
type drafted struct {
	total  int64
	newest uint64
}

// drafts are the drafts billing the time of each project sums has on one,
// by its project. A draft billing a project's work names the project, which
// it stops doing once none of the work is left on it (services/invoices).
func (s *Service) drafts(ctx context.Context, sums []timeSum) (map[uint64]drafted, error) {
	out := map[uint64]drafted{}
	var ids []uint64
	for _, sum := range sums {
		if sum.OnDraft == 1 {
			ids = append(ids, sum.ProjectID)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []models.Invoice
	if err := s.db.WithContext(ctx).Select("id", "project_id", "total").
		Where("project_id IN ? AND status = ?", ids, models.InvoiceDraft).Order("id").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read the drafts of the time to invoice: %w", err)
	}
	for _, inv := range rows {
		d := out[*inv.ProjectID]
		d.total += inv.Total
		d.newest = inv.ID
		out[*inv.ProjectID] = d
	}
	return out, nil
}

// projectOf is the project with the ID that n names, and its customer.
func projectOf(n *names, id uint64) (models.Project, *models.Customer) {
	on := n.on(&id, nil, nil)
	return *on.Project, on.Customer
}
