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

package invoices_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// The references the office move's two lines carry, as the projects
// service makes them: random, in hexadecimal.
const (
	refSurvey = "5e1b42c68d9e0a1b2c3d4e5f0f3c9a7d"
	refPhones = "a1b2c3d4e5f60718293a4b5c6d7e8f90"
)

// office is a project of a customer's by the hour at $125.00, with nine and
// a quarter hours logged on it: three and two by Sam Ortiz on the survey,
// and four and a quarter by Priya Nair on the phones, kept as the projects
// and the time services would have them; and a fixed price of theirs with
// a milestone.
type office struct {
	project   models.Project
	entries   []models.TimeEntry
	fixed     models.Project
	milestone models.ProjectMilestone
}

func (w *world) office(t *testing.T, c *models.Customer) *office {
	t.Helper()
	o := &office{
		project: models.Project{
			CustomerID: &c.ID, Name: "Office move, network and phones", Billing: models.ProjectHourly,
			Currency: "USD", Rate: 12500, StartedOn: "2026-11-23", Status: models.ProjectActive,
			CreatedBy: "Sam Ortiz", CreatedAt: w.clock, UpdatedAt: w.clock,
		},
		fixed: models.Project{
			CustomerID: &c.ID, Name: "Website rebuild", Billing: models.ProjectFixed, Currency: "USD",
			StartedOn: "2026-11-02", Status: models.ProjectActive, CreatedBy: "Sam Ortiz", CreatedAt: w.clock,
			UpdatedAt: w.clock,
		},
	}
	for _, p := range []*models.Project{&o.project, &o.fixed} {
		if err := w.db.Create(p).Error; err != nil {
			t.Fatal(err)
		}
	}
	o.milestone = models.ProjectMilestone{
		ProjectID: o.fixed.ID, Name: "Design approved", Amount: 400000, DueOn: "2026-12-15", SortNo: 1,
		CreatedAt: w.clock,
	}
	if err := w.db.Create(&o.milestone).Error; err != nil {
		t.Fatal(err)
	}
	people := map[string]uint64{}
	for _, name := range []string{"Sam Ortiz", "Priya Nair"} {
		key := strings.ToLower(strings.Fields(name)[0])
		m := models.Staff{Username: key, Name: name, Email: key + "@fjordworks.example", Role: models.RoleStaff,
			CreatedAt: w.clock, UpdatedAt: w.clock}
		if err := w.db.Create(&m).Error; err != nil {
			t.Fatal(err)
		}
		people[name] = m.ID
	}
	for _, e := range []struct {
		who, on string
		minutes int
	}{{"Sam Ortiz", "2026-11-23", 180}, {"Sam Ortiz", "2026-11-24", 120}, {"Priya Nair", "2026-11-25", 255}} {
		entry := models.TimeEntry{
			StaffID: people[e.who], ProjectID: &o.project.ID, WorkedOn: e.on, Minutes: e.minutes, Billable: true,
			CreatedByID: people[e.who], CreatedAt: w.clock, UpdatedAt: w.clock,
		}
		if err := w.db.Create(&entry).Error; err != nil {
			t.Fatal(err)
		}
		o.entries = append(o.entries, entry)
	}
	return o
}

// work is the office move's time as the projects service bills it: a line
// for Sam Ortiz's survey, five hours, and one for Priya Nair's phones, four
// and a quarter.
func (o *office) work() invoices.Work {
	return invoices.Work{
		Project: o.project.ID, Name: o.project.Name, Currency: "USD",
		Lines: []models.InvoiceLine{
			{LineNo: 1, Kind: models.LineItem, Description: "Survey new office", Details: "Office move (time from the project)",
				Quantity: models.Hours(300), UnitPrice: 12500, TimeRef: refSurvey},
			{LineNo: 2, Kind: models.LineItem, Description: "Move day: network and phones",
				Details: "Office move (time from the project)", Quantity: models.Hours(255), UnitPrice: 12500,
				TimeRef: refPhones},
		},
		Details: map[string]any{"project": o.project.Name, "minutes": 555},
	}
}

// bill drafts the office move's time for c, marking each entry with its
// line's reference in the same transaction, as the projects service does,
// and returns the draft as the editor opens it.
func (w *world) bill(t *testing.T, c *models.Customer, o *office) *invoices.Draft {
	t.Helper()
	var id uint64
	err := db.WithTx(t.Context(), w.db, db.DefaultRetries, func(tx *gorm.DB) error {
		inv, err := w.svc.DraftWork(t.Context(), tx, sam, *c, o.work())
		if err != nil {
			return err
		}
		id = inv.ID
		return w.mark(tx, id, o.entries[:2], refSurvey, o.entries[2:], refPhones)
	})
	if err != nil {
		t.Fatalf("draft the office move's time: %v", err)
	}
	d, err := w.svc.Get(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// mark puts entries on the invoice with id under their lines' references,
// given in turn after each group of entries.
func (w *world) mark(tx *gorm.DB, id uint64, groups ...any) error {
	for i := 0; i < len(groups); i += 2 {
		var ids []uint64
		for _, e := range groups[i].([]models.TimeEntry) {
			ids = append(ids, e.ID)
		}
		if err := tx.Model(&models.TimeEntry{}).Where("id IN ?", ids).
			Updates(map[string]any{"invoice_id": id, "time_ref": groups[i+1]}).Error; err != nil {
			return err
		}
	}
	return nil
}

// billed is where each of the office move's entries stands: free, or on
// the invoice it is on under the reference it carries.
func (w *world) billed(t *testing.T, o *office) []string {
	t.Helper()
	var rows []models.TimeEntry
	if err := w.db.Where("project_id = ?", o.project.ID).Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range rows {
		if e.InvoiceID == nil {
			out = append(out, "free"+e.TimeRef)
			continue
		}
		out = append(out, fmt.Sprintf("on %d %s", *e.InvoiceID, e.TimeRef))
	}
	return out
}

// input is d as the editor sends it back, each line with the reference it
// carries.
func input(d *invoices.Draft) invoices.Input {
	in := invoices.Input{
		Customer: d.Customer.Slug, SendTo: d.Invoice.SendTo, Title: d.Invoice.Title, IssuedOn: d.Invoice.IssuedOn,
		TermsDays: d.Invoice.TermsDays, DueOn: d.Invoice.DueOn, Note: d.Invoice.Note, TermsText: d.Invoice.TermsText,
	}
	for _, l := range d.Lines {
		in.Lines = append(in.Lines, invoices.LineInput{
			Kind: l.Kind, Description: l.Description, Details: l.Details, Quantity: l.Quantity, UnitPrice: l.UnitPrice,
			Taxable: l.Taxable, DiscountPercent: l.DiscountPercent, DiscountAmount: l.DiscountAmount, TimeRef: l.TimeRef,
		})
	}
	return in
}

// A project's time is drafted to its customer as a new invoice of its own:
// dated today and due by the customer's terms, to every address their
// invoices go to, titled by the project and kept with it; each line keeps
// the reference its entries carry, and the trail says what it billed. The
// draft then says whose project it bills, the minutes each line bills, and
// who logged them.
func TestDraftWork(t *testing.T) {
	w := newWorld(t)
	c := w.kestrel(t)
	o := w.office(t, c)
	d := w.bill(t, c, o)
	inv := d.Invoice
	if inv.Status != models.InvoiceDraft || inv.ProjectID == nil || *inv.ProjectID != o.project.ID ||
		inv.Title != "Office move, network and phones" || inv.IssuedOn != today || inv.TermsDays != 30 ||
		inv.DueOn != "2027-01-07" || !slices.Equal(inv.SendTo, []string{c.Email}) || inv.CreatedBy != "Sam Ortiz" ||
		inv.Total != 115625 || inv.Number != nil {
		t.Errorf("drafted %+v", inv)
	}
	if got := []string{d.Lines[0].TimeRef, d.Lines[1].TimeRef}; !slices.Equal(got, []string{refSurvey, refPhones}) {
		t.Errorf("the lines carry %v", got)
	}
	if got := lineWords(d.Lines); !slices.Equal(got, []string{
		"1 item Survey new office 62500", "2 item Move day: network and phones 53125",
	}) {
		t.Errorf("lines %v", got)
	}
	if d.Project == nil || d.Project.ID != o.project.ID || d.Time[refSurvey] != 300 || d.Time[refPhones] != 255 ||
		len(d.Time) != 2 || !slices.Equal(d.LoggedBy, []string{"Priya Nair", "Sam Ortiz"}) {
		t.Errorf("the draft bills %v of %+v, logged by %v", d.Time, d.Project, d.LoggedBy)
	}
	if got := w.billed(t, o); !slices.Equal(got, []string{
		fmt.Sprintf("on %d ", inv.ID) + refSurvey, fmt.Sprintf("on %d ", inv.ID) + refSurvey,
		fmt.Sprintf("on %d ", inv.ID) + refPhones,
	}) {
		t.Errorf("the time stands %v", got)
	}
	e := w.last(t)
	if e.Action != invoices.ActionDraftMade || e.Actor != "Sam Ortiz" || *e.Customer != c.ID ||
		said(t, e.Details) != `{"currency":"USD","minutes":555,"project":"Office move, network and phones",`+
			`"title":"Office move, network and phones","total":115625}` {
		t.Errorf("recorded %+v", e)
	}
}

// A project's work is not drafted in a currency its customer is not billed
// in, nor onto more lines than an invoice has.
func TestDraftWorkRefuses(t *testing.T) {
	tests := []struct {
		name string
		work func(o *office) invoices.Work
		code apierr.Code
	}{
		{"priced in another currency", func(o *office) invoices.Work {
			w := o.work()
			w.Currency = "CAD"
			return w
		}, apierr.CodeConflict},
		{"a line for each of more entries than an invoice has lines", func(o *office) invoices.Work {
			w := o.work()
			for len(w.Lines) <= 200 {
				w.Lines = append(w.Lines, w.Lines[0])
			}
			return w
		}, apierr.CodeValidation},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.kestrel(t)
			o := w.office(t, c)
			before := w.snapshot(t)
			err := db.WithTx(t.Context(), w.db, db.DefaultRetries, func(tx *gorm.DB) error {
				_, err := w.svc.DraftWork(t.Context(), tx, sam, *c, tt.work(o))
				return err
			})
			if !coded(err, tt.code) {
				t.Fatalf("err = %v, want %s", err, tt.code)
			}
			if w.snapshot(t) != before {
				t.Error("the refusal changed something")
			}
		})
	}
}

// The references a draft's lines carry survive each save: the same draft
// saved again is left as it was; a quantity changed by hand keeps the time
// its line bills; a line taken off frees its time, and the last taken off
// leaves the draft a project's no more.
func TestTimeSurvivesSaves(t *testing.T) {
	w := newWorld(t)
	c := w.kestrel(t)
	o := w.office(t, c)
	d := w.bill(t, c, o)
	on := fmt.Sprintf("on %d ", d.Invoice.ID)

	again, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, input(d))
	if err != nil {
		t.Fatal(err)
	}
	if !again.Invoice.UpdatedAt.Equal(d.Invoice.UpdatedAt) || again.Time[refSurvey] != 300 {
		t.Errorf("saved as it was, the draft changed: %+v, time %v", again.Invoice, again.Time)
	}

	in := input(d)
	in.Lines[0].Quantity = 4000
	in.Lines = append(in.Lines, invoices.LineInput{Description: "Cabling", Quantity: 1000, UnitPrice: 30000})
	changed, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	if changed.Lines[0].TimeRef != refSurvey || changed.Lines[0].Quantity != 4000 || changed.Lines[2].TimeRef != "" ||
		changed.Time[refSurvey] != 300 {
		t.Errorf("after a quantity changed by hand, lines %+v, time %v", changed.Lines, changed.Time)
	}
	if got := w.billed(t, o); !slices.Equal(got, []string{on + refSurvey, on + refSurvey, on + refPhones}) {
		t.Errorf("after a quantity changed by hand, the time stands %v", got)
	}

	in = input(changed)
	in.Lines = slices.Delete(in.Lines, 0, 1)
	took, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	if got := w.billed(t, o); !slices.Equal(got, []string{"free", "free", on + refPhones}) {
		t.Errorf("after the survey's line was taken off, the time stands %v", got)
	}
	if took.Invoice.ProjectID == nil || len(took.Time) != 1 || !slices.Equal(took.LoggedBy, []string{"Priya Nair"}) {
		t.Errorf("after the survey's line was taken off, %+v bills %v by %v", took.Invoice, took.Time, took.LoggedBy)
	}

	in = input(took)
	in.Lines = slices.Delete(in.Lines, 0, 1)
	last, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	if got := w.billed(t, o); !slices.Equal(got, []string{"free", "free", "free"}) {
		t.Errorf("after the last time's line was taken off, the time stands %v", got)
	}
	if last.Invoice.ProjectID != nil || last.Project != nil || len(last.Time) != 0 {
		t.Errorf("after the last time's line was taken off, the draft is %+v, of %+v", last.Invoice, last.Project)
	}
}

// Only the references a draft's lines carried come back on them, each on
// one line: a new draft carries none, as no time is on it yet.
func TestForeignRefsAreRefused(t *testing.T) {
	tests := []struct {
		name  string
		edit  func(in *invoices.Input)
		field string
	}{
		{"a reference the draft never had", func(in *invoices.Input) { in.Lines[1].TimeRef = strings.Repeat("f", 32) },
			"lines.1.time_ref"},
		{"one reference on two lines", func(in *invoices.Input) { in.Lines[1].TimeRef = refSurvey }, "lines.1.time_ref"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.kestrel(t)
			o := w.office(t, c)
			d := w.bill(t, c, o)
			before := w.snapshot(t)
			in := input(d)
			tt.edit(&in)
			_, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, in)
			if e, field := refusal(t, err); e.Code != apierr.CodeValidation || field != tt.field {
				t.Errorf("refused %v under %q, want %s", err, field, tt.field)
			}
			if w.snapshot(t) != before {
				t.Error("the refusal changed something")
			}
		})
	}
	t.Run("a new draft", func(t *testing.T) {
		w := newWorld(t)
		c := w.kestrel(t)
		in := invoices.Input{Customer: c.Slug, IssuedOn: today, Lines: []invoices.LineInput{
			{Description: "Survey", Quantity: 1000, UnitPrice: 12500, TimeRef: refSurvey},
		}}
		_, err := w.svc.Create(t.Context(), sam, in)
		if e, field := refusal(t, err); e.Code != apierr.CodeValidation || field != "lines.0.time_ref" {
			t.Errorf("refused %v under %q", err, field)
		}
	})
}

// A draft billing a project's work stays its customer's.
func TestAProjectsDraftKeepsItsCustomer(t *testing.T) {
	w := newWorld(t)
	c := w.kestrel(t)
	other := w.customer(t, "Harbor Dental", "Montpelier", "VT")
	d := w.bill(t, c, w.office(t, c))
	in := input(d)
	in.Customer = other.Slug
	_, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, in)
	if e, field := refusal(t, err); e.Code != apierr.CodeValidation || field != "customer" {
		t.Errorf("refused %v under %q", err, field)
	}
}

// Deleting a draft frees what it billed of projects: its time, and its
// milestone, which may be invoiced again. Another draft's stays on it.
func TestDeleteFreesTheWork(t *testing.T) {
	w := newWorld(t)
	c := w.kestrel(t)
	o := w.office(t, c)
	d := w.bill(t, c, o)
	ms := w.billMilestone(t, c, o)
	for _, id := range []uint64{d.Invoice.ID, ms} {
		if err := w.svc.Delete(t.Context(), sam, id); err != nil {
			t.Fatal(err)
		}
	}
	if got := w.billed(t, o); !slices.Equal(got, []string{"free", "free", "free"}) {
		t.Errorf("the time stands %v", got)
	}
	var m models.ProjectMilestone
	w.db.Take(&m, o.milestone.ID)
	if m.InvoiceID != nil {
		t.Errorf("the milestone is still on invoice %d", *m.InvoiceID)
	}
}

// billMilestone drafts o's milestone for c, marking it billed by the draft,
// and returns the draft's ID.
func (w *world) billMilestone(t *testing.T, c *models.Customer, o *office) uint64 {
	t.Helper()
	var id uint64
	err := db.WithTx(t.Context(), w.db, db.DefaultRetries, func(tx *gorm.DB) error {
		inv, err := w.svc.DraftWork(t.Context(), tx, audit.System, *c, invoices.Work{
			Project: o.fixed.ID, Name: o.fixed.Name, Currency: "USD",
			Lines: []models.InvoiceLine{{LineNo: 1, Kind: models.LineItem, Description: o.milestone.Name,
				Quantity: 1000, UnitPrice: o.milestone.Amount, TimeRef: o.milestone.Ref()}},
			Details: map[string]any{"project": o.fixed.Name, "milestone": o.milestone.Name},
		})
		if err != nil {
			return err
		}
		id = inv.ID
		return tx.Model(&models.ProjectMilestone{}).Where("id = ?", o.milestone.ID).Update("invoice_id", id).Error
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// A milestone's line taken off its draft frees the milestone, as a line of
// time frees its time.
func TestTakingAMilestonesLineOffFreesIt(t *testing.T) {
	w := newWorld(t)
	c := w.kestrel(t)
	o := w.office(t, c)
	id := w.billMilestone(t, c, o)
	d, err := w.svc.Get(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if d.Lines[0].TimeRef != o.milestone.Ref() || d.Project == nil || d.Project.ID != o.fixed.ID || len(d.Time) != 0 {
		t.Fatalf("the milestone's draft is %+v of %+v", d.Lines, d.Project)
	}
	in := input(d)
	in.Lines[0].TimeRef = ""
	in.Lines[0].Description = "Design, as agreed"
	if _, err := w.svc.Change(t.Context(), sam, id, in); err != nil {
		t.Fatal(err)
	}
	var m models.ProjectMilestone
	w.db.Take(&m, o.milestone.ID)
	if m.InvoiceID != nil {
		t.Errorf("the milestone is still on invoice %d", *m.InvoiceID)
	}
}

// Sending marks the time invoiced: it stays on the invoice, under the
// references its lines keep as they are worked out again. Voiding the
// invoice frees it to be invoiced again; a credit note leaves it invoiced.
func TestSendingMarksAndVoidingFrees(t *testing.T) {
	w := newWorld(t)
	c := w.kestrel(t)
	o := w.office(t, c)
	d := w.bill(t, c, o)
	sent := w.send(t, d, c.Email)
	if sent.Invoice.Status != models.InvoiceDue || sent.Lines[0].TimeRef != refSurvey ||
		sent.Lines[1].TimeRef != refPhones {
		t.Fatalf("sent %+v with lines %+v", sent.Invoice, sent.Lines)
	}
	on := fmt.Sprintf("on %d ", d.Invoice.ID)
	if got := w.billed(t, o); !slices.Equal(got, []string{on + refSurvey, on + refSurvey, on + refPhones}) {
		t.Errorf("once sent, the time stands %v", got)
	}
	number := *sent.Invoice.Number
	if _, err := w.svc.Void(t.Context(), sam, number, "Billed at the wrong rate.", number); err != nil {
		t.Fatal(err)
	}
	if got := w.billed(t, o); !slices.Equal(got, []string{"free", "free", "free"}) {
		t.Errorf("once voided, the time stands %v", got)
	}
}

// Time from a project goes under a draft's own lines, the draft then kept
// with the project and worked out again, and the trail says what came onto
// it and what the draft came to before.
func TestAddWork(t *testing.T) {
	w := newWorld(t)
	c := w.kestrel(t)
	o := w.office(t, c)
	w.product(t, "design-day", "Design, one day", 120000, false)
	d := w.make(t, redesign(c))
	var added *models.Invoice
	err := db.WithTx(t.Context(), w.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var err error
		if added, err = w.svc.AddWork(t.Context(), tx, sam, d.Invoice.ID, *c, o.work()); err != nil {
			return err
		}
		return w.mark(tx, added.ID, o.entries[:2], refSurvey, o.entries[2:], refPhones)
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := w.svc.Get(t.Context(), d.Invoice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Invoice.ProjectID == nil || *got.Invoice.ProjectID != o.project.ID || got.Invoice.Total != 219600+115625 ||
		len(got.Lines) != 5 || got.Lines[3].LineNo != 4 || got.Lines[3].TimeRef != refSurvey ||
		got.Lines[4].TimeRef != refPhones || got.Time[refPhones] != 255 {
		t.Errorf("the draft is %+v, with lines %v", got.Invoice, lineWords(got.Lines))
	}
	e := w.last(t)
	if e.Action != invoices.ActionDraftChanged || said(t, e.Details) != `{"currency":"USD","minutes":555,`+
		`"project":"Office move, network and phones","title":"Website redesign","total":335225,"total_before":219600}` {
		t.Errorf("recorded %+v", e)
	}
}

// Time goes only onto a draft of its project's customer, in the currency of
// its rate, that bills no other project's work, and that could be saved: a
// sent invoice, or one with a send waiting, is refused.
func TestAddWorkRefuses(t *testing.T) {
	tests := []struct {
		name  string
		draft func(t *testing.T, w *world, c *models.Customer, o *office) uint64
		work  func(o *office) invoices.Work
		code  apierr.Code
	}{
		{"another customer's draft", func(t *testing.T, w *world, _ *models.Customer, _ *office) uint64 {
			return w.make(t, redesign(w.customer(t, "Harbor Dental", "Montpelier", "VT"))).Invoice.ID
		}, nil, apierr.CodeValidation},
		{"priced in another currency", func(t *testing.T, w *world, c *models.Customer, _ *office) uint64 {
			return w.make(t, redesign(c)).Invoice.ID
		}, func(o *office) invoices.Work {
			work := o.work()
			work.Currency = "CAD"
			return work
		}, apierr.CodeConflict},
		{"a draft of another project's", func(t *testing.T, w *world, c *models.Customer, o *office) uint64 {
			return w.billMilestone(t, c, o)
		}, nil, apierr.CodeConflict},
		{"a sent invoice", func(t *testing.T, w *world, c *models.Customer, _ *office) uint64 {
			return w.send(t, w.make(t, redesign(c)), c.Email).Invoice.ID
		}, nil, apierr.CodeConflict},
		{"a draft with a send waiting", func(t *testing.T, w *world, c *models.Customer, _ *office) uint64 {
			return w.schedule(t, w.make(t, redesign(c)), "2026-12-09T08:00", c.Email).Invoice.ID
		}, nil, apierr.CodeConflict},
		{"more lines than an invoice has", func(t *testing.T, w *world, c *models.Customer, _ *office) uint64 {
			return w.make(t, redesign(c)).Invoice.ID
		}, func(o *office) invoices.Work {
			work := o.work()
			for len(work.Lines) <= 198 {
				work.Lines = append(work.Lines, work.Lines[0])
			}
			return work
		}, apierr.CodeValidation},
		{"no draft at all", func(*testing.T, *world, *models.Customer, *office) uint64 { return 999 }, nil,
			apierr.CodeNotFound},
		{"less than the deposit it takes off", func(t *testing.T, w *world, c *models.Customer, _ *office) uint64 {
			id := w.make(t, redesign(c)).Invoice.ID
			if err := w.db.Model(&models.Invoice{}).Where("id = ?", id).Update("deposit", 100_000_000).Error; err != nil {
				t.Fatal(err)
			}
			return id
		}, nil, apierr.CodeValidation},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.kestrel(t)
			o := w.office(t, c)
			w.product(t, "design-day", "Design, one day", 120000, false)
			id := tt.draft(t, w, c, o)
			work := o.work()
			if tt.work != nil {
				work = tt.work(o)
			}
			before := w.snapshot(t)
			err := db.WithTx(t.Context(), w.db, db.DefaultRetries, func(tx *gorm.DB) error {
				_, err := w.svc.AddWork(t.Context(), tx, sam, id, *c, work)
				return err
			})
			if !coded(err, tt.code) {
				t.Fatalf("err = %v, want %s", err, tt.code)
			}
			if w.snapshot(t) != before {
				t.Error("the refusal changed something")
			}
		})
	}
}

// Each statement drafting, adding, freeing and reading a project's work
// sends, failed in turn, is an error that says what was being done, and
// leaves the invoices, the time and the trail as they were.
func TestEveryProjectWorkStatementThatFailsChangesNothing(t *testing.T) {
	// A call readies what it needs, and returns what the fault then fails.
	type call func(t *testing.T, w *world, c *models.Customer, o *office, d *invoices.Draft) func() error
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	op := func(o testsupport.Op, table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: o, Table: table, After: after}
	}
	inTx := func(t *testing.T, w *world, do func(tx *gorm.DB) error) error {
		return db.WithTx(t.Context(), w.db, db.DefaultRetries, do)
	}
	draft := func(t *testing.T, w *world, c *models.Customer, o *office, _ *invoices.Draft) func() error {
		return func() error {
			return inTx(t, w, func(tx *gorm.DB) error {
				_, err := w.svc.DraftWork(t.Context(), tx, sam, *c, o.work())
				return err
			})
		}
	}
	add := func(t *testing.T, w *world, c *models.Customer, o *office, _ *invoices.Draft) func() error {
		id := w.make(t, invoices.Input{Customer: c.Slug, IssuedOn: today, Lines: []invoices.LineInput{
			{Description: "Cabling", Quantity: 1000, UnitPrice: 30000},
		}}).Invoice.ID
		return func() error {
			return inTx(t, w, func(tx *gorm.DB) error {
				_, err := w.svc.AddWork(t.Context(), tx, sam, id, *c, o.work())
				return err
			})
		}
	}
	takeOff := func(t *testing.T, w *world, _ *models.Customer, _ *office, d *invoices.Draft) func() error {
		in := input(d)
		in.Lines = in.Lines[1:]
		return func() error {
			_, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, in)
			return err
		}
	}
	takeMilestoneOff := func(t *testing.T, w *world, c *models.Customer, o *office, _ *invoices.Draft) func() error {
		id := w.billMilestone(t, c, o)
		return func() error {
			_, err := w.svc.Change(t.Context(), sam, id, invoices.Input{Customer: c.Slug, IssuedOn: today,
				Lines: []invoices.LineInput{{Description: "Design", Quantity: 1000, UnitPrice: 400000}}})
			return err
		}
	}
	del := func(t *testing.T, w *world, _ *models.Customer, _ *office, d *invoices.Draft) func() error {
		return func() error { return w.svc.Delete(t.Context(), sam, d.Invoice.ID) }
	}
	void := func(t *testing.T, w *world, c *models.Customer, _ *office, d *invoices.Draft) func() error {
		number := *w.send(t, d, c.Email).Invoice.Number
		return func() error {
			_, err := w.svc.Void(t.Context(), sam, number, "Billed at the wrong rate.", number)
			return err
		}
	}
	get := func(t *testing.T, w *world, _ *models.Customer, _ *office, d *invoices.Draft) func() error {
		return func() error {
			_, err := w.svc.Get(t.Context(), d.Invoice.ID)
			return err
		}
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    call
		says  string
	}{
		{"draft: the rates", q("tax_regions", 0), draft, "find the tax rates"},
		{"draft: the invoice", op(testsupport.Create, "invoices", 0), draft, "draft the project's invoice"},
		{"draft: its lines", op(testsupport.Create, "invoice_lines", 0), draft, "write the draft's lines"},
		{"draft: the trail", op(testsupport.Create, "activity", 0), draft, "record invoices.draft_made"},
		{"add: the rates", q("tax_regions", 0), add, "find the tax rates"},
		{"add: the lines", q("invoice_lines", 0), add, "read the invoice's lines"},
		{"add: saving the draft", op(testsupport.Update, "invoices", 0), add, "save the draft"},
		{"add: clearing its lines", op(testsupport.Delete, "invoice_lines", 0), add, "clear the draft's lines"},
		{"add: writing them", op(testsupport.Create, "invoice_lines", 0), add, "write the draft's lines"},
		{"add: the trail", op(testsupport.Create, "activity", 0), add, "record invoices.draft_changed"},
		{"taking time off", op(testsupport.Update, "time_entries", 0), takeOff, "free the time taken off the draft"},
		{"taking a milestone off", op(testsupport.Update, "project_milestones", 0), takeMilestoneOff,
			"free the milestones taken off the draft"},
		{"taking time off: the project", q("projects", 0), takeOff, "read the draft's project"},
		{"delete: the time", op(testsupport.Update, "time_entries", 0), del, "free the invoice's time"},
		{"delete: the milestones", op(testsupport.Update, "project_milestones", 0), del,
			"free the invoice's milestones"},
		{"void: the time", op(testsupport.Update, "time_entries", 0), void, "free the invoice's time"},
		{"get: the project", q("projects", 0), get, "read the draft's project"},
		{"get: the time", q("time_entries", 0), get, "read the draft's time"},
		{"get: who logged it", q("staff", 0), get, "read who logged the draft's time"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.kestrel(t)
			o := w.office(t, c)
			do := tt.do(t, w, c, o, w.bill(t, c, o))
			before := w.snapshot(t) + strings.Join(w.billed(t, o), ",")
			w.clock = now.Add(time.Hour)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := do()
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.snapshot(t) + strings.Join(w.billed(t, o), ","); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}
