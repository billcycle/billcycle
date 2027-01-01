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
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/projects"
	"github.com/billcycle/billcycle/testsupport"
)

// dashboard is Copperline's fleet dashboard, a fixed price in three
// milestones, as the window started it: Design, Build and Launch.
func (w *world) dashboard(t *testing.T) (*models.Project, []models.ProjectMilestone) {
	t.Helper()
	p := w.add(t, w.fixed(w.customer(t, "Copperline Logistics")))
	return p, w.get(t, p.ID).Milestones
}

// sendIt marks the invoice with the ID sent, as sending it would, or paid.
func (w *world) sendIt(t *testing.T, id uint64, status, number string) {
	t.Helper()
	if err := w.db.Model(&models.Invoice{}).Where("id = ?", id).
		Updates(map[string]any{"status": status, "number": number}).Error; err != nil {
		t.Fatal(err)
	}
}

// statuses are the project's milestones' statuses, in their order.
func (w *world) statuses(t *testing.T, id uint64) []string {
	t.Helper()
	one := w.get(t, id)
	var out []string
	for i := range one.Milestones {
		out = append(out, one.MilestoneStatus(&one.Milestones[i]))
	}
	return out
}

// Invoice now drafts an invoice to the project's customer of the milestone
// alone, in a line that says which part of the price it is, and marks the
// milestone as on it: on a draft, invoiced once it is sent, and paid. What
// the list has still to invoice counts it until it is sent, and the next
// milestone's day is of one on no invoice.
func TestInvoiceMilestone(t *testing.T) {
	w := newWorld(t)
	p, ms := w.dashboard(t)
	inv, err := w.svc.InvoiceMilestone(t.Context(), w.as("sam"), p.ID, ms[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	got, lines := w.draft(t, inv.ID)
	if got.Status != models.InvoiceDraft || got.ProjectID == nil || *got.ProjectID != p.ID ||
		got.Title != "Fleet dashboard, version 2" || got.CustomerID != *p.CustomerID || got.CreatedBy != "Sam Ortiz" ||
		got.Total != 600000 {
		t.Errorf("drafted %+v", got)
	}
	if len(lines) != 1 || lines[0].Description != "Build" ||
		lines[0].Details != "Fleet dashboard, version 2 (milestone 2 of 3)" || lines[0].Quantity != 1000 ||
		lines[0].UnitPrice != 600000 || lines[0].Taxable || lines[0].TimeRef != ms[1].Ref() {
		t.Errorf("lines %+v", lines)
	}
	e := w.entries(t)
	if last := e[len(e)-1]; last.Action != invoices.ActionDraftMade ||
		!strings.Contains(last.Details, `"milestone":"Build"`) {
		t.Errorf("recorded %s %s", last.Action, last.Details)
	}
	if got := w.statuses(t, p.ID); !slices.Equal(got, []string{"scheduled", "drafted", "pending"}) {
		t.Errorf("statuses %q", got)
	}
	if one := w.get(t, p.ID); len(one.Invoices) != 1 || one.Invoices[0].ID != inv.ID {
		t.Errorf("the project's invoices %+v", one.Invoices)
	}
	still := func(amount, n int64, next string) {
		t.Helper()
		list, _, err := w.svc.List(t.Context(), projects.ListOptions{Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		figures, err := w.svc.Figures(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		on := ""
		if figures.Next != nil {
			on = figures.Next.On
		}
		if len(list) != 1 || list[0].Price != 1200000 || list[0].ToInvoice != amount || list[0].Milestones != n ||
			len(figures.ToInvoice) != 1 || figures.ToInvoice[0].Amount != amount || on != next {
			t.Errorf("still to invoice %+v, figures %+v, next %q; want %d in %d, next %q", list, figures, on, amount,
				n, next)
		}
	}
	still(1200000, 3, "2026-12-15")

	w.sendIt(t, inv.ID, models.InvoiceDue, "INV-2026-0412")
	if got := w.statuses(t, p.ID); !slices.Equal(got, []string{"scheduled", "invoiced", "pending"}) {
		t.Errorf("statuses once sent %q", got)
	}
	still(600000, 2, "2026-12-15")
	design, err := w.svc.InvoiceMilestone(t.Context(), w.as("sam"), p.ID, ms[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, lines := w.draft(t, design.ID); lines[0].Details != "Fleet dashboard, version 2 (milestone 1 of 3)" {
		t.Errorf("the design's line %+v", lines[0])
	}
	still(600000, 2, "")
	w.sendIt(t, inv.ID, models.InvoicePaid, "INV-2026-0412")
	if got := w.statuses(t, p.ID); !slices.Equal(got, []string{"drafted", "paid", "pending"}) {
		t.Errorf("statuses once paid %q", got)
	}
}

// A milestone priced from a product is taxed as the product is.
func TestInvoiceMilestoneFromAProduct(t *testing.T) {
	w := newWorld(t)
	p, ms := w.dashboard(t)
	product := w.product(t, "Web development", models.ProductService, 600000)
	if err := w.db.Model(&models.Product{}).Where("id = ?", product.ID).Update("taxable", true).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(p).Update("product_id", product.ID).Error; err != nil {
		t.Fatal(err)
	}
	inv, err := w.svc.InvoiceMilestone(t.Context(), w.as("sam"), p.ID, ms[2].ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, lines := w.draft(t, inv.ID); !lines[0].Taxable || lines[0].ProductID == nil ||
		*lines[0].ProductID != product.ID {
		t.Errorf("lines %+v", lines)
	}
}

// Only a fixed price's own milestone on no invoice yet is invoiced, to a
// customer on the lists.
func TestInvoiceMilestoneRefuses(t *testing.T) {
	tests := []struct {
		name  string
		which func(t *testing.T, w *world, p *models.Project, ms []models.ProjectMilestone) (uint64, uint64)
		code  apierr.Code
		field string
	}{
		{"a project by the hour", func(t *testing.T, w *world, _ *models.Project, ms []models.ProjectMilestone,
		) (uint64, uint64) {
			return w.add(t, w.hourly(w.customer(t, "Kestrel Law"))).ID, ms[0].ID
		}, apierr.CodeValidation, "project"},
		{"an internal project", func(t *testing.T, w *world, _ *models.Project, ms []models.ProjectMilestone,
		) (uint64, uint64) {
			return w.add(t, w.internal()).ID, ms[0].ID
		}, apierr.CodeValidation, "project"},
		{"a customer archived", func(t *testing.T, w *world, p *models.Project, ms []models.ProjectMilestone,
		) (uint64, uint64) {
			if err := w.db.Model(&models.Customer{}).Where("id = ?", *p.CustomerID).Update("archived_at", now).
				Error; err != nil {
				t.Fatal(err)
			}
			return p.ID, ms[0].ID
		}, apierr.CodeValidation, "project"},
		{"another project's milestone", func(t *testing.T, w *world, p *models.Project, _ []models.ProjectMilestone,
		) (uint64, uint64) {
			theirs := w.add(t, w.fixed(w.customer(t, "Harbor Dental")))
			return p.ID, w.get(t, theirs.ID).Milestones[0].ID
		}, apierr.CodeNotFound, ""},
		{"a milestone on an invoice", func(t *testing.T, w *world, p *models.Project, ms []models.ProjectMilestone,
		) (uint64, uint64) {
			if _, err := w.svc.InvoiceMilestone(t.Context(), w.as("sam"), p.ID, ms[0].ID); err != nil {
				t.Fatal(err)
			}
			return p.ID, ms[0].ID
		}, apierr.CodeConflict, ""},
		{"no project", func(*testing.T, *world, *models.Project, []models.ProjectMilestone) (uint64, uint64) {
			return 999, 1
		}, apierr.CodeNotFound, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			p, ms := w.dashboard(t)
			id, milestone := tt.which(t, w, p, ms)
			before := w.snapshot(t)
			_, err := w.svc.InvoiceMilestone(t.Context(), w.as("sam"), id, milestone)
			refused(t, err, tt.code, tt.field, "")
			if w.snapshot(t) != before {
				t.Error("the refusal changed something")
			}
		})
	}
}

// A milestone on an invoice stays on the project, at the amount invoiced,
// through every save of the window, which may still rename it or move its
// day; and the project stays with the customer it was invoiced to, billed
// as it was. Once the draft is deleted, the milestone is the project's to
// change again.
func TestInvoicedMilestonesStay(t *testing.T) {
	w := newWorld(t)
	p, ms := w.dashboard(t)
	inv, err := w.svc.InvoiceMilestone(t.Context(), w.as("sam"), p.ID, ms[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	harbor := w.customer(t, "Harbor Dental")
	window := func(edit func(in *projects.Input)) projects.Input {
		in := w.fixed(&models.Customer{Slug: "copperline-logistics"})
		for i := range in.Milestones {
			in.Milestones[i].ID = ms[i].ID
		}
		edit(&in)
		return in
	}
	tests := []struct {
		name  string
		edit  func(in *projects.Input)
		field string
	}{
		{"its amount changed", func(in *projects.Input) { in.Milestones[1].Amount = 650000 }, "milestones.1.amount"},
		{"it removed", func(in *projects.Input) { in.Milestones = slices.Delete(in.Milestones, 1, 2) }, "milestones"},
		{"a price no more", func(in *projects.Input) {
			in.Billing, in.Rate, in.Milestones = models.ProjectHourly, 12500, nil
		}, "billing"},
		{"another customer's", func(in *projects.Input) { in.Customer = harbor.Slug }, "customer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := w.snapshot(t)
			_, err := w.svc.Change(t.Context(), w.as("alex"), p.ID, window(tt.edit))
			refused(t, err, apierr.CodeValidation, tt.field, "")
			if w.snapshot(t) != before {
				t.Error("the refusal changed something")
			}
		})
	}

	if _, err := w.svc.Change(t.Context(), w.as("alex"), p.ID, window(func(in *projects.Input) {
		in.Milestones[1].Name, in.Milestones[1].DueOn = "Build and test", "2027-01-22"
	})); err != nil {
		t.Fatal(err)
	}
	var build models.ProjectMilestone
	if err := w.db.Take(&build, ms[1].ID).Error; err != nil {
		t.Fatal(err)
	}
	if build.InvoiceID == nil || *build.InvoiceID != inv.ID || build.Name != "Build and test" {
		t.Errorf("the milestone renamed is %+v", build)
	}

	if err := w.invoices.Delete(t.Context(), w.as("sam"), inv.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Change(t.Context(), w.as("alex"), p.ID, window(func(in *projects.Input) {
		in.Customer, in.Milestones = harbor.Slug, in.Milestones[:1]
	})); err != nil {
		t.Fatalf("once the draft is deleted: %v", err)
	}
}

// Each statement invoicing a milestone sends, failed in turn, is an error
// that says what was being done, and leaves the projects, the invoices and
// the milestones as they were; so does one reading whether a project moved
// to another customer is invoiced.
func TestEveryMilestoneStatementThatFailsChangesNothing(t *testing.T) {
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	invoice := func(t *testing.T, w *world, p *models.Project, ms []models.ProjectMilestone) error {
		_, err := w.svc.InvoiceMilestone(t.Context(), w.as("sam"), p.ID, ms[0].ID)
		return err
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    func(t *testing.T, w *world, p *models.Project, ms []models.ProjectMilestone) error
		says  string
	}{
		{"the customer", q("customers", 0), invoice, "read the project's customer"},
		{"the milestones", q("project_milestones", 0), invoice, "read the project's milestones"},
		{"the product", q("products", 0), invoice, "read the project's product"},
		{"the draft", testsupport.Fault{Op: testsupport.Create, Table: "invoices"}, invoice,
			"draft the project's invoice"},
		{"marking the milestone", testsupport.Fault{Op: testsupport.Update, Table: "project_milestones"}, invoice,
			"mark the milestone invoiced"},
		{"whether it is invoiced", q("invoices", 0),
			func(t *testing.T, w *world, p *models.Project, _ []models.ProjectMilestone) error {
				_, err := w.svc.Change(t.Context(), w.as("alex"), p.ID, w.fixed(&models.Customer{Slug: "harbor-dental"}))
				return err
			}, "read whether the project is invoiced"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			p, ms := w.dashboard(t)
			product := w.product(t, "Web development", models.ProductService, 600000)
			if err := w.db.Model(p).Update("product_id", product.ID).Error; err != nil {
				t.Fatal(err)
			}
			w.customer(t, "Harbor Dental")
			before := w.snapshot(t)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(t, w, p, ms)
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
