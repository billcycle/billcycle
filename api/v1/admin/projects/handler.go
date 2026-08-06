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

// Package projects is admin's Projects: the work done for customers, by the
// hour or at a fixed price paid in milestones, and the business's own, each
// with what there is to do on it. Whoever may see the customers sees the
// projects; whoever manages projects starts them, from a quote or afresh,
// changes them, marks them done and keeps their tasks.
//
// A project is addressed by its ID (/admin/projects/4): it has no number,
// and its name is the business's to change.
package projects

import (
	"time"

	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customfields"
	projsvc "github.com/billcycle/billcycle/services/projects"
)

// Handler serves the projects.
type Handler struct {
	projects *projsvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *projsvc.Service) *Handler {
	return &Handler{projects: s}
}

// projectRequest is the project window, every field each time it is sent: a
// field left out is emptied. The field names are those a refusal names in
// its details, for the window to say what is wrong under the field; a
// milestone's are milestones.0.name and so on.
type projectRequest struct {
	// Customer is the slug of the customer it is for, and empty for an
	// internal project.
	Customer string `json:"customer"`
	Name     string `json:"name"`
	// Billing is hourly, fixed or internal.
	Billing string `json:"billing"`
	// Rate is what an hour costs a project by the hour, in minor units of
	// its customer's currency: cents for the dollar.
	Rate int64 `json:"rate"`
	// BudgetMinutes is the time it is expected to take, to the minute, or
	// null for no budget. The window takes hours, and sends minutes, so no
	// budget crosses as a fraction that could round.
	BudgetMinutes *int   `json:"budget_minutes"`
	DueOn         string `json:"due_on"`
	// Lead is the ID of the member of staff who leads it, or null.
	Lead *uint64 `json:"lead"`
	// Quote is the number of the quote a new project by the hour starts
	// from, or empty. A project changed keeps the quote it started from.
	Quote string `json:"quote"`
	// Milestones are a fixed price's, in their order: one kept with its ID,
	// a new one without. A project billed any other way has none.
	Milestones []milestoneRequest `json:"milestones"`
	// Done marks it done, or under way again; null leaves it as it is.
	Done *bool `json:"done"`
	// Fields are what it holds in the business's own fields on projects, by
	// variable: text, or for several of a list a list of its choices. A
	// field left out keeps what it holds, and a refusal names one as
	// fields.<var>.
	Fields customfields.Entered `json:"fields"`
}

// milestoneRequest is a milestone as the window sends it: invoiced on a day,
// or once what it waits for has happened.
type milestoneRequest struct {
	ID     uint64 `json:"id"`
	Name   string `json:"name"`
	Amount int64  `json:"amount"`
	// DueOn is the day it is invoiced on, or empty when it waits for
	// WaitsFor ("When it launches").
	DueOn    string `json:"due_on"`
	WaitsFor string `json:"waits_for"`
}

func (r projectRequest) input() projsvc.Input {
	in := projsvc.Input{
		Customer: r.Customer, Name: r.Name, Billing: r.Billing, Rate: r.Rate, BudgetMinutes: r.BudgetMinutes,
		DueOn: r.DueOn, Lead: r.Lead, Quote: r.Quote, Done: r.Done, Fields: r.Fields,
	}
	for _, m := range r.Milestones {
		in.Milestones = append(in.Milestones, projsvc.MilestoneInput{
			ID: m.ID, Name: m.Name, Amount: m.Amount, DueOn: m.DueOn, WaitsFor: m.WaitsFor,
		})
	}
	return in
}

// taskRequest is a task as it is added, renamed, or ticked off or not: a
// field left out stays as it is. A task is added with a name.
type taskRequest struct {
	Name *string `json:"name"`
	Done *bool   `json:"done"`
}

// customerRef is the customer a project is for, as a page names and links
// to them.
type customerRef struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

func newCustomerRef(c *models.Customer) *customerRef {
	if c == nil {
		return nil
	}
	return &customerRef{Slug: c.Slug, Name: c.Name}
}

// personRef is a member of staff as a page names them: who leads a project.
type personRef struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

func newPersonRef(m *models.Staff) *personRef {
	if m == nil {
		return nil
	}
	return &personRef{ID: m.ID, Name: m.Name}
}

// productRef is the product a project's rate came from, which its time is
// invoiced as.
type productRef struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

func newProductRef(p *models.Product) *productRef {
	if p == nil {
		return nil
	}
	return &productRef{Slug: p.Slug, Name: p.Name}
}

// projectResponse is a project as the list shows it, and as its page does
// with what follows it in oneResponse.
type projectResponse struct {
	ID      uint64 `json:"id"`
	Name    string `json:"name"`
	Billing string `json:"billing"`
	// Currency is its customer's, or the business's for an internal
	// project, as it was when the project was started or moved.
	Currency string `json:"currency"`
	// Rate is what an hour costs, in minor units of Currency; 0 for a
	// project not billed by the hour.
	Rate          int64  `json:"rate"`
	BudgetMinutes *int   `json:"budget_minutes"`
	DueOn         string `json:"due_on"`
	StartedOn     string `json:"started_on"`
	// Status is active or done.
	Status string     `json:"status"`
	DoneAt *time.Time `json:"done_at"`
	// Customer is null for an internal project; Lead for one nobody leads.
	Customer *customerRef `json:"customer"`
	Lead     *personRef   `json:"lead"`
	// Price is what a fixed price comes to, its milestones added up, and
	// ToInvoice what of it is still to invoice, in MilestonesLeft
	// milestones; each is 0 for a project billed any other way.
	Price          int64     `json:"price"`
	ToInvoice      int64     `json:"to_invoice"`
	MilestonesLeft int64     `json:"milestones_left"`
	CreatedBy      string    `json:"created_by"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func newProjectResponse(l projsvc.Listed) projectResponse {
	p := l.Project
	return projectResponse{
		ID: p.ID, Name: p.Name, Billing: p.Billing, Currency: p.Currency, Rate: p.Rate,
		BudgetMinutes: p.BudgetMinutes, DueOn: p.DueOn, StartedOn: p.StartedOn, Status: p.Status, DoneAt: p.DoneAt,
		Customer: newCustomerRef(l.Customer), Lead: newPersonRef(l.Lead), Price: l.Price, ToInvoice: l.ToInvoice,
		MilestonesLeft: l.Milestones, CreatedBy: p.CreatedBy, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

// taskResponse is a task on a project's page.
type taskResponse struct {
	ID     uint64     `json:"id"`
	Name   string     `json:"name"`
	Done   bool       `json:"done"`
	DoneAt *time.Time `json:"done_at"`
}

func newTaskResponse(t *models.ProjectTask) taskResponse {
	return taskResponse{ID: t.ID, Name: t.Name, Done: t.Done, DoneAt: t.DoneAt}
}

// milestoneResponse is a milestone of a fixed price, on its page and in its
// window.
type milestoneResponse struct {
	ID       uint64 `json:"id"`
	Name     string `json:"name"`
	Amount   int64  `json:"amount"`
	DueOn    string `json:"due_on"`
	WaitsFor string `json:"waits_for"`
	// Status is scheduled, for one with a day, or pending, for one that
	// waits for something to happen.
	Status string `json:"status"`
}

// quoteRef is the quote a project started from.
type quoteRef struct {
	Number string `json:"number"`
	Title  string `json:"title"`
}

// oneResponse is a project as its page and its window show it: with the
// product its rate came from and the quote it started from, each null when
// there is none or it is gone, and its tasks and milestones in their order.
// Today is the business's day, which the page counts the days to the due day
// from.
type oneResponse struct {
	projectResponse
	Product    *productRef         `json:"product"`
	Quote      *quoteRef           `json:"quote"`
	Tasks      []taskResponse      `json:"tasks"`
	Milestones []milestoneResponse `json:"milestones"`
	Today      string              `json:"today"`
	// Fields are what it holds in the business's own fields on projects, by
	// variable: text, or for several of a list a list of its choices. A
	// field holding nothing is left out.
	Fields map[string]any `json:"fields"`
}

func newOneResponse(one *projsvc.One, today string) oneResponse {
	listed := projsvc.Listed{Project: one.Project, Customer: one.Customer, Lead: one.Lead}
	out := oneResponse{
		Product: newProductRef(one.Product), Tasks: make([]taskResponse, 0, len(one.Tasks)),
		Milestones: make([]milestoneResponse, 0, len(one.Milestones)), Today: today,
		Fields: customfields.Form(one.Fields),
	}
	if one.Quote != nil {
		out.Quote = &quoteRef{Number: one.Quote.Number, Title: one.Quote.Title}
	}
	for i := range one.Tasks {
		out.Tasks = append(out.Tasks, newTaskResponse(&one.Tasks[i]))
	}
	for _, m := range one.Milestones {
		out.Milestones = append(out.Milestones, milestoneResponse{
			ID: m.ID, Name: m.Name, Amount: m.Amount, DueOn: m.DueOn, WaitsFor: m.WaitsFor, Status: m.Status(),
		})
		listed.Price += m.Amount
		listed.Milestones++
	}
	// Nothing invoices a milestone yet, so each is still to invoice.
	listed.ToInvoice = listed.Price
	out.projectResponse = newProjectResponse(listed)
	return out
}

// projectsResponse is a page of projects, with what the page needs beside
// them: the tabs' counts, with the same customer, lead and search; the
// figures, whatever the filters; and what the filters offer.
type projectsResponse struct {
	response.Page[projectResponse]
	Counts  countsResponse  `json:"counts"`
	Figures figuresResponse `json:"figures"`
	Filters filtersResponse `json:"filters"`
}

// countsResponse is how many projects each tab holds.
type countsResponse struct {
	All    int64 `json:"all"`
	Active int64 `json:"active"`
	Done   int64 `json:"done"`
}

// figuresResponse is what the page's figures say: how many projects there
// are, are under way, and of those how many are internal; what the
// milestones of fixed prices still have to invoice, in each currency, the
// business's first, Currency being the business's; and the next day one is
// invoiced on, with its project, or null.
type figuresResponse struct {
	Currency  string        `json:"currency"`
	All       int64         `json:"all"`
	Active    int64         `json:"active"`
	Internal  int64         `json:"internal"`
	ToInvoice []sumResponse `json:"to_invoice"`
	Next      *nextResponse `json:"next"`
}

// sumResponse is an amount in one currency.
type sumResponse struct {
	Currency string `json:"currency"`
	Amount   int64  `json:"amount"`
}

// nextResponse is the next milestone's day, and the project it is of.
type nextResponse struct {
	On        string `json:"on"`
	ProjectID uint64 `json:"project_id"`
}

// filtersResponse is what the filters offer: the customers with projects,
// and those who lead one.
type filtersResponse struct {
	Customers []customerRef `json:"customers"`
	Leads     []personRef   `json:"leads"`
}

// choicesResponse is what the project window offers: the customers a project
// may be for, with the currency each is billed in; the business's currency,
// an internal project's; who may lead one; and the quotes of the customer
// asked about that a project by the hour may start from, the latest first.
// Theirs is what that customer holds in their own fields, by variable, as
// their page has it, for the window to mark a field on projects required
// while one of theirs is yes; empty when it asks about nobody.
type choicesResponse struct {
	Today     string              `json:"today"`
	Currency  string              `json:"currency"`
	Customers []choiceCustomer    `json:"customers"`
	Leads     []personRef         `json:"leads"`
	Quotes    []startableResponse `json:"quotes"`
	Theirs    map[string]any      `json:"theirs"`
}

// choiceCustomer is a customer as the window offers them.
type choiceCustomer struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Currency string `json:"currency"`
}

// startableResponse is a quote a project may start from, and what it gives
// one: its lines as tasks, and from its lines for time their price and
// product as the rate, and their hours as the budget, to the minute; the
// last two are null when it has no such line. Standing is pending, for one
// waiting for an answer, or approved.
type startableResponse struct {
	Number        string      `json:"number"`
	Title         string      `json:"title"`
	Standing      string      `json:"standing"`
	Tasks         []string    `json:"tasks"`
	Rate          int64       `json:"rate"`
	Product       *productRef `json:"product"`
	BudgetMinutes *int        `json:"budget_minutes"`
}
