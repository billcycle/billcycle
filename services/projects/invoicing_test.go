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

package projects_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/projects"
	"github.com/billcycle/billcycle/testsupport"
)

// move is Kestrel Law's office move, by the hour at $125.00, with its time
// as the time service would have kept it: Sam's survey on its first task,
// three hours on November 23, then two on the 24th; Priya's phones, four and
// a quarter on the 25th, on no task with a note; an hour switched off; and
// Priya's call on another project.
type move struct {
	project *models.Project
	survey  models.ProjectTask
	entries []models.TimeEntry
	off     models.TimeEntry
	other   models.TimeEntry
}

func (w *world) move(t *testing.T) *move {
	t.Helper()
	c := w.customer(t, "Kestrel Law")
	m := &move{project: w.add(t, w.hourly(c))}
	m.survey = models.ProjectTask{ProjectID: m.project.ID, Name: "Survey new office", SortNo: 1, CreatedAt: now}
	phones := models.ProjectTask{ProjectID: m.project.ID, Name: "Move day: network and phones", SortNo: 2, CreatedAt: now}
	for _, task := range []*models.ProjectTask{&m.survey, &phones} {
		if err := w.db.Create(task).Error; err != nil {
			t.Fatal(err)
		}
	}
	other := w.add(t, w.hourly(w.customer(t, "Harbor Dental")))
	keep := func(who string, project uint64, task *uint64, on string, minutes int, note string, billable bool,
	) models.TimeEntry {
		e := models.TimeEntry{
			StaffID: w.team[who].ID, ProjectID: &project, TaskID: task, WorkedOn: on, Minutes: minutes, Note: note,
			Billable: billable, CreatedByID: w.team[who].ID, CreatedAt: now, UpdatedAt: now,
		}
		if err := w.db.Create(&e).Error; err != nil {
			t.Fatal(err)
		}
		return e
	}
	m.entries = []models.TimeEntry{
		keep("sam", m.project.ID, &m.survey.ID, "2026-11-23", 180, "Walked the new office", true),
		keep("sam", m.project.ID, &m.survey.ID, "2026-11-24", 120, "", true),
		keep("priya", m.project.ID, nil, "2026-11-25", 255, "Phone number port and internet install dates", true),
	}
	m.off = keep("priya", m.project.ID, nil, "2026-11-26", 60, "Lunch with the movers", false)
	m.other = keep("priya", other.ID, nil, "2026-11-26", 90, "", true)
	return m
}

// ids are the entries' IDs.
func ids(entries ...models.TimeEntry) []uint64 {
	var out []uint64
	for _, e := range entries {
		out = append(out, e.ID)
	}
	return out
}

// draft is the draft invoice with the ID, with its lines, in order.
func (w *world) draft(t *testing.T, id uint64) (models.Invoice, []models.InvoiceLine) {
	t.Helper()
	var inv models.Invoice
	var lines []models.InvoiceLine
	if err := w.db.Take(&inv, id).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Where("invoice_id = ?", id).Order("line_no").Find(&lines).Error; err != nil {
		t.Fatal(err)
	}
	return inv, lines
}

// standing is where each of the entries stands now: on the invoice it is
// on, under which of lines, or free.
func (w *world) standing(t *testing.T, lines []models.InvoiceLine, entries ...models.TimeEntry) []string {
	t.Helper()
	var out []string
	for _, e := range entries {
		var now models.TimeEntry
		if err := w.db.Take(&now, e.ID).Error; err != nil {
			t.Fatal(err)
		}
		if now.InvoiceID == nil {
			out = append(out, "free")
			continue
		}
		line := slices.IndexFunc(lines, func(l models.InvoiceLine) bool { return l.TimeRef == now.TimeRef })
		out = append(out, fmt.Sprintf("invoice %d line %d", *now.InvoiceID, line+1))
	}
	return out
}

// overdueInvoice keeps an invoice to c sent and due on the day given, with
// part of it paid, as the invoices service would have.
func (w *world) overdueInvoice(t *testing.T, c uint64, number, due string, total, paid int64) {
	t.Helper()
	inv := models.Invoice{
		CustomerID: c, Status: models.InvoiceDue, Number: &number, Title: "Network care", IssuedOn: "2026-10-15",
		TermsDays: 30, DueOn: due, Currency: "USD", SendTo: []string{}, Subtotal: total, Total: total,
		AmountPaid: paid, CreatedBy: "Sam Ortiz", CreatedAt: now, UpdatedAt: now,
	}
	if err := w.db.Create(&inv).Error; err != nil {
		t.Fatal(err)
	}
}

// The time not invoiced yet on a project by the hour is its billable time on
// no invoice, the latest first, each with whose it is, its task and what it
// comes to; a line of all of it is called by the project, or by the product
// its rate came from; and what its customer owes past due is said with it.
func TestUnbilled(t *testing.T) {
	w := newWorld(t)
	m := w.move(t)
	u, err := w.svc.Unbilled(t.Context(), m.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range u.Entries {
		task := ""
		if e.Task != nil {
			task = e.Task.Name
		}
		got = append(got, fmt.Sprintf("%s %s %d %s %d", e.WorkedOn, e.Staff.Name, e.Minutes, task, e.Amount))
	}
	if want := []string{
		"2026-11-25 Priya Nair 255  53125", "2026-11-24 Sam Ortiz 120 Survey new office 25000",
		"2026-11-23 Sam Ortiz 180 Survey new office 37500",
	}; !slices.Equal(got, want) {
		t.Errorf("unbilled %q, want %q", got, want)
	}
	if u.Line != "Office move, network and phones" || u.Customer.Name != "Kestrel Law" || u.Overdue != nil {
		t.Errorf("a line of all of it is %q, for %s, with %+v overdue", u.Line, u.Customer.Name, u.Overdue)
	}

	product := w.product(t, "IT support", models.ProductTime, 12500)
	if err := w.db.Model(m.project).Update("product_id", product.ID).Error; err != nil {
		t.Fatal(err)
	}
	w.overdueInvoice(t, *m.project.CustomerID, "INV-2026-0358", "2026-11-14", 147500, 50000)
	w.overdueInvoice(t, *m.project.CustomerID, "INV-2026-0371", "2026-11-30", 30000, 0)
	w.overdueInvoice(t, *m.project.CustomerID, "INV-2026-0390", "2026-12-06", 99900, 0)
	if u, err = w.svc.Unbilled(t.Context(), m.project.ID); err != nil {
		t.Fatal(err)
	}
	if u.Line != "IT support" || u.Overdue == nil ||
		*u.Overdue != (projects.Overdue{Amount: 127500, Count: 2, Number: "INV-2026-0358", Days: 22}) {
		t.Errorf("a line of all of it is %q, with %+v overdue", u.Line, u.Overdue)
	}
}

// Only a project by the hour has time to invoice.
func TestUnbilledRefuses(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Copperline Logistics")
	fixed := w.add(t, w.fixed(c))
	internal := w.add(t, w.internal())
	tests := []struct {
		name    string
		id      uint64
		code    apierr.Code
		message string
	}{
		{"a fixed price", fixed.ID, apierr.CodeValidation,
			"Fleet dashboard, version 2 is a fixed price: it is invoiced by its milestones, not by its time."},
		{"an internal project", internal.ID, apierr.CodeValidation,
			"Moving billing to BillCycle is internal: its time is never invoiced."},
		{"no project", 999, apierr.CodeNotFound, "There is no project 999."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := w.svc.Unbilled(t.Context(), tt.id)
			refused(t, err, tt.code, "", tt.message)
		})
	}
}

// The time chosen goes onto a new draft to the project's customer, titled by
// the project, at its rate, and is marked as on it: in one line for all of
// it, called by the project and dated by its first and last days; one for
// each task, in the tasks' order and the time on none last; or one for each
// entry, by its task or else its note, dated and named by whose it is. Each
// line carries its own reference, which its entries share.
func TestInvoiceTime(t *testing.T) {
	tests := []struct {
		name  string
		lines string
		want  []string
		where []string
	}{
		{"one line for all of it", projects.LinesAll, []string{
			"Office move, network and phones|Office move, network and phones, Nov 23–Nov 25 (time from the project)|9250",
		}, []string{"line 1", "line 1", "line 1"}},
		{"one for each task", projects.LinesTask, []string{
			"Survey new office|Office move, network and phones (time from the project)|5000",
			"Office move, network and phones|Office move, network and phones (time from the project)|4250",
		}, []string{"line 1", "line 1", "line 2"}},
		{"one for each entry", projects.LinesEntry, []string{
			"Survey new office|Nov 23 · Sam Ortiz|3000",
			"Survey new office|Nov 24 · Sam Ortiz|2000",
			"Phone number port and internet install dates|Nov 25 · Priya Nair|4250",
		}, []string{"line 1", "line 2", "line 3"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			m := w.move(t)
			inv, err := w.svc.InvoiceTime(t.Context(), w.as("sam"), m.project.ID, projects.TimeInput{
				Entries: ids(m.entries...), Lines: tt.lines,
			})
			if err != nil {
				t.Fatal(err)
			}
			got, lines := w.draft(t, inv.ID)
			if got.Status != models.InvoiceDraft || got.ProjectID == nil || *got.ProjectID != m.project.ID ||
				got.Title != "Office move, network and phones" || got.CustomerID != *m.project.CustomerID ||
				got.CreatedBy != "Sam Ortiz" || got.Total != 115625 {
				t.Errorf("drafted %+v", got)
			}
			var said []string
			refs := map[string]bool{}
			for _, l := range lines {
				said = append(said, fmt.Sprintf("%s|%s|%d", l.Description, l.Details, l.Quantity))
				if l.UnitPrice != 12500 || l.Taxable || l.ProductID != nil || len(l.TimeRef) != 32 || refs[l.TimeRef] {
					t.Errorf("line %+v", l)
				}
				refs[l.TimeRef] = true
			}
			if !slices.Equal(said, tt.want) {
				t.Errorf("lines\n%q\nwant\n%q", said, tt.want)
			}
			var where []string
			for _, s := range w.standing(t, lines, m.entries...) {
				where = append(where, strings.TrimPrefix(s, fmt.Sprintf("invoice %d ", inv.ID)))
			}
			if !slices.Equal(where, tt.where) {
				t.Errorf("the time stands %q, want %q", where, tt.where)
			}
			if got := w.standing(t, lines, m.off, m.other); !slices.Equal(got, []string{"free", "free"}) {
				t.Errorf("time not chosen stands %q", got)
			}
			e := w.entries(t)
			last := e[len(e)-1]
			if last.Action != invoices.ActionDraftMade || !strings.Contains(last.Details, `"minutes":555`) ||
				!strings.Contains(last.Details, `"project":"Office move, network and phones"`) {
				t.Errorf("recorded %s %s", last.Action, last.Details)
			}
		})
	}
}

// A line of time from a project whose rate came from a product is called by
// the product, and taxed as it is; time chosen twice is billed once; and the
// time of one day is dated by that day alone.
func TestInvoiceTimeFromAProduct(t *testing.T) {
	w := newWorld(t)
	m := w.move(t)
	product := w.product(t, "IT support", models.ProductTime, 12500)
	if err := w.db.Model(&models.Product{}).Where("id = ?", product.ID).Update("taxable", true).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(m.project).Update("product_id", product.ID).Error; err != nil {
		t.Fatal(err)
	}
	inv, err := w.svc.InvoiceTime(t.Context(), w.as("sam"), m.project.ID, projects.TimeInput{
		Entries: ids(m.entries[2], m.entries[2]),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, lines := w.draft(t, inv.ID)
	if len(lines) != 1 || lines[0].Description != "IT support" || !lines[0].Taxable || lines[0].ProductID == nil ||
		*lines[0].ProductID != product.ID || lines[0].Quantity != 4250 ||
		lines[0].Details != "Office move, network and phones, Nov 25 (time from the project)" {
		t.Errorf("lines %+v", lines)
	}
}

// Only time chosen on a project by the hour, billable and on no invoice yet,
// is invoiced, for a customer on the lists, in one of the ways lines read.
func TestInvoiceTimeRefuses(t *testing.T) {
	all := func(m *move) projects.TimeInput { return projects.TimeInput{Entries: ids(m.entries...)} }
	tests := []struct {
		name    string
		project func(t *testing.T, w *world, m *move) uint64
		in      func(m *move) projects.TimeInput
		code    apierr.Code
		field   string
	}{
		{"no time chosen", nil, func(*move) projects.TimeInput { return projects.TimeInput{} },
			apierr.CodeValidation, "entries"},
		{"lines that read no way there is", nil, func(m *move) projects.TimeInput {
			return projects.TimeInput{Entries: ids(m.entries...), Lines: "week"}
		}, apierr.CodeValidation, "lines"},
		{"time switched off", nil, func(m *move) projects.TimeInput {
			return projects.TimeInput{Entries: ids(m.entries[0], m.off)}
		}, apierr.CodeConflict, ""},
		{"another project's time", nil, func(m *move) projects.TimeInput {
			return projects.TimeInput{Entries: ids(m.other)}
		}, apierr.CodeConflict, ""},
		{"time invoiced already", func(t *testing.T, w *world, m *move) uint64 {
			if _, err := w.svc.InvoiceTime(t.Context(), w.as("sam"), m.project.ID, projects.TimeInput{
				Entries: ids(m.entries[0]),
			}); err != nil {
				t.Fatal(err)
			}
			return m.project.ID
		}, all, apierr.CodeConflict, ""},
		{"a fixed price", func(t *testing.T, w *world, _ *move) uint64 {
			return w.add(t, w.fixed(w.customer(t, "Copperline Logistics"))).ID
		}, all, apierr.CodeValidation, "project"},
		{"a customer archived", func(t *testing.T, w *world, m *move) uint64 {
			if err := w.db.Model(&models.Customer{}).Where("id = ?", *m.project.CustomerID).
				Update("archived_at", now).Error; err != nil {
				t.Fatal(err)
			}
			return m.project.ID
		}, all, apierr.CodeValidation, "project"},
		{"no project", func(*testing.T, *world, *move) uint64 { return 999 }, all, apierr.CodeNotFound, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			m := w.move(t)
			id := m.project.ID
			if tt.project != nil {
				id = tt.project(t, w, m)
			}
			before := w.snapshot(t)
			_, err := w.svc.InvoiceTime(t.Context(), w.as("sam"), id, tt.in(m))
			refused(t, err, tt.code, tt.field, "")
			if w.snapshot(t) != before {
				t.Error("the refusal changed something")
			}
		})
	}
}

// The editor's Time from a project puts the time chosen under a draft's own
// lines, kept with the project from then on.
func TestAddTime(t *testing.T) {
	w := newWorld(t)
	m := w.move(t)
	c := *m.project.CustomerID
	var kestrel models.Customer
	if err := w.db.Take(&kestrel, c).Error; err != nil {
		t.Fatal(err)
	}
	d, err := w.invoices.Create(t.Context(), w.as("sam"), invoices.Input{
		Customer: kestrel.Slug, IssuedOn: "2026-12-06", TermsDays: 30,
		Lines: []invoices.LineInput{{Description: "Cabling", Quantity: 1000, UnitPrice: 30000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// What the draft cannot take is refused, the time left free.
	before := w.snapshot(t)
	err = w.svc.AddTime(t.Context(), w.as("sam"), d.Invoice.ID+1, projects.TimeInput{
		Project: m.project.ID, Entries: ids(m.entries...),
	})
	refused(t, err, apierr.CodeNotFound, "", "")
	err = w.svc.AddTime(t.Context(), w.as("sam"), d.Invoice.ID, projects.TimeInput{
		Project: m.project.ID, Entries: ids(m.off),
	})
	refused(t, err, apierr.CodeConflict, "", "")
	if w.snapshot(t) != before {
		t.Error("the refusals changed something")
	}

	if err := w.svc.AddTime(t.Context(), w.as("sam"), d.Invoice.ID, projects.TimeInput{
		Project: m.project.ID, Entries: ids(m.entries...), Lines: projects.LinesTask,
	}); err != nil {
		t.Fatal(err)
	}
	inv, lines := w.draft(t, d.Invoice.ID)
	if inv.ProjectID == nil || *inv.ProjectID != m.project.ID || len(lines) != 3 || lines[0].Description != "Cabling" ||
		lines[1].Description != "Survey new office" || inv.Total != 30000+115625 {
		t.Errorf("the draft is %+v with %+v", inv, lines)
	}
	if got := w.standing(t, lines, m.entries...); !slices.Equal(got, []string{
		fmt.Sprintf("invoice %d line 2", inv.ID), fmt.Sprintf("invoice %d line 2", inv.ID),
		fmt.Sprintf("invoice %d line 3", inv.ID),
	}) {
		t.Errorf("the time stands %q", got)
	}
}

// A note longer than a line's description is cut where a character starts.
func TestALongNoteIsCut(t *testing.T) {
	w := newWorld(t)
	m := w.move(t)
	note := strings.Repeat("a", 254) + "é" + strings.Repeat("b", 200)
	if err := w.db.Model(&m.entries[2]).Update("note", note).Error; err != nil {
		t.Fatal(err)
	}
	inv, err := w.svc.InvoiceTime(t.Context(), w.as("sam"), m.project.ID, projects.TimeInput{
		Entries: ids(m.entries[2]), Lines: projects.LinesEntry,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, lines := w.draft(t, inv.ID); lines[0].Description != strings.Repeat("a", 254) {
		t.Errorf("the line reads %q", lines[0].Description)
	}
}

// Each statement invoicing time sends, failed in turn, is an error that says
// what was being done, and leaves the projects, the invoices and the time as
// they were.
func TestEveryInvoicingStatementThatFailsChangesNothing(t *testing.T) {
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	invoice := func(t *testing.T, w *world, m *move) error {
		_, err := w.svc.InvoiceTime(t.Context(), w.as("sam"), m.project.ID, projects.TimeInput{Entries: ids(m.entries...)})
		return err
	}
	unbilled := func(t *testing.T, w *world, m *move) error {
		_, err := w.svc.Unbilled(t.Context(), m.project.ID)
		return err
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    func(t *testing.T, w *world, m *move) error
		says  string
	}{
		{"invoice: the customer", q("customers", 0), invoice, "read the project's customer"},
		{"invoice: the time", q("time_entries", 0), invoice, "read the project's time"},
		{"invoice: the product", q("products", 0), invoice, "read the project's product"},
		{"invoice: the tasks", q("project_tasks", 0), invoice, "read the project's tasks"},
		{"invoice: whose it is", q("staff", 0), invoice, "read whose the time is"},
		{"invoice: the draft", testsupport.Fault{Op: testsupport.Create, Table: "invoices"}, invoice,
			"draft the project's invoice"},
		{"invoice: marking the time", testsupport.Fault{Op: testsupport.Update, Table: "time_entries"}, invoice,
			"mark the time invoiced"},
		{"unbilled: the customer", q("customers", 0), unbilled, "read the project's customer"},
		{"unbilled: the time", q("time_entries", 0), unbilled, "read the project's time"},
		{"unbilled: what is overdue", q("invoices", 0), unbilled, "read what the customer owes past due"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			m := w.move(t)
			product := w.product(t, "IT support", models.ProductTime, 12500)
			if err := w.db.Model(m.project).Update("product_id", product.ID).Error; err != nil {
				t.Fatal(err)
			}
			before := w.snapshot(t)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(t, w, m)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
			})
			if w.snapshot(t) != before {
				t.Error("the failure changed what was there")
			}
		})
	}
}

// A project by the hour with time on an invoice stays with its customer,
// billed by the hour, until the time is free again.
func TestAnInvoicedProjectStaysBilledAsItWas(t *testing.T) {
	w := newWorld(t)
	m := w.move(t)
	inv, err := w.svc.InvoiceTime(t.Context(), w.as("sam"), m.project.ID, projects.TimeInput{Entries: ids(m.entries...)})
	if err != nil {
		t.Fatal(err)
	}
	kestrel := &models.Customer{Slug: "kestrel-law"}
	tests := []struct {
		name    string
		in      projects.Input
		field   string
		message string
	}{
		{"made internal, for nobody", w.internal(), "customer",
			"Office move, network and phones is invoiced to its customer already, so it stays theirs."},
		{"a fixed price", w.fixed(kestrel), "billing",
			"Office move, network and phones is invoiced already, so it stays billed as it was."},
		{"another customer's", w.hourly(&models.Customer{Slug: "harbor-dental"}), "customer",
			"Office move, network and phones is invoiced to its customer already, so it stays theirs."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := w.snapshot(t)
			_, err := w.svc.Change(t.Context(), w.as("alex"), m.project.ID, tt.in)
			refused(t, err, apierr.CodeValidation, tt.field, tt.message)
			if w.snapshot(t) != before {
				t.Error("the refusal changed something")
			}
		})
	}
	if err := w.invoices.Delete(t.Context(), w.as("sam"), inv.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Change(t.Context(), w.as("alex"), m.project.ID, w.internal()); err != nil {
		t.Fatalf("once the draft is deleted: %v", err)
	}
}
