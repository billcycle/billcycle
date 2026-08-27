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
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/projects"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/testsupport"
)

// timeOn is the file's time on the project with id.
func timeOn(f *importfile.File, id string) []*importfile.TimeEntry {
	var out []*importfile.TimeEntry
	for i := range f.TimeEntries {
		if f.TimeEntries[i].Project == id {
			out = append(out, &f.TimeEntries[i])
		}
	}
	return out
}

// projectOf is the file's project with id.
func projectOf(t *testing.T, f *importfile.File, id string) *importfile.Project {
	t.Helper()
	for i := range f.Projects {
		if f.Projects[i].ID == id {
			return &f.Projects[i]
		}
	}
	t.Fatalf("no project %s", id)
	return nil
}

func TestCheckTheProjects(t *testing.T) {
	const (
		harbor   = "projects.jsonl, line 1, prj-harbor-portal: "
		fleet    = "projects.jsonl, line 2, prj-copperline-fleet: "
		move     = "projects.jsonl, line 3, prj-kestrel-move: "
		intake   = "projects.jsonl, line 4, prj-kestrel-intake: "
		internal = "projects.jsonl, line 5, prj-billing-move: "
	)
	for _, tc := range []struct {
		name   string
		change func(t *testing.T, f *importfile.File)
		says   string
	}{
		{"an internal project for a customer", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-billing-move").Customer = "cus-harbor-pine"
		}, internal + "customer is cus-harbor-pine, and an internal project is the business's own: it is for nobody."},
		{"an internal project in another currency", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-billing-move").Currency = "EUR"
		}, internal + "currency is EUR, and an internal project is in the business's, USD."},
		{"a customer's project for nobody", func(t *testing.T, f *importfile.File) {
			p := projectOf(t, f, "prj-harbor-portal")
			p.Customer, p.Currency = "", ""
		}, harbor + "customer is missing: every project but an internal one is a customer's."},
		{"no currency", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-harbor-portal").Currency = ""
		}, harbor + "currency is missing: a customer's project is in their currency, USD."},
		{"another currency than its customer's", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-harbor-portal").Currency = "CAD"
		}, harbor + "currency is CAD, and Harbor & Pine Dental is billed in USD."},
		{"no rate by the hour", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-harbor-portal").Rate = ""
		}, harbor + "rate is missing: a project billed by the hour has one."},
		{"a rate on a fixed price", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-copperline-fleet").Rate = "100.00"
		}, fleet + "rate is for a project billed by the hour alone."},
		{"a rate of nothing", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-harbor-portal").Rate = "0.00"
		}, harbor + "rate is 0.00: an hour costs more than nothing."},
		{"a rate past what an hour costs", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-harbor-portal").Rate = "1000000000.00"
		}, harbor + "rate is 1000000000.00, and an hour costs 999999999.99 at most."},
		{"a rate in more places than its currency has", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-harbor-portal").Rate = "135.005"
		}, harbor + "rate has more places than USD has."},
		{"a product on an internal project", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-billing-move").Product = "prd-dev-hr"
		}, internal + "product is for a project that bills its customer: an internal one bills nobody."},
		{"a budget of less than nothing", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-harbor-portal").BudgetMinutes = -60
		}, harbor + "budget_minutes is -60: a budget is more than no time at all."},
		{"a budget past what one can be", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-harbor-portal").BudgetMinutes = maxBudget + 1
		}, harbor + "budget_minutes is 6000001, and a budget is 100000 hours at most."},
		{"started after the import", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-harbor-portal").StartedOn = "2026-12-09"
		}, harbor + "started_on is 2026-12-09, after the day of the import, 2026-12-08."},
		{"done at for a project under way", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-harbor-portal").DoneAt = "2026-11-30T10:00:00-05:00"
		}, harbor + "done_at is for a project that is done alone."},
		{"a fixed price from a quote", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-copperline-fleet").Quote = "q-copperline-it"
		}, fleet + "quote is QUO-2026-0004: only a project billed by the hour starts from a quote."},
		{"another customer's quote", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-harbor-portal").Quote = "q-juniper-cabling"
		}, harbor + "quote is QUO-2026-0005, a quote to Juniper Ridge Veterinary: a project starts from its own " +
			"customer's quotes."},
		{"a draft quote", func(t *testing.T, f *importfile.File) {
			p := projectOf(t, f, "prj-kestrel-move")
			p.Customer, p.Quote = "cus-bluebird", "q-bluebird-second"
		}, move + "quote is QUO-2026-0008, which is draft: a project starts from a quote waiting for an answer, or " +
			"approved."},
		{"a quote that started two projects", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-harbor-portal").Quote = "q-harbor-refresh"
			p := projectOf(t, f, "prj-kestrel-move")
			p.Customer, p.Quote = "cus-harbor-pine", "q-harbor-refresh"
		}, move + "quote is QUO-2026-0007, which prj-harbor-portal, on line 1, started already: a quote starts one " +
			"project at most."},
		{"a task's id twice", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-harbor-portal").Tasks[1].ID = "t1"
		}, harbor + "tasks[2].id is that of tasks[1]: each of a project's tasks has its own."},
		{"when a task not done was done", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-harbor-portal").Tasks[2].DoneAt = "2026-12-01T10:00:00-05:00"
		}, harbor + "tasks[3].done_at is for a task that is done alone."},
		{"too many tasks", func(t *testing.T, f *importfile.File) {
			p := projectOf(t, f, "prj-harbor-portal")
			for i := len(p.Tasks); i <= maxTasks; i++ {
				p.Tasks = append(p.Tasks, importfile.Task{ID: fmt.Sprintf("more-%d", i), Name: "More"})
			}
		}, harbor + "it has 501 tasks, and a project has 500 at most."},
		{"milestones by the hour", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-harbor-portal").Milestones = []importfile.Milestone{
				{ID: "ms-portal", Name: "Portal", Amount: "100.00", DueOn: "2027-01-29"},
			}
		}, harbor + "milestones are for a project at a fixed price alone."},
		{"a fixed price without milestones", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-copperline-fleet").Milestones = nil
			for _, e := range timeOn(f, "prj-copperline-fleet") {
				e.Milestone = ""
			}
		}, fleet + "milestones are missing: a fixed price is paid in them, from 1 to 50."},
		{"too many milestones", func(t *testing.T, f *importfile.File) {
			p := projectOf(t, f, "prj-copperline-fleet")
			for i := len(p.Milestones); i <= maxMilestones; i++ {
				p.Milestones = append(p.Milestones, importfile.Milestone{
					ID: fmt.Sprintf("ms-more-%d", i), Name: "More", Amount: "1.00", WaitsFor: "More",
				})
			}
		}, fleet + "it has 51 milestones, and a fixed price is paid in 50 at most."},
		{"a milestone's id twice", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-copperline-fleet").Milestones[2].ID = "ms-fleet-design"
		}, fleet + "milestones[3].id is that of a milestone of prj-copperline-fleet, on line 2: each milestone has " +
			"its own."},
		{"a milestone worth nothing", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-copperline-fleet").Milestones[1].Amount = "0.00"
		}, fleet + "milestones[2].amount is 0.00: a milestone is worth more than nothing."},
		{"a milestone worth too much", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-copperline-fleet").Milestones[1].Amount = "1000000000.00"
		}, fleet + "milestones[2].amount is 1000000000.00, and a milestone is worth 999999999.99 at most."},
		{"a milestone's amount in more places than its currency has", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-copperline-fleet").Milestones[1].Amount = "6000.001"
		}, fleet + "milestones[2].amount has more places than USD has."},
		{"a day and something to wait for", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-copperline-fleet").Milestones[1].WaitsFor = "Sign-off"
		}, fleet + "milestones[2] gives both due_on and waits_for: a milestone is invoiced on its day, or once what " +
			"it waits for has happened."},
		{"neither a day nor something to wait for", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-copperline-fleet").Milestones[1].DueOn = ""
		}, fleet + "milestones[2] gives neither due_on nor waits_for: a milestone is invoiced on its day, or once " +
			"what it waits for has happened."},
		{"an invoice without its line", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-copperline-fleet").Milestones[0].InvoiceLine = 0
		}, fleet + "milestones[1].invoice_line is missing: the line of inv-2026-0017 that billed it, from 1."},
		{"a line without its invoice", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-copperline-fleet").Milestones[1].InvoiceLine = 1
		}, fleet + "milestones[2].invoice_line is given without the invoice it is a line of."},
		{"billed by an invoice of no project", func(t *testing.T, f *importfile.File) {
			invoiceOf(t, f, "inv-2026-0017").Project = ""
		}, fleet + "milestones[1].invoice is INV-2026-0017, which does not name the project: an invoice billing a " +
			"milestone names its project."},
		{"billed by a void invoice", func(t *testing.T, f *importfile.File) {
			inv := invoiceOf(t, f, "inv-2026-0017")
			inv.Status, inv.VoidedAt, inv.VoidReason = models.InvoiceVoid, "2026-12-02T09:00:00-05:00", "Sent twice"
			f.Manifest.Totals.Invoices["USD"] = importfile.InvoiceTotals{
				Total: "18506.65", Outstanding: "6141.65", Open: 5,
			}
		}, fleet + "milestones[1].invoice is INV-2026-0017, which is void: a void invoice bills nothing."},
		{"a line the invoice does not have", func(t *testing.T, f *importfile.File) {
			projectOf(t, f, "prj-copperline-fleet").Milestones[0].InvoiceLine = 3
		}, fleet + "milestones[1].invoice_line is 3, and INV-2026-0017 has 2 lines."},
		{"a discount's line", func(t *testing.T, f *importfile.File) {
			p := projectOf(t, f, "prj-kestrel-intake")
			p.Billing, p.Rate = models.ProjectFixed, ""
			p.Milestones = []importfile.Milestone{{
				ID: "ms-intake", Name: "Intake form", Amount: "472.50", DueOn: "2026-12-01", Invoice: "inv-2026-0012",
				InvoiceLine: 3,
			}}
			for _, e := range timeOn(f, "prj-kestrel-intake") {
				e.Invoice, e.InvoiceLine = "", 0
			}
		}, intake + "milestones[1].invoice_line is 3 of INV-2026-0012, a discount: an item bills a milestone."},
		{"a line billing two milestones", func(t *testing.T, f *importfile.File) {
			m := &projectOf(t, f, "prj-copperline-fleet").Milestones[1]
			m.Invoice, m.InvoiceLine = "inv-2026-0017", 2
		}, fleet + "milestones[2].invoice_line is 2 of INV-2026-0017, which bills ms-fleet-design already: a line " +
			"bills one milestone."},
		{"an invoice of an internal project", func(t *testing.T, f *importfile.File) {
			invoiceOf(t, f, "inv-2026-0009").Project = "prj-billing-move"
		}, "invoices.jsonl, line 11, inv-2026-0009: project is prj-billing-move, an internal one, which bills nobody."},
		{"an invoice of another customer's project", func(t *testing.T, f *importfile.File) {
			invoiceOf(t, f, "inv-2026-0009").Project = "prj-harbor-portal"
		}, "invoices.jsonl, line 11, inv-2026-0009: project is prj-harbor-portal, which is for another customer: an " +
			"invoice bills its own customer's work."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			f := sample(t)
			tc.change(t, f)
			w := l.workOut(t, fileOf(t, f), Choices{}, nil)
			if got := said(w); got != tc.says {
				t.Errorf("said %q,\nwant %q", got, tc.says)
			}
		})
	}
}

func TestWriteTheProjects(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	// The portal's project started from the refresh's quote, which is still
	// waiting for an answer.
	projectOf(t, f, "prj-harbor-portal").Quote = "q-harbor-refresh"
	w := l.workOut(t, fileOf(t, f), Choices{}, func(tx *gorm.DB, w *work) {
		var all []models.Project
		tx.Order("id").Find(&all)
		by := map[string]models.Project{}
		for _, p := range all {
			by[p.Name] = p
		}
		ids := w.ids
		alex := *l.alex.ID
		portal := by["Patient portal integration"]
		if len(all) != 5 || *portal.CustomerID != ids["customers"]["cus-harbor-pine"] ||
			portal.Billing != models.ProjectHourly || portal.Currency != "USD" || portal.Rate != 13500 ||
			*portal.ProductID != ids["products"]["prd-dev-hr"] || *portal.BudgetMinutes != 3600 ||
			portal.DueOn != "2027-01-29" || portal.StartedOn != "2026-10-05" || *portal.LeadID != alex ||
			portal.Status != models.ProjectActive || portal.DoneAt != nil ||
			*portal.QuoteID != ids["quotes"]["q-harbor-refresh"] || portal.CreatedByID != alex ||
			portal.CreatedBy != "Alex Rivera" ||
			!portal.CreatedAt.Equal(time.Date(2026, 10, 5, 13, 40, 0, 0, time.UTC)) ||
			!portal.UpdatedAt.Equal(testNow) || portal.BudgetToldAt != nil {
			t.Errorf("%d projects, the portal's %+v", len(all), portal)
		}
		// Sam is not on this Team: what he leads, Alex does, as the dry run
		// says.
		intake := by["Client intake form"]
		if intake.Status != models.ProjectDone || intake.DoneAt == nil ||
			!intake.DoneAt.Equal(time.Date(2026, 11, 28, 21, 0, 0, 0, time.UTC)) || *intake.LeadID != alex ||
			intake.CreatedByID != alex || intake.BudgetMinutes != nil || intake.DueOn != "" {
			t.Errorf("the intake form's %+v", intake)
		}
		own := by["Moving billing to BillCycle"]
		if own.CustomerID != nil || own.Billing != models.ProjectInternal || own.Currency != "USD" || own.Rate != 0 ||
			own.ProductID != nil || own.QuoteID != nil {
			t.Errorf("the business's own %+v", own)
		}

		var tasks []models.ProjectTask
		tx.Where("project_id = ?", portal.ID).Order("sort_no").Find(&tasks)
		if len(tasks) != 4 || tasks[0].Name != "Discovery and requirements" || !tasks[0].Done ||
			!tasks[0].DoneAt.Equal(time.Date(2026, 10, 16, 19, 30, 0, 0, time.UTC)) || !tasks[1].Done ||
			tasks[2].Done || tasks[2].DoneAt != nil || tasks[3].SortNo != 4 || !tasks[3].CreatedAt.Equal(portal.CreatedAt) {
			t.Errorf("the portal's tasks %+v", tasks)
		}

		dashboard := by["Fleet dashboard, version 2"]
		invs := invoicesOf(t, tx)
		design := invs["INV-2026-0017"]
		var ms []models.ProjectMilestone
		tx.Where("project_id = ?", dashboard.ID).Order("sort_no").Find(&ms)
		if len(ms) != 3 || ms[0].Name != "Design" || ms[0].Amount != 300000 || ms[0].DueOn != "2026-12-01" ||
			ms[0].InvoiceID == nil || *ms[0].InvoiceID != design.ID || ms[1].Name != "Build" ||
			ms[1].DueOn != "2027-01-15" || ms[1].InvoiceID != nil || ms[2].WaitsFor != "The dashboard goes live" ||
			ms[2].DueOn != "" || ms[2].InvoiceID != nil || dashboard.Rate != 0 || dashboard.ProductID != nil {
			t.Errorf("the dashboard's milestones %+v", ms)
		}
		// The line that billed the design is the milestone's, as drafting
		// it makes it; the visit before it is the invoice's own.
		var lines []models.InvoiceLine
		tx.Where("invoice_id = ?", design.ID).Order("line_no").Find(&lines)
		if len(lines) != 2 || lines[0].TimeRef != "" || lines[1].TimeRef != ms[0].Ref() ||
			*design.ProjectID != dashboard.ID || *invs["INV-2026-0012"].ProjectID != intake.ID ||
			invs["INV-2026-0013"].ProjectID != nil {
			t.Errorf("the design's invoice %+v, lines %+v", design, lines)
		}
		if len(w.wrote["projects"]) != 5 || len(w.wrote["project_tasks"]) != 14 ||
			len(w.wrote["project_milestones"]) != 3 {
			t.Errorf("noted %d projects, %d tasks, %d milestones", len(w.wrote["projects"]),
				len(w.wrote["project_tasks"]), len(w.wrote["project_milestones"]))
		}
	})
	if said(w) != "" || warning(w, WarnMilestonesPassed) != nil {
		t.Errorf("said %q, warned %+v", said(w), warning(w, WarnMilestonesPassed))
	}
}

// After the import, the fixed price's page says the design was invoiced
// and offers the build to invoice, and the design is not offered again:
// its milestone is on its invoice. The build is drafted on its day, and
// not before.
func TestAnImportedProjectsPage(t *testing.T) {
	l := newLab(t)
	imp := l.imported(t)
	ctx := context.Background()
	clock := func() time.Time { return testNow }
	log := testsupport.Logger()
	rates := taxes.New(l.db, l.rules, taxes.Options{Now: clock}, log)
	svc := projects.New(l.db, l.rules, projects.Options{
		Now: clock, Invoices: invoices.New(l.db, l.rules, rates, invoices.Sending{}, invoices.Options{Now: clock}, log),
	}, log)
	id := l.idOf(t, imp, "projects", "prj-copperline-fleet")
	one, err := svc.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for i := range one.Milestones {
		said = append(said, one.MilestoneStatus(&one.Milestones[i]))
	}
	design := l.idOf(t, imp, "invoices", "inv-2026-0017")
	if !slices.Equal(said, []string{models.MilestoneInvoiced, models.MilestoneScheduled, models.MilestonePending}) ||
		len(one.Invoices) != 1 || one.Invoices[0].ID != design || one.Billed[design] != 300000 ||
		one.Customer == nil || one.Customer.Name != "Copperline Logistics" || one.Lead == nil ||
		one.Lead.Name != "Alex Rivera" || len(one.Tasks) != 3 {
		t.Errorf("the page says %v, invoices %+v, billed %v", said, one.Invoices, one.Billed)
	}
	_, err = svc.InvoiceMilestone(ctx, l.alex, id, one.Milestones[0].ID)
	if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeConflict {
		t.Errorf("invoicing the design again: %v", err)
	}
	for _, tc := range []struct {
		after, through string
		drafted        int
	}{
		{"2026-12-07", "2026-12-08", 0},
		{"2027-01-14", "2027-01-15", 1},
	} {
		made, err := svc.DraftMilestonesDue(ctx, tc.after, tc.through)
		if err != nil || made != tc.drafted {
			t.Errorf("through %s drafted %d, %v; want %d", tc.through, made, err, tc.drafted)
		}
	}
	var build models.ProjectMilestone
	if err := l.db.Take(&build, one.Milestones[1].ID).Error; err != nil || build.InvoiceID == nil {
		t.Errorf("the build is on no invoice: %v", err)
	}
}

func TestTheMilestonesThatPassed(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	p := projectOf(t, f, "prj-copperline-fleet")
	// The build's day is the day of the import, whose run has gone, and
	// another's was a week before; the launch waits for something, and the
	// design was billed.
	p.Milestones[1].DueOn = "2026-12-08"
	p.Milestones = append(p.Milestones,
		importfile.Milestone{ID: "ms-fleet-training", Name: "Training", Amount: "500.00", DueOn: "2026-12-01"},
		importfile.Milestone{ID: "ms-fleet-support", Name: "Support", Amount: "500.00", DueOn: "2026-12-09"})
	w := l.workOut(t, fileOf(t, f), Choices{}, nil)
	if x := warning(w, WarnMilestonesPassed); x == nil || x.Count != 2 {
		t.Errorf("passed: %+v", x)
	}
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		at   time.Time
		want string
	}{
		{time.Date(2026, 12, 8, 5, 59, 0, 0, zone), "2026-12-07"},
		{time.Date(2026, 12, 8, 6, 0, 0, 0, zone), "2026-12-08"},
	} {
		if got := ranThrough(tc.at); got != tc.want {
			t.Errorf("ran through %s at %v, want %s", got, tc.at, tc.want)
		}
	}
}

func TestLeavingWhatProjectsName(t *testing.T) {
	f := sample(t)
	projectOf(t, f, "prj-harbor-portal").Quote = "q-harbor-refresh"
	data := fileOf(t, f)
	for _, tc := range []struct {
		name  string
		leave []string
		link  string
		n     int
		look  func(t *testing.T, tx *gorm.DB)
	}{
		{"projects", []string{"projects"}, "invoice_projects", 2, func(t *testing.T, tx *gorm.DB) {
			var n int64
			tx.Model(&models.Invoice{}).Where("project_id IS NOT NULL").Count(&n)
			var refs int64
			tx.Model(&models.InvoiceLine{}).Where("time_ref <> ?", "").Count(&refs)
			if n != 0 || refs != 0 {
				t.Errorf("%d invoices name a project, %d lines a milestone", n, refs)
			}
		}},
		{"quotes", []string{"quotes"}, "project_quotes", 1, func(t *testing.T, tx *gorm.DB) {
			var n int64
			tx.Model(&models.Project{}).Where("quote_id IS NOT NULL").Count(&n)
			if n != 0 {
				t.Errorf("%d projects name a quote", n)
			}
		}},
		{"products", []string{"products"}, "project_products", 2, func(t *testing.T, tx *gorm.DB) {
			var n int64
			tx.Model(&models.Project{}).Where("product_id IS NOT NULL").Count(&n)
			if n != 0 {
				t.Errorf("%d projects name a product", n)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			w := l.workOut(t, data, Choices{Leave: tc.leave}, func(tx *gorm.DB, _ *work) { tc.look(t, tx) })
			if said(w) != "" || unlinked(w, tc.link) != tc.n {
				t.Errorf("said %q, %d unlinked", said(w), unlinked(w, tc.link))
			}
		})
	}
	// A file of internal projects alone brings them without the customers,
	// and their time with them, as it does the time on no project.
	f = sample(t)
	f.Projects = slices.DeleteFunc(f.Projects, func(p importfile.Project) bool {
		return p.Billing != models.ProjectInternal
	})
	f.TimeEntries = slices.DeleteFunc(f.TimeEntries, func(e importfile.TimeEntry) bool {
		return e.Project != "" && e.Project != "prj-billing-move"
	})
	f.Manifest.Counts["projects"], f.Manifest.Counts["time_entries"] = len(f.Projects), len(f.TimeEntries)
	for i := range f.Invoices {
		f.Invoices[i].Project = ""
	}
	b, ps, err := FileSource().Read(context.Background(), Staged{Data: fileOf(t, f)},
		Choices{Leave: []string{"customers"}})
	if err != nil || ps.Count() != 0 {
		t.Fatalf("%v, %v", ps.List, err)
	}
	if len(b.File.Projects) != 1 || len(b.File.TimeEntries) != 11 || slices.Contains(b.Left, "projects") ||
		slices.Contains(b.Left, "time_entries") {
		t.Errorf("left %v, %d projects, %d entries", b.Left, len(b.File.Projects), len(b.File.TimeEntries))
	}
}

func TestWritingProjectsFails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fault testsupport.Fault
	}{
		{"a project", testsupport.Fault{Op: testsupport.Create, Table: "projects"}},
		{"the tasks", testsupport.Fault{Op: testsupport.Create, Table: "project_tasks"}},
		{"the milestones", testsupport.Fault{Op: testsupport.Create, Table: "project_milestones"}},
		{"reading the tasks back", testsupport.Fault{Op: testsupport.Query, Table: "project_tasks"}},
		{"reading the milestones back", testsupport.Fault{Op: testsupport.Query, Table: "project_milestones"}},
		{"naming the invoice that billed a milestone", testsupport.Fault{Op: testsupport.Update,
			Table: "project_milestones"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			testsupport.Fail(t, l.db, tc.fault)
			if _, err := l.tryWorkOut(Sample(), Choices{}, nil); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("err = %v, want the injected failure", err)
			}
		})
	}
}
