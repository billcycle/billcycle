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
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/utils"
)

// How the lines of the time invoiced read, as Invoice unbilled time offers
// them: one line for all of it, one for each task, or one for each entry.
const (
	LinesAll   = "all"
	LinesTask  = "task"
	LinesEntry = "entry"
)

// Invoices drafts what a project bills (services/invoices), through the
// transaction that marks the work billed, so that the two are kept together
// or not at all: as a new draft to the project's customer, or under the
// lines of a draft of theirs staff are writing.
type Invoices interface {
	DraftWork(ctx context.Context, tx *gorm.DB, by audit.Actor, c models.Customer, work invoices.Work,
	) (*models.Invoice, error)
	AddWork(ctx context.Context, tx *gorm.DB, by audit.Actor, id uint64, c models.Customer, work invoices.Work,
	) (*models.Invoice, error)
}

// TimeInput is time to invoice, as Invoice unbilled time sends it: the
// project, which the editor's Time from a project names and a project's
// page is of; the entries chosen, by their IDs; and how the lines read,
// one of the Lines above, "" being one line for all of it.
type TimeInput struct {
	Project uint64
	Entries []uint64
	Lines   string
}

// Unbilled is a project's time not invoiced yet, as Invoice unbilled time
// offers it: the project, by the hour, and its customer; what a line of all
// of it is called, the name of the product its rate came from or else the
// project's; each billable entry on no invoice, the latest first; and what
// the customer owes past due, nil for nothing, which the window warns of.
type Unbilled struct {
	Project  models.Project
	Customer models.Customer
	Line     string
	Entries  []UnbilledEntry
	Overdue  *Overdue
}

// UnbilledEntry is an entry of time not invoiced, with whose it is, the task
// it is on, nil for none, and what it comes to at the project's rate.
type UnbilledEntry struct {
	models.TimeEntry
	Staff  models.Staff
	Task   *models.ProjectTask
	Amount int64
}

// Overdue is what a customer owes past due, which a project's page and its
// window warn of before more is invoiced: how much, on how many invoices,
// and the one longest overdue, by its number, and how many days late it is.
type Overdue struct {
	Amount int64
	Count  int
	Number string
	Days   int
}

// Unbilled is the time not invoiced yet on the project with the ID, which
// is billed by the hour.
func (s *Service) Unbilled(ctx context.Context, id uint64) (*Unbilled, error) {
	p, err := find(ctx, s.db, id, false)
	if err != nil {
		return nil, err
	}
	if err := hourly(p); err != nil {
		return nil, err
	}
	out := &Unbilled{Project: *p, Entries: []UnbilledEntry{}}
	q := s.db.WithContext(ctx)
	if err := q.Where("id = ?", *p.CustomerID).Take(&out.Customer).Error; err != nil {
		return nil, fmt.Errorf("read the project's customer: %w", err)
	}
	b := &billing{project: *p}
	if err := b.read(ctx, s.db, q.Where("project_id = ? AND billable = ? AND invoice_id IS NULL", id, true).
		Order("worked_on DESC").Order("id DESC")); err != nil {
		return nil, err
	}
	out.Line = b.name()
	for _, e := range b.entries {
		u := UnbilledEntry{TimeEntry: e, Staff: models.Staff{ID: e.StaffID, Name: b.staff[e.StaffID]}}
		u.Amount = models.TimeAmount(e.Minutes, p.Rate)
		if e.TaskID != nil {
			if t, ok := b.tasks[*e.TaskID]; ok {
				u.Task = &t
			}
		}
		out.Entries = append(out.Entries, u)
	}
	if out.Overdue, err = overdue(ctx, s.db, out.Customer.ID, s.Today()); err != nil {
		return nil, err
	}
	return out, nil
}

// InvoiceTime drafts a new invoice to its customer for the time chosen on
// the project with the ID, by the hour at its rate, its lines reading as in
// says (lines), and marks the time as on it. It says the draft made.
func (s *Service) InvoiceTime(ctx context.Context, by audit.Actor, id uint64, in TimeInput) (*models.Invoice, error) {
	var out *models.Invoice
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		b, err := s.billable(ctx, tx, id, in)
		if err != nil {
			return err
		}
		work, marks := b.work(in.Lines)
		if out, err = s.invoices.DraftWork(ctx, tx, by, b.customer, work); err != nil {
			return err
		}
		return mark(ctx, tx, out.ID, marks)
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("project time invoiced", "project", id, "invoice", out.ID, "by", by.Name)
	return out, nil
}

// AddTime puts the time chosen on a project of the draft's customer under
// the lines of the draft with the ID, as the editor's Time from a project
// does, and marks it as on the draft.
func (s *Service) AddTime(ctx context.Context, by audit.Actor, draft uint64, in TimeInput) error {
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		b, err := s.billable(ctx, tx, in.Project, in)
		if err != nil {
			return err
		}
		work, marks := b.work(in.Lines)
		if _, err := s.invoices.AddWork(ctx, tx, by, draft, b.customer, work); err != nil {
			return err
		}
		return mark(ctx, tx, draft, marks)
	})
	if err != nil {
		return err
	}
	s.log.Info("project time added to a draft", "project", in.Project, "invoice", draft, "by", by.Name)
	return nil
}

// hourly refuses p unless it is billed by the hour, the only time invoiced
// as time.
func hourly(p *models.Project) error {
	switch p.Billing {
	case models.ProjectFixed:
		return invalid("project", "%s is a fixed price: it is invoiced by its milestones, not by its time.", p.Name)
	case models.ProjectInternal:
		return invalid("project", "%s is internal: its time is never invoiced.", p.Name)
	}
	return nil
}

// billable reads, through tx, the project with the ID and the time in
// chooses on it, refusing what is not its billable time on no invoice, a
// project not billed by the hour, a customer archived, and lines that are
// none of the ways they read. The project and the time are locked, so that
// two windows invoicing it at once invoice each entry once.
func (s *Service) billable(ctx context.Context, tx *gorm.DB, id uint64, in TimeInput) (*billing, error) {
	if !slices.Contains([]string{"", LinesAll, LinesTask, LinesEntry}, in.Lines) {
		return nil, invalid("lines", "There is no way of writing the lines %q: it is %s, %s or %s.", in.Lines, LinesAll,
			LinesTask, LinesEntry)
	}
	if len(in.Entries) == 0 {
		return nil, invalid("entries", "Choose the time to invoice.")
	}
	p, err := find(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if err := hourly(p); err != nil {
		return nil, err
	}
	b := &billing{project: *p}
	if err := tx.WithContext(ctx).Where("id = ?", *p.CustomerID).Take(&b.customer).Error; err != nil {
		return nil, fmt.Errorf("read the project's customer: %w", err)
	}
	if b.customer.Archived() {
		return nil, invalid("project", "%s is archived: bring them back to bill them.", b.customer.Name)
	}
	ids := slices.Compact(slices.Sorted(slices.Values(in.Entries)))
	chosen := db.LockForUpdate(tx.WithContext(ctx)).
		Where("id IN ? AND project_id = ? AND billable = ? AND invoice_id IS NULL", ids, id, true).
		Order("worked_on").Order("id")
	if err := b.read(ctx, tx, chosen); err != nil {
		return nil, err
	}
	if len(b.entries) != len(ids) {
		return nil, apierr.Conflict("Some of that time is invoiced already, or is no longer billable on %s: open the "+
			"project again to see what is left to invoice.", p.Name)
	}
	return b, nil
}

// billing is a project's time as it is invoiced: the project and its
// customer, the product its rate came from, nil for none, and the entries,
// with the names of their tasks and of whose they are.
type billing struct {
	project  models.Project
	customer models.Customer
	product  *models.Product
	entries  []models.TimeEntry
	tasks    map[uint64]models.ProjectTask
	staff    map[uint64]string
}

// read reads the entries chosen finds, in its order, with the tasks they
// are on and whose they are, and the product b's project's rate came from.
func (b *billing) read(ctx context.Context, tx *gorm.DB, chosen *gorm.DB) error {
	if err := chosen.Find(&b.entries).Error; err != nil {
		return fmt.Errorf("read the project's time: %w", err)
	}
	var err error
	if b.product, err = optional[models.Product](ctx, tx, b.project.ProductID, "read the project's product"); err != nil {
		return err
	}
	b.tasks, b.staff = map[uint64]models.ProjectTask{}, map[uint64]string{}
	var tasks []models.ProjectTask
	if err := tx.WithContext(ctx).Where("project_id = ?", b.project.ID).Find(&tasks).Error; err != nil {
		return fmt.Errorf("read the project's tasks: %w", err)
	}
	for _, t := range tasks {
		b.tasks[t.ID] = t
	}
	var who []uint64
	for _, e := range b.entries {
		who = append(who, e.StaffID)
	}
	if len(who) == 0 {
		return nil
	}
	var staff []models.Staff
	if err := tx.WithContext(ctx).Select("id", "name").Where("id IN ?", who).Find(&staff).Error; err != nil {
		return fmt.Errorf("read whose the time is: %w", err)
	}
	for _, m := range staff {
		b.staff[m.ID] = m.Name
	}
	return nil
}

// name is what a line of all of b's time is called: the name of the
// product its rate came from, or the project's.
func (b *billing) name() string {
	if b.product != nil {
		return b.product.Name
	}
	return b.project.Name
}

// marked is a line of time and the entries it bills, which carry its
// reference.
type marked struct {
	ref     string
	entries []uint64
}

// work is b's time as lines of a draft, reading as lines says, each at the
// project's rate and as many hours as its entries hold, taxed as the
// product it came from is, and carrying a reference of its own; and the
// entries each line bills, to be marked with its reference.
//
// The words are those a line from time is written with, which staff
// may change on the draft. They are English, as a subscription's run names
// its month in English.
func (b *billing) work(lines string) (invoices.Work, []marked) {
	project := b.project.Name
	var groups [][]models.TimeEntry
	var named []string
	var details []string
	switch lines {
	case LinesTask:
		byTask := map[uint64][]models.TimeEntry{}
		for _, e := range b.entries {
			byTask[taskOf(e)] = append(byTask[taskOf(e)], e)
		}
		keys := make([]uint64, 0, len(byTask))
		for k := range byTask {
			keys = append(keys, k)
		}
		// In the tasks' order, and the time on no task last.
		order := func(k uint64) int {
			if t, ok := b.tasks[k]; ok {
				return t.SortNo
			}
			return math.MaxInt
		}
		slices.SortFunc(keys, func(a, c uint64) int {
			return cmp.Or(cmp.Compare(order(a), order(c)), cmp.Compare(a, c))
		})
		for _, k := range keys {
			groups = append(groups, byTask[k])
			name := b.name()
			if t, ok := b.tasks[k]; ok {
				name = t.Name
			}
			named = append(named, name)
			details = append(details, project+" (time from the project)")
		}
	case LinesEntry:
		for _, e := range b.entries {
			groups = append(groups, []models.TimeEntry{e})
			name := b.name()
			if t, ok := b.tasks[taskOf(e)]; ok {
				name = t.Name
			} else if e.Note != "" {
				name = e.Note
			}
			named = append(named, name)
			details = append(details, utils.MonthDay(e.WorkedOn)+" · "+b.staff[e.StaffID])
		}
	default:
		groups = append(groups, b.entries)
		named = append(named, b.name())
		first, last := b.entries[0].WorkedOn, b.entries[0].WorkedOn
		for _, e := range b.entries {
			first, last = min(first, e.WorkedOn), max(last, e.WorkedOn)
		}
		days := utils.MonthDay(first)
		if last != first {
			days += "–" + utils.MonthDay(last)
		}
		details = append(details, project+", "+days+" (time from the project)")
	}
	work := invoices.Work{
		Project: b.project.ID, Name: project, Currency: b.project.Currency,
		Details: map[string]any{"project": project},
	}
	var marks []marked
	total := 0
	for i, group := range groups {
		m := marked{ref: newRef()}
		minutes := 0
		for _, e := range group {
			minutes += e.Minutes
			m.entries = append(m.entries, e.ID)
		}
		total += minutes
		line := models.InvoiceLine{
			LineNo: i + 1, Kind: models.LineItem, Description: within(named[i], maxDescription),
			Details: within(details[i], maxDetails), Quantity: models.Hours(minutes), UnitPrice: b.project.Rate,
			TimeRef: m.ref,
		}
		if b.product != nil {
			line.ProductID, line.Taxable = &b.product.ID, b.product.Taxable
		}
		work.Lines = append(work.Lines, line)
		marks = append(marks, m)
	}
	work.Details["minutes"] = total
	return work, marks
}

// taskOf is the ID of the task e is on, 0 for none.
func taskOf(e models.TimeEntry) uint64 {
	if e.TaskID == nil {
		return 0
	}
	return *e.TaskID
}

// mark marks, through tx, each line's entries as on the invoice with id,
// under the line's reference.
func mark(ctx context.Context, tx *gorm.DB, id uint64, marks []marked) error {
	for _, m := range marks {
		if err := tx.WithContext(ctx).Model(&models.TimeEntry{}).Where("id IN ?", m.entries).
			Updates(map[string]any{"invoice_id": id, "time_ref": m.ref}).Error; err != nil {
			return fmt.Errorf("mark the time invoiced: %w", err)
		}
	}
	return nil
}

// newRef is a new reference for a line of time and its entries: 128 random
// bits in hexadecimal, which fill a line's 32 characters.
//
// Read never fails: without randomness it ends the program instead.
func newRef() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// The most bytes a line's words may come to, as an invoice keeps them
// (services/invoices): a note can be longer than a line's description.
const (
	maxDescription = 255
	maxDetails     = 2000
)

// within is text cut to at most limit bytes, at the start of a character.
func within(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit]
}

// overdue is what the customer with the ID owes past due on today, through
// tx, nil for nothing. Each invoice's balance is read and added up here, as
// there are never many overdue at once.
func overdue(ctx context.Context, tx *gorm.DB, customerID uint64, today string) (*Overdue, error) {
	var late []models.Invoice
	if err := tx.WithContext(ctx).Select("id", "number", "status", "total", "amount_paid", "due_on").
		Where("customer_id = ? AND status = ? AND due_on < ?", customerID, models.InvoiceDue, today).
		Order("due_on").Order("id").Find(&late).Error; err != nil {
		return nil, fmt.Errorf("read what the customer owes past due: %w", err)
	}
	if len(late) == 0 {
		return nil, nil
	}
	out := &Overdue{Count: len(late)}
	if late[0].Number != nil {
		out.Number = *late[0].Number
	}
	due, _ := time.Parse(time.DateOnly, late[0].DueOn)
	on, _ := time.Parse(time.DateOnly, today)
	out.Days = int(on.Sub(due).Hours() / 24)
	for _, inv := range late {
		out.Amount += inv.Balance()
	}
	return out, nil
}
