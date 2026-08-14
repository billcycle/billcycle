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

package projects

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
)

// ListOptions say which projects a list is of.
type ListOptions struct {
	// Status is models.ProjectActive or models.ProjectDone, or "" for every
	// project.
	Status string
	// Customer is the slug of the customer they are for, or "".
	Customer string
	// Lead is the ID of the member of staff who leads them, or 0.
	Lead uint64
	// Query is found in a project's name or its customer's.
	Query         string
	Limit, Offset int
}

// Listed is a project as a list shows it, with who it is for, nil for an
// internal project, and who leads it, nil for nobody. A fixed price's
// Price is the sum of its milestones, and ToInvoice what of it is still to
// invoice, in Milestones milestones: those on no sent invoice, a draft's
// included until it is sent. A project by the hour's ToInvoice is its
// billable time on no sent invoice at its rate, Unbilled minutes of it,
// Drafted of them on a draft, and Invoiced the minutes on one sent. Each
// is 0 for a project billed any other way.
type Listed struct {
	Project    models.Project
	Customer   *models.Customer
	Lead       *models.Staff
	Price      int64
	ToInvoice  int64
	Milestones int64
	Unbilled   int
	Drafted    int
	Invoiced   int
}

// List is a page of projects, those under way first, each by the day it is
// due, the soonest first and those with no day after, and how many there are
// in all with the same options.
func (s *Service) List(ctx context.Context, o ListOptions) ([]Listed, int64, error) {
	if o.Status != "" && o.Status != models.ProjectActive && o.Status != models.ProjectDone {
		return nil, 0, invalid("status", "There is no status %q: it is %s or %s, or left out for every project.",
			o.Status, models.ProjectActive, models.ProjectDone)
	}
	q := s.filtered(ctx, o)
	if o.Status != "" {
		q = q.Where("projects.status = ?", o.Status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count the projects: %w", err)
	}
	var found []models.Project
	if err := ordered(q.Select("projects.*")).Limit(o.Limit).Offset(o.Offset).Find(&found).Error; err != nil {
		return nil, 0, fmt.Errorf("list the projects: %w", err)
	}
	out, err := s.listed(ctx, found)
	if err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// ordered is q, of projects, in a list's order: those under way first, each
// by the day it is due, the soonest first and those with no day after, then
// by name.
func ordered(q *gorm.DB) *gorm.DB {
	return q.Order("CASE WHEN projects.status = '" + models.ProjectDone + "' THEN 1 ELSE 0 END").
		Order("CASE WHEN projects.due_on = '' THEN 1 ELSE 0 END").Order("projects.due_on").Order("projects.name").
		Order("projects.id")
}

// Counts are how many projects each of the list's tabs holds.
type Counts struct {
	All, Active, Done int64
}

// Counts are the tabs' counts with o's customer, lead and search, whatever
// its status.
func (s *Service) Counts(ctx context.Context, o ListOptions) (Counts, error) {
	var rows []struct {
		Status string
		N      int64
	}
	if err := s.filtered(ctx, o).Select("projects.status AS status, COUNT(*) AS n").Group("projects.status").
		Scan(&rows).Error; err != nil {
		return Counts{}, fmt.Errorf("count the projects: %w", err)
	}
	var out Counts
	for _, r := range rows {
		out.All += r.N
		switch r.Status {
		case models.ProjectActive:
			out.Active = r.N
		case models.ProjectDone:
			out.Done = r.N
		}
	}
	return out, nil
}

// filtered is the projects o's customer, lead and search choose, whatever
// their status, with their customers joined: an internal project has none.
func (s *Service) filtered(ctx context.Context, o ListOptions) *gorm.DB {
	q := s.db.WithContext(ctx).Model(&models.Project{}).
		Joins("LEFT JOIN customers ON customers.id = projects.customer_id")
	if o.Customer != "" {
		q = q.Where("customers.slug = ?", o.Customer)
	}
	if o.Lead != 0 {
		q = q.Where("projects.lead_id = ?", o.Lead)
	}
	if text := strings.TrimSpace(o.Query); text != "" {
		q = db.Search(q, text, "projects.name", "customers.name")
	}
	return q.Session(&gorm.Session{})
}

// sent are the statuses of an invoice sent and not void, which is what
// invoices a project's work; a draft does not until it is sent.
var sent = []string{models.InvoiceDue, models.InvoicePaid}

// Sum is an amount in one currency.
type Sum struct {
	Currency string
	Amount   int64
}

// Figures are what the list's figures say, whatever its filters.
type Figures struct {
	// Currency is the business's, which ToInvoice puts first, and which
	// the page says nothing to invoice in.
	Currency string
	// All is how many projects there are, Active how many are under way, and
	// Internal how many of those are the business's own.
	All, Active, Internal int64
	// ToInvoice is what the milestones of fixed prices still have to
	// invoice, those on no sent invoice, in each currency they are in, the
	// business's first and the rest by their codes, never converted.
	ToInvoice []Sum
	// Next is the next day a milestone on no invoice yet is invoiced on,
	// from today, with the project it is of; nil when none is.
	Next *Next
	// Time is the billable time of the projects by the hour still to
	// invoice.
	Time TimeToInvoice
}

// TimeToInvoice is the billable time of projects by the hour on no sent
// invoice, a draft's included until it is sent: Minutes of it, what it
// comes to at each project's rate in each currency it is in (Amounts), and
// what of that is on a draft (Drafted), each in ToInvoice's order, never
// converted.
type TimeToInvoice struct {
	Minutes int
	Amounts []Sum
	Drafted []Sum
}

// Next is a milestone's day, and its project.
type Next struct {
	On        string
	ProjectID uint64
}

// Figures are the list's figures, as the projects stand.
func (s *Service) Figures(ctx context.Context) (Figures, error) {
	var out Figures
	var rows []struct {
		Status  string
		Billing string
		N       int64
	}
	q := s.db.WithContext(ctx)
	if err := q.Model(&models.Project{}).Select("status, billing, COUNT(*) AS n").Group("status, billing").
		Scan(&rows).Error; err != nil {
		return Figures{}, fmt.Errorf("count the projects: %w", err)
	}
	for _, r := range rows {
		out.All += r.N
		if r.Status != models.ProjectActive {
			continue
		}
		out.Active += r.N
		if r.Billing == models.ProjectInternal {
			out.Internal += r.N
		}
	}
	fixed := q.Model(&models.ProjectMilestone{}).
		Joins("JOIN projects ON projects.id = project_milestones.project_id").
		Where("projects.billing = ?", models.ProjectFixed)
	if err := fixed.Session(&gorm.Session{}).
		Where("(project_milestones.invoice_id IS NULL OR project_milestones.invoice_id NOT IN (?))",
			s.db.Model(&models.Invoice{}).Select("id").Where("status IN ?", sent)).
		Select("projects.currency AS currency, SUM(project_milestones.amount) AS amount").
		Group("projects.currency").Scan(&out.ToInvoice).Error; err != nil {
		return Figures{}, fmt.Errorf("add up the milestones to invoice: %w", err)
	}
	home := s.settings.Current().General.Currency
	out.Currency = home
	homeFirst(out.ToInvoice, home)
	var err error
	if out.Time, err = s.timeToInvoice(ctx, home); err != nil {
		return Figures{}, err
	}
	var next []struct {
		DueOn     string
		ProjectID uint64
	}
	if err := fixed.Session(&gorm.Session{}).
		Select("project_milestones.due_on AS due_on, project_milestones.project_id AS project_id").
		Where("project_milestones.due_on >= ? AND project_milestones.invoice_id IS NULL", s.Today()).
		Order("project_milestones.due_on").Order("project_milestones.id").Limit(1).Scan(&next).Error; err != nil {
		return Figures{}, fmt.Errorf("find the next milestone: %w", err)
	}
	if len(next) > 0 {
		out.Next = &Next{On: next[0].DueOn, ProjectID: next[0].ProjectID}
	}
	return out, nil
}

// homeFirst sorts sums the business's currency first (home), and the rest
// by their codes.
func homeFirst(sums []Sum, home string) {
	rank := func(s Sum) int {
		if s.Currency == home {
			return 0
		}
		return 1
	}
	slices.SortFunc(sums, func(a, b Sum) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), strings.Compare(a.Currency, b.Currency))
	})
}

// timeToInvoice is the billable time of every project by the hour still to
// invoice, home being the business's currency.
func (s *Service) timeToInvoice(ctx context.Context, home string) (TimeToInvoice, error) {
	q := s.db.WithContext(ctx)
	stand, err := timeStood(q.Joins("JOIN projects ON projects.id = time_entries.project_id").
		Where("projects.billing = ?", models.ProjectHourly), "add up the time to invoice")
	if err != nil {
		return TimeToInvoice{}, err
	}
	out := TimeToInvoice{Amounts: []Sum{}, Drafted: []Sum{}}
	if len(stand) == 0 {
		return out, nil
	}
	var hourly []models.Project
	if err := q.Select("id", "currency", "rate").Where("id IN ?", slices.Collect(maps.Keys(stand))).
		Find(&hourly).Error; err != nil {
		return TimeToInvoice{}, fmt.Errorf("read the projects' rates: %w", err)
	}
	amounts, drafted := map[string]int64{}, map[string]int64{}
	for _, p := range hourly {
		st := stand[p.ID]
		if st.unbilled == 0 {
			continue
		}
		out.Minutes += st.unbilled
		amounts[p.Currency] += models.TimeAmount(st.unbilled, p.Rate)
		drafted[p.Currency] += models.TimeAmount(st.drafted, p.Rate)
	}
	for currency, amount := range amounts {
		out.Amounts = append(out.Amounts, Sum{Currency: currency, Amount: amount})
		out.Drafted = append(out.Drafted, Sum{Currency: currency, Amount: drafted[currency]})
	}
	homeFirst(out.Amounts, home)
	homeFirst(out.Drafted, home)
	return out, nil
}

// standing is where a project's billable time stands, in minutes: unbilled
// on no sent invoice, drafted of it on a draft, and invoiced on one sent.
type standing struct {
	unbilled, drafted, invoiced int
}

// timeStood is where the billable time q chooses stands, by its project.
// An invoice voided freed what it billed, so time is never on one.
func timeStood(q *gorm.DB, doing string) (map[uint64]standing, error) {
	var rows []struct {
		ProjectID uint64
		Status    *string
		Minutes   int
	}
	if err := q.Model(&models.TimeEntry{}).Joins("LEFT JOIN invoices ON invoices.id = time_entries.invoice_id").
		Select("time_entries.project_id AS project_id, invoices.status AS status, "+
			"SUM(time_entries.minutes) AS minutes").
		Where("time_entries.billable = ?", true).Group("time_entries.project_id, invoices.status").Scan(&rows).
		Error; err != nil {
		return nil, fmt.Errorf("%s: %w", doing, err)
	}
	out := map[uint64]standing{}
	for _, r := range rows {
		st := out[r.ProjectID]
		switch {
		case r.Status == nil:
			st.unbilled += r.Minutes
		case *r.Status == models.InvoiceDraft:
			st.unbilled += r.Minutes
			st.drafted += r.Minutes
		default:
			st.invoiced += r.Minutes
		}
		out[r.ProjectID] = st
	}
	return out, nil
}

// Filters are what the list's filters offer: the customers with projects,
// and those who lead one, each by name.
type Filters struct {
	Customers []models.Customer
	Leads     []models.Staff
}

// Filters are the filters' choices, as the projects stand.
func (s *Service) Filters(ctx context.Context) (Filters, error) {
	out := Filters{Customers: []models.Customer{}, Leads: []models.Staff{}}
	q := s.db.WithContext(ctx)
	theirs := s.db.Model(&models.Project{}).Select("customer_id").Where("customer_id IS NOT NULL")
	if err := q.Select("id", "slug", "name").Where("id IN (?)", theirs).Order("name_key").Order("id").
		Find(&out.Customers).Error; err != nil {
		return Filters{}, fmt.Errorf("list the customers with projects: %w", err)
	}
	leading := s.db.Model(&models.Project{}).Select("lead_id").Where("lead_id IS NOT NULL")
	if err := q.Select("id", "name").Where("id IN (?)", leading).Order("name").Order("id").Find(&out.Leads).
		Error; err != nil {
		return Filters{}, fmt.Errorf("list who leads projects: %w", err)
	}
	return out, nil
}

// ForCustomer is every project of the customer whose slug it is, in a list's
// order.
func (s *Service) ForCustomer(ctx context.Context, slug string) ([]Listed, error) {
	var c models.Customer
	if err := s.db.WithContext(ctx).Where("slug = ?", slug).Take(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apierr.NotFound("There is no customer %q.", slug)
		}
		return nil, fmt.Errorf("read the customer: %w", err)
	}
	var found []models.Project
	if err := ordered(s.db.WithContext(ctx).Where("customer_id = ?", c.ID)).Find(&found).Error; err != nil {
		return nil, fmt.Errorf("list the customer's projects: %w", err)
	}
	return s.listed(ctx, found)
}

// listed is each of found with its customer, its lead and its milestones'
// sums.
func (s *Service) listed(ctx context.Context, found []models.Project) ([]Listed, error) {
	out := make([]Listed, 0, len(found))
	if len(found) == 0 {
		return out, nil
	}
	var ids, customerIDs, leadIDs []uint64
	for _, p := range found {
		ids = append(ids, p.ID)
		if p.CustomerID != nil {
			customerIDs = append(customerIDs, *p.CustomerID)
		}
		if p.LeadID != nil {
			leadIDs = append(leadIDs, *p.LeadID)
		}
	}
	q := s.db.WithContext(ctx)
	customers := map[uint64]models.Customer{}
	if len(customerIDs) > 0 {
		var rows []models.Customer
		if err := q.Where("id IN ?", customerIDs).Find(&rows).Error; err != nil {
			return nil, fmt.Errorf("read the projects' customers: %w", err)
		}
		for _, c := range rows {
			customers[c.ID] = c
		}
	}
	leads := map[uint64]models.Staff{}
	if len(leadIDs) > 0 {
		var rows []models.Staff
		if err := q.Select("id", "name").Where("id IN ?", leadIDs).Find(&rows).Error; err != nil {
			return nil, fmt.Errorf("read who leads the projects: %w", err)
		}
		for _, m := range rows {
			leads[m.ID] = m
		}
	}
	// A milestone is still to invoice until an invoice billing it is sent.
	open := "CASE WHEN invoices.status IN ('" + strings.Join(sent, "', '") + "') THEN 0 ELSE "
	var sums []struct {
		ProjectID  uint64
		Amount     int64
		OpenN      int64
		OpenAmount int64
	}
	if err := q.Model(&models.ProjectMilestone{}).
		Joins("LEFT JOIN invoices ON invoices.id = project_milestones.invoice_id").
		Select("project_milestones.project_id AS project_id, SUM(project_milestones.amount) AS amount, "+
			"SUM("+open+"1 END) AS open_n, SUM("+open+"project_milestones.amount END) AS open_amount").
		Where("project_milestones.project_id IN ?", ids).Group("project_milestones.project_id").Scan(&sums).
		Error; err != nil {
		return nil, fmt.Errorf("add up the projects' milestones: %w", err)
	}
	byProject := make(map[uint64]int, len(sums))
	for i, sum := range sums {
		byProject[sum.ProjectID] = i
	}
	stand, err := timeStood(q.Where("time_entries.project_id IN ?", ids), "add up where the projects' time stands")
	if err != nil {
		return nil, err
	}
	for _, p := range found {
		l := Listed{Project: p}
		if p.CustomerID != nil {
			if c, ok := customers[*p.CustomerID]; ok {
				l.Customer = &c
			}
		}
		if p.LeadID != nil {
			if m, ok := leads[*p.LeadID]; ok {
				l.Lead = &m
			}
		}
		if i, ok := byProject[p.ID]; ok && p.Billing == models.ProjectFixed {
			l.Price, l.ToInvoice, l.Milestones = sums[i].Amount, sums[i].OpenAmount, sums[i].OpenN
		}
		if st := stand[p.ID]; p.Billing == models.ProjectHourly {
			l.Unbilled, l.Drafted, l.Invoiced = st.unbilled, st.drafted, st.invoiced
			l.ToInvoice = models.TimeAmount(st.unbilled, p.Rate)
		}
		out = append(out, l)
	}
	return out, nil
}
