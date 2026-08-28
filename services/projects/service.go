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

// Package projects keeps the projects: work done for a customer, billed by
// the hour at a rate or at a fixed price paid in milestones, and the
// business's own work, which is billed to nobody (internal). Each has its
// tasks, what there is to do, and a fixed price its milestones, whose sum it
// is.
//
// A project may start from one of its customer's quotes, waiting for an
// answer or approved, as long as the quote has started none before: the
// quote's lines become its first tasks, and the hours on its lines for time
// its budget, at their price. Approving a quote starts no project.
//
// A project is marked done when the work is, and can be reopened. It is
// never deleted, as the time logged on it is the business's record of the
// work.
//
// A project by the hour invoices its time not invoiced yet, and a fixed
// price its milestones, each onto a draft invoice to its customer, which
// staff send: the time and the milestones stay on the invoice, and are
// free to be invoiced again once the draft is deleted, their line taken
// off it, or the invoice voided (services/invoices). A dated milestone is
// drafted on its day by a run each morning (RunMilestones), and any
// milestone by hand before then.
//
// Who may do what is the route groups' to say (api/v1/routes.go); the
// service takes who did it, for the trail.
package projects

import (
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
)

// The actions the trail records.
const (
	ActionAdded    = "projects.added"
	ActionChanged  = "projects.changed"
	ActionDone     = "projects.done"
	ActionReopened = "projects.reopened"
)

// Billings are the ways a project is billed, in the order the window offers
// them.
func Billings() []string {
	return []string{models.ProjectHourly, models.ProjectFixed, models.ProjectInternal}
}

// Settings is where the service reads the business's rules: the currency an
// internal project is kept in, and the time zone its days are.
type Settings interface {
	Current() settings.Values
}

// Options configure the service.
type Options struct {
	// Now is the clock; nil means db.Now, the time in UTC.
	Now func() time.Time
	// Invoices drafts the invoices a project's time and milestones are
	// billed on. Whatever invoices them needs it; a service that only keeps
	// and reads projects may go without.
	Invoices Invoices
	// Runs keeps how the milestones' run went, which RunMilestones needs
	// to know the days it has drafted.
	Runs Runs
	// Imports says the day of the last import, before which RunMilestones
	// drafts no milestone; nil is a BillCycle that has imported nothing.
	Imports Imports
}

// Service keeps the projects.
type Service struct {
	db       *gorm.DB
	settings Settings
	invoices Invoices
	runs     Runs
	imports  Imports
	now      func() time.Time
	log      *slog.Logger
}

// New returns the service.
func New(gdb *gorm.DB, st Settings, opts Options, log *slog.Logger) *Service {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	return &Service{
		db: gdb, settings: st, invoices: opts.Invoices, runs: opts.Runs, imports: opts.Imports, now: now,
		log: log.With("component", "projects"),
	}
}

// Today is the day it is where the business is, as 2006-01-02.
func (s *Service) Today() string { return s.local(s.now()) }

// local is the day t falls on where the business is, as 2006-01-02.
func (s *Service) local(t time.Time) string { return t.In(s.zone()).Format(time.DateOnly) }

// zone is where the business is, as Settings › General says; UTC when it
// names no zone this server knows.
func (s *Service) zone() *time.Location {
	loc, err := time.LoadLocation(s.settings.Current().General.TimeZone)
	if err != nil {
		return time.UTC
	}
	return loc
}
