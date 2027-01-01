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
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/projects"
	"github.com/billcycle/billcycle/testsupport"
)

// A project by the hour is kept for its customer, in their currency, at its
// rate, started today where the business is, under way, and on the trail as
// started by whoever added it. Its page has its customer and lead, and no
// tasks or milestones yet.
func TestAddAProjectByTheHour(t *testing.T) {
	w := newWorld(t)
	kestrel := w.customer(t, "Kestrel Law")
	p := w.add(t, w.hourly(kestrel))

	if p.CustomerID == nil || *p.CustomerID != kestrel.ID || p.Currency != "USD" || p.Rate != 12500 ||
		p.Billing != models.ProjectHourly || p.Status != models.ProjectActive || p.DoneAt != nil {
		t.Errorf("kept %+v, want Kestrel's, by the hour at $125.00, under way", p)
	}
	if p.StartedOn != "2026-12-06" || p.DueOn != "2026-12-18" || *p.BudgetMinutes != 1440 {
		t.Errorf("started %s, due %s, budget %d; want 2026-12-06, 2026-12-18 and 24 hours", p.StartedOn, p.DueOn,
			*p.BudgetMinutes)
	}
	if p.CreatedBy != "Alex Rivera" || p.CreatedByID != w.team["alex"].ID || !p.CreatedAt.Equal(now) {
		t.Errorf("added by %q (%d) at %v, want Alex Rivera now", p.CreatedBy, p.CreatedByID, p.CreatedAt)
	}
	one := w.get(t, p.ID)
	if one.Customer == nil || one.Customer.Slug != "kestrel-law" || one.Lead == nil || one.Lead.Name != "Sam Ortiz" {
		t.Errorf("page: customer %v, lead %v; want Kestrel Law and Sam Ortiz", one.Customer, one.Lead)
	}
	if one.Product != nil || one.Quote != nil || len(one.Tasks) != 0 || len(one.Milestones) != 0 {
		t.Errorf("page: product %v, quote %v, %d tasks, %d milestones; want none of them", one.Product, one.Quote,
			len(one.Tasks), len(one.Milestones))
	}
	rows := w.entries(t)
	if len(rows) != 1 || rows[0].Action != projects.ActionAdded || rows[0].SubjectKind != models.SubjectProject ||
		*rows[0].SubjectID != p.ID || rows[0].CustomerID == nil || *rows[0].CustomerID != kestrel.ID ||
		rows[0].ActorName != "Alex Rivera" {
		t.Fatalf("trail = %+v, want one entry about the project, on Kestrel's activity", rows)
	}
	var details map[string]any
	if err := json.Unmarshal([]byte(rows[0].Details), &details); err != nil {
		t.Fatal(err)
	}
	if details["name"] != "Office move, network and phones" || details["billing"] != "hourly" || details["quote"] != nil {
		t.Errorf("details = %v, want its name and billing, and no quote", details)
	}
}

// A fixed price keeps its milestones in their order, each with its day or
// what it waits for, and has no rate; an internal project has no customer,
// and is kept in the business's currency, on nobody's activity. A project
// with nobody leading it is one too, which an imported one may be.
func TestAddAFixedPriceAndAnInternalProject(t *testing.T) {
	w := newWorld(t)
	copperline := w.customer(t, "Copperline Logistics", func(c *models.Customer) { c.Currency = "CAD" })
	in := w.fixed(copperline)
	in.Rate = 9900
	p := w.add(t, in)
	if p.Rate != 0 || p.Currency != "CAD" {
		t.Errorf("fixed price at %d %s, want no rate, in Copperline's dollars", p.Rate, p.Currency)
	}
	one := w.get(t, p.ID)
	var got []string
	for _, m := range one.Milestones {
		got = append(got, strings.Join([]string{m.Name, m.DueOn, m.WaitsFor, m.Status()}, "|"))
	}
	want := []string{"Design|2026-12-15||scheduled", "Build|2027-01-15||scheduled", "Launch||When it launches|pending"}
	if !slices.Equal(got, want) {
		t.Errorf("milestones = %q, want %q", got, want)
	}

	mine := w.internal()
	mine.Lead = nil
	p = w.add(t, mine)
	if p.CustomerID != nil || p.Currency != "USD" || p.LeadID != nil || p.Billing != models.ProjectInternal {
		t.Errorf("internal kept as %+v, want nobody's, in US dollars, led by nobody", p)
	}
	if one := w.get(t, p.ID); one.Customer != nil || one.Lead != nil {
		t.Errorf("internal page: customer %v, lead %v; want neither", one.Customer, one.Lead)
	}
	rows := w.entries(t)
	if last := rows[len(rows)-1]; last.CustomerID != nil {
		t.Errorf("the internal project's entry concerns customer %d, want none", *last.CustomerID)
	}
}

// What the window sends is checked before anything is kept, and a refusal
// names the field it is about.
func TestTheWindowIsChecked(t *testing.T) {
	w := newWorld(t)
	kestrel := w.customer(t, "Kestrel Law")
	w.customer(t, "Old Mill Bakery", func(c *models.Customer) { c.ArchivedAt = &now })
	tests := []struct {
		name    string
		edit    func(in *projects.Input)
		field   string
		message string
	}{
		{"no name", func(in *projects.Input) { in.Name = "  " }, "name", "A project needs a name."},
		{"a name too long", func(in *projects.Input) { in.Name = strings.Repeat("a", 256) }, "name", ""},
		{"a name that is not text", func(in *projects.Input) { in.Name = "\xff" }, "name", "That is not text."},
		{"billed some other way", func(in *projects.Input) { in.Billing = "monthly" }, "billing", ""},
		{"internal, for a customer", func(in *projects.Input) { in.Billing = models.ProjectInternal }, "customer",
			"An internal project is for nobody: it has no customer."},
		{"for nobody", func(in *projects.Input) { in.Customer = "" }, "customer", "Choose who the project is for."},
		{"for a customer nobody has", func(in *projects.Input) { in.Customer = "nobody" }, "customer",
			`There is no customer "nobody".`},
		{"for an archived customer", func(in *projects.Input) { in.Customer = "old-mill-bakery" }, "customer",
			"Old Mill Bakery is archived: bring them back to start work for them."},
		{"no rate", func(in *projects.Input) { in.Rate = 0 }, "rate", "A project by the hour needs its rate."},
		{"a rate too high", func(in *projects.Input) { in.Rate = 100_000_000_000 }, "rate", ""},
		{"no time to budget", func(in *projects.Input) { in.BudgetMinutes = ptr(0) }, "budget", ""},
		{"a budget too large", func(in *projects.Input) { in.BudgetMinutes = ptr(6_000_001) }, "budget",
			"That is more than a budget can be: 100000 hours at most."},
		{"due on no day", func(in *projects.Input) { in.DueOn = "Dec 18" }, "due_on", "That is not a day."},
		{"led by nobody on the team", func(in *projects.Input) { in.Lead = ptr(uint64(999)) }, "lead", ""},
		{"led by a Viewer", func(in *projects.Input) { in.Lead = w.id("lee") }, "lead",
			"Lee Chen does not log time, so cannot lead a project."},
		{"led by somebody turned off", func(in *projects.Input) { in.Lead = w.id("ana") }, "lead", ""},
		{"a fixed price from a quote", func(in *projects.Input) {
			*in = w.fixed(kestrel)
			in.Quote = "QUO-2026-0089"
		}, "quote", "Only a project billed by the hour starts from a quote."},
		{"a fixed price without milestones", func(in *projects.Input) {
			*in = w.fixed(kestrel)
			in.Milestones = nil
		}, "milestones", "A fixed price is paid in milestones: add the first."},
		{"too many milestones", func(in *projects.Input) {
			*in = w.fixed(kestrel)
			for range 48 {
				in.Milestones = append(in.Milestones, projects.MilestoneInput{Name: "More", Amount: 100, DueOn: "2027-03-01"})
			}
		}, "milestones", "That is too many milestones: 50 at most."},
		{"a milestone with no name", func(in *projects.Input) {
			*in = w.fixed(kestrel)
			in.Milestones[1].Name = ""
		}, "milestones.1.name", "A milestone needs a name."},
		{"a milestone worth nothing", func(in *projects.Input) {
			*in = w.fixed(kestrel)
			in.Milestones[2].Amount = 0
		}, "milestones.2.amount", "A milestone is worth more than nothing."},
		{"a milestone worth too much", func(in *projects.Input) {
			*in = w.fixed(kestrel)
			in.Milestones[0].Amount = 100_000_000_000
		}, "milestones.0.amount", ""},
		{"a milestone on no day", func(in *projects.Input) {
			*in = w.fixed(kestrel)
			in.Milestones[0].DueOn = "soon"
		}, "milestones.0.due_on", "That is not a day."},
		{"a milestone neither dated nor waiting", func(in *projects.Input) {
			*in = w.fixed(kestrel)
			in.Milestones[2].WaitsFor = " "
		}, "milestones.2.waits_for", "Say when it is invoiced: on a day, or once something has happened."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := w.hourly(kestrel)
			tt.edit(&in)
			before := w.snapshot(t)
			_, err := w.svc.Add(t.Context(), w.as("alex"), in)
			refused(t, err, apierr.CodeValidation, tt.field, tt.message)
			if w.snapshot(t) != before {
				t.Error("a refusal changed what is kept")
			}
		})
	}
}

// A milestone with a day is invoiced on it: the words for what it would
// wait for are not kept beside it.
func TestADatedMilestoneWaitsForNothing(t *testing.T) {
	w := newWorld(t)
	in := w.fixed(w.customer(t, "Copperline Logistics"))
	in.Milestones[0].WaitsFor = "Sign-off"
	p := w.add(t, in)
	if m := w.get(t, p.ID).Milestones[0]; m.WaitsFor != "" || m.DueOn != "2026-12-15" {
		t.Errorf("Design kept as %+v, want its day and nothing it waits for", m)
	}
}

// Changing a project saves every field the window sends, names those that
// changed on the trail, and writes nothing when nothing did.
func TestChangeAProject(t *testing.T) {
	w := newWorld(t)
	kestrel := w.customer(t, "Kestrel Law")
	harbor := w.customer(t, "Harbor & Pine Dental", func(c *models.Customer) { c.Currency = "CAD" })
	p := w.add(t, w.hourly(kestrel))
	w.clock = now.Add(time.Hour)

	in := w.hourly(kestrel)
	got, err := w.svc.Change(t.Context(), w.as("sam"), p.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.entries(t)) != 1 || !got.UpdatedAt.Equal(now) {
		t.Errorf("saved as it was: %d entries, updated %v; want the one entry, and unchanged", len(w.entries(t)),
			got.UpdatedAt)
	}

	in.Customer, in.Name, in.Rate, in.BudgetMinutes, in.DueOn, in.Lead = harbor.Slug, "Patient portal", 13500, nil,
		"", w.id("priya")
	got, err = w.svc.Change(t.Context(), w.as("sam"), p.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	if *got.CustomerID != harbor.ID || got.Currency != "CAD" || got.Rate != 13500 || got.BudgetMinutes != nil ||
		got.DueOn != "" || *got.LeadID != w.team["priya"].ID || !got.UpdatedAt.Equal(w.clock) {
		t.Errorf("changed to %+v, want Harbor's, in their dollars, at $135.00, no budget or day, led by Priya", got)
	}
	rows := w.entries(t)
	last := rows[len(rows)-1]
	var details struct {
		Name   string   `json:"name"`
		Fields []string `json:"fields"`
	}
	if err := json.Unmarshal([]byte(last.Details), &details); err != nil {
		t.Fatal(err)
	}
	want := []string{"customer", "name", "rate", "budget", "due_on", "lead"}
	if last.Action != projects.ActionChanged || details.Name != "Patient portal" || !slices.Equal(details.Fields, want) ||
		*last.CustomerID != harbor.ID || last.ActorName != "Sam Ortiz" {
		t.Errorf("entry %s %+v on %d, want the change naming %q, on Harbor's activity", last.Action, details,
			*last.CustomerID, want)
	}

	// Made internal, it is nobody's, in the business's currency, with no rate.
	in = w.internal()
	in.Name, in.Lead = "Patient portal", w.id("priya")
	if got, err = w.svc.Change(t.Context(), w.as("sam"), p.ID, in); err != nil {
		t.Fatal(err)
	}
	if got.CustomerID != nil || got.Currency != "USD" || got.Rate != 0 {
		t.Errorf("made internal: %+v, want nobody's, in US dollars, with no rate", got)
	}
}

// Its lead is told once when its hours pass 80% of its budget, and again
// only once the budget is raised: set where there was none, or made larger.
// Lowered, taken away or left as it is, the lead stays told.
func TestRaisingTheBudgetTellsItsLeadAgain(t *testing.T) {
	tests := []struct {
		name   string
		budget *int
		told   bool
	}{
		{"left as it is", ptr(24 * 60), true},
		{"lowered", ptr(20 * 60), true},
		{"taken away", nil, true},
		{"raised", ptr(30 * 60), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			kestrel := w.customer(t, "Kestrel Law")
			p := w.add(t, w.hourly(kestrel))
			if err := w.db.Model(p).Update("budget_told_at", now).Error; err != nil {
				t.Fatal(err)
			}
			in := w.hourly(kestrel)
			in.BudgetMinutes = tt.budget
			if _, err := w.svc.Change(t.Context(), w.as("alex"), p.ID, in); err != nil {
				t.Fatal(err)
			}
			if got := w.get(t, p.ID).Project.BudgetToldAt; (got != nil) != tt.told {
				t.Errorf("told at %v, want told %v", got, tt.told)
			}
		})
	}
	t.Run("set where there was none", func(t *testing.T) {
		w := newWorld(t)
		in := w.hourly(w.customer(t, "Kestrel Law"))
		in.BudgetMinutes = nil
		p := w.add(t, in)
		if err := w.db.Model(p).Update("budget_told_at", now).Error; err != nil {
			t.Fatal(err)
		}
		in.BudgetMinutes = ptr(10 * 60)
		if _, err := w.svc.Change(t.Context(), w.as("alex"), p.ID, in); err != nil {
			t.Fatal(err)
		}
		if got := w.get(t, p.ID).Project.BudgetToldAt; got != nil {
			t.Errorf("told at %v, want not yet", got)
		}
	})
}

// A fixed price's milestones are changed with it: one kept by its ID is
// changed where it differs, one new is added, and one left out is removed.
// Billed some other way, it has none. A milestone of another project is not
// this one's to change.
func TestChangeAFixedPricesMilestones(t *testing.T) {
	w := newWorld(t)
	copperline := w.customer(t, "Copperline Logistics")
	p := w.add(t, w.fixed(copperline))
	other := w.add(t, w.fixed(copperline))
	kept := w.get(t, p.ID).Milestones
	theirs := w.get(t, other.ID).Milestones

	in := w.fixed(copperline)
	in.Milestones = []projects.MilestoneInput{
		{ID: kept[1].ID, Name: "Build", Amount: 650000, DueOn: "2027-01-22"},
		{ID: kept[0].ID, Name: "Design", Amount: 300000, DueOn: "2026-12-15"},
		{Name: "Training", Amount: 50000, WaitsFor: "After launch"},
	}
	if _, err := w.svc.Change(t.Context(), w.as("alex"), p.ID, in); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range w.get(t, p.ID).Milestones {
		got = append(got, m.Name)
	}
	if !slices.Equal(got, []string{"Build", "Design", "Training"}) {
		t.Errorf("milestones = %q, want Build, Design and Training, in that order", got)
	}
	ms := w.get(t, p.ID).Milestones
	if ms[0].ID != kept[1].ID || ms[0].Amount != 650000 || ms[0].DueOn != "2027-01-22" || ms[1].ID != kept[0].ID ||
		!ms[2].CreatedAt.Equal(now) {
		t.Errorf("milestones = %+v, want Build and Design kept by their IDs, Build changed", ms)
	}
	rows := w.entries(t)
	if !strings.Contains(rows[len(rows)-1].Details, `"fields":["milestones"]`) {
		t.Errorf("entry = %s, want the milestones named", rows[len(rows)-1].Details)
	}

	// Sent back as they are, with the name changed, the milestones are left
	// alone, and the trail names the name alone.
	same := w.fixed(copperline)
	same.Name, same.Milestones = "Fleet dashboard, version 3", nil
	for _, m := range ms {
		same.Milestones = append(same.Milestones, projects.MilestoneInput{
			ID: m.ID, Name: m.Name, Amount: m.Amount, DueOn: m.DueOn, WaitsFor: m.WaitsFor,
		})
	}
	if _, err := w.svc.Change(t.Context(), w.as("alex"), p.ID, same); err != nil {
		t.Fatal(err)
	}
	// Times are compared as instants: an engine may read one back in
	// another zone than it was written in.
	if again := w.get(t, p.ID).Milestones; !slices.EqualFunc(again, ms, func(a, b models.ProjectMilestone) bool {
		a.CreatedAt, b.CreatedAt = a.CreatedAt.UTC(), b.CreatedAt.UTC()
		return a == b
	}) {
		t.Errorf("milestones = %+v, want them as they were, %+v", again, ms)
	}
	rows = w.entries(t)
	if !strings.Contains(rows[len(rows)-1].Details, `"fields":["name"]`) {
		t.Errorf("entry = %s, want the name alone", rows[len(rows)-1].Details)
	}

	in.Milestones[0].ID = theirs[0].ID
	_, err := w.svc.Change(t.Context(), w.as("alex"), p.ID, in)
	refused(t, err, apierr.CodeValidation, "milestones.0", "That milestone is not one of the project's.")

	hourly := w.hourly(copperline)
	hourly.Name = in.Name
	if _, err := w.svc.Change(t.Context(), w.as("alex"), p.ID, hourly); err != nil {
		t.Fatal(err)
	}
	if ms := w.get(t, p.ID).Milestones; len(ms) != 0 {
		t.Errorf("billed by the hour, it has %d milestones, want none", len(ms))
	}
	if len(w.get(t, other.ID).Milestones) != 3 {
		t.Error("another project's milestones changed")
	}
}

// A project is marked done, and reopened, through its window, each on the
// trail beside whatever else changed. Marked done again, or reopened when
// it is under way, nothing is written.
func TestMarkAProjectDoneAndReopenIt(t *testing.T) {
	w := newWorld(t)
	p := w.add(t, w.internal())
	w.clock = now.Add(2 * time.Hour)

	in := w.internal()
	in.Done = ptr(true)
	in.DueOn = "2027-01-15"
	got, err := w.svc.Change(t.Context(), w.as("alex"), p.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != models.ProjectDone || got.DoneAt == nil || !got.DoneAt.Equal(w.clock) {
		t.Errorf("marked done: %s at %v, want done now", got.Status, got.DoneAt)
	}
	rows := w.entries(t)
	if len(rows) != 3 || rows[1].Action != projects.ActionChanged || rows[2].Action != projects.ActionDone {
		t.Fatalf("trail = %+v, want the change, then the project done", rows)
	}
	if _, err := w.svc.Change(t.Context(), w.as("alex"), p.ID, in); err != nil {
		t.Fatal(err)
	}
	if len(w.entries(t)) != 3 {
		t.Error("marked done again, something was written")
	}

	in.Done = ptr(false)
	if got, err = w.svc.Change(t.Context(), w.as("alex"), p.ID, in); err != nil {
		t.Fatal(err)
	}
	rows = w.entries(t)
	if got.Status != models.ProjectActive || got.DoneAt != nil || rows[len(rows)-1].Action != projects.ActionReopened {
		t.Errorf("reopened: %s, done at %v, last entry %s; want under way again", got.Status, got.DoneAt,
			rows[len(rows)-1].Action)
	}
	in.Done = nil
	if got, err = w.svc.Change(t.Context(), w.as("alex"), p.ID, in); err != nil || got.Done() {
		t.Errorf("saved without a word on it: %v, done %v; want it left under way", err, got.Done())
	}
}

// A customer archived since keeps the projects already theirs, and so does
// a lead who no longer logs time; neither is given a project anew.
func TestWhatAProjectHasAlreadyStays(t *testing.T) {
	w := newWorld(t)
	kestrel := w.customer(t, "Kestrel Law")
	p := w.add(t, w.hourly(kestrel))
	if err := w.db.Model(kestrel).Update("archived_at", now).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&models.Staff{}).Where("username = ?", "sam").Update("role", models.RoleViewer).
		Error; err != nil {
		t.Fatal(err)
	}
	in := w.hourly(kestrel)
	in.Rate = 13000
	if _, err := w.svc.Change(t.Context(), w.as("alex"), p.ID, in); err != nil {
		t.Fatalf("changing the rate of an archived customer's project led by a Viewer now: %v", err)
	}
	_, err := w.svc.Add(t.Context(), w.as("alex"), w.hourly(w.customer(t, "Juniper Ridge Veterinary")))
	refused(t, err, apierr.CodeValidation, "lead", "Sam Ortiz does not log time, so cannot lead a project.")
}

// A project nobody has is not found, to read or to change, and a window
// refused is refused before the project is looked for.
func TestAProjectNobodyHas(t *testing.T) {
	w := newWorld(t)
	_, err := w.svc.Get(t.Context(), 42)
	refused(t, err, apierr.CodeNotFound, "", "There is no project 42.")
	_, err = w.svc.Change(t.Context(), w.as("alex"), 42, w.internal())
	refused(t, err, apierr.CodeNotFound, "", "There is no project 42.")
	_, err = w.svc.Change(t.Context(), w.as("alex"), 42, projects.Input{})
	refused(t, err, apierr.CodeValidation, "name", "")
}

// A project's page names who leads it and the product its rate came from as
// they are now, and leaves out one that is no longer there.
func TestAPageLeavesOutWhatIsGone(t *testing.T) {
	w := newWorld(t)
	p := w.add(t, w.hourly(w.customer(t, "Kestrel Law")))
	if err := w.db.Model(p).Updates(map[string]any{"lead_id": 999, "product_id": 998, "quote_id": 997}).
		Error; err != nil {
		t.Fatal(err)
	}
	one := w.get(t, p.ID)
	if one.Lead != nil || one.Product != nil || one.Quote != nil {
		t.Errorf("page: lead %v, product %v, quote %v; want none of them", one.Lead, one.Product, one.Quote)
	}
}

// Today is the day it is where the business is, and in UTC where it names a
// zone this server does not know.
func TestToday(t *testing.T) {
	w := newWorld(t)
	w.clock = time.Date(2026, 12, 7, 3, 0, 0, 0, time.UTC)
	if got := w.svc.Today(); got != "2026-12-06" {
		t.Errorf("Today in Vermont = %s, want 2026-12-06", got)
	}
	w.rules.v.General.TimeZone = "Nowhere/Special"
	if got := w.svc.Today(); got != "2026-12-07" {
		t.Errorf("Today nowhere = %s, want 2026-12-07", got)
	}
}

// Without a clock of its own, the service keeps the time in UTC.
func TestTheServiceKeepsTimeInUTC(t *testing.T) {
	w := newWorld(t)
	svc := projects.New(w.db, w.rules, projects.Options{}, testsupport.Logger())
	p, err := svc.Add(t.Context(), w.as("alex"), w.internal())
	if err != nil {
		t.Fatal(err)
	}
	if p.CreatedAt.Location() != time.UTC || time.Since(p.CreatedAt) > time.Minute {
		t.Fatalf("CreatedAt = %v, want now in UTC", p.CreatedAt)
	}
}

// The ways of billing are offered in the window's order.
func TestBillings(t *testing.T) {
	want := []string{models.ProjectHourly, models.ProjectFixed, models.ProjectInternal}
	if got := projects.Billings(); !slices.Equal(got, want) {
		t.Errorf("Billings() = %q, want %q", got, want)
	}
}
