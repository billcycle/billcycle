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

package reports

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/projects"
	"github.com/billcycle/billcycle/services/timekeeping"
)

// Projects are the projects as their list adds them up
// (projects.Service): each with what is still to invoice of it.
type Projects interface {
	List(ctx context.Context, o projects.ListOptions) ([]projects.Listed, int64, error)
}

// Logged is the time staff log, as the Time page and the projects add it up
// (timekeeping.Service): a week of it, by person, and each project's.
type Logged interface {
	Week(ctx context.Context, day string) (*timekeeping.Week, error)
	Logged(ctx context.Context, ids []uint64) (map[uint64]int, error)
}

// sent are the statuses of an invoice that went out and stands: what it
// bills is invoiced. A draft's is not yet, and a voided one freed its time.
var sent = []string{models.InvoiceDue, models.InvoicePaid}

// Time is the time logged, what of it is still to invoice and what was
// invoiced, with the money in one currency. It is of today, and takes no
// period: this week's time, what is still to invoice now, and what was
// invoiced this year.
type Time struct {
	Of
	// Minutes are the minutes the team logged this week, where the business
	// is, and Billable those billable.
	Minutes, Billable int
	// NotInvoiced is what the billable time on the projects by the hour in
	// the currency comes to at their rates, on no invoice sent, a draft's
	// included until it is sent, as the Projects page's figure adds it up,
	// and Unbilled its minutes.
	NotInvoiced int64
	Unbilled    int
	// FromTime is what the invoices dated this year billed of time, and
	// FromTimeMinutes the minutes they billed; Milestones what they billed
	// of fixed prices' milestones. An invoice counts once it is sent, and
	// no longer once it is voided.
	FromTime        int64
	FromTimeMinutes int
	Milestones      int64
	// Projects are the projects in the currency, an internal one being in
	// the business's: those under way, and those done this year, in the
	// Projects list's order, but the internal ones, which bill nobody, after
	// those billed to somebody.
	Projects []TimeProject
	// People are everybody who logged time this week, the largest billable
	// share first, as drawn, and those whose shares are alike by name.
	People []TimePerson
}

// TimeProject is a project as the Time tab lists it: its customer's name,
// "" for an internal project; the minutes logged on it, and its budget's;
// what of its time is still to invoice, by the hour alone; and what its
// invoices billed of its time or milestones, nil for an internal project,
// which is billed to nobody.
type TimeProject struct {
	ID          uint64
	Name        string
	Billing     string
	Customer    string
	Logged      int
	Budget      *int
	NotInvoiced *int64
	Invoiced    *int64
}

// TimePerson is a member of staff's time this week: all of it, and what of
// it is billable.
type TimePerson struct {
	Name              string
	Minutes, Billable int
}

// Time adds up the time logged and invoiced, the money in currency, as the
// Time tab shows it.
func (s *Service) Time(ctx context.Context, currency string) (Time, error) {
	today := s.today()
	of, err := s.inCurrency(ctx, Of{Today: today.Format(time.DateOnly)}, currency)
	if err != nil {
		return Time{}, err
	}
	cur := of.Currency
	out := Time{Of: of, Projects: []TimeProject{}, People: []TimePerson{}}
	week, err := s.logged.Week(ctx, "")
	if err != nil {
		return Time{}, err
	}
	out.Minutes, out.Billable = week.Minutes, week.Billable
	for _, p := range week.People {
		// A timer running is nobody's time until it stops.
		if p.Minutes > 0 {
			out.People = append(out.People, TimePerson{Name: p.Staff.Name, Minutes: p.Minutes, Billable: p.Billable})
		}
	}
	// The week lists them by name, which a stable sort keeps among those
	// whose shares are alike. The shares are compared multiplied out, as
	// whole minutes, rather than divided.
	slices.SortStableFunc(out.People, func(a, b TimePerson) int {
		return cmp.Compare(b.Billable*a.Minutes, a.Billable*b.Minutes)
	})
	all, _, err := s.work.List(ctx, projects.ListOptions{Limit: -1})
	if err != nil {
		return Time{}, err
	}
	year := today.Format("2006")
	var listed, internal []projects.Listed
	for _, l := range all {
		p := l.Project
		if p.Currency != cur {
			continue
		}
		if p.Billing == models.ProjectHourly {
			out.NotInvoiced += l.ToInvoice
			out.Unbilled += l.Unbilled
		}
		switch {
		case p.Done() && (p.DoneAt == nil || p.DoneAt.In(s.zone()).Format("2006") != year):
		case p.Internal():
			internal = append(internal, l)
		default:
			listed = append(listed, l)
		}
	}
	listed = append(listed, internal...)
	invoiced, err := s.invoiced(ctx, cur, year, &out)
	if err != nil {
		return Time{}, err
	}
	ids := make([]uint64, 0, len(listed))
	for _, l := range listed {
		ids = append(ids, l.Project.ID)
	}
	minutes, err := s.logged.Logged(ctx, ids)
	if err != nil {
		return Time{}, err
	}
	for _, l := range listed {
		p := l.Project
		row := TimeProject{ID: p.ID, Name: p.Name, Billing: p.Billing, Logged: minutes[p.ID], Budget: p.BudgetMinutes}
		if l.Customer != nil {
			row.Customer = l.Customer.Name
		}
		if p.Billing == models.ProjectHourly {
			row.NotInvoiced = &l.ToInvoice
		}
		if !p.Internal() {
			amount := invoiced[p.ID]
			row.Invoiced = &amount
		}
		out.Projects = append(out.Projects, row)
	}
	return out, nil
}

// invoiced is what the invoices in currency sent billed of each project's
// time or milestones, by its ID, ever; and it fills in out's sums of those
// dated in year (2006): what they billed of time and how many minutes, and
// what of milestones.
func (s *Service) invoiced(ctx context.Context, currency, year string, out *Time) (map[uint64]int64, error) {
	var lines []struct {
		ProjectID *uint64
		IssuedOn  string
		TimeRef   string
		Amount    int64
	}
	q := s.db.WithContext(ctx)
	if err := q.Model(&models.InvoiceLine{}).Joins("JOIN invoices ON invoices.id = invoice_lines.invoice_id").
		Select("invoices.project_id AS project_id, invoices.issued_on AS issued_on, "+
			"invoice_lines.time_ref AS time_ref, invoice_lines.amount AS amount").
		Where("invoices.status IN ? AND invoices.currency = ? AND invoice_lines.time_ref <> ?", sent, currency, "").
		Scan(&lines).Error; err != nil {
		return nil, fmt.Errorf("find what the invoices billed of the projects: %w", err)
	}
	from, to := year+"-01-01", year+"-12-31"
	byProject := map[uint64]int64{}
	for _, l := range lines {
		if l.ProjectID != nil {
			byProject[*l.ProjectID] += l.Amount
		}
		if l.IssuedOn < from || l.IssuedOn > to {
			continue
		}
		if _, ok := models.MilestoneOf(l.TimeRef); ok {
			out.Milestones += l.Amount
		} else {
			out.FromTime += l.Amount
		}
	}
	if err := q.Model(&models.TimeEntry{}).Joins("JOIN invoices ON invoices.id = time_entries.invoice_id").
		Where("invoices.status IN ? AND invoices.currency = ? AND invoices.issued_on BETWEEN ? AND ?",
			sent, currency, from, to).
		Select("COALESCE(SUM(time_entries.minutes), 0)").Scan(&out.FromTimeMinutes).Error; err != nil {
		return nil, fmt.Errorf("add up the time the invoices billed: %w", err)
	}
	return byProject, nil
}
