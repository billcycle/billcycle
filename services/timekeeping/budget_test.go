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

package timekeeping_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/timekeeping"
)

// emails are the emails queued, the first first.
func (w *world) emails(t *testing.T) []models.Email {
	t.Helper()
	var rows []models.Email
	if err := w.db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

// toldAt is when the project with the ID last told its lead its hours had
// passed 80% of its budget.
func (w *world) toldAt(t *testing.T, id uint64) *time.Time {
	t.Helper()
	var p models.Project
	if err := w.db.Where("id = ?", id).Take(&p).Error; err != nil {
		t.Fatal(err)
	}
	return p.BudgetToldAt
}

// A project's lead is told when the time logged on it reaches 80% of its
// budget, once, however much more is logged: the email says how the hours
// stand, and leads to the project.
func TestTheLeadIsToldAtEightyPercentOnce(t *testing.T) {
	w := newWorld(t)
	w.log(t, "priya", w.on(w.hourly, 1100))
	if got := w.emails(t); len(got) != 0 || w.toldAt(t, w.hourly.ID) != nil {
		t.Fatalf("at 76%% of the budget: %d emails, told at %v; want none", len(got), w.toldAt(t, w.hourly.ID))
	}
	w.clock = now.Add(time.Minute)
	w.log(t, "priya", w.on(w.hourly, 52))
	got := w.emails(t)
	if len(got) != 1 {
		t.Fatalf("at 80%% of the budget: %d emails, want one", len(got))
	}
	e := got[0]
	want := map[string]any{
		"name": "Office move, network and phones", "customer": "Kestrel Law", "logged": "19.2 hours",
		"budget": "24 hours", "percent": "80%", "left": "4.8 hours", "over": "",
		"link": fmt.Sprintf("%s/admin/projects/%d", site, w.hourly.ID),
	}
	if e.Template != mail.TemplateProjectBudget || e.ToAddress != "sam@fjordworks.example" || e.ToName != "Sam Ortiz" ||
		e.StaffID == nil || *e.StaffID != w.team["sam"].ID || e.CustomerID != nil ||
		e.Subject != "Office move, network and phones has used 80% of its budget" || !equal(e.Kept, want) {
		t.Errorf("queued %+v\nkept %v, want %v", e, e.Kept, want)
	}
	if at := w.toldAt(t, w.hourly.ID); at == nil || !at.Equal(w.clock) {
		t.Errorf("told at %v, want %v", at, w.clock)
	}
	w.clock = now.Add(2 * time.Minute)
	w.log(t, "sam", w.on(w.hourly, 600))
	if got := w.emails(t); len(got) != 1 {
		t.Errorf("past the budget: %d emails, want the one", len(got))
	}
}

// Raised, the budget tells its lead again when the time reaches 80% of
// what it is now, as projects.Change clears when they were told.
func TestARaisedBudgetTellsItsLeadAgain(t *testing.T) {
	w := newWorld(t)
	w.log(t, "priya", w.on(w.hourly, 1200))
	if err := w.db.Model(w.hourly).Updates(map[string]any{"budget_minutes": 40 * 60, "budget_told_at": nil}).
		Error; err != nil {
		t.Fatal(err)
	}
	w.clock = now.Add(time.Hour)
	w.log(t, "priya", w.on(w.hourly, 600))
	if got := w.emails(t); len(got) != 1 {
		t.Fatalf("at 75%% of the raised budget: %d emails, want the first alone", len(got))
	}
	w.log(t, "priya", w.on(w.hourly, 1300))
	got := w.emails(t)
	if len(got) != 2 || got[1].Kept["percent"] != "129%" || got[1].Kept["over"] != "11.67 hours" ||
		got[1].Kept["left"] != "" || got[1].Kept["logged"] != "51.67 hours" || got[1].Kept["budget"] != "40 hours" {
		t.Fatalf("past the raised budget: %+v", got)
	}
}

// Time changed onto a project, or made longer, tells its lead as time
// logged does; an internal project's budget tells its lead too, and names
// no customer.
func TestChangedTimeTellsTheLead(t *testing.T) {
	w := newWorld(t)
	if err := w.db.Model(w.internal).Update("budget_minutes", 10*60).Error; err != nil {
		t.Fatal(err)
	}
	e := w.log(t, "alex", timekeeping.Input{WorkedOn: "2026-12-06", Minutes: 9 * 60})
	if got := w.emails(t); len(got) != 0 {
		t.Fatalf("on no project: %d emails", len(got))
	}
	in := w.on(w.internal, 9*60)
	if _, err := w.svc.Change(t.Context(), w.who("alex"), e.ID, in); err != nil {
		t.Fatal(err)
	}
	got := w.emails(t)
	if len(got) != 1 || got[0].ToAddress != "alex@fjordworks.example" || got[0].Kept["customer"] != "" ||
		got[0].Kept["percent"] != "90%" || got[0].Kept["left"] != "1 hour" {
		t.Fatalf("moved onto the internal project: %+v", got)
	}
}

// Nobody is told of a project with no budget, or no lead, or a lead turned
// off or with no address; once one can be, the next time logged tells them.
func TestNobodyToTell(t *testing.T) {
	tests := []struct {
		name string
		edit func(w *world) error
	}{
		{"no budget", func(w *world) error { return w.db.Model(w.hourly).Update("budget_minutes", nil).Error }},
		{"no lead", func(w *world) error { return w.db.Model(w.hourly).Update("lead_id", nil).Error }},
		{"a lead turned off", func(w *world) error {
			return w.db.Model(&models.Staff{}).Where("id = ?", w.team["sam"].ID).Update("disabled", true).Error
		}},
		{"a lead with no address", func(w *world) error {
			return w.db.Model(&models.Staff{}).Where("id = ?", w.team["sam"].ID).Update("email", "").Error
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			if err := tt.edit(w); err != nil {
				t.Fatal(err)
			}
			w.log(t, "priya", w.on(w.hourly, 23*60))
			if got := w.emails(t); len(got) != 0 || w.toldAt(t, w.hourly.ID) != nil {
				t.Fatalf("%d emails, told at %v; want nobody told", len(got), w.toldAt(t, w.hourly.ID))
			}
		})
	}
	t.Run("a lead with an address since", func(t *testing.T) {
		w := newWorld(t)
		sam := w.db.Model(&models.Staff{}).Where("id = ?", w.team["sam"].ID)
		if err := sam.Update("email", "").Error; err != nil {
			t.Fatal(err)
		}
		w.log(t, "priya", w.on(w.hourly, 23*60))
		if err := w.db.Model(&models.Staff{}).Where("id = ?", w.team["sam"].ID).
			Update("email", "sam@fjordworks.example").Error; err != nil {
			t.Fatal(err)
		}
		w.log(t, "priya", w.on(w.hourly, 10))
		if got := w.emails(t); len(got) != 1 || got[0].Kept["percent"] != "96%" {
			t.Fatalf("emails %+v, want the lead told", got)
		}
	})
}
