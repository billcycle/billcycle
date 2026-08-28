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
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
)

// entry is an entry of time in the file, checked, as it will be written:
// the row, the project it was worked on, nil for none, the place of its
// task there, 0 for none, its milestone, and the invoice that billed it
// with the place of the line that did, nil and 0 while none has.
type entry struct {
	file      *importfile.TimeEntry
	row       models.TimeEntry
	project   *project
	task      int
	milestone *milestone
	invoice   *invoice
	line      int
}

// lineOf is a line of an invoice, by its place there, from 1.
type lineOf struct {
	invoice *invoice
	place   int
}

// checkTime works out each entry of time as it will be written, once the
// projects and the invoices are checked, and notes what stops the import:
// a length of no time or of more than a day, a day after the import's, a
// task or a milestone not its project's, billable time on a project that
// bills none or the other way round, and an invoice that could not have
// billed it (timeBilled).
//
// A project whose time comes to 80% of its budget or more is taken as one
// whose lead was told so at the import: they are emailed once it gets
// there, and the import sets nothing off, so the time logged next does not
// tell them of what was reached before.
func (w *work) checkTime() {
	logged, refs := map[*project]int{}, map[lineOf]string{}
	for i := range w.file.TimeEntries {
		f := &w.file.TimeEntries[i]
		bad := func(format string, args ...any) { w.problem("time_entries", f.At, f.ID, format, args...) }
		staff := w.user(f.Staff)
		by := staff
		if f.CreatedBy != "" {
			by = w.user(f.CreatedBy)
		}
		e := &entry{file: f, row: models.TimeEntry{
			StaffID: staff.id, WorkedOn: f.WorkedOn, Minutes: f.Minutes, Note: strings.TrimSpace(f.Note),
			Billable: f.Billable, CreatedByID: by.id, CreatedAt: instant(f.CreatedAt, w.now), UpdatedAt: w.now,
		}}
		switch {
		case f.Minutes < 1:
			bad("minutes is %d: time is a minute at least.", f.Minutes)
		case f.Minutes > models.MaxEntryMinutes:
			bad("minutes is %d, and a day holds %d at most.", f.Minutes, models.MaxEntryMinutes)
		}
		if f.WorkedOn > w.today {
			bad("worked_on is %s, after the day of the import, %s: time is logged once it is worked.", f.WorkedOn,
				w.today)
		}
		w.timeOn(e, bad)
		w.timeBilled(e, refs, bad)
		if e.project != nil {
			logged[e.project] += f.Minutes
		}
		w.entries = append(w.entries, e)
	}
	for p, minutes := range logged {
		if b := p.row.BudgetMinutes; b != nil && minutes*100 >= *b*80 {
			told := w.now
			p.row.BudgetToldAt = &told
		}
	}
}

// timeOn notes the project entry e was worked on, with its task and its
// milestone, which must be the project's own, and what its billable
// disagrees with: time by the hour is billable as the file says, a fixed
// price's always is, in its price, and time internal or on no project
// never is, as logging it makes it.
func (w *work) timeOn(e *entry, bad func(string, ...any)) {
	f := e.file
	if f.Project == "" {
		if f.Task != "" {
			bad("task is %s, and time on no project has no task.", f.Task)
		}
		if f.Milestone != "" {
			bad("milestone is %s, and time on no project has no milestone.", f.Milestone)
		}
		if f.Billable {
			bad("billable is true, and time on no project never is.")
		}
		return
	}
	p := w.projectByID[f.Project]
	e.project = p
	if f.Task != "" {
		e.task = slices.IndexFunc(p.file.Tasks, func(t importfile.Task) bool { return t.ID == f.Task }) + 1
		if e.task == 0 {
			bad("task is %s, which is not one of %s's tasks.", f.Task, p.file.ID)
		}
	}
	if f.Milestone != "" {
		i := slices.IndexFunc(p.milestones, func(m *milestone) bool { return m.file.ID == f.Milestone })
		switch {
		case p.file.Billing != models.ProjectFixed:
			bad("milestone is %s, and only a fixed price's time is logged against a milestone.", f.Milestone)
		case i < 0:
			bad("milestone is %s, which is not one of %s's milestones.", f.Milestone, p.file.ID)
		default:
			e.milestone = p.milestones[i]
		}
	}
	switch {
	case p.file.Billing == models.ProjectInternal && f.Billable:
		bad("billable is true, and time on an internal project never is.")
	case p.file.Billing == models.ProjectFixed && !f.Billable:
		bad("billable is false, and a fixed price's time always is, in its price.")
	}
}

// timeBilled notes the line of the invoice that billed entry e, and what
// that disagrees with, as BillCycle invoices time: billable time by the
// hour, on an invoice naming its project, not void, on an item. The
// entries one line billed share its reference, made afresh for each line
// as invoicing time makes one, which refs keeps by the line. An invoice
// bills one project's work, so a line billing time bills no milestone,
// which only a fixed price has.
func (w *work) timeBilled(e *entry, refs map[lineOf]string, bad func(string, ...any)) {
	f := e.file
	switch {
	case f.Invoice == "" && f.InvoiceLine == 0:
		return
	case f.Invoice == "":
		bad("invoice_line is given without the invoice it is a line of.")
		return
	case f.InvoiceLine == 0:
		bad("invoice_line is missing: the line of %s that billed it, from 1.", f.Invoice)
		return
	}
	inv, n := w.invoiceByID[f.Invoice], f.InvoiceLine
	switch {
	case e.project == nil || e.project.file.Billing != models.ProjectHourly:
		bad("invoice is %s, and only time on a project billed by the hour is invoiced as time.", inv.name())
	case !f.Billable:
		bad("invoice is %s, and time that is not billable is never invoiced.", inv.name())
	case inv.project != e.project:
		bad("invoice is %s, which does not name the project: an invoice billing time names its project.",
			inv.name())
	case inv.file.Status == models.InvoiceVoid:
		bad("invoice is %s, which is void: a void invoice bills nothing.", inv.name())
	case n < 1 || n > len(inv.lines):
		bad("invoice_line is %d, and %s has %d lines.", n, inv.name(), len(inv.lines))
	case inv.lines[n-1].Kind != models.LineItem:
		bad("invoice_line is %d of %s, a discount: an item bills time.", n, inv.name())
	default:
		ref, ok := refs[lineOf{inv, n}]
		if !ok {
			ref = newRef()
			refs[lineOf{inv, n}] = ref
			inv.lines[n-1].TimeRef = ref
		}
		e.invoice, e.line, e.row.TimeRef = inv, n, ref
	}
}

// newRef is a new reference for a line of time and its entries, as
// invoicing time makes one: 128 random bits in hexadecimal, which fill a
// line's 32 characters.
//
// Read never fails: without randomness it ends the program instead.
func newRef() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// writeTime writes the time through tx, once the projects and the invoices
// are written, each entry at a time, so that it is certain of its ID on
// every engine: on its project, task and milestone, and on the invoice
// that billed it.
func (w *work) writeTime(ctx context.Context, tx *gorm.DB) error {
	for _, e := range w.entries {
		if p := e.project; p != nil {
			e.row.ProjectID = &p.row.ID
			if e.task > 0 {
				e.row.TaskID = &p.tasks[e.task-1].ID
			}
		}
		if e.milestone != nil {
			e.row.MilestoneID = &e.milestone.row.ID
		}
		if e.invoice != nil {
			e.row.InvoiceID = &e.invoice.row.ID
		}
		if err := tx.WithContext(ctx).Create(&e.row).Error; err != nil {
			return fmt.Errorf("write time entry %s: %w", e.file.ID, err)
		}
		w.setID("time_entries", e.file.ID, e.row.ID)
		w.noteRow("time_entries", e.row.ID, e.file.ID)
	}
	return nil
}
