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
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/customfields"
)

// One is a project as its page shows it: who it is for, who leads it, the
// product its rate was taken from and the quote it started from, each nil
// when there is none or it is no longer there, its tasks and its milestones,
// each in their order, and what it holds in the business's own fields on
// projects, every one of them in theirs.
type One struct {
	Project    models.Project
	Customer   *models.Customer
	Lead       *models.Staff
	Product    *models.Product
	Quote      *models.Quote
	Tasks      []models.ProjectTask
	Milestones []models.ProjectMilestone
	Fields     []customfields.Held
	// Invoices are those billing the project's work, none of them void:
	// its drafts, then the rest, the latest first; and Billed what each,
	// by its ID, bills of the work, its lines of time or milestones added
	// up, before tax.
	Invoices []models.Invoice
	Billed   map[uint64]int64
	// Overdue is what the customer of a project billed to them owes past
	// due, which its page warns of before more is invoiced; nil for
	// nothing, and for an internal project.
	Overdue *Overdue
}

// MilestoneStatus is m's status, as the invoice billing it, of o's, says
// it is; one on no invoice is scheduled or pending.
func (o *One) MilestoneStatus(m *models.ProjectMilestone) string {
	return m.StatusOn(o.InvoiceStatus(m.InvoiceID))
}

// TimeStanding is where a project by the hour's billable time stands, in
// minutes and in money: free, on no invoice, at its rate; drafted, on its
// drafts, which come to their totals; and invoiced, on its invoices sent,
// which billed it what their lines of time came to.
type TimeStanding struct {
	FreeMinutes, DraftedMinutes, InvoicedMinutes int
	FreeAmount, DraftedAmount, InvoicedAmount    int64
}

// TimeStanding is where the billable time of entries, all o's time, stands
// on o's invoices.
func (o *One) TimeStanding(entries []models.TimeEntry) TimeStanding {
	var out TimeStanding
	for _, e := range entries {
		if !e.Billable {
			continue
		}
		switch o.InvoiceStatus(e.InvoiceID) {
		case "":
			out.FreeMinutes += e.Minutes
		case models.InvoiceDraft:
			out.DraftedMinutes += e.Minutes
		default:
			out.InvoicedMinutes += e.Minutes
		}
	}
	out.FreeAmount = models.TimeAmount(out.FreeMinutes, o.Project.Rate)
	for _, inv := range o.Invoices {
		if inv.Status == models.InvoiceDraft {
			out.DraftedAmount += inv.Total
		} else {
			out.InvoicedAmount += o.Billed[inv.ID]
		}
	}
	return out
}

// InvoiceStatus is the status of the invoice of o's with the ID, which
// bills some of its work: "" for none, as for nil.
func (o *One) InvoiceStatus(id *uint64) string {
	if id != nil {
		for _, inv := range o.Invoices {
			if inv.ID == *id {
				return inv.Status
			}
		}
	}
	return ""
}

// Get is the project with the ID.
func (s *Service) Get(ctx context.Context, id uint64) (*One, error) {
	p, err := find(ctx, s.db, id, false)
	if err != nil {
		return nil, err
	}
	out := &One{
		Project: *p, Tasks: []models.ProjectTask{}, Milestones: []models.ProjectMilestone{},
		Invoices: []models.Invoice{}, Billed: map[uint64]int64{},
	}
	q := s.db.WithContext(ctx)
	if p.CustomerID != nil {
		var c models.Customer
		if err := q.Where("id = ?", *p.CustomerID).Take(&c).Error; err != nil {
			return nil, fmt.Errorf("read the project's customer: %w", err)
		}
		out.Customer = &c
	}
	if out.Lead, err = optional[models.Staff](ctx, s.db, p.LeadID, "read who leads the project", "id", "name"); err != nil {
		return nil, err
	}
	if out.Product, err = optional[models.Product](ctx, s.db, p.ProductID, "read the project's product"); err != nil {
		return nil, err
	}
	if out.Quote, err = optional[models.Quote](ctx, s.db, p.QuoteID, "read the project's quote"); err != nil {
		return nil, err
	}
	if err := q.Where("project_id = ?", id).Order("sort_no").Order("id").Find(&out.Tasks).Error; err != nil {
		return nil, fmt.Errorf("read the project's tasks: %w", err)
	}
	if err := q.Where("project_id = ?", id).Order("sort_no").Order("id").Find(&out.Milestones).Error; err != nil {
		return nil, fmt.Errorf("read the project's milestones: %w", err)
	}
	if out.Fields, err = customfields.Holding(ctx, s.db, models.FieldOnProject, id); err != nil {
		return nil, err
	}
	if err := q.Where("project_id = ? AND status <> ?", id, models.InvoiceVoid).
		Order("CASE WHEN status = '" + models.InvoiceDraft + "' THEN 0 ELSE 1 END").Order("issued_on DESC").
		Order("id DESC").Find(&out.Invoices).Error; err != nil {
		return nil, fmt.Errorf("read the project's invoices: %w", err)
	}
	if out.Billed, err = billed(ctx, q, out.Invoices); err != nil {
		return nil, err
	}
	if p.CustomerID != nil && p.Billing != models.ProjectInternal {
		if out.Overdue, err = overdue(ctx, s.db, *p.CustomerID, s.Today()); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// billed is what each of invoices bills of its project's work, by its ID:
// its lines of time or milestones, which carry a reference, added up.
func billed(ctx context.Context, q *gorm.DB, invoices []models.Invoice) (map[uint64]int64, error) {
	out := map[uint64]int64{}
	if len(invoices) == 0 {
		return out, nil
	}
	ids := make([]uint64, 0, len(invoices))
	for _, inv := range invoices {
		ids = append(ids, inv.ID)
	}
	var sums []struct {
		InvoiceID uint64
		Amount    int64
	}
	if err := q.WithContext(ctx).Model(&models.InvoiceLine{}).Select("invoice_id, SUM(amount) AS amount").
		Where("invoice_id IN ? AND time_ref <> ?", ids, "").Group("invoice_id").Scan(&sums).Error; err != nil {
		return nil, fmt.Errorf("add up what the project's invoices bill: %w", err)
	}
	for _, sum := range sums {
		out[sum.InvoiceID] = sum.Amount
	}
	return out, nil
}

// optional is the row of T with the ID, or nil when there is no ID or no
// such row; columns, when given, are the only ones read.
func optional[T any](ctx context.Context, tx *gorm.DB, id *uint64, doing string, columns ...string) (*T, error) {
	if id == nil {
		return nil, nil
	}
	q := tx.WithContext(ctx)
	if len(columns) > 0 {
		q = q.Select(columns)
	}
	var rows []T
	if err := q.Where("id = ?", *id).Limit(1).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("%s: %w", doing, err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

// Add starts a project, under way from today where the business is, for the
// customer the input names, in their currency, or internal, in the
// business's. Started from a quote, its lines become the first tasks and the
// project keeps the product its rate came from.
func (s *Service) Add(ctx context.Context, by audit.Actor, in Input) (*models.Project, error) {
	c, err := check(in)
	if err != nil {
		return nil, err
	}
	now := s.now()
	p := &models.Project{
		Name: c.name, Billing: c.billing, Rate: c.rate, BudgetMinutes: c.budget, DueOn: c.dueOn, LeadID: in.Lead,
		Status: models.ProjectActive, StartedOn: s.local(now), CreatedBy: by.Name, CreatedAt: now, UpdatedAt: now,
		Currency: s.settings.Current().General.Currency,
	}
	if by.ID != nil {
		p.CreatedByID = *by.ID
	}
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		customer, err := s.customer(ctx, tx, in.Customer, nil)
		if err != nil {
			return err
		}
		if customer != nil {
			p.CustomerID, p.Currency = &customer.ID, customer.Currency
		}
		if err := lead(ctx, tx, in.Lead, nil); err != nil {
			return err
		}
		var from *Startable
		if in.Quote != "" {
			if from, err = s.startable(ctx, tx, in.Quote, customer); err != nil {
				return err
			}
			p.QuoteID = &from.Quote.ID
			if from.Product != nil {
				p.ProductID = &from.Product.ID
			}
		}
		if err := tx.WithContext(ctx).Create(p).Error; err != nil {
			return fmt.Errorf("add the project: %w", err)
		}
		if _, err := milestones(ctx, tx, p.ID, c.milestones, now); err != nil {
			return err
		}
		if _, err := customfields.Set(ctx, tx, models.FieldOnProject, p.ID, in.Fields, now); err != nil {
			return err
		}
		if err := customfields.Missing(ctx, tx, models.FieldOnProject, p.ID, whose(customer)); err != nil {
			return err
		}
		details := map[string]any{"name": p.Name, "billing": p.Billing}
		if from != nil {
			if err := addTasks(ctx, tx, p.ID, from.Tasks, now); err != nil {
				return err
			}
			details["quote"] = from.Quote.Number
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionAdded, Details: details, About: audit.Project(p.ID, p.CustomerID),
		})
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("project added", "project", p.ID, "billing", p.Billing, "by", by.Name)
	return p, nil
}

// Change saves the window over the project with the ID: every field, its
// milestones as a fixed price has them, and done or under way again. The
// trail names the fields that changed, and says when it was marked done or
// reopened; nothing is written when nothing changed. Its quote stays the one
// it started from. A customer archived since keeps the projects already
// theirs, but no project is moved to one.
func (s *Service) Change(ctx context.Context, by audit.Actor, id uint64, in Input) (*models.Project, error) {
	c, err := check(in)
	if err != nil {
		return nil, err
	}
	var p *models.Project
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		if p, err = find(ctx, tx, id, true); err != nil {
			return err
		}
		before := *p
		now := s.now()
		customer, err := s.customer(ctx, tx, in.Customer, p.CustomerID)
		if err != nil {
			return err
		}
		p.CustomerID, p.Currency = nil, s.settings.Current().General.Currency
		if customer != nil {
			p.CustomerID, p.Currency = &customer.ID, customer.Currency
		}
		if err := lead(ctx, tx, in.Lead, before.LeadID); err != nil {
			return err
		}
		p.Name, p.Billing, p.Rate, p.BudgetMinutes, p.DueOn, p.LeadID = c.name, c.billing, c.rate, c.budget, c.dueOn,
			in.Lead
		if err := invoicedAs(ctx, tx, &before, p); err != nil {
			return err
		}
		// Its lead is told once its hours pass 80% of its budget
		// (services/timekeeping), and again only once the budget is raised.
		if raised(before.BudgetMinutes, c.budget) {
			p.BudgetToldAt = nil
		}
		moved, err := milestones(ctx, tx, p.ID, c.milestones, now)
		if err != nil {
			return err
		}
		own, err := customfields.Set(ctx, tx, models.FieldOnProject, p.ID, in.Fields, now)
		if err != nil {
			return err
		}
		// What is required is asked of every save, as a customer's is: a
		// field made required since the project was started is filled in
		// the next time it is changed, done or not.
		if err := customfields.Missing(ctx, tx, models.FieldOnProject, p.ID, whose(customer)); err != nil {
			return err
		}
		fields := changed(&before, p)
		if moved {
			fields = append(fields, "milestones")
		}
		fields = append(fields, own...)
		action := ""
		if in.Done != nil && *in.Done != p.Done() {
			action, p.Status, p.DoneAt = ActionReopened, models.ProjectActive, nil
			if *in.Done {
				action, p.Status, p.DoneAt = ActionDone, models.ProjectDone, &now
			}
		}
		if len(fields) == 0 && action == "" {
			return nil
		}
		p.UpdatedAt = now
		if err := tx.WithContext(ctx).Save(p).Error; err != nil {
			return fmt.Errorf("change the project: %w", err)
		}
		if p.Billing != before.Billing {
			if err := rebill(ctx, tx, p); err != nil {
				return err
			}
		}
		about := audit.Project(p.ID, p.CustomerID)
		if len(fields) > 0 {
			if err := audit.Record(ctx, tx, now, audit.Event{
				Actor: by, Action: ActionChanged, Details: map[string]any{"name": p.Name, "fields": fields},
				About: about,
			}); err != nil {
				return err
			}
		}
		if action == "" {
			return nil
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: action, Details: map[string]any{"name": p.Name}, About: about,
		})
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// invoicedAs refuses, through tx, to move the project before was to
// another customer, or bill it another way, as after has it, once any of
// its work is on an invoice: what was invoiced was invoiced to its
// customer, billed as it was, and so is the rest of it.
func invoicedAs(ctx context.Context, tx *gorm.DB, before, after *models.Project) error {
	field := "customer"
	switch {
	case !sameID(before.CustomerID, after.CustomerID):
	case before.Billing != after.Billing:
		field = "billing"
	default:
		return nil
	}
	var n int64
	if err := tx.WithContext(ctx).Model(&models.Invoice{}).
		Where("project_id = ? AND status <> ?", before.ID, models.InvoiceVoid).Count(&n).Error; err != nil {
		return fmt.Errorf("read whether the project is invoiced: %w", err)
	}
	switch {
	case n == 0:
		return nil
	case field == "customer":
		return invalid(field, "%s is invoiced to its customer already, so it stays theirs.", before.Name)
	}
	return invalid(field, "%s is invoiced already, so it stays billed as it was.", before.Name)
}

// find is the project with the ID, locked for the transaction when lock is
// set.
func find(ctx context.Context, tx *gorm.DB, id uint64, lock bool) (*models.Project, error) {
	q := tx.WithContext(ctx)
	if lock {
		q = db.LockForUpdate(q)
	}
	var p models.Project
	if err := q.Where("id = ?", id).Take(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apierr.NotFound("There is no project %d.", id)
		}
		return nil, fmt.Errorf("read the project: %w", err)
	}
	return &p, nil
}

// customer is the customer whose slug is typed, nil for none, as an internal
// project has. A project is started for a customer on the list, not one
// archived; was is the customer the project is for already, who stays its
// customer when archived since.
func (s *Service) customer(ctx context.Context, tx *gorm.DB, typed string, was *uint64) (*models.Customer, error) {
	if typed == "" {
		return nil, nil
	}
	var c models.Customer
	if err := tx.WithContext(ctx).Where("slug = ?", typed).Take(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, invalid("customer", "There is no customer %q.", typed)
		}
		return nil, fmt.Errorf("read the customer: %w", err)
	}
	if c.Archived() && (was == nil || *was != c.ID) {
		return nil, invalid("customer", "%s is archived: bring them back to start work for them.", c.Name)
	}
	return &c, nil
}

// whose is the customer a project is for, as the business's own fields ask
// it: nobody's for an internal project, which holds yes in none of them, so
// that no field is required of it by one.
func whose(c *models.Customer) models.Customer {
	if c == nil {
		return models.Customer{}
	}
	return *c
}

// lead refuses id unless it is a member of staff who logs time, as whoever
// leads a project is told how its hours stand. was is who leads it already,
// who stays its lead whatever has changed for them since.
func lead(ctx context.Context, tx *gorm.DB, id, was *uint64) error {
	if id == nil || (was != nil && *was == *id) {
		return nil
	}
	var m models.Staff
	if err := tx.WithContext(ctx).Select("id", "name", "role", "disabled").Where("id = ?", *id).Take(&m).
		Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return invalid("lead", "There is nobody on the team with the ID %d.", *id)
		}
		return fmt.Errorf("read who leads the project: %w", err)
	}
	if m.Disabled || !slices.Contains(Leading(), m.Role) {
		return invalid("lead", "%s does not log time, so cannot lead a project.", m.Name)
	}
	return nil
}

// milestones makes the project's milestones want, matched to those it has by
// their IDs: one kept is changed where it differs, one new is added, and one
// left out is removed. It says whether any of them changed. A milestone
// named that is not the project's is refused, and so is removing one on an
// invoice, or changing its amount: the invoice bills it as it was.
func milestones(ctx context.Context, tx *gorm.DB, projectID uint64, want []models.ProjectMilestone,
	now time.Time,
) (bool, error) {
	var has []models.ProjectMilestone
	if err := tx.WithContext(ctx).Where("project_id = ?", projectID).Order("sort_no").Order("id").Find(&has).
		Error; err != nil {
		return false, fmt.Errorf("read the project's milestones: %w", err)
	}
	kept := make(map[uint64]models.ProjectMilestone, len(has))
	for _, m := range has {
		kept[m.ID] = m
	}
	moved := false
	for i := range want {
		m := &want[i]
		m.ProjectID = projectID
		if m.ID == 0 {
			m.CreatedAt = now
			if err := tx.WithContext(ctx).Create(m).Error; err != nil {
				return false, fmt.Errorf("add the milestone %s: %w", m.Name, err)
			}
			moved = true
			continue
		}
		was, ok := kept[m.ID]
		if !ok {
			return false, invalid(fmt.Sprintf("milestones.%d", i), "That milestone is not one of the project's.")
		}
		delete(kept, m.ID)
		m.CreatedAt, m.InvoiceID = was.CreatedAt, was.InvoiceID
		if was.InvoiceID != nil && m.Amount != was.Amount {
			return false, invalid(fmt.Sprintf("milestones.%d.amount", i),
				"%s is on an invoice, so its amount stays as it was invoiced.", was.Name)
		}
		if *m == was {
			continue
		}
		if err := tx.WithContext(ctx).Save(m).Error; err != nil {
			return false, fmt.Errorf("change the milestone %s: %w", m.Name, err)
		}
		moved = true
	}
	if len(kept) == 0 {
		return moved, nil
	}
	gone := make([]uint64, 0, len(kept))
	for _, m := range has {
		if _, ok := kept[m.ID]; !ok {
			continue
		}
		if m.InvoiceID != nil {
			return false, invalid("milestones", "%s is on an invoice, so it stays on the project.", m.Name)
		}
		gone = append(gone, m.ID)
	}
	// The time logged against a milestone removed, and a timer running on
	// one, stay on the project.
	for _, on := range []any{&models.TimeEntry{}, &models.Timer{}} {
		if err := tx.WithContext(ctx).Model(on).Where("milestone_id IN ?", gone).Update("milestone_id", nil).
			Error; err != nil {
			return false, fmt.Errorf("keep the time on the milestones removed: %w", err)
		}
	}
	if err := tx.WithContext(ctx).Where("id IN ?", gone).Delete(&models.ProjectMilestone{}).Error; err != nil {
		return false, fmt.Errorf("remove the project's milestones: %w", err)
	}
	return true, nil
}

// rebill makes the time logged on p, and the timers running on it, billable
// as its billing now says: all of it by the hour or at a fixed price, none
// of it internal. Time switched off by the hour is billable again once the
// project is billed another way.
func rebill(ctx context.Context, tx *gorm.DB, p *models.Project) error {
	billable := p.Billing != models.ProjectInternal
	if err := tx.WithContext(ctx).Model(&models.TimeEntry{}).Where("project_id = ?", p.ID).
		Update("billable", billable).Error; err != nil {
		return fmt.Errorf("bill the project's time as it is billed now: %w", err)
	}
	if err := tx.WithContext(ctx).Model(&models.Timer{}).Where("project_id = ?", p.ID).
		Update("billable", billable).Error; err != nil {
		return fmt.Errorf("bill the project's timers as it is billed now: %w", err)
	}
	return nil
}

// changed names the fields of the window that differ between before and
// after, in its order, for the trail.
func changed(before, after *models.Project) []string {
	var out []string
	add := func(field string, differ bool) {
		if differ {
			out = append(out, field)
		}
	}
	add("customer", !sameID(before.CustomerID, after.CustomerID))
	add("name", before.Name != after.Name)
	add("billing", before.Billing != after.Billing)
	add("rate", before.Rate != after.Rate)
	add("budget", !sameBudget(before.BudgetMinutes, after.BudgetMinutes))
	add("due_on", before.DueOn != after.DueOn)
	add("lead", !sameID(before.LeadID, after.LeadID))
	return out
}

// sameID reports whether two IDs are one, nil being none.
func sameID(a, b *uint64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

// raised reports whether a budget was raised from was to now: set where
// there was none, or made larger.
func raised(was, now *int) bool { return now != nil && (was == nil || *now > *was) }

// sameBudget reports whether two budgets are one, nil being none.
func sameBudget(a, b *int) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
