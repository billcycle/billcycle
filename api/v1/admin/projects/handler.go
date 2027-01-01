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
// with what there is to do on it and the time logged on it. Whoever may see
// the customers sees the projects; whoever manages projects starts them,
// from a quote or afresh, changes them, marks them done and keeps their
// tasks.
//
// A project is addressed by its ID (/admin/projects/4): it has no number,
// and its name is the business's to change.
package projects

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customfields"
	projsvc "github.com/billcycle/billcycle/services/projects"
	timesvc "github.com/billcycle/billcycle/services/timekeeping"
)

// Handler serves the projects, with the time logged on them.
type Handler struct {
	projects *projsvc.Service
	time     *timesvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *projsvc.Service, t *timesvc.Service) *Handler {
	return &Handler{projects: s, time: t}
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

// timeRequest is the time chosen to invoice, as Invoice unbilled time sends
// it from a project's page: the entries, by their IDs, and how the lines
// read, all, task or entry, empty being one line for all of it.
type timeRequest struct {
	Entries []uint64 `json:"entries"`
	Lines   string   `json:"lines"`
}

// input is the request as the projects service takes it, of the project
// with the ID.
func (r timeRequest) input(project uint64) projsvc.TimeInput {
	return projsvc.TimeInput{Project: project, Entries: r.Entries, Lines: r.Lines}
}

// draftMade is the draft invoicing made, by its ID, which the editor opens.
type draftMade struct {
	ID uint64 `json:"id"`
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
	Price          int64 `json:"price"`
	ToInvoice      int64 `json:"to_invoice"`
	MilestonesLeft int64 `json:"milestones_left"`
	// UnbilledMinutes is a project by the hour's billable time on no sent
	// invoice, which ToInvoice is at its rate, DraftedMinutes of it on a
	// draft, and InvoicedMinutes its time on one sent; each 0 for a
	// project billed any other way.
	UnbilledMinutes int `json:"unbilled_minutes"`
	DraftedMinutes  int `json:"drafted_minutes"`
	InvoicedMinutes int `json:"invoiced_minutes"`
	// LoggedMinutes is all the time logged on it, to the minute, which its
	// hours used of the budget are.
	LoggedMinutes int       `json:"logged_minutes"`
	CreatedBy     string    `json:"created_by"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func newProjectResponse(l projsvc.Listed, logged int) projectResponse {
	p := l.Project
	return projectResponse{
		ID: p.ID, Name: p.Name, Billing: p.Billing, Currency: p.Currency, Rate: p.Rate,
		BudgetMinutes: p.BudgetMinutes, DueOn: p.DueOn, StartedOn: p.StartedOn, Status: p.Status, DoneAt: p.DoneAt,
		Customer: newCustomerRef(l.Customer), Lead: newPersonRef(l.Lead), Price: l.Price, ToInvoice: l.ToInvoice,
		MilestonesLeft: l.Milestones, UnbilledMinutes: l.Unbilled, DraftedMinutes: l.Drafted,
		InvoicedMinutes: l.Invoiced, LoggedMinutes: logged, CreatedBy: p.CreatedBy, CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt,
	}
}

// newProjectResponses are projects as a list shows them, each with the time
// logged on it, which h reads for all of them at once.
func (h *Handler) newProjectResponses(ctx context.Context, list []projsvc.Listed) ([]projectResponse, error) {
	ids := make([]uint64, 0, len(list))
	for _, l := range list {
		ids = append(ids, l.Project.ID)
	}
	logged, err := h.time.Logged(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]projectResponse, 0, len(list))
	for _, l := range list {
		out = append(out, newProjectResponse(l, logged[l.Project.ID]))
	}
	return out, nil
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
	// waits for something to happen, until an invoice bills it: drafted
	// while it is on a draft, then invoiced once sent, and paid.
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
	// WeekStart and WeekEnd are the first and last days of this week where
	// the business is, whose time a fixed price's page and an internal
	// project's list; Entries is all the time logged on it, the latest
	// first.
	WeekStart string          `json:"week_start"`
	WeekEnd   string          `json:"week_end"`
	Entries   []entryResponse `json:"entries"`
	// Invoices are those billing its work, none void: its drafts, then the
	// rest, the latest first. Overdue is what its customer owes past due,
	// null for nothing and for an internal project. Time is where a project
	// by the hour's billable time stands, null for one billed any other way.
	Invoices []projectInvoice      `json:"invoices"`
	Overdue  *overdueResponse      `json:"overdue"`
	Time     *timeStandingResponse `json:"time"`
}

// projectInvoice is an invoice billing a project's work, as its Invoices
// card lists it: a draft has no number yet. Billed is what it bills of the
// work, before tax, and Minutes the time it bills.
type projectInvoice struct {
	ID       uint64  `json:"id"`
	Number   *string `json:"number"`
	Status   string  `json:"status"`
	IssuedOn string  `json:"issued_on"`
	DueOn    string  `json:"due_on"`
	Total    int64   `json:"total"`
	Billed   int64   `json:"billed"`
	Minutes  int     `json:"minutes"`
}

// timeStandingResponse is where a project by the hour's billable time
// stands: on no invoice, and what it comes to at the rate; on its drafts,
// and their totals; and on its invoices sent, and what they billed for it.
type timeStandingResponse struct {
	FreeMinutes     int   `json:"free_minutes"`
	FreeAmount      int64 `json:"free_amount"`
	DraftedMinutes  int   `json:"drafted_minutes"`
	DraftedAmount   int64 `json:"drafted_amount"`
	InvoicedMinutes int   `json:"invoiced_minutes"`
	InvoicedAmount  int64 `json:"invoiced_amount"`
}

// entryResponse is time logged on a project, as its page lists it: whose it
// is, and the task or milestone it is on, each null for none or for one
// removed since. Billed is the status of the invoice it is on, draft, due
// or paid, and "" while it is on none.
type entryResponse struct {
	ID        uint64    `json:"id"`
	WorkedOn  string    `json:"worked_on"`
	Minutes   int       `json:"minutes"`
	Note      string    `json:"note"`
	Billable  bool      `json:"billable"`
	Billed    string    `json:"billed"`
	Person    personRef `json:"person"`
	Task      *partRef  `json:"task"`
	Milestone *partRef  `json:"milestone"`
}

// partRef is a task or a milestone, as time names what it is on.
type partRef struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

func newEntryResponse(e timesvc.Entry, billed string) entryResponse {
	out := entryResponse{
		ID: e.ID, WorkedOn: e.WorkedOn, Minutes: e.Minutes, Note: e.Note, Billable: e.Billable, Billed: billed,
		Person: personRef{ID: e.Staff.ID, Name: e.Staff.Name},
	}
	if e.Task != nil {
		out.Task = &partRef{ID: e.Task.ID, Name: e.Task.Name}
	}
	if e.Milestone != nil {
		out.Milestone = &partRef{ID: e.Milestone.ID, Name: e.Milestone.Name}
	}
	return out
}

// one is the project with the ID as its page shows it, with its time.
func (h *Handler) one(ctx context.Context, id uint64) (*oneResponse, error) {
	one, err := h.projects.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	logged, err := h.time.OnProject(ctx, id)
	if err != nil {
		return nil, err
	}
	out := newOneResponse(one, h.projects.Today(), logged)
	return &out, nil
}

func newOneResponse(one *projsvc.One, today string, logged *timesvc.ProjectTime) oneResponse {
	listed := projsvc.Listed{Project: one.Project, Customer: one.Customer, Lead: one.Lead}
	out := oneResponse{
		Product: newProductRef(one.Product), Tasks: make([]taskResponse, 0, len(one.Tasks)),
		Milestones: make([]milestoneResponse, 0, len(one.Milestones)), Today: today,
		Fields: customfields.Form(one.Fields), WeekStart: logged.Start, WeekEnd: logged.End,
		Entries: make([]entryResponse, 0, len(logged.Entries)), Invoices: make([]projectInvoice, 0, len(one.Invoices)),
		Overdue: newOverdueResponse(one.Overdue),
	}
	minutes := 0
	onInvoice := map[uint64]int{}
	entries := make([]models.TimeEntry, 0, len(logged.Entries))
	for _, e := range logged.Entries {
		out.Entries = append(out.Entries, newEntryResponse(e, one.InvoiceStatus(e.InvoiceID)))
		minutes += e.Minutes
		if e.InvoiceID != nil {
			onInvoice[*e.InvoiceID] += e.Minutes
		}
		entries = append(entries, e.TimeEntry)
	}
	for _, inv := range one.Invoices {
		out.Invoices = append(out.Invoices, projectInvoice{
			ID: inv.ID, Number: inv.Number, Status: inv.Status, IssuedOn: inv.IssuedOn, DueOn: inv.DueOn,
			Total: inv.Total, Billed: one.Billed[inv.ID], Minutes: onInvoice[inv.ID],
		})
	}
	if one.Project.Billing == models.ProjectHourly {
		st := one.TimeStanding(entries)
		out.Time = &timeStandingResponse{
			FreeMinutes: st.FreeMinutes, FreeAmount: st.FreeAmount, DraftedMinutes: st.DraftedMinutes,
			DraftedAmount: st.DraftedAmount, InvoicedMinutes: st.InvoicedMinutes, InvoicedAmount: st.InvoicedAmount,
		}
		// As the list says it: what is on a draft is still to invoice.
		listed.Unbilled, listed.Drafted, listed.Invoiced = st.FreeMinutes+st.DraftedMinutes, st.DraftedMinutes,
			st.InvoicedMinutes
		listed.ToInvoice = models.TimeAmount(listed.Unbilled, one.Project.Rate)
	}
	if one.Quote != nil {
		out.Quote = &quoteRef{Number: one.Quote.Number, Title: one.Quote.Title}
	}
	for i := range one.Tasks {
		out.Tasks = append(out.Tasks, newTaskResponse(&one.Tasks[i]))
	}
	for i := range one.Milestones {
		m := &one.Milestones[i]
		status := one.MilestoneStatus(m)
		out.Milestones = append(out.Milestones, milestoneResponse{
			ID: m.ID, Name: m.Name, Amount: m.Amount, DueOn: m.DueOn, WaitsFor: m.WaitsFor, Status: status,
		})
		listed.Price += m.Amount
		// One on a draft is still to invoice until the draft is sent, as the
		// list counts it.
		if status != models.MilestoneInvoiced && status != models.MilestonePaid {
			listed.ToInvoice += m.Amount
			listed.Milestones++
		}
	}
	out.projectResponse = newProjectResponse(listed, minutes)
	return out
}

// unbilledResponse is a project's time not invoiced yet, as Invoice unbilled
// time offers it: the project, with its customer, rate and currency; what a
// line of all of it is called; the tasks its entries are on, in the order a
// line for each task takes, which the window's preview follows; each entry,
// the latest first, with what it comes to; and what the customer owes past
// due, null for nothing.
type unbilledResponse struct {
	Project unbilledProject  `json:"project"`
	Line    string           `json:"line"`
	Tasks   []partRef        `json:"tasks"`
	Entries []unbilledEntry  `json:"entries"`
	Overdue *overdueResponse `json:"overdue"`
}

// unbilledProject is the project whose time it is.
type unbilledProject struct {
	ID       uint64      `json:"id"`
	Name     string      `json:"name"`
	Customer customerRef `json:"customer"`
	Currency string      `json:"currency"`
	Rate     int64       `json:"rate"`
}

// unbilledEntry is an entry of time not invoiced: whose it is, the task it
// is on, null for none, and what it comes to at the project's rate.
type unbilledEntry struct {
	ID       uint64    `json:"id"`
	WorkedOn string    `json:"worked_on"`
	Minutes  int       `json:"minutes"`
	Note     string    `json:"note"`
	Person   personRef `json:"person"`
	Task     *partRef  `json:"task"`
	Amount   int64     `json:"amount"`
}

// overdueResponse is what a customer owes past due: how much, on how many
// invoices, and the one longest overdue, by its number, and its days late.
type overdueResponse struct {
	Amount int64  `json:"amount"`
	Count  int    `json:"count"`
	Number string `json:"number"`
	Days   int    `json:"days"`
}

func newOverdueResponse(o *projsvc.Overdue) *overdueResponse {
	if o == nil {
		return nil
	}
	return &overdueResponse{Amount: o.Amount, Count: o.Count, Number: o.Number, Days: o.Days}
}

func newUnbilledResponse(u *projsvc.Unbilled) unbilledResponse {
	out := unbilledResponse{
		Project: unbilledProject{
			ID: u.Project.ID, Name: u.Project.Name, Customer: customerRef{Slug: u.Customer.Slug, Name: u.Customer.Name},
			Currency: u.Project.Currency, Rate: u.Project.Rate,
		},
		Line: u.Line, Tasks: []partRef{}, Entries: make([]unbilledEntry, 0, len(u.Entries)),
		Overdue: newOverdueResponse(u.Overdue),
	}
	var tasks []models.ProjectTask
	for _, e := range u.Entries {
		if e.Task != nil && !slices.ContainsFunc(tasks, func(t models.ProjectTask) bool { return t.ID == e.Task.ID }) {
			tasks = append(tasks, *e.Task)
		}
	}
	slices.SortFunc(tasks, func(a, b models.ProjectTask) int {
		return cmp.Or(cmp.Compare(a.SortNo, b.SortNo), cmp.Compare(a.ID, b.ID))
	})
	for _, t := range tasks {
		out.Tasks = append(out.Tasks, partRef{ID: t.ID, Name: t.Name})
	}
	for _, e := range u.Entries {
		entry := unbilledEntry{
			ID: e.ID, WorkedOn: e.WorkedOn, Minutes: e.Minutes, Note: e.Note,
			Person: personRef{ID: e.Staff.ID, Name: e.Staff.Name}, Amount: e.Amount,
		}
		if e.Task != nil {
			entry.Task = &partRef{ID: e.Task.ID, Name: e.Task.Name}
		}
		out.Entries = append(out.Entries, entry)
	}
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
// business's first, Currency being the business's; the next day one is
// invoiced on, with its project, or null; the time of projects by the hour
// still to invoice; and the minutes the team has logged this week, all of
// them and those billable.
type figuresResponse struct {
	Currency     string                `json:"currency"`
	All          int64                 `json:"all"`
	Active       int64                 `json:"active"`
	Internal     int64                 `json:"internal"`
	ToInvoice    []sumResponse         `json:"to_invoice"`
	Next         *nextResponse         `json:"next"`
	Time         timeToInvoiceResponse `json:"time"`
	WeekMinutes  int                   `json:"week_minutes"`
	WeekBillable int                   `json:"week_billable"`
}

// timeToInvoiceResponse is the billable time of projects by the hour on no
// sent invoice: its minutes, what it comes to in each currency, the
// business's first, and what of that is on a draft, in the same order.
type timeToInvoiceResponse struct {
	Minutes int           `json:"minutes"`
	Amounts []sumResponse `json:"amounts"`
	Drafted []sumResponse `json:"drafted"`
}

// newSumResponses are sums as the page reads them.
func newSumResponses(sums []projsvc.Sum) []sumResponse {
	out := make([]sumResponse, 0, len(sums))
	for _, s := range sums {
		out = append(out, sumResponse{Currency: s.Currency, Amount: s.Amount})
	}
	return out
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
