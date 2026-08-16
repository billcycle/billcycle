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

package reports_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/reports"
	"github.com/billcycle/billcycle/testsupport"
)

// member adds a member of staff named name, who logs time.
func (w *world) member(t *testing.T, name string) models.Staff {
	t.Helper()
	username := strings.ToLower(strings.Fields(name)[0])
	m := models.Staff{
		Username: username, Name: name, Email: username + "@fjordworks.example", Role: models.RoleStaff,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := w.db.Create(&m).Error; err != nil {
		t.Fatal(err)
	}
	return m
}

// project adds a project called name, for c (nil for an internal one),
// billed as billing, under way, as edits change it.
func (w *world) project(t *testing.T, c *models.Customer, name, billing string, edits ...func(*models.Project),
) models.Project {
	t.Helper()
	p := models.Project{
		Name: name, Billing: billing, Currency: "USD", StartedOn: "2026-01-05", Status: models.ProjectActive,
		CreatedBy: "Sam Ortiz", CreatedAt: now, UpdatedAt: now,
	}
	if c != nil {
		p.CustomerID, p.Currency = &c.ID, c.Currency
	}
	for _, edit := range edits {
		edit(&p)
	}
	if err := w.db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	return p
}

// logged keeps minutes m worked on p on the day on, billable or not, on the
// invoice inv when it is not nil, its line's reference ref.
func (w *world) logged(t *testing.T, m models.Staff, p models.Project, on string, minutes int, billable bool,
	inv *models.Invoice, ref string,
) {
	t.Helper()
	e := models.TimeEntry{
		StaffID: m.ID, ProjectID: &p.ID, WorkedOn: on, Minutes: minutes, Billable: billable, CreatedByID: m.ID,
		CreatedAt: now, UpdatedAt: now, TimeRef: ref,
	}
	if inv != nil {
		e.InvoiceID = &inv.ID
	}
	if err := w.db.Create(&e).Error; err != nil {
		t.Fatal(err)
	}
}

// billing is an invoice that bills p's work, by edits besides.
func billing(p models.Project, edits ...func(*models.Invoice)) func(*models.Invoice) {
	return func(i *models.Invoice) {
		i.ProjectID = &p.ID
		for _, edit := range edits {
			edit(i)
		}
	}
}

// line adds the line of amount to inv, its reference ref.
func (w *world) line(t *testing.T, inv models.Invoice, ref string, amount int64) {
	t.Helper()
	l := models.InvoiceLine{
		InvoiceID: inv.ID, LineNo: 1, Kind: models.LineItem, Description: "Work", Quantity: 1000, UnitPrice: amount,
		Amount: amount, TimeRef: ref,
	}
	if err := w.db.Create(&l).Error; err != nil {
		t.Fatal(err)
	}
}

// timeWorld is a team's projects and time, today being Sunday, December 20,
// and the week begun on Monday the 14th.
//
// Harbor & Pine's website rebuild is by the hour, at $125.00 with a budget
// of 40 hours: Alex logged two hours this week, still to invoice, and an
// hour on a draft; Sam's five hours in March were invoiced in March, and two
// last December in December. Its brand refresh is at a fixed price, whose
// first milestone was invoiced in March, and Alex logged 45 minutes on it
// this week. Sam logged an hour and a half on internal tooling, not
// billable, and Lee half an hour. Its spring campaign, by the hour, was
// done in May, its half hour invoiced in April; its old site was done last
// year, with an hour never invoiced, at $100.00. An invoice voided billed
// time that is free again.
// Nordlicht's shop is in euros, at €90.00, an hour of it logged by Sam this
// week.
func timeWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	alex, sam, lee := w.member(t, "Alex Rivera"), w.member(t, "Sam Ortiz"), w.member(t, "Lee Chen")
	harbor := w.customer(t, "Harbor & Pine Dental", "USD")
	nordlicht := w.customer(t, "Nordlicht GmbH", "EUR")
	budget := 40 * 60
	rebuild := w.project(t, &harbor, "Website rebuild", models.ProjectHourly, func(p *models.Project) {
		p.Rate, p.BudgetMinutes = 12500, &budget
	})
	brand := w.project(t, &harbor, "Brand refresh", models.ProjectFixed)
	tooling := w.project(t, nil, "Internal tooling", models.ProjectInternal)
	doneIn := func(year int) func(*models.Project) {
		return func(p *models.Project) {
			done := time.Date(year, 5, 1, 15, 0, 0, 0, time.UTC)
			p.Rate, p.Status, p.DoneAt = 10000, models.ProjectDone, &done
		}
	}
	campaign := w.project(t, &harbor, "Spring campaign", models.ProjectHourly, doneIn(2026), func(p *models.Project) {
		p.Rate = 12500
	})
	old := w.project(t, &harbor, "Old site", models.ProjectHourly, doneIn(2025))
	shop := w.project(t, &nordlicht, "Shop", models.ProjectHourly, func(p *models.Project) { p.Rate = 9000 })

	march := w.bill(t, harbor, "2026-03-05", 62500, billing(rebuild))
	w.line(t, march, "a1", 62500)
	lastDecember := w.bill(t, harbor, "2025-12-15", 25000, billing(rebuild, paidOn("2026-01-10")))
	w.line(t, lastDecember, "a2", 25000)
	draft := w.bill(t, harbor, "2026-12-15", 12500, billing(rebuild, drafted))
	w.line(t, draft, "a3", 12500)
	gone := w.bill(t, harbor, "2026-06-01", 99999, billing(rebuild, voided))
	w.line(t, gone, "a4", 99999)
	april := w.bill(t, harbor, "2026-04-10", 6250, billing(campaign, paidOn("2026-04-20")))
	w.line(t, april, "a5", 6250)
	milestone := w.bill(t, harbor, "2026-03-01", 50000, billing(brand))
	first := models.ProjectMilestone{ProjectID: brand.ID, Name: "Design", Amount: 50000, CreatedAt: now,
		InvoiceID: &milestone.ID}
	second := models.ProjectMilestone{ProjectID: brand.ID, Name: "Launch", Amount: 30000, CreatedAt: now, SortNo: 1}
	for _, m := range []*models.ProjectMilestone{&first, &second} {
		if err := w.db.Create(m).Error; err != nil {
			t.Fatal(err)
		}
	}
	w.line(t, milestone, first.Ref(), 50000)

	w.logged(t, alex, rebuild, "2026-12-14", 120, true, nil, "")
	w.logged(t, alex, rebuild, "2026-12-15", 60, true, &draft, "a3")
	w.logged(t, sam, rebuild, "2026-03-02", 300, true, &march, "a1")
	w.logged(t, sam, rebuild, "2025-12-10", 120, true, &lastDecember, "a2")
	w.logged(t, alex, brand, "2026-12-17", 45, true, nil, "")
	w.logged(t, sam, tooling, "2026-12-16", 90, false, nil, "")
	w.logged(t, lee, tooling, "2026-12-16", 30, false, nil, "")
	w.logged(t, alex, campaign, "2026-04-01", 30, true, &april, "a5")
	w.logged(t, sam, old, "2025-05-01", 60, true, nil, "")
	w.logged(t, sam, shop, "2026-12-18", 60, true, nil, "")
	return w
}

// timeProjects are the projects listed, as text: name, customer, logged
// minutes and budget, what is not invoiced and what is.
func timeProjects(ps []reports.TimeProject) string {
	var out []string
	for _, p := range ps {
		out = append(out, fmt.Sprintf("%s (%s, %s) %d/%v %v %v", p.Name, p.Billing, p.Customer, p.Logged,
			deref(p.Budget), deref(p.NotInvoiced), deref(p.Invoiced)))
	}
	return strings.Join(out, "; ")
}

// The Time tab is this week's time, all of it and what is billable, by
// person; the billable time by the hour still to invoice, a draft's
// included, at each project's rate; what the invoices sent this year billed
// of time, and in how many minutes, and of milestones; and the projects
// under way and done this year, each with its time and what it invoiced,
// in the currency asked for.
func TestTime(t *testing.T) {
	w := timeWorld(t)
	r, err := w.svc.Time(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Currency != "USD" || r.Period.Name != "" || r.Minutes != 405 || r.Billable != 285 {
		t.Errorf("%s, %q: %d minutes, %d billable", r.Currency, r.Period.Name, r.Minutes, r.Billable)
	}
	if got, want := fmt.Sprintf("%+v", r.People),
		"[{Name:Alex Rivera Minutes:225 Billable:225} {Name:Sam Ortiz Minutes:150 Billable:60} "+
			"{Name:Lee Chen Minutes:30 Billable:0}]"; got != want {
		t.Errorf("people %s, want %s", got, want)
	}
	if r.NotInvoiced != 47500 || r.Unbilled != 240 {
		t.Errorf("not invoiced %d in %d minutes, want 47500 in 240", r.NotInvoiced, r.Unbilled)
	}
	if r.FromTime != 68750 || r.FromTimeMinutes != 330 || r.Milestones != 50000 {
		t.Errorf("invoiced %d of time in %d minutes, %d of milestones", r.FromTime, r.FromTimeMinutes, r.Milestones)
	}
	if got, want := timeProjects(r.Projects),
		"Brand refresh (fixed, Harbor & Pine Dental) 45/<nil> <nil> 50000; "+
			"Website rebuild (hourly, Harbor & Pine Dental) 600/2400 37500 87500; "+
			"Spring campaign (hourly, Harbor & Pine Dental) 30/<nil> 0 6250; "+
			"Internal tooling (internal, ) 120/<nil> <nil> <nil>"; got != want {
		t.Errorf("projects:\n%s\nwant:\n%s", got, want)
	}

	r, err = w.svc.Time(t.Context(), "eur")
	if err != nil || r.Currency != "EUR" || r.NotInvoiced != 9000 || r.Unbilled != 60 || r.FromTime != 0 ||
		r.Milestones != 0 || timeProjects(r.Projects) != "Shop (hourly, Nordlicht GmbH) 60/<nil> 9000 0" ||
		r.Minutes != 405 {
		t.Fatalf("Time in euros = %+v, %v", r, err)
	}
}

// A week with nobody's time in it but a timer running lists nobody, and a
// business with no projects has none to list.
func TestTimeOfNothing(t *testing.T) {
	w := newWorld(t)
	sam := w.member(t, "Sam Ortiz")
	if err := w.db.Create(&models.Timer{StaffID: sam.ID, StartedAt: now.Add(-time.Hour)}).Error; err != nil {
		t.Fatal(err)
	}
	r, err := w.svc.Time(t.Context(), "")
	if err != nil || r.Minutes != 0 || len(r.People) != 0 || len(r.Projects) != 0 || r.NotInvoiced != 0 {
		t.Fatalf("Time of nothing = %+v, %v", r, err)
	}
}

// A currency that is none is refused, and each read that fails says what it
// was reading.
func TestTimeThatCannotBeRead(t *testing.T) {
	w := newWorld(t)
	_, err := w.svc.Time(t.Context(), "dollars")
	refused(t, err, "currency")

	tests := []struct {
		name  string
		fault testsupport.Fault
		want  string
	}{
		{"the week", testsupport.Fault{Op: testsupport.Query, Table: "time_entries"}, "read the week's time"},
		{"the projects", testsupport.Fault{Op: testsupport.Query, Table: "projects", After: 1}, "count the projects"},
		{"what was invoiced", testsupport.Fault{Op: testsupport.Row, Table: "invoice_lines"},
			"find what the invoices billed of the projects"},
		{"the time invoiced", testsupport.Fault{Op: testsupport.Row, Table: "time_entries", After: 1},
			"add up the time the invoices billed"},
		{"the time logged", testsupport.Fault{Op: testsupport.Row, Table: "time_entries", After: 2},
			"add up the projects' time"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := timeWorld(t)
			testsupport.Fail(t, w.db, tt.fault)
			if _, err := w.svc.Time(t.Context(), ""); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}
