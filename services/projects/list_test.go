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
	"slices"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/projects"
)

// drawn are the drawing's five projects: Harbor's portal and Kestrel's
// office move by the hour, Copperline's dashboard at a fixed price, the
// move to BillCycle, internal, and Cedar & Stone's brand refresh, done.
type drawn struct {
	harbor, copperline, cedar, kestrel *models.Customer
	portal, dashboard, refresh, move   *models.Project
	billing                            *models.Project
}

func (w *world) drawn(t *testing.T) drawn {
	t.Helper()
	var d drawn
	d.harbor = w.customer(t, "Harbor & Pine Dental")
	d.copperline = w.customer(t, "Copperline Logistics")
	d.cedar = w.customer(t, "Cedar & Stone Architects")
	d.kestrel = w.customer(t, "Kestrel Law")
	in := w.hourly(d.harbor)
	in.Name, in.Rate, in.DueOn, in.Lead = "Patient portal integration", 13500, "2027-01-29", w.id("priya")
	d.portal = w.add(t, in)
	d.dashboard = w.add(t, w.fixed(d.copperline))
	in = w.hourly(d.cedar)
	in.Name, in.Rate, in.DueOn, in.Lead, in.Done = "Brand refresh", 13500, "2026-10-30", w.id("priya"), ptr(true)
	d.refresh = w.add(t, in)
	if _, err := w.svc.Change(t.Context(), w.as("alex"), d.refresh.ID, in); err != nil {
		t.Fatal(err)
	}
	d.move = w.add(t, w.hourly(d.kestrel))
	d.billing = w.add(t, w.internal())
	return d
}

// names are the projects' names, in the order listed.
func names(list []projects.Listed) []string {
	out := make([]string, 0, len(list))
	for _, l := range list {
		out = append(out, l.Project.Name)
	}
	return out
}

// The list has those under way first, the soonest due first and those with
// no day after, then those done; each with its customer, nil for an internal
// project, who leads it, and for a fixed price what its milestones add up
// to. Each tab, customer, lead and search narrows it, and the tabs' counts
// follow every filter but the tab.
func TestTheList(t *testing.T) {
	w := newWorld(t)
	d := w.drawn(t)
	undated := w.internal()
	undated.Name, undated.DueOn, undated.Lead = "Tidy the price list", "", nil
	w.add(t, undated)

	tests := []struct {
		name   string
		o      projects.ListOptions
		want   []string
		counts projects.Counts
	}{
		{"every project", projects.ListOptions{}, []string{
			"Office move, network and phones", "Moving billing to BillCycle", "Patient portal integration",
			"Fleet dashboard, version 2", "Tidy the price list", "Brand refresh",
		}, projects.Counts{All: 6, Active: 5, Done: 1}},
		{"under way", projects.ListOptions{Status: models.ProjectActive}, []string{
			"Office move, network and phones", "Moving billing to BillCycle", "Patient portal integration",
			"Fleet dashboard, version 2", "Tidy the price list",
		}, projects.Counts{All: 6, Active: 5, Done: 1}},
		{"done", projects.ListOptions{Status: models.ProjectDone}, []string{"Brand refresh"},
			projects.Counts{All: 6, Active: 5, Done: 1}},
		{"Cedar & Stone's", projects.ListOptions{Customer: d.cedar.Slug}, []string{"Brand refresh"},
			projects.Counts{All: 1, Done: 1}},
		{"led by Priya", projects.ListOptions{Lead: w.team["priya"].ID}, []string{
			"Patient portal integration", "Brand refresh",
		}, projects.Counts{All: 2, Active: 1, Done: 1}},
		{"a word of a customer's name", projects.ListOptions{Query: "copper"}, []string{"Fleet dashboard, version 2"},
			projects.Counts{All: 1, Active: 1}},
		{"a word of a project's name", projects.ListOptions{Query: "BILLING"}, []string{"Moving billing to BillCycle"},
			projects.Counts{All: 1, Active: 1}},
		{"a page", projects.ListOptions{Limit: 2, Offset: 2}, []string{
			"Patient portal integration", "Fleet dashboard, version 2",
		}, projects.Counts{All: 6, Active: 5, Done: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.o.Limit == 0 {
				tt.o.Limit = 50
			}
			list, total, err := w.svc.List(t.Context(), tt.o)
			if err != nil {
				t.Fatal(err)
			}
			if got := names(list); !slices.Equal(got, tt.want) {
				t.Errorf("listed %q, want %q", got, tt.want)
			}
			wantTotal := int64(len(tt.want))
			if tt.o.Offset > 0 {
				wantTotal = 6
			}
			if total != wantTotal {
				t.Errorf("total = %d, want %d", total, wantTotal)
			}
			counts, err := w.svc.Counts(t.Context(), tt.o)
			if err != nil {
				t.Fatal(err)
			}
			if counts != tt.counts {
				t.Errorf("counts = %+v, want %+v", counts, tt.counts)
			}
		})
	}

	list, _, err := w.svc.List(t.Context(), projects.ListOptions{Customer: d.copperline.Slug, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if l := list[0]; l.Customer.Name != "Copperline Logistics" || l.Lead.Name != "Alex Rivera" || l.Price != 1200000 ||
		l.ToInvoice != 1200000 || l.Milestones != 3 {
		t.Errorf("the dashboard listed as %+v, want Copperline's, led by Alex, $12,000.00 in 3 milestones", l)
	}
	list, _, err = w.svc.List(t.Context(), projects.ListOptions{Query: "price list", Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if l := list[0]; l.Customer != nil || l.Lead != nil || l.Price != 0 || l.Milestones != 0 {
		t.Errorf("the internal project listed as %+v, want nobody's, led by nobody, with no price", l)
	}
	_, _, err = w.svc.List(t.Context(), projects.ListOptions{Status: "lost"})
	refused(t, err, apierr.CodeValidation, "status", "")
}

// A lead or customer no longer there leaves the row without them, rather
// than the list without the row.
func TestAListedProjectWhoseLeadIsGone(t *testing.T) {
	w := newWorld(t)
	p := w.add(t, w.hourly(w.customer(t, "Kestrel Law")))
	if err := w.db.Model(p).Updates(map[string]any{"lead_id": 999, "customer_id": 998}).Error; err != nil {
		t.Fatal(err)
	}
	list, _, err := w.svc.List(t.Context(), projects.ListOptions{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Lead != nil || list[0].Customer != nil {
		t.Errorf("listed %+v, want the project, without its lead or customer", list)
	}
}

// The figures, whatever the filters: how many projects there are, are under
// way, and of those how many are internal; what the milestones of fixed
// prices still have to invoice, in each currency, the business's first; and
// the next day one is invoiced on, today counting and a day gone not.
func TestTheFigures(t *testing.T) {
	w := newWorld(t)
	f, err := w.svc.Figures(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if f.All != 0 || f.Active != 0 || len(f.ToInvoice) != 0 || f.Next != nil || f.Currency != "USD" {
		t.Errorf("with no projects, figures = %+v, want nothing", f)
	}

	d := w.drawn(t)
	aurora := w.customer(t, "Aurora Bakery", func(c *models.Customer) { c.Currency = "EUR" })
	birch := w.customer(t, "Birch Dental", func(c *models.Customer) { c.Currency = "CAD" })
	for _, c := range []*models.Customer{aurora, birch} {
		in := w.fixed(c)
		in.Milestones = []projects.MilestoneInput{
			{Name: "Gone", Amount: 1000, DueOn: "2026-12-05"},
			{Name: "Today", Amount: 2000, DueOn: "2026-12-06"},
		}
		w.add(t, in)
	}
	f, err = w.svc.Figures(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if f.All != 7 || f.Active != 6 || f.Internal != 1 {
		t.Errorf("counted %d, %d under way, %d internal; want 7, 6 and 1", f.All, f.Active, f.Internal)
	}
	want := []projects.Sum{{Currency: "USD", Amount: 1200000}, {Currency: "CAD", Amount: 3000}, {Currency: "EUR", Amount: 3000}}
	if !slices.Equal(f.ToInvoice, want) {
		t.Errorf("to invoice = %+v, want %+v", f.ToInvoice, want)
	}
	if f.Next == nil || f.Next.On != "2026-12-06" || f.Next.ProjectID == d.dashboard.ID {
		t.Errorf("next = %+v, want today's, on the bakery's or the dentist's", f.Next)
	}

	// A business billing in Canadian dollars has those first.
	w.rules.v.General.Currency = "CAD"
	if f, err = w.svc.Figures(t.Context()); err != nil {
		t.Fatal(err)
	}
	want = []projects.Sum{{Currency: "CAD", Amount: 3000}, {Currency: "EUR", Amount: 3000}, {Currency: "USD", Amount: 1200000}}
	if !slices.Equal(f.ToInvoice, want) || f.Currency != "CAD" {
		t.Errorf("for a Canadian business, to invoice = %+v in %s, want %+v in CAD", f.ToInvoice, f.Currency, want)
	}
}

// A customer's projects are theirs alone, in a list's order; a customer
// nobody has is not found.
func TestACustomersProjects(t *testing.T) {
	w := newWorld(t)
	d := w.drawn(t)
	in := w.hourly(d.cedar)
	in.Name, in.DueOn = "Brand refresh, phase 2", "2027-02-26"
	w.add(t, in)
	list, err := w.svc.ForCustomer(t.Context(), d.cedar.Slug)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(list); !slices.Equal(got, []string{"Brand refresh, phase 2", "Brand refresh"}) {
		t.Errorf("Cedar & Stone's projects = %q, want phase 2, then the one done", got)
	}
	if list, err = w.svc.ForCustomer(t.Context(), w.customer(t, "Juniper Ridge Veterinary").Slug); err != nil ||
		len(list) != 0 {
		t.Errorf("a customer with none: %v, %d; want an empty list", err, len(list))
	}
	_, err = w.svc.ForCustomer(t.Context(), "nobody")
	refused(t, err, apierr.CodeNotFound, "", `There is no customer "nobody".`)
}

// The filters offer the customers with projects, and those who lead one,
// each by name.
func TestTheFilters(t *testing.T) {
	w := newWorld(t)
	f, err := w.svc.Filters(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Customers) != 0 || len(f.Leads) != 0 {
		t.Errorf("with no projects, filters = %+v, want none", f)
	}
	w.drawn(t)
	w.customer(t, "Juniper Ridge Veterinary")
	if f, err = w.svc.Filters(t.Context()); err != nil {
		t.Fatal(err)
	}
	var customers, leads []string
	for _, c := range f.Customers {
		customers = append(customers, c.Name)
	}
	for _, m := range f.Leads {
		leads = append(leads, m.Name)
	}
	if !slices.Equal(customers, []string{
		"Cedar & Stone Architects", "Copperline Logistics", "Harbor & Pine Dental", "Kestrel Law",
	}) {
		t.Errorf("customers = %q, want the four with projects, by name", customers)
	}
	if !slices.Equal(leads, []string{"Alex Rivera", "Priya Nair", "Sam Ortiz"}) {
		t.Errorf("leads = %q, want the three who lead one, by name", leads)
	}
}
