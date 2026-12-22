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

package projects

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/products"
)

// Input is the project window, every field each time it is sent: a field
// left out is emptied.
type Input struct {
	// Customer is the slug of who the work is for, and empty for an internal
	// project, which is for nobody.
	Customer string
	Name     string
	// Billing is one of Billings.
	Billing string
	// Rate is what an hour costs, in minor units of the customer's currency,
	// on a project billed by the hour.
	Rate int64
	// BudgetMinutes is the time the work is expected to take, in whole
	// minutes, or nil for no budget.
	BudgetMinutes *int
	// DueOn is when it is due, as 2006-01-02, or empty.
	DueOn string
	// Lead is the ID of the member of staff who leads it, or nil.
	Lead *uint64
	// Quote is the number of the quote a project by the hour starts from,
	// when it is added; a project changed keeps the one it started from.
	Quote string
	// Milestones are a fixed price's, in their order: each kept one by its
	// ID, and a new one with none. A project billed any other way has none.
	Milestones []MilestoneInput
	// Done marks the project done, or under way again; nil leaves it as it
	// is. A project is added under way.
	Done *bool
	// Fields are what it holds in the business's own fields on projects, by
	// their variables, as the window sends them: one not named keeps what it
	// holds (customfields.Set).
	Fields customfields.Entered
}

// MilestoneInput is one of a fixed price's milestones, as the window sends
// it.
type MilestoneInput struct {
	// ID is the milestone's, as the window opened it, and 0 for a new one.
	ID     uint64
	Name   string
	Amount int64
	// DueOn is the day it is invoiced on, as 2006-01-02, or empty when it
	// waits for what WaitsFor says.
	DueOn    string
	WaitsFor string
}

// The longest and largest each part may be.
const (
	// maxName is a column's worth, as an invoice's title is.
	maxName = 255
	// maxMilestones is far more than any price is paid in.
	maxMilestones = 50
	// maxTasks is far more than anyone keeps on one project.
	maxTasks = 500
	// maxBudget is a hundred thousand hours, in minutes: far beyond any one
	// piece of work, and well inside what a column holds.
	maxBudget = 100_000 * 60
)

// invalid is a refusal of the field named, which the window shows under it.
func invalid(field, format string, args ...any) error {
	return apierr.Validation(format, args...).WithDetails(map[string]any{"field": field})
}

// checked is the window's input as it will be kept, checked field by field
// before anything is read: everything but what needs the database (the
// customer, the lead, the quote and the custom fields).
type checked struct {
	name       string
	billing    string
	rate       int64
	budget     *int
	dueOn      string
	milestones []models.ProjectMilestone
}

// check reads in as it will be kept, or says which field is wrong.
func check(in Input) (checked, error) {
	var out checked
	var err error
	if out.name, err = text("name", in.Name, "A project needs a name."); err != nil {
		return out, err
	}
	out.billing = strings.TrimSpace(in.Billing)
	if !slices.Contains(Billings(), out.billing) {
		return out, invalid("billing", "There is no way of billing a project %q.", in.Billing)
	}
	if out.billing == models.ProjectInternal && strings.TrimSpace(in.Customer) != "" {
		return out, invalid("customer", "An internal project is for nobody: it has no customer.")
	}
	if out.billing != models.ProjectInternal && strings.TrimSpace(in.Customer) == "" {
		return out, invalid("customer", "Choose who the project is for.")
	}
	if out.billing == models.ProjectHourly {
		switch {
		case in.Rate <= 0:
			return out, invalid("rate", "A project by the hour needs its rate.")
		case in.Rate > products.MaxPrice:
			return out, invalid("rate", "That is more than an hour can cost.")
		}
		out.rate = in.Rate
	}
	if in.BudgetMinutes != nil {
		switch b := *in.BudgetMinutes; {
		case b <= 0:
			return out, invalid("budget", "A budget is more than no time at all.")
		case b > maxBudget:
			return out, invalid("budget", "That is more than a budget can be: %d hours at most.", maxBudget/60)
		}
		budget := *in.BudgetMinutes
		out.budget = &budget
	}
	if out.dueOn, err = day("due_on", in.DueOn); err != nil {
		return out, err
	}
	// A quote's lines become tasks, and its time the budget at its price: a
	// fixed price's time is kept against its milestones, and an internal
	// project has no customer to have quoted.
	if out.billing != models.ProjectHourly && strings.TrimSpace(in.Quote) != "" {
		return out, invalid("quote", "Only a project billed by the hour starts from a quote.")
	}
	if out.billing != models.ProjectFixed {
		return out, nil
	}
	switch {
	case len(in.Milestones) == 0:
		return out, invalid("milestones", "A fixed price is paid in milestones: add the first.")
	case len(in.Milestones) > maxMilestones:
		return out, invalid("milestones", "That is too many milestones: %d at most.", maxMilestones)
	}
	for i, m := range in.Milestones {
		got, err := milestone(i, m)
		if err != nil {
			return out, err
		}
		out.milestones = append(out.milestones, got)
	}
	return out, nil
}

// milestone is the ith of the window's milestones as it will be kept, its
// ID that of the one it was, or says what is wrong with it.
func milestone(i int, in MilestoneInput) (models.ProjectMilestone, error) {
	field := func(name string) string { return fmt.Sprintf("milestones.%d.%s", i, name) }
	name, err := text(field("name"), in.Name, "A milestone needs a name.")
	if err != nil {
		return models.ProjectMilestone{}, err
	}
	switch {
	case in.Amount <= 0:
		return models.ProjectMilestone{}, invalid(field("amount"), "A milestone is worth more than nothing.")
	case in.Amount > products.MaxPrice:
		return models.ProjectMilestone{}, invalid(field("amount"), "That is more than a milestone can be worth.")
	}
	due, err := day(field("due_on"), in.DueOn)
	if err != nil {
		return models.ProjectMilestone{}, err
	}
	// A milestone is invoiced on its day, or once what it waits for has
	// happened: a day makes the words for it nothing to keep.
	waits := ""
	if due == "" {
		if waits, err = text(field("waits_for"), in.WaitsFor,
			"Say when it is invoiced: on a day, or once something has happened."); err != nil {
			return models.ProjectMilestone{}, err
		}
	}
	return models.ProjectMilestone{ID: in.ID, Name: name, Amount: in.Amount, DueOn: due, WaitsFor: waits,
		SortNo: i + 1}, nil
}

// text is a line of text as it is kept: trimmed, with its runs of spaces made
// one, and no longer than its column. Empty is refused with needed.
func text(field, typed string, needed apierr.Phrase) (string, error) {
	t := strings.Join(strings.Fields(typed), " ")
	switch {
	case t == "":
		return "", invalid(field, "%s", needed)
	case !utf8.ValidString(t):
		return "", invalid(field, "That is not text.")
	case len(t) > maxName:
		return "", invalid(field, "That is too long: %d characters at most.", maxName)
	}
	return t, nil
}

// day is a day as it is kept, 2006-01-02, or empty for none.
func day(field, typed string) (string, error) {
	d := strings.TrimSpace(typed)
	if d == "" {
		return "", nil
	}
	if _, err := time.Parse(time.DateOnly, d); err != nil {
		return "", invalid(field, "That is not a day.")
	}
	return d, nil
}
