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
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/projects"
	"github.com/billcycle/billcycle/testsupport"
)

// fixture is what each failure is tried on: Cedar & Stone's project by the
// hour, started from a quote, with its tasks; a second quote of theirs that
// could start another; and Copperline's fixed price, with its milestones.
type fixture struct {
	cedar, copperline *models.Customer
	hourly, fixed     *models.Project
	task              models.ProjectTask
	milestones        []models.ProjectMilestone
}

func (w *world) fixture(t *testing.T) fixture {
	t.Helper()
	var f fixture
	f.cedar = w.customer(t, "Cedar & Stone Architects")
	w.cedarQuote(t, f.cedar, "QUO-2026-0089")
	design := w.product(t, "Design", models.ProductTime, 12000)
	w.quote(t, f.cedar, "QUO-2026-0090", []line{{models.LineItem, design, "Signage", 6000, 12000}})
	in := w.hourly(f.cedar)
	in.Quote = "QUO-2026-0089"
	f.hourly = w.add(t, in)
	f.task = w.get(t, f.hourly.ID).Tasks[0]
	f.copperline = w.customer(t, "Copperline Logistics")
	f.fixed = w.add(t, w.fixed(f.copperline))
	f.milestones = w.get(t, f.fixed.ID).Milestones
	return f
}

// Each statement the service sends, failed in turn, is an error that says
// what was being done, and leaves the projects, their tasks and milestones,
// and the trail as they were: a change is all written or none of it.
func TestEveryStatementThatFailsChangesNothing(t *testing.T) {
	type call func(t *testing.T, w *world, f fixture) error
	fault := func(op testsupport.Op, table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: op, Table: table, After: after}
	}
	addFromQuote := func(t *testing.T, w *world, f fixture) error {
		in := w.hourly(f.cedar)
		in.Name, in.Quote = "Signage", "QUO-2026-0090"
		_, err := w.svc.Add(t.Context(), w.as("alex"), in)
		return err
	}
	addFixed := func(t *testing.T, w *world, f fixture) error {
		_, err := w.svc.Add(t.Context(), w.as("alex"), w.fixed(f.copperline))
		return err
	}
	// addWithFields starts the fixed price with a cost centre typed in.
	addWithFields := func(t *testing.T, w *world, f fixture) error {
		in := w.fixed(f.copperline)
		in.Fields = customfields.Entered{"cost_centre": typed(t, "CC-104")}
		_, err := w.svc.Add(t.Context(), w.as("alex"), in)
		return err
	}
	// changeFixed renames the dashboard, hands it to Sam, changes its first
	// milestone, adds one, drops the other two and marks it done.
	changeFixed := func(t *testing.T, w *world, f fixture) error {
		in := w.fixed(f.copperline)
		in.Name, in.Lead, in.Done = "Fleet dashboard, version 3", w.id("sam"), ptr(true)
		in.Milestones = []projects.MilestoneInput{
			{ID: f.milestones[0].ID, Name: "Design", Amount: 350000, DueOn: "2026-12-15"},
			{Name: "Training", Amount: 50000, WaitsFor: "After launch"},
		}
		_, err := w.svc.Change(t.Context(), w.as("alex"), f.fixed.ID, in)
		return err
	}
	// changeFields types a cost centre into the fixed price.
	changeFields := func(t *testing.T, w *world, f fixture) error {
		in := w.fixed(f.copperline)
		in.Fields = customfields.Entered{"cost_centre": typed(t, "CC-104")}
		_, err := w.svc.Change(t.Context(), w.as("alex"), f.fixed.ID, in)
		return err
	}
	get := func(t *testing.T, w *world, f fixture) error {
		_, err := w.svc.Get(t.Context(), f.hourly.ID)
		return err
	}
	addTask := func(t *testing.T, w *world, f fixture) error {
		_, err := w.svc.AddTask(t.Context(), f.hourly.ID, "Signage")
		return err
	}
	tick := func(t *testing.T, w *world, f fixture) error {
		_, err := w.svc.ChangeTask(t.Context(), f.hourly.ID, f.task.ID, projects.TaskInput{Done: ptr(true)})
		return err
	}
	removeTask := func(t *testing.T, w *world, f fixture) error {
		return w.svc.RemoveTask(t.Context(), f.hourly.ID, f.task.ID)
	}
	// changeBilling makes the office move internal, which bills none of its
	// time.
	changeBilling := func(t *testing.T, w *world, f fixture) error {
		_, err := w.svc.Change(t.Context(), w.as("alex"), f.hourly.ID, w.internal())
		return err
	}
	list := func(t *testing.T, w *world, _ fixture) error {
		_, _, err := w.svc.List(t.Context(), projects.ListOptions{Limit: 50})
		return err
	}
	counts := func(t *testing.T, w *world, _ fixture) error {
		_, err := w.svc.Counts(t.Context(), projects.ListOptions{})
		return err
	}
	figures := func(t *testing.T, w *world, _ fixture) error {
		_, err := w.svc.Figures(t.Context())
		return err
	}
	filters := func(t *testing.T, w *world, _ fixture) error {
		_, err := w.svc.Filters(t.Context())
		return err
	}
	theirs := func(t *testing.T, w *world, f fixture) error {
		_, err := w.svc.ForCustomer(t.Context(), f.cedar.Slug)
		return err
	}
	choices := func(t *testing.T, w *world, f fixture) error {
		_, err := w.svc.Choices(t.Context(), f.cedar.Slug)
		return err
	}
	q, row := testsupport.Query, testsupport.Row
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    call
		says  string
	}{
		{"add: the customer", fault(q, "customers", 0), addFromQuote, "read the customer"},
		{"add: the lead", fault(q, "staff", 0), addFromQuote, "read who leads the project"},
		{"add: the quote", fault(q, "quotes", 0), addFromQuote, "read the quote"},
		{"add: a project the quote started", fault(q, "projects", 0), addFromQuote, "look for a project the quote started"},
		{"add: the quote's lines", fault(q, "quote_lines", 0), addFromQuote, "read the quote's lines"},
		{"add: the quote's products", fault(q, "products", 0), addFromQuote, "read the quote's products"},
		{"add: the project", fault(testsupport.Create, "projects", 0), addFromQuote, "add the project"},
		{"add: reading the milestones", fault(q, "project_milestones", 0), addFromQuote, "read the project's milestones"},
		{"add: the tasks", fault(testsupport.Create, "project_tasks", 0), addFromQuote, "add the quote's lines as tasks"},
		{"add: the trail", fault(testsupport.Create, "activity", 0), addFromQuote, "record projects.added"},
		{"add: a milestone", fault(testsupport.Create, "project_milestones", 0), addFixed, "add the milestone Design"},
		{"add: the fields typed", fault(q, "custom_fields", 0), addWithFields, "read the custom fields on projects"},
		{"add: the fields required", fault(q, "custom_fields", 0), addFixed, "read the custom fields on projects"},

		{"change: the project", fault(q, "projects", 0), changeFixed, "read the project"},
		{"change: the customer", fault(q, "customers", 0), changeFixed, "read the customer"},
		{"change: the lead", fault(q, "staff", 0), changeFixed, "read who leads the project"},
		{"change: reading the milestones", fault(q, "project_milestones", 0), changeFixed, "read the project's milestones"},
		{"change: a milestone kept", fault(testsupport.Update, "project_milestones", 0), changeFixed, "change the milestone Design"},
		{"change: a milestone added", fault(testsupport.Create, "project_milestones", 0), changeFixed, "add the milestone Training"},
		{"change: the milestones dropped", fault(testsupport.Delete, "project_milestones", 0), changeFixed, "remove the project's milestones"},
		{"change: the fields typed", fault(q, "custom_fields", 0), changeFields, "read the custom fields on projects"},
		{"change: the fields required", fault(q, "custom_fields", 0), changeFixed, "read the custom fields on projects"},
		{"change: saving the project", fault(testsupport.Update, "projects", 0), changeFixed, "change the project"},
		{"change: the trail", fault(testsupport.Create, "activity", 0), changeFixed, "record projects.changed"},
		{"change: done, on the trail", fault(testsupport.Create, "activity", 1), changeFixed, "record projects.done"},
		{"change: the time on a milestone removed", fault(testsupport.Update, "time_entries", 0), changeFixed, "keep the time on the milestones removed"},
		{"change: a timer on a milestone removed", fault(testsupport.Update, "timers", 0), changeFixed, "keep the time on the milestones removed"},
		{"change: billing its time", fault(testsupport.Update, "time_entries", 0), changeBilling, "bill the project's time as it is billed now"},
		{"change: billing its timers", fault(testsupport.Update, "timers", 0), changeBilling, "bill the project's timers as it is billed now"},

		{"get: the project", fault(q, "projects", 0), get, "read the project"},
		{"get: the customer", fault(q, "customers", 0), get, "read the project's customer"},
		{"get: the lead", fault(q, "staff", 0), get, "read who leads the project"},
		{"get: the product", fault(q, "products", 0), get, "read the project's product"},
		{"get: the quote", fault(q, "quotes", 0), get, "read the project's quote"},
		{"get: the tasks", fault(q, "project_tasks", 0), get, "read the project's tasks"},
		{"get: the milestones", fault(q, "project_milestones", 0), get, "read the project's milestones"},
		{"get: the fields", fault(q, "custom_fields", 0), get, "read the custom fields on projects"},
		{"get: the invoices", fault(q, "invoices", 0), get, "read the project's invoices"},

		{"add a task: the project", fault(q, "projects", 0), addTask, "read the project"},
		{"add a task: counting", fault(row, "project_tasks", 0), addTask, "count the project's tasks"},
		{"add a task: the task", fault(testsupport.Create, "project_tasks", 0), addTask, "add the task"},
		{"tick a task: the task", fault(q, "project_tasks", 0), tick, "read the task"},
		{"tick a task: saving it", fault(testsupport.Update, "project_tasks", 0), tick, "change the task"},
		{"remove a task: the task", fault(q, "project_tasks", 0), removeTask, "read the task"},
		{"remove a task: its time", fault(q, "time_entries", 0), removeTask, "look for time logged on the task"},
		{"remove a task: its timer", fault(q, "timers", 0), removeTask, "look for a timer on the task"},
		{"remove a task: removing it", fault(testsupport.Delete, "project_tasks", 0), removeTask, "remove the task"},

		{"list: counting", fault(q, "projects", 0), list, "count the projects"},
		{"list: the page", fault(q, "projects", 1), list, "list the projects"},
		{"list: the customers", fault(q, "customers", 0), list, "read the projects' customers"},
		{"list: the leads", fault(q, "staff", 0), list, "read who leads the projects"},
		{"list: the milestones", fault(row, "project_milestones", 0), list, "add up the projects' milestones"},
		{"counts", fault(row, "projects", 0), counts, "count the projects"},
		{"figures: counting", fault(row, "projects", 0), figures, "count the projects"},
		{"figures: to invoice", fault(row, "project_milestones", 0), figures, "add up the milestones to invoice"},
		{"figures: the next", fault(row, "project_milestones", 1), figures, "find the next milestone"},
		{"filters: the customers", fault(q, "customers", 0), filters, "list the customers with projects"},
		{"filters: the leads", fault(q, "staff", 0), filters, "list who leads projects"},
		{"a customer's: the customer", fault(q, "customers", 0), theirs, "read the customer"},
		{"a customer's: the projects", fault(q, "projects", 0), theirs, "list the customer's projects"},
		{"choices: the customers", fault(q, "customers", 0), choices, "list the customers a project may be for"},
		{"choices: the leads", fault(q, "staff", 0), choices, "list who may lead a project"},
		{"choices: the customer", fault(q, "customers", 1), choices, "read the customer"},
		{"choices: the quotes", fault(q, "quotes", 0), choices, "list the quotes a project may start from"},
		{"choices: a quote's lines", fault(q, "quote_lines", 0), choices, "read the quote's lines"},
		{"choices: what the customer holds", fault(q, "custom_fields", 0), choices, "read the custom fields on customers"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			f := w.fixture(t)
			before := w.snapshot(t)
			w.clock = now.Add(time.Hour)

			// The fault holds for the subtest alone, so that what is there
			// afterwards can be read.
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(t, w, f)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.snapshot(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}
