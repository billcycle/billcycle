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

package models

import (
	"strconv"
	"strings"
	"time"
)

// How a project is billed, as its window offers it: by the hour at its rate,
// at a fixed price paid in milestones, or not at all, the business's own
// work.
const (
	ProjectHourly   = "hourly"
	ProjectFixed    = "fixed"
	ProjectInternal = "internal"
)

// The statuses of a project: under way, or marked done, which can be undone.
const (
	ProjectActive = "active"
	ProjectDone   = "done"
)

// The statuses of a milestone, as its project's page shows them: one with a
// date is invoiced on it, and one that waits for something to happen is
// invoiced by hand. Once an invoice bills it, it is on a draft, invoiced
// once that is sent, and paid once that is paid.
const (
	MilestoneScheduled = "scheduled"
	MilestonePending   = "pending"
	MilestoneDrafted   = "drafted"
	MilestoneInvoiced  = "invoiced"
	MilestonePaid      = "paid"
)

// milestoneRef starts the reference the line billing a milestone carries
// (InvoiceLine.TimeRef), the milestone's ID after it. The references of
// time are hexadecimal, which never starts so.
const milestoneRef = "milestone-"

// Project is work done for a customer, billed by the hour or at a fixed
// price, or the business's own work, which is billed to nobody: an internal
// project has no customer, rate or milestones. Its tasks (ProjectTask) are
// what there is to do, and a fixed price is the sum of its milestones
// (ProjectMilestone).
//
// No table declares a foreign key: the service keeps the customer, the
// lead, the product and the quote it names, which are archived or turned off
// rather than deleted.
type Project struct {
	ID uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	// CustomerID is who the work is for, and nil for an internal project.
	CustomerID *uint64 `gorm:"column:customer_id;index:idx_projects_customer_id"`
	Name       string  `gorm:"column:name;size:255;not null"`
	// Billing is one of the Project billings above.
	Billing string `gorm:"column:billing;size:16;not null"`
	// Currency is what its rate and its milestones are in: its customer's,
	// or the business's for an internal project.
	Currency string `gorm:"column:currency;size:3;not null"`
	// Rate is what an hour costs, in minor units of Currency, on a project
	// billed by the hour; 0 on any other.
	Rate int64 `gorm:"column:rate;not null"`
	// ProductID is the product the rate was taken from, the line of a quote
	// the project started from, or nil.
	ProductID *uint64 `gorm:"column:product_id"`
	// BudgetMinutes is the time the work is expected to take, in whole
	// minutes, as all time is kept; nil for no budget.
	BudgetMinutes *int `gorm:"column:budget_minutes"`
	// DueOn is when the work is due, as 2006-01-02, and blank for no day.
	DueOn string `gorm:"column:due_on;size:10;not null"`
	// StartedOn is the day it was added, where the business is.
	StartedOn string `gorm:"column:started_on;size:10;not null"`
	// LeadID is the member of staff who leads it, or nil.
	LeadID *uint64 `gorm:"column:lead_id"`
	// Status is one of the Project statuses above, and DoneAt when it was
	// marked done, nil while it is active.
	Status string     `gorm:"column:status;size:16;not null;index:idx_projects_status"`
	DoneAt *time.Time `gorm:"column:done_at"`
	// QuoteID is the quote it was started from, whose lines became its first
	// tasks, or nil. A quote starts one project at most.
	QuoteID *uint64 `gorm:"column:quote_id"`
	// CreatedByID and CreatedBy are who added it, CreatedBy as they were
	// named then; CreatedByID is 0 for a project nobody on the team added.
	CreatedByID uint64    `gorm:"column:created_by_id;not null"`
	CreatedBy   string    `gorm:"column:created_by;size:255;not null"`
	CreatedAt   time.Time `gorm:"column:created_at;not null"`
	// UpdatedAt is when somebody last changed it, by the service's clock
	// rather than GORM's.
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`
	// BudgetToldAt is when its lead was told its hours had passed 80% of its
	// budget, nil until they are: the email goes once, and again only once
	// the budget is raised, which clears it.
	BudgetToldAt *time.Time `gorm:"column:budget_told_at"`
}

// TableName is the projects table.
func (Project) TableName() string { return "projects" }

// Internal reports whether it is the business's own work, billed to nobody.
func (p *Project) Internal() bool { return p.Billing == ProjectInternal }

// Done reports whether it was marked done.
func (p *Project) Done() bool { return p.Status == ProjectDone }

// ProjectTask is a piece of a project's work, ticked off once it is done.
// A task has no price: what the work costs is the project's rate or its
// milestones.
type ProjectTask struct {
	ID        uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	ProjectID uint64 `gorm:"column:project_id;not null;index:idx_project_tasks_project_id"`
	Name      string `gorm:"column:name;size:255;not null"`
	// Done is a task ticked off, and DoneAt when, nil while it is not.
	Done   bool       `gorm:"column:done;not null"`
	DoneAt *time.Time `gorm:"column:done_at"`
	// SortNo is its place among its project's tasks, the first added first.
	SortNo    int       `gorm:"column:sort_no;not null"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
}

// TableName is the project_tasks table.
func (ProjectTask) TableName() string { return "project_tasks" }

// ProjectMilestone is a part of a fixed price, invoiced on its date or, when
// it has none, once what it waits for has happened.
type ProjectMilestone struct {
	ID        uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	ProjectID uint64 `gorm:"column:project_id;not null;index:idx_project_milestones_project_id"`
	Name      string `gorm:"column:name;size:255;not null"`
	// Amount is its part of the price, in minor units of the project's
	// currency.
	Amount int64 `gorm:"column:amount;not null"`
	// DueOn is the day it is invoiced, as 2006-01-02, and blank when it
	// waits for something to happen, which WaitsFor says in words ("When it
	// launches"). Only one of the two is ever set.
	DueOn    string `gorm:"column:due_on;size:10;not null"`
	WaitsFor string `gorm:"column:waits_for;size:255;not null"`
	// SortNo is its place among its project's milestones, in the order
	// they were typed.
	SortNo    int       `gorm:"column:sort_no;not null"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
	// InvoiceID is the invoice that bills it, a draft or one sent, and nil
	// until one does. Deleting the draft, taking its line off or voiding the
	// invoice sets it back.
	InvoiceID *uint64 `gorm:"column:invoice_id;index:idx_project_milestones_invoice_id"`
}

// TableName is the project_milestones table.
func (ProjectMilestone) TableName() string { return "project_milestones" }

// Status is the milestone's, as its project's page shows it: scheduled for
// its day, or pending what it waits for.
func (m *ProjectMilestone) Status() string {
	if m.DueOn != "" {
		return MilestoneScheduled
	}
	return MilestonePending
}

// StatusOn is the milestone's status once billed by an invoice whose status
// is invoice: on a draft, invoiced once sent, and paid once paid; "" is no
// invoice, which leaves its own (Status). A void invoice bills nothing, as
// voiding frees what it billed.
func (m *ProjectMilestone) StatusOn(invoice string) string {
	switch invoice {
	case InvoiceDraft:
		return MilestoneDrafted
	case InvoiceDue:
		return MilestoneInvoiced
	case InvoicePaid:
		return MilestonePaid
	}
	return m.Status()
}

// Ref is the reference the line billing the milestone carries
// (InvoiceLine.TimeRef).
func (m *ProjectMilestone) Ref() string { return milestoneRef + strconv.FormatUint(m.ID, 10) }

// MilestoneOf is the ID of the milestone a line's reference names, and false
// for one that names none, such as time's.
func MilestoneOf(ref string) (uint64, bool) {
	digits, ok := strings.CutPrefix(ref, milestoneRef)
	if !ok {
		return 0, false
	}
	id, err := strconv.ParseUint(digits, 10, 64)
	return id, err == nil && id > 0
}
