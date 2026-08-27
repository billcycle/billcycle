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

package imports

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/products"
	"github.com/billcycle/billcycle/services/projects"
)

// The most a project may have, as its window allows them (projects'
// input): tasks, milestones, and a budget of a hundred thousand hours, in
// minutes.
const (
	maxTasks      = 500
	maxMilestones = 50
	maxBudget     = 100_000 * 60
)

// project is a project of the file, checked, as it will be written: the
// row, its customer, nil for an internal one, the product it names by the
// file's id, the quote it started from, its tasks, and its milestones.
type project struct {
	file       *importfile.Project
	customer   *customer
	row        models.Project
	product    string
	quote      *quote
	tasks      []models.ProjectTask
	milestones []*milestone
}

// milestone is one of a fixed price's milestones, as it will be written,
// with the invoice that billed it and the place of the line that did, nil
// and 0 while none has.
type milestone struct {
	file    *importfile.Milestone
	row     models.ProjectMilestone
	invoice *invoice
	line    int
}

// checkProjects works out each project as it will be written, with its
// tasks and milestones, and notes what stops the import: a customer on an
// internal project, or none on another; a currency other than its
// customer's; a rate on a project not billed by the hour, or none on one
// that is; milestones on a project not at a fixed price, or none on one
// that is; parts given the same id twice; a quote that could not have
// started it; days its status disagrees with. Which invoices billed its
// milestones is checked once the invoices are (checkBilled).
//
// Whoever the file names as its lead leads it, whatever has changed for
// them since, as a project keeps its lead when their role does.
func (w *work) checkProjects() {
	started := map[*quote]*importfile.Project{}
	ids := map[string]*importfile.Project{}
	for i := range w.file.Projects {
		f := &w.file.Projects[i]
		bad := func(format string, args ...any) { w.problem("projects", f.At, f.ID, format, args...) }
		by := w.user(f.CreatedBy)
		p := &project{file: f, product: f.Product, row: models.Project{
			Name: oneLine(f.Name), Billing: f.Billing, DueOn: f.DueOn, StartedOn: f.StartedOn, Status: f.Status,
			CreatedByID: by.id, CreatedBy: by.name, CreatedAt: instant(f.CreatedAt, w.now), UpdatedAt: w.now,
		}}
		w.projectFor(p, bad)
		if f.Billing == models.ProjectHourly {
			p.row.Rate = w.hourly(f, p.row.Currency, bad)
		} else if f.Rate != "" {
			bad("rate is for a project billed by the hour alone.")
		}
		if f.Product != "" && f.Billing == models.ProjectInternal {
			bad("product is for a project that bills its customer: an internal one bills nobody.")
		}
		switch b := f.BudgetMinutes; {
		case b < 0:
			bad("budget_minutes is %d: a budget is more than no time at all.", b)
		case b > maxBudget:
			bad("budget_minutes is %d, and a budget is %d hours at most.", b, maxBudget/60)
		case b > 0:
			p.row.BudgetMinutes = &b
		}
		if f.StartedOn > w.today {
			bad("started_on is %s, after the day of the import, %s.", f.StartedOn, w.today)
		}
		switch {
		case f.Status == models.ProjectDone:
			at := instant(f.DoneAt, w.now)
			p.row.DoneAt = &at
		case f.DoneAt != "":
			bad("done_at is for a project that is done alone.")
		}
		if f.Lead != "" {
			if lead := w.user(f.Lead); lead.id != 0 {
				p.row.LeadID = &lead.id
			}
		}
		w.startedFrom(p, started, bad)
		p.tasks = w.tasksOf(f, p.row.CreatedAt, bad)
		p.milestones = w.milestonesOf(f, p.row.Currency, ids, bad)
		w.projectByID[f.ID] = p
		w.projects = append(w.projects, p)
	}
}

// projectFor works out who project p is for, and so its currency: its
// customer's, or the business's for an internal project, which is for
// nobody.
func (w *work) projectFor(p *project, bad func(string, ...any)) {
	f := p.file
	home := w.v.General.Currency
	switch {
	case f.Billing == models.ProjectInternal:
		p.row.Currency = home
		if f.Customer != "" {
			bad("customer is %s, and an internal project is the business's own: it is for nobody.", f.Customer)
		}
		if f.Currency != "" && f.Currency != home {
			bad("currency is %s, and an internal project is in the business's, %s.", f.Currency, home)
		}
	case f.Customer == "":
		p.row.Currency = home
		bad("customer is missing: every project but an internal one is a customer's.")
	default:
		c := w.customerByID[f.Customer]
		p.customer, p.row.Currency = c, c.row.Currency
		switch {
		case f.Currency == "":
			bad("currency is missing: a customer's project is in their currency, %s.", c.row.Currency)
		case f.Currency != c.row.Currency:
			bad("currency is %s, and %s is billed in %s.", f.Currency, c.row.Name, c.row.Currency)
		}
	}
}

// hourly is what an hour costs on the project f, billed by the hour, in
// minor units of currency.
func (w *work) hourly(f *importfile.Project, currency string, bad func(string, ...any)) int64 {
	if f.Rate == "" {
		bad("rate is missing: a project billed by the hour has one.")
		return 0
	}
	n, ok := w.amount(bad, "rate", f.Rate, currency)
	switch {
	case !ok:
	case n <= 0:
		bad("rate is %s: an hour costs more than nothing.", f.Rate)
	case n > products.MaxPrice:
		bad("rate is %s, and an hour costs %s at most.", f.Rate, importfile.MoneyOf(products.MaxPrice, currency))
	}
	return n
}

// startedFrom notes the quote project p started from, which the quote's
// lines may have become the tasks of, and what it disagrees with, as
// BillCycle starts a project from one: billed by the hour, for the quote's
// customer, from a quote waiting for an answer or approved, which starts
// one project at most. started are the quotes that started a project
// before it.
func (w *work) startedFrom(p *project, started map[*quote]*importfile.Project, bad func(string, ...any)) {
	f := p.file
	if f.Quote == "" {
		return
	}
	q := w.quoteByID[f.Quote]
	p.quote = q
	switch {
	case f.Billing != models.ProjectHourly:
		bad("quote is %s: only a project billed by the hour starts from a quote.", q.row.Number)
	case q.customer != p.customer:
		bad("quote is %s, a quote to %s: a project starts from its own customer's quotes.", q.row.Number,
			q.customer.row.Name)
	case q.file.Status != models.QuotePending && q.file.Status != models.QuoteApproved:
		bad("quote is %s, which is %s: a project starts from a quote waiting for an answer, or approved.",
			q.row.Number, q.file.Status)
	}
	if first, ok := started[q]; ok {
		bad("quote is %s, which %s, on line %d, started already: a quote starts one project at most.",
			q.row.Number, first.ID, first.At)
		return
	}
	started[q] = f
}

// tasksOf are the tasks of the project f, in the order the file gives them,
// each added when the project was, at.
func (w *work) tasksOf(f *importfile.Project, at time.Time, bad func(string, ...any)) []models.ProjectTask {
	if len(f.Tasks) > maxTasks {
		bad("it has %d tasks, and a project has %d at most.", len(f.Tasks), maxTasks)
	}
	ids := map[string]int{}
	out := make([]models.ProjectTask, 0, len(f.Tasks))
	for j, t := range f.Tasks {
		field := "tasks[" + strconv.Itoa(j+1) + "]"
		if first, ok := ids[t.ID]; ok {
			bad("%s.id is that of tasks[%d]: each of a project's tasks has its own.", field, first)
		} else {
			ids[t.ID] = j + 1
		}
		task := models.ProjectTask{Name: oneLine(t.Name), Done: t.Done, SortNo: j + 1, CreatedAt: at}
		switch {
		case t.Done:
			doneAt := instant(t.DoneAt, w.now)
			task.DoneAt = &doneAt
		case t.DoneAt != "":
			bad("%s.done_at is for a task that is done alone.", field)
		}
		out = append(out, task)
	}
	return out
}

// milestonesOf are the milestones of the project f, in currency, in the
// order the file gives them: a fixed price's alone, from one to
// maxMilestones. ids are the milestones of the projects before it, by the
// file's ids, which are each milestone's own across the file.
func (w *work) milestonesOf(f *importfile.Project, currency string, ids map[string]*importfile.Project,
	bad func(string, ...any)) []*milestone {
	switch {
	case f.Billing != models.ProjectFixed:
		if len(f.Milestones) > 0 {
			bad("milestones are for a project at a fixed price alone.")
		}
		return nil
	case len(f.Milestones) == 0:
		bad("milestones are missing: a fixed price is paid in them, from 1 to %d.", maxMilestones)
	case len(f.Milestones) > maxMilestones:
		bad("it has %d milestones, and a fixed price is paid in %d at most.", len(f.Milestones), maxMilestones)
	}
	out := make([]*milestone, 0, len(f.Milestones))
	for j := range f.Milestones {
		m := &f.Milestones[j]
		field := "milestones[" + strconv.Itoa(j+1) + "]"
		if first, ok := ids[m.ID]; ok {
			bad("%s.id is that of a milestone of %s, on line %d: each milestone has its own.", field, first.ID,
				first.At)
		} else {
			ids[m.ID] = f
		}
		ms := &milestone{file: m, row: models.ProjectMilestone{
			Name: oneLine(m.Name), DueOn: m.DueOn, WaitsFor: oneLine(m.WaitsFor), SortNo: j + 1,
			CreatedAt: instant(f.CreatedAt, w.now),
		}}
		if n, ok := w.amount(bad, field+".amount", m.Amount, currency); ok {
			ms.row.Amount = n
			switch {
			case n <= 0:
				bad("%s.amount is %s: a milestone is worth more than nothing.", field, m.Amount)
			case n > products.MaxPrice:
				bad("%s.amount is %s, and a milestone is worth %s at most.", field, m.Amount,
					importfile.MoneyOf(products.MaxPrice, currency))
			}
		}
		switch {
		case ms.row.DueOn != "" && ms.row.WaitsFor != "":
			bad("%s gives both due_on and waits_for: a milestone is invoiced on its day, or once what it waits "+
				"for has happened.", field)
		case ms.row.DueOn == "" && ms.row.WaitsFor == "":
			bad("%s gives neither due_on nor waits_for: a milestone is invoiced on its day, or once what it "+
				"waits for has happened.", field)
		}
		switch {
		case m.Invoice != "" && m.InvoiceLine == 0:
			bad("%s.invoice_line is missing: the line of %s that billed it, from 1.", field, m.Invoice)
		case m.Invoice == "" && m.InvoiceLine != 0:
			bad("%s.invoice_line is given without the invoice it is a line of.", field)
		}
		out = append(out, ms)
	}
	return out
}

// checkInvoiceProject notes the project the invoice inv names as the one
// whose work it bills, and what that disagrees with: a project of the
// invoice's own customer, as an internal project bills nobody.
func (w *work) checkInvoiceProject(inv *invoice, bad func(string, ...any)) {
	f := inv.file
	if f.Project == "" {
		return
	}
	p := w.projectByID[f.Project]
	inv.project = p
	switch {
	case p.file.Billing == models.ProjectInternal:
		bad("project is %s, an internal one, which bills nobody.", f.Project)
	case p.customer != inv.customer:
		bad("project is %s, which is for another customer: an invoice bills its own customer's work.", f.Project)
	}
}

// checkBilled notes, once the invoices are checked, what the invoice each
// milestone names as the one that billed it disagrees with: an invoice that
// names the milestone's project, not void, whose line given is an item that
// bills that milestone alone. Then it counts the milestones whose day the
// projects' run has passed with no invoice billing them, which it drafts
// none of: the system they came from had their day to bill them.
func (w *work) checkBilled() {
	billed := map[*invoice]map[int]string{}
	passed := 0
	through := ranThrough(w.now.In(zoneOf(w.v)))
	for _, p := range w.projects {
		f := p.file
		bad := func(format string, args ...any) { w.problem("projects", f.At, f.ID, format, args...) }
		for j, m := range p.milestones {
			field := "milestones[" + strconv.Itoa(j+1) + "]"
			if m.file.Invoice == "" {
				if m.row.DueOn != "" && m.row.DueOn <= through {
					passed++
				}
				continue
			}
			inv := w.invoiceByID[m.file.Invoice]
			n := m.file.InvoiceLine
			switch {
			case n == 0:
				continue
			case inv.project != p:
				bad("%s.invoice is %s, which does not name the project: an invoice billing a milestone names "+
					"its project.", field, inv.name())
				continue
			case inv.file.Status == models.InvoiceVoid:
				bad("%s.invoice is %s, which is void: a void invoice bills nothing.", field, inv.name())
				continue
			case n < 1 || n > len(inv.lines):
				bad("%s.invoice_line is %d, and %s has %d lines.", field, n, inv.name(), len(inv.lines))
				continue
			case inv.lines[n-1].Kind != models.LineItem:
				bad("%s.invoice_line is %d of %s, a discount: an item bills a milestone.", field, n, inv.name())
				continue
			}
			if billed[inv] == nil {
				billed[inv] = map[int]string{}
			}
			if first, ok := billed[inv][n]; ok {
				bad("%s.invoice_line is %d of %s, which bills %s already: a line bills one milestone.", field, n,
					inv.name(), first)
				continue
			}
			billed[inv][n] = m.file.ID
			m.invoice, m.line = inv, n
		}
	}
	if passed > 0 {
		w.warn(WarnMilestonesPassed).Count = passed
	}
}

// ranThrough is the last day whose milestones the projects' run has drafted
// by t, where the business is: t's own from the run hour, and the day
// before until then.
func ranThrough(t time.Time) string {
	if t.Hour() < projects.RunHour {
		t = t.AddDate(0, 0, -1)
	}
	return t.Format(time.DateOnly)
}

// writeProjects writes the projects through tx: each one at a time, so that
// it is certain of its ID on every engine, then their tasks and milestones
// together, read back by their projects and places, as the time names
// them. The line of each invoice that billed a milestone carries the
// milestone's reference, as a line drafting it does, once the milestone's
// ID is known.
func (w *work) writeProjects(ctx context.Context, tx *gorm.DB) error {
	var tasks []models.ProjectTask
	var milestones []models.ProjectMilestone
	for _, p := range w.projects {
		if p.customer != nil {
			p.row.CustomerID = &p.customer.row.ID
		}
		if p.product != "" {
			id := w.ids["products"][p.product]
			p.row.ProductID = &id
		}
		if p.quote != nil {
			p.row.QuoteID = &p.quote.row.ID
		}
		if err := tx.WithContext(ctx).Create(&p.row).Error; err != nil {
			return fmt.Errorf("write project %s: %w", p.file.ID, err)
		}
		w.setID("projects", p.file.ID, p.row.ID)
		w.noteRow("projects", p.row.ID, p.file.ID)
		for i := range p.tasks {
			p.tasks[i].ProjectID = p.row.ID
			tasks = append(tasks, p.tasks[i])
		}
		for _, m := range p.milestones {
			m.row.ProjectID = p.row.ID
			milestones = append(milestones, m.row)
		}
	}
	if err := writeChildren(ctx, tx, "the projects' tasks", tasks); err != nil {
		return err
	}
	if err := writeChildren(ctx, tx, "the projects' milestones", milestones); err != nil {
		return err
	}
	tasksPlaced, err := w.readPlaced(ctx, tx, "project_tasks")
	if err != nil {
		return err
	}
	placed, err := w.readPlaced(ctx, tx, "project_milestones")
	if err != nil {
		return err
	}
	for _, p := range w.projects {
		for i := range p.tasks {
			p.tasks[i].ID = tasksPlaced[projectPart{p.row.ID, p.tasks[i].SortNo}]
		}
		for _, m := range p.milestones {
			m.row.ID = placed[projectPart{p.row.ID, m.row.SortNo}]
			if m.invoice != nil {
				m.invoice.lines[m.line-1].TimeRef = m.row.Ref()
			}
		}
	}
	return nil
}

// projectPart is where a part of a project is: its project's ID and its place
// there, by which the file's parts are told apart once written.
type projectPart struct {
	project uint64
	sortNo  int
}

// readPlaced notes the rows of table, the parts of the projects written,
// as readBack does, and gives each one's ID by its place.
func (w *work) readPlaced(ctx context.Context, tx *gorm.DB, table string) (map[projectPart]uint64, error) {
	out := map[projectPart]uint64{}
	for part := range slices.Chunk(w.idsOf("projects"), chunk) {
		var rows []struct {
			ID, ProjectID uint64
			SortNo        int
		}
		if err := tx.WithContext(ctx).Table(table).Select("id", "project_id", "sort_no").
			Where("project_id IN ?", part).Order("id").Find(&rows).Error; err != nil {
			return nil, fmt.Errorf("read back %s: %w", table, err)
		}
		for _, r := range rows {
			w.noteRow(table, r.ID, "")
			out[projectPart{r.ProjectID, r.SortNo}] = r.ID
		}
	}
	return out, nil
}

// billMilestones names on each milestone an invoice billed that invoice,
// once the invoices are written, as drafting it does.
func (w *work) billMilestones(ctx context.Context, tx *gorm.DB) error {
	for _, p := range w.projects {
		for _, m := range p.milestones {
			if m.invoice == nil {
				continue
			}
			m.row.InvoiceID = &m.invoice.row.ID
			if err := tx.WithContext(ctx).Model(&models.ProjectMilestone{}).Where("id = ?", m.row.ID).
				Update("invoice_id", m.invoice.row.ID).Error; err != nil {
				return fmt.Errorf("name the invoice that billed milestone %s: %w", m.file.ID, err)
			}
		}
	}
	return nil
}
