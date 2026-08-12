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
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/projects"
	"github.com/billcycle/billcycle/testsupport"
)

// listed is the project with the ID as the list shows it.
func (w *world) listed(t *testing.T, id uint64) projects.Listed {
	t.Helper()
	list, _, err := w.svc.List(t.Context(), projects.ListOptions{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range list {
		if l.Project.ID == id {
			return l
		}
	}
	t.Fatalf("project %d is not listed", id)
	return projects.Listed{}
}

// A project by the hour's billable time is to invoice until it is on a sent
// invoice: on a draft it still is, and says so, at its rate; once sent it
// is invoiced. Time switched off is never to invoice. The list, a
// customer's tab and the figures say the same, the figures in each
// currency, the business's first.
func TestWhereTheTimeStands(t *testing.T) {
	w := newWorld(t)
	m := w.move(t)
	stands := func(want projects.Listed) {
		t.Helper()
		got := w.listed(t, m.project.ID)
		if got.Unbilled != want.Unbilled || got.Drafted != want.Drafted || got.Invoiced != want.Invoiced ||
			got.ToInvoice != want.ToInvoice {
			t.Errorf("listed %+v, want %+v", got, want)
		}
		theirs, err := w.svc.ForCustomer(t.Context(), "kestrel-law")
		if err != nil {
			t.Fatal(err)
		}
		if len(theirs) != 1 || theirs[0].Unbilled != want.Unbilled || theirs[0].Invoiced != want.Invoiced {
			t.Errorf("their tab %+v", theirs)
		}
	}
	stands(projects.Listed{Unbilled: 555, ToInvoice: 115625})
	inv, err := w.svc.InvoiceTime(t.Context(), w.as("sam"), m.project.ID, projects.TimeInput{
		Entries: ids(m.entries[0]),
	})
	if err != nil {
		t.Fatal(err)
	}
	stands(projects.Listed{Unbilled: 555, Drafted: 180, ToInvoice: 115625})
	page := func(want projects.TimeStanding) {
		t.Helper()
		var entries []models.TimeEntry
		if err := w.db.Where("project_id = ?", m.project.ID).Find(&entries).Error; err != nil {
			t.Fatal(err)
		}
		if got := w.get(t, m.project.ID).TimeStanding(entries); got != want {
			t.Errorf("the page's time %+v, want %+v", got, want)
		}
	}
	page(projects.TimeStanding{FreeMinutes: 375, FreeAmount: 78125, DraftedMinutes: 180, DraftedAmount: 37500})
	figures, err := w.svc.Figures(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got := figures.Time; got.Minutes != 645 || len(got.Amounts) != 1 || got.Amounts[0].Amount != 115625+18750 ||
		got.Drafted[0].Amount != 37500 {
		t.Errorf("the time to invoice %+v", got)
	}

	w.sendIt(t, inv.ID, models.InvoiceDue, "INV-2026-0412")
	stands(projects.Listed{Unbilled: 375, Invoiced: 180, ToInvoice: 78125})
	page(projects.TimeStanding{FreeMinutes: 375, FreeAmount: 78125, InvoicedMinutes: 180, InvoicedAmount: 37500})
	one := w.get(t, m.project.ID)
	if len(one.Invoices) != 1 || one.Billed[inv.ID] != 37500 || one.InvoiceStatus(&inv.ID) != models.InvoiceDue ||
		one.InvoiceStatus(nil) != "" || one.Overdue != nil {
		t.Errorf("the project's invoices %+v, billing %v, overdue %+v", one.Invoices, one.Billed, one.Overdue)
	}
	w.overdueInvoice(t, *m.project.CustomerID, "INV-2026-0358", "2026-11-14", 147500, 50000)
	if one := w.get(t, m.project.ID); one.Overdue == nil || one.Overdue.Number != "INV-2026-0358" ||
		one.Overdue.Days != 22 {
		t.Errorf("overdue %+v", one.Overdue)
	}
	if own := w.get(t, w.add(t, w.internal()).ID); own.Overdue != nil || len(own.Billed) != 0 {
		t.Errorf("an internal project %+v", own)
	}

	// Another currency's time is added up apart.
	tea := w.customer(t, "Maple Tea House", func(c *models.Customer) { c.Currency = "CAD" })
	maple := w.add(t, w.hourly(tea))
	entry := models.TimeEntry{
		StaffID: w.team["sam"].ID, ProjectID: &maple.ID, WorkedOn: "2026-12-01", Minutes: 60, Billable: true,
		CreatedByID: w.team["sam"].ID, CreatedAt: now, UpdatedAt: now,
	}
	if err := w.db.Create(&entry).Error; err != nil {
		t.Fatal(err)
	}
	if figures, err = w.svc.Figures(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := figures.Time; got.Minutes != 525 || len(got.Amounts) != 2 || got.Amounts[0].Currency != "USD" ||
		got.Amounts[0].Amount != 78125+18750 || got.Amounts[1].Currency != "CAD" || got.Amounts[1].Amount != 12500 ||
		got.Drafted[1].Amount != 0 {
		t.Errorf("the time to invoice %+v", got)
	}
}

// With no time to invoice, all of it invoiced, the figures say none, in no
// currency.
func TestNoTimeToInvoice(t *testing.T) {
	w := newWorld(t)
	m := w.move(t)
	for _, e := range append(m.entries, m.other) {
		inv, err := w.svc.InvoiceTime(t.Context(), w.as("sam"), *e.ProjectID, projects.TimeInput{Entries: ids(e)})
		if err != nil {
			t.Fatal(err)
		}
		w.sendIt(t, inv.ID, models.InvoiceDue, fmt.Sprintf("INV-2026-%04d", inv.ID))
	}
	figures, err := w.svc.Figures(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got := figures.Time; got.Minutes != 0 || got.Amounts == nil || len(got.Amounts) != 0 || len(got.Drafted) != 0 {
		t.Errorf("the time to invoice %+v", got)
	}
}

// Each statement reading where a project's work stands, failed in turn, is
// an error that says what was being done.
func TestEveryStandingStatementThatFails(t *testing.T) {
	row, q := testsupport.Row, testsupport.Query
	list := func(t *testing.T, w *world, _ *move) error {
		_, _, err := w.svc.List(t.Context(), projects.ListOptions{Limit: 50})
		return err
	}
	figures := func(t *testing.T, w *world, _ *move) error {
		_, err := w.svc.Figures(t.Context())
		return err
	}
	get := func(t *testing.T, w *world, m *move) error {
		_, err := w.svc.Get(t.Context(), m.project.ID)
		return err
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    func(t *testing.T, w *world, m *move) error
		says  string
	}{
		{"list: the time", testsupport.Fault{Op: row, Table: "time_entries"}, list,
			"add up where the projects' time stands"},
		{"figures: the time", testsupport.Fault{Op: row, Table: "time_entries"}, figures, "add up the time to invoice"},
		{"figures: the rates", testsupport.Fault{Op: q, Table: "projects"}, figures, "read the projects' rates"},
		{"get: what the invoices bill", testsupport.Fault{Op: row, Table: "invoice_lines"}, get,
			"add up what the project's invoices bill"},
		{"get: the overdue", testsupport.Fault{Op: q, Table: "invoices", After: 1}, get,
			"read what the customer owes past due"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			m := w.move(t)
			if _, err := w.svc.InvoiceTime(t.Context(), w.as("sam"), m.project.ID, projects.TimeInput{
				Entries: ids(m.entries[0]),
			}); err != nil {
				t.Fatal(err)
			}
			testsupport.Fail(t, w.db, tt.fault)
			if err := tt.do(t, w, m); !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
			}
		})
	}
}
