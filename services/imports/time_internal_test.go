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
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/invoices"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/projects"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/services/timekeeping"
	"github.com/billcycle/billcycle/testsupport"
)

// entryOf is the file's entry of time with id.
func entryOf(t *testing.T, f *importfile.File, id string) *importfile.TimeEntry {
	t.Helper()
	for i := range f.TimeEntries {
		if f.TimeEntries[i].ID == id {
			return &f.TimeEntries[i]
		}
	}
	t.Fatalf("no time entry %s", id)
	return nil
}

func TestCheckTheTime(t *testing.T) {
	const (
		intake = "time_entries.jsonl, line 1, te-0001: "
		portal = "time_entries.jsonl, line 13, te-0013: "
		inside = "time_entries.jsonl, line 18, te-0018: "
		build  = "time_entries.jsonl, line 21, te-0021: "
		move   = "time_entries.jsonl, line 29, te-0029: "
		calls  = "time_entries.jsonl, line 31, te-0031: "
	)
	for _, tc := range []struct {
		name   string
		change func(t *testing.T, f *importfile.File)
		says   string
	}{
		{"no time at all", func(t *testing.T, f *importfile.File) {
			entryOf(t, f, "te-0013").Minutes = 0
		}, portal + "minutes is 0: time is a minute at least."},
		{"more than a day", func(t *testing.T, f *importfile.File) {
			entryOf(t, f, "te-0013").Minutes = 1441
		}, portal + "minutes is 1441, and a day holds 1440 at most."},
		{"a day after the import's", func(t *testing.T, f *importfile.File) {
			entryOf(t, f, "te-0013").WorkedOn = "2026-12-09"
		}, portal + "worked_on is 2026-12-09, after the day of the import, 2026-12-08: time is logged once it is " +
			"worked."},
		{"a task on no project", func(t *testing.T, f *importfile.File) {
			entryOf(t, f, "te-0031").Task = "t1"
		}, calls + "task is t1, and time on no project has no task."},
		{"a milestone on no project", func(t *testing.T, f *importfile.File) {
			entryOf(t, f, "te-0031").Milestone = "ms-fleet-build"
		}, calls + "milestone is ms-fleet-build, and time on no project has no milestone."},
		{"billable time on no project", func(t *testing.T, f *importfile.File) {
			entryOf(t, f, "te-0031").Billable = true
		}, calls + "billable is true, and time on no project never is."},
		{"a task the project does not have", func(t *testing.T, f *importfile.File) {
			entryOf(t, f, "te-0013").Task = "t9"
		}, portal + "task is t9, which is not one of prj-harbor-portal's tasks."},
		{"a milestone on a project by the hour", func(t *testing.T, f *importfile.File) {
			entryOf(t, f, "te-0013").Milestone = "ms-fleet-build"
		}, portal + "milestone is ms-fleet-build, and only a fixed price's time is logged against a milestone."},
		{"a milestone the project does not have", func(t *testing.T, f *importfile.File) {
			entryOf(t, f, "te-0021").Milestone = "ms-fleet-training"
		}, build + "milestone is ms-fleet-training, which is not one of prj-copperline-fleet's milestones."},
		{"billable internal time", func(t *testing.T, f *importfile.File) {
			entryOf(t, f, "te-0018").Billable = true
		}, inside + "billable is true, and time on an internal project never is."},
		{"a fixed price's time not billable", func(t *testing.T, f *importfile.File) {
			entryOf(t, f, "te-0021").Billable = false
		}, build + "billable is false, and a fixed price's time always is, in its price."},
		{"a line without its invoice", func(t *testing.T, f *importfile.File) {
			entryOf(t, f, "te-0013").InvoiceLine = 1
		}, portal + "invoice_line is given without the invoice it is a line of."},
		{"an invoice without its line", func(t *testing.T, f *importfile.File) {
			entryOf(t, f, "te-0001").InvoiceLine = 0
		}, intake + "invoice_line is missing: the line of inv-2026-0012 that billed it, from 1."},
		{"a fixed price's time billed as time", func(t *testing.T, f *importfile.File) {
			e := entryOf(t, f, "te-0021")
			e.Invoice, e.InvoiceLine = "inv-2026-0017", 1
		}, build + "invoice is INV-2026-0017, and only time on a project billed by the hour is invoiced as time."},
		{"time on no project billed", func(t *testing.T, f *importfile.File) {
			e := entryOf(t, f, "te-0031")
			e.Invoice, e.InvoiceLine = "inv-2026-0012", 2
		}, calls + "invoice is INV-2026-0012, and only time on a project billed by the hour is invoiced as time."},
		{"time not billable billed", func(t *testing.T, f *importfile.File) {
			e := entryOf(t, f, "te-0029")
			e.Billable, e.Invoice, e.InvoiceLine = false, "inv-2026-0012", 2
		}, move + "invoice is INV-2026-0012, and time that is not billable is never invoiced."},
		{"billed by an invoice of another project", func(t *testing.T, f *importfile.File) {
			e := entryOf(t, f, "te-0029")
			e.Invoice, e.InvoiceLine = "inv-2026-0012", 2
		}, move + "invoice is INV-2026-0012, which does not name the project: an invoice billing time names its " +
			"project."},
		{"billed by a void invoice", func(t *testing.T, f *importfile.File) {
			void := *invoiceOf(t, f, "inv-2026-0015")
			void.ID, void.Number, void.Customer, void.Project = "inv-harbor-void", "INV-2026-0018", "cus-harbor-pine",
				"prj-harbor-portal"
			void.EarlierLinks = nil
			f.Invoices = append(f.Invoices, void)
			f.Manifest.Counts["invoices"]++
			e := entryOf(t, f, "te-0013")
			e.Invoice, e.InvoiceLine = "inv-harbor-void", 1
		}, portal + "invoice is INV-2026-0018, which is void: a void invoice bills nothing."},
		{"a line the invoice does not have", func(t *testing.T, f *importfile.File) {
			entryOf(t, f, "te-0001").InvoiceLine = 9
		}, intake + "invoice_line is 9, and INV-2026-0012 has 3 lines."},
		{"a discount's line", func(t *testing.T, f *importfile.File) {
			entryOf(t, f, "te-0001").InvoiceLine = 3
		}, intake + "invoice_line is 3 of INV-2026-0012, a discount: an item bills time."},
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

func TestWriteTheTime(t *testing.T) {
	l := newLab(t)
	alex := *l.alex.ID
	// Time is whoever's the file says, and logged by them unless it says
	// who else did.
	priya := models.Staff{
		Username: "pnair", Name: "Priya Nair", Email: "priya@northwind.example", Role: models.RoleStaff,
		CreatedAt: testNow, UpdatedAt: testNow,
	}
	mustCreate(t, l.db, &priya)
	f := sample(t)
	for _, id := range []string{"te-0013", "te-0014"} {
		entryOf(t, f, id).Staff = "pnair"
	}
	entryOf(t, f, "te-0014").CreatedBy = "alex"
	w := l.workOut(t, fileOf(t, f), Choices{}, func(tx *gorm.DB, w *work) {
		entries := map[string]models.TimeEntry{}
		for id, row := range w.ids["time_entries"] {
			var e models.TimeEntry
			if err := tx.Take(&e, row).Error; err != nil {
				t.Fatal(err)
			}
			entries[id] = e
		}
		place := func(table, project string, sortNo int) *uint64 {
			var id uint64
			tx.Table(table).Where("project_id = ? AND sort_no = ?", w.ids["projects"][project], sortNo).
				Pluck("id", &id)
			return &id
		}
		same := func(a, b *uint64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
		intake, billed := entries["te-0001"], w.ids["invoices"]["inv-2026-0012"]
		var lines []models.InvoiceLine
		tx.Where("invoice_id = ?", billed).Order("line_no").Find(&lines)
		if _, err := hex.DecodeString(intake.TimeRef); err != nil || len(intake.TimeRef) != 32 ||
			entries["te-0002"].TimeRef != intake.TimeRef || len(lines) != 3 || lines[1].TimeRef != intake.TimeRef ||
			lines[0].TimeRef != "" || lines[2].TimeRef != "" {
			t.Errorf("the intake's time carries %q and %q, its lines %+v", intake.TimeRef,
				entries["te-0002"].TimeRef, lines)
		}
		if intake.InvoiceID == nil || *intake.InvoiceID != billed || intake.StaffID != alex ||
			intake.CreatedByID != alex || !same(intake.TaskID, place("project_tasks", "prj-kestrel-intake", 1)) ||
			intake.MilestoneID != nil || !intake.Billable || intake.WorkedOn != "2026-11-12" || intake.Minutes != 120 ||
			intake.Note != "Form layout" || !intake.CreatedAt.Equal(time.Date(2026, 11, 12, 22, 30, 0, 0, time.UTC)) ||
			!intake.UpdatedAt.Equal(testNow) {
			t.Errorf("the intake's time: %+v", intake)
		}
		design := place("project_milestones", "prj-copperline-fleet", 1)
		if e := entries["te-0003"]; !same(e.MilestoneID, design) || e.TaskID != nil || e.InvoiceID != nil ||
			e.TimeRef != "" {
			t.Errorf("the design's time: %+v", e)
		}
		if e := entries["te-0011"]; !same(e.MilestoneID, design) ||
			!same(e.TaskID, place("project_tasks", "prj-copperline-fleet", 1)) {
			t.Errorf("the design review's time: %+v", e)
		}
		if e := entries["te-0031"]; e.ProjectID != nil || e.TaskID != nil || e.Billable || e.InvoiceID != nil {
			t.Errorf("the calls: %+v", e)
		}
		if a, b := entries["te-0013"], entries["te-0014"]; a.StaffID != priya.ID || a.CreatedByID != priya.ID ||
			b.StaffID != priya.ID || b.CreatedByID != alex {
			t.Errorf("Priya's time: %+v, %+v", a, b)
		}
		var told, timers int64
		tx.Model(&models.Project{}).Where("budget_told_at IS NOT NULL").Count(&told)
		tx.Model(&models.Timer{}).Count(&timers)
		if len(entries) != 35 || len(w.wrote["time_entries"]) != 35 || told != 0 || timers != 0 {
			t.Errorf("%d entries, %d noted, %d projects told, %d timers", len(entries), len(w.wrote["time_entries"]),
				told, timers)
		}
	})
	if got := said(w); got != "" {
		t.Errorf("problems:\n%s", got)
	}
}

// Imported time is the project's as the time BillCycle logs and invoices
// is: what an invoice billed is counted invoiced, is never offered to
// invoice again and is refused if asked for, and comes free once the
// invoice is voided; what none billed is offered, at the project's rate.
func TestImportedTimeOnItsProject(t *testing.T) {
	l := newLab(t)
	imp := l.imported(t)
	ctx := context.Background()
	clock := func() time.Time { return testNow }
	log := testsupport.Logger()
	rates := taxes.New(l.db, l.rules, taxes.Options{Now: clock}, log)
	bills := invoices.New(l.db, l.rules, rates, invoices.Sending{}, invoices.Options{Now: clock}, log)
	svc := projects.New(l.db, l.rules, projects.Options{Now: clock, Invoices: bills}, log)

	intake, billed := l.idOf(t, imp, "projects", "prj-kestrel-intake"), l.idOf(t, imp, "invoices", "inv-2026-0012")
	one, err := svc.Get(ctx, intake)
	if err != nil {
		t.Fatal(err)
	}
	var entries []models.TimeEntry
	if err := l.db.Where("project_id = ?", intake).Order("id").Find(&entries).Error; err != nil {
		t.Fatal(err)
	}
	if got := one.TimeStanding(entries); got != (projects.TimeStanding{InvoicedMinutes: 210, InvoicedAmount: 47250}) ||
		len(one.Invoices) != 1 || one.Invoices[0].ID != billed || one.Billed[billed] != 47250 {
		t.Errorf("the intake stands at %+v, billed %v", got, one.Billed)
	}
	free, err := svc.Unbilled(ctx, intake)
	if err != nil || len(free.Entries) != 0 {
		t.Errorf("offered again: %+v, %v", free, err)
	}
	_, err = svc.InvoiceTime(ctx, l.alex, intake, projects.TimeInput{Entries: []uint64{entries[0].ID}})
	if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeConflict {
		t.Errorf("invoicing the intake's time again: %v", err)
	}

	portal := l.idOf(t, imp, "projects", "prj-harbor-portal")
	free, err = svc.Unbilled(ctx, portal)
	if err != nil || len(free.Entries) != 5 || free.Entries[0].WorkedOn != "2026-12-04" ||
		free.Entries[0].Amount != models.TimeAmount(180, 13500) || free.Line != "Web development" {
		t.Errorf("the portal offers %+v, %v", free, err)
	}

	if _, err := bills.Void(ctx, l.alex, "INV-2026-0012", "Billed the wrong hours.", "INV-2026-0012"); err != nil {
		t.Fatal(err)
	}
	if free, err = svc.Unbilled(ctx, intake); err != nil || len(free.Entries) != 2 {
		t.Errorf("voided, the intake offers %+v, %v", free, err)
	}
}

// A project whose time had reached 80% of its budget by the import is taken
// as told, so the time logged next tells its lead nothing; one short of it
// tells them as BillCycle's own does, once the time logged gets there.
func TestTheBudgetAtTheImport(t *testing.T) {
	for _, tc := range []struct {
		name   string
		budget int
		// more is how much longer the survey took than the sample has it,
		// for 315 minutes on the move in all.
		more   int
		told   bool
		emails int
	}{
		{"past 80%", 390, 0, true, 0},
		{"at 80%", 400, 5, true, 0},
		{"short of 80%", 400, 0, false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			f := sample(t)
			projectOf(t, f, "prj-kestrel-move").BudgetMinutes = tc.budget
			entryOf(t, f, "te-0012").Minutes += tc.more
			f.Manifest.Totals.TimeEntries.Minutes += tc.more
			imp := l.importedFrom(t, fileOf(t, f))
			move := l.idOf(t, imp, "projects", "prj-kestrel-move")
			var p models.Project
			if err := l.db.Take(&p, move).Error; err != nil {
				t.Fatal(err)
			}
			if told := p.BudgetToldAt != nil && p.BudgetToldAt.Equal(testNow); told != tc.told {
				t.Errorf("told at %v", p.BudgetToldAt)
			}
			var sent queued
			clock := func() time.Time { return testNow }
			tk := timekeeping.New(l.db, l.rules, &sent, timekeeping.Options{Now: clock}, testsupport.Logger())
			if _, err := tk.Log(context.Background(), timekeeping.Who{ID: *l.alex.ID, Name: l.alex.Name},
				timekeeping.Input{WorkedOn: "2026-12-08", Project: &move, Minutes: 15, Billable: true}); err != nil {
				t.Fatal(err)
			}
			if len(sent) != tc.emails || (tc.emails > 0 && sent[0].Template != mailer.TemplateProjectBudget) {
				t.Errorf("sent %+v", sent)
			}
		})
	}
}

// Time on no project may be logged by hand before the import, and the
// import's total is of the time it brings alone.
func TestTimeLoggedBeforeTheImport(t *testing.T) {
	l := newLab(t)
	mustCreate(t, l.db, &models.TimeEntry{
		StaffID: *l.alex.ID, WorkedOn: "2026-12-07", Minutes: 45, Note: "Setting up", CreatedByID: *l.alex.ID,
		CreatedAt: testNow, UpdatedAt: testNow,
	})
	imp := l.imported(t)
	if n := l.rows(t, "time_entries"); n != 36 {
		t.Fatalf("%d entries", n)
	}
	if _, err := l.svc.Undo(context.Background(), l.alex, imp.ID); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	l.want(t, imp.ID, models.ImportUndone)
	if n := l.rows(t, "time_entries"); n != 1 {
		t.Errorf("%d entries after the undo", n)
	}
}

func TestTheTimeTotal(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	f.Manifest.Totals.TimeEntries.Minutes = 6400
	w := l.workOut(t, fileOf(t, f), Choices{}, nil)
	if got, want := said(w), "manifest.json: totals.time_entries.minutes is 6400, and the time imported comes to "+
		"6405 minutes."; got != want {
		t.Errorf("said %q,\nwant %q", got, want)
	}
	// Time left out is not added up.
	w = l.workOut(t, fileOf(t, f), Choices{Leave: []string{"time_entries"}}, nil)
	if got := said(w); got != "" {
		t.Errorf("left out, said %q", got)
	}
}

func TestWritingTimeFails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fault testsupport.Fault
	}{
		{"an entry", testsupport.Fault{Op: testsupport.Create, Table: "time_entries"}},
		// The first sum of the time is where it stood before the import.
		{"adding it up", testsupport.Fault{Op: testsupport.Row, Table: "time_entries", After: 1}},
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
