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

// Package timekeeping is admin's Time: the hours staff log, by the week or
// the day, or with a timer, on a project or on none. Everybody who logs time
// sees the team's week; each logs, changes and removes their own time and
// stops their own timer, and Admins and Billing anybody's.
package timekeeping

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/staff"
	timesvc "github.com/billcycle/billcycle/services/timekeeping"
)

// Handler serves the time.
type Handler struct {
	time *timesvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *timesvc.Service) *Handler {
	return &Handler{time: s}
}

// who is the member of staff asking, as the service weighs whose time they
// may touch: their own, or anybody's when their role changes others' time.
func who(c *gin.Context) timesvc.Who {
	p, _ := middlewares.Staff(c)
	return timesvc.Who{ID: p.Staff.ID, Name: p.Staff.Name, Others: p.Can(staff.EditOthersTime)}
}

// entryRequest is time as Add time and its Edit send it, every field each
// time. The field names are those a refusal names in its details, for the
// window to say what is wrong under the field.
type entryRequest struct {
	// Staff is the ID of whoever's time it is; null for the one logging
	// it, or for a change whoever's it is already.
	Staff    *uint64 `json:"staff"`
	WorkedOn string  `json:"worked_on"`
	// Project, Task and Milestone are what it is on, each null for none.
	Project   *uint64 `json:"project"`
	Task      *uint64 `json:"task"`
	Milestone *uint64 `json:"milestone"`
	// Minutes is how long, to the minute: the window takes hours, or a
	// start and an end, and sends minutes, so nothing crosses as a fraction
	// that could round.
	Minutes int    `json:"minutes"`
	Note    string `json:"note"`
	// Billable is asked only of time on a project billed by the hour.
	Billable bool `json:"billable"`
}

func (r entryRequest) input() timesvc.Input {
	return timesvc.Input{
		Staff: r.Staff, WorkedOn: r.WorkedOn, Project: r.Project, Task: r.Task, Milestone: r.Milestone,
		Minutes: r.Minutes, Note: r.Note, Billable: r.Billable,
	}
}

// timerRequest is a timer as Start timer sends it, for whoever starts it.
type timerRequest struct {
	Project   *uint64 `json:"project"`
	Task      *uint64 `json:"task"`
	Milestone *uint64 `json:"milestone"`
	Note      string  `json:"note"`
	Billable  bool    `json:"billable"`
}

// entryResponse is time as it was saved, whose it is and what it is on by
// ID.
type entryResponse struct {
	ID          uint64    `json:"id"`
	Staff       uint64    `json:"staff_id"`
	WorkedOn    string    `json:"worked_on"`
	Project     *uint64   `json:"project_id"`
	Task        *uint64   `json:"task_id"`
	Milestone   *uint64   `json:"milestone_id"`
	Minutes     int       `json:"minutes"`
	Note        string    `json:"note"`
	Billable    bool      `json:"billable"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	CreatedByID uint64    `json:"created_by_id"`
}

func newEntryResponse(e *models.TimeEntry) entryResponse {
	return entryResponse{
		ID: e.ID, Staff: e.StaffID, WorkedOn: e.WorkedOn, Project: e.ProjectID, Task: e.TaskID,
		Milestone: e.MilestoneID, Minutes: e.Minutes, Note: e.Note, Billable: e.Billable, CreatedAt: e.CreatedAt,
		UpdatedAt: e.UpdatedAt, CreatedByID: e.CreatedByID,
	}
}

// personRef is a member of staff as a page names them.
type personRef struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

// customerRef is the customer a project is for, as a page names and links
// to them.
type customerRef struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// projectRef is a project as time names it: enough to name it, link to it,
// say whether its time is billable and what an hour of it costs.
type projectRef struct {
	ID      uint64 `json:"id"`
	Name    string `json:"name"`
	Billing string `json:"billing"`
	// Rate is what an hour costs, in minor units of Currency, on a project
	// billed by the hour; 0 on any other.
	Rate     int64        `json:"rate"`
	Currency string       `json:"currency"`
	Status   string       `json:"status"`
	Customer *customerRef `json:"customer"`
}

// partRef is a task or a milestone of a project, as time names it.
type partRef struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

// onResponse is what time is on, by name: each null for none, or for a task
// or milestone removed since.
type onResponse struct {
	Project   *projectRef `json:"project"`
	Task      *partRef    `json:"task"`
	Milestone *partRef    `json:"milestone"`
}

func newOnResponse(on timesvc.On) onResponse {
	var out onResponse
	if p := on.Project; p != nil {
		out.Project = &projectRef{
			ID: p.ID, Name: p.Name, Billing: p.Billing, Rate: p.Rate, Currency: p.Currency, Status: p.Status,
		}
		if c := on.Customer; c != nil {
			out.Project.Customer = &customerRef{Slug: c.Slug, Name: c.Name}
		}
	}
	if on.Task != nil {
		out.Task = &partRef{ID: on.Task.ID, Name: on.Task.Name}
	}
	if on.Milestone != nil {
		out.Milestone = &partRef{ID: on.Milestone.ID, Name: on.Milestone.Name}
	}
	return out
}

// listedResponse is time as a page lists it: as it was saved, with whose it
// is and what it is on by name.
type listedResponse struct {
	entryResponse
	onResponse
	Person personRef `json:"person"`
}

func newListedResponse(e timesvc.Entry) listedResponse {
	return listedResponse{
		entryResponse: newEntryResponse(&e.TimeEntry), onResponse: newOnResponse(e.On),
		Person: personRef{ID: e.Staff.ID, Name: e.Staff.Name},
	}
}

// timerResponse is a timer as it was started, whose it is and what it is
// on by ID.
type timerResponse struct {
	ID        uint64    `json:"id"`
	Staff     uint64    `json:"staff_id"`
	Project   *uint64   `json:"project_id"`
	Task      *uint64   `json:"task_id"`
	Milestone *uint64   `json:"milestone_id"`
	Note      string    `json:"note"`
	Billable  bool      `json:"billable"`
	StartedAt time.Time `json:"started_at"`
}

func newTimerResponse(t *models.Timer) timerResponse {
	return timerResponse{
		ID: t.ID, Staff: t.StaffID, Project: t.ProjectID, Task: t.TaskID, Milestone: t.MilestoneID, Note: t.Note,
		Billable: t.Billable, StartedAt: t.StartedAt,
	}
}

// runningResponse is a timer running, as Running now shows it: whose it is,
// and what it is on by name.
type runningResponse struct {
	timerResponse
	onResponse
	Person personRef `json:"person"`
}

func newRunningResponse(r timesvc.Running) runningResponse {
	return runningResponse{
		timerResponse: newTimerResponse(&r.Timer), onResponse: newOnResponse(r.On),
		Person: personRef{ID: r.Staff.ID, Name: r.Staff.Name},
	}
}

func newRunningResponses(running []timesvc.Running) []runningResponse {
	out := make([]runningResponse, 0, len(running))
	for _, r := range running {
		out = append(out, newRunningResponse(r))
	}
	return out
}

// weekResponse is the team's week, as the Time page shows it. Start and End
// are its first and last days and Days all seven; Today is the business's
// day, This the first day of this week, which Next week goes no further
// than, and First the first day of the earliest week with time logged,
// which Last week goes no further back than. Minutes and Billable are the
// week's, and ByDay its minutes each day.
type weekResponse struct {
	Start    string            `json:"start"`
	End      string            `json:"end"`
	Days     []string          `json:"days"`
	Today    string            `json:"today"`
	This     string            `json:"this"`
	First    string            `json:"first"`
	People   []personResponse  `json:"people"`
	ByDay    []int             `json:"by_day"`
	Minutes  int               `json:"minutes"`
	Billable int               `json:"billable"`
	Projects []barResponse     `json:"projects"`
	Running  []runningResponse `json:"running"`
	Ready    []readyResponse   `json:"ready"`
}

// personResponse is one person's week: their rows, and their minutes, all
// of them and those billable.
type personResponse struct {
	Person   personRef     `json:"person"`
	Minutes  int           `json:"minutes"`
	Billable int           `json:"billable"`
	Rows     []rowResponse `json:"rows"`
}

// rowResponse is a row of the week: what it is on, its note when it has
// neither task nor milestone, whether it is billable, its minutes each day
// and all of them, and the ID of the timer running in today's cell, or
// null.
type rowResponse struct {
	onResponse
	Note     string  `json:"note"`
	Billable bool    `json:"billable"`
	Days     []int   `json:"days"`
	Minutes  int     `json:"minutes"`
	Running  *uint64 `json:"running"`
}

// barResponse is a project's minutes in the week, or those on no project
// when Project is null, and whether any of them are billable.
type barResponse struct {
	Project  *projectRef `json:"project"`
	Minutes  int         `json:"minutes"`
	Billable bool        `json:"billable"`
}

// readyResponse is something ready to invoice: a project by the hour's
// billable time on no invoice, its minutes and what they come to at its
// rate; its time on a draft, Draft being the draft the row opens, and the
// drafts' totals; or a fixed price's next dated milestone and its amount,
// in the project's currency.
type readyResponse struct {
	Project   projectRef         `json:"project"`
	Minutes   int                `json:"minutes"`
	Draft     *uint64            `json:"draft"`
	Milestone *milestoneResponse `json:"milestone"`
	Amount    int64              `json:"amount"`
}

// milestoneResponse is a fixed price's milestone as Ready to invoice names
// it.
type milestoneResponse struct {
	ID     uint64 `json:"id"`
	Name   string `json:"name"`
	DueOn  string `json:"due_on"`
	Amount int64  `json:"amount"`
}

func newWeekResponse(w *timesvc.Week, ready []timesvc.Ready) weekResponse {
	out := weekResponse{
		Start: w.Start, End: w.End, Days: w.Days, Today: w.Today, This: w.This, First: w.First,
		People: make([]personResponse, 0, len(w.People)), ByDay: w.ByDay, Minutes: w.Minutes,
		Billable: w.Billable, Projects: make([]barResponse, 0, len(w.Projects)),
		Running: newRunningResponses(w.Running), Ready: make([]readyResponse, 0, len(ready)),
	}
	for _, p := range w.People {
		pr := personResponse{
			Person: personRef{ID: p.Staff.ID, Name: p.Staff.Name}, Minutes: p.Minutes, Billable: p.Billable,
			Rows: make([]rowResponse, 0, len(p.Rows)),
		}
		for _, r := range p.Rows {
			row := rowResponse{onResponse: newOnResponse(r.On), Note: r.Note, Billable: r.Billable, Days: r.Days,
				Minutes: r.Minutes}
			if r.Running != nil {
				row.Running = &r.Running.ID
			}
			pr.Rows = append(pr.Rows, row)
		}
		out.People = append(out.People, pr)
	}
	for _, b := range w.Projects {
		out.Projects = append(out.Projects, barResponse{
			Project: newOnResponse(timesvc.On{Project: b.Project}).Project, Minutes: b.Minutes, Billable: b.Billable,
		})
	}
	for _, r := range ready {
		rr := readyResponse{
			Project: *newOnResponse(timesvc.On{Project: &r.Project, Customer: r.Customer}).Project,
			Minutes: r.Minutes, Draft: r.Draft, Amount: r.Amount,
		}
		if m := r.Milestone; m != nil {
			rr.Milestone = &milestoneResponse{ID: m.ID, Name: m.Name, DueOn: m.DueOn, Amount: m.Amount}
		}
		out.Ready = append(out.Ready, rr)
	}
	return out
}

// dayResponse is a day's time, as the Day view shows it, with its week:
// everybody's entries on it, by whose they are, and its minutes, all of
// them and those billable.
type dayResponse struct {
	Day      string           `json:"day"`
	Today    string           `json:"today"`
	Start    string           `json:"start"`
	End      string           `json:"end"`
	Days     []string         `json:"days"`
	Entries  []listedResponse `json:"entries"`
	Minutes  int              `json:"minutes"`
	Billable int              `json:"billable"`
}

func newDayResponse(d *timesvc.Day) dayResponse {
	out := dayResponse{
		Day: d.Day, Today: d.Today, Start: d.Start, End: d.End, Days: d.Days,
		Entries: make([]listedResponse, 0, len(d.Entries)), Minutes: d.Minutes, Billable: d.Billable,
	}
	for _, e := range d.Entries {
		out.Entries = append(out.Entries, newListedResponse(e))
	}
	return out
}

// choicesResponse is what Add time and Start timer offer: whoever logs
// time, by name, and the projects under way, by name, each with its tasks
// and a fixed price's milestones.
type choicesResponse struct {
	Today    string           `json:"today"`
	People   []memberResponse `json:"people"`
	Projects []choiceResponse `json:"projects"`
}

// memberResponse is somebody time can be logged for.
type memberResponse struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

// choiceResponse is a project time can be logged on.
type choiceResponse struct {
	projectRef
	Tasks      []taskResponse `json:"tasks"`
	Milestones []partRef      `json:"milestones"`
}

// taskResponse is a task time can be logged on, done or not: Add time picks
// the first not done.
type taskResponse struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
	Done bool   `json:"done"`
}

func newChoicesResponse(ch *timesvc.Choices) choicesResponse {
	out := choicesResponse{
		Today: ch.Today, People: make([]memberResponse, 0, len(ch.People)),
		Projects: make([]choiceResponse, 0, len(ch.Projects)),
	}
	for _, m := range ch.People {
		out.People = append(out.People, memberResponse{ID: m.ID, Name: m.Name, Role: m.Role})
	}
	for _, c := range ch.Projects {
		cr := choiceResponse{
			projectRef: *newOnResponse(timesvc.On{Project: &c.Project, Customer: c.Customer}).Project,
			Tasks:      make([]taskResponse, 0, len(c.Tasks)), Milestones: make([]partRef, 0, len(c.Milestones)),
		}
		for _, t := range c.Tasks {
			cr.Tasks = append(cr.Tasks, taskResponse{ID: t.ID, Name: t.Name, Done: t.Done})
		}
		for _, m := range c.Milestones {
			cr.Milestones = append(cr.Milestones, partRef{ID: m.ID, Name: m.Name})
		}
		out.Projects = append(out.Projects, cr)
	}
	return out
}
