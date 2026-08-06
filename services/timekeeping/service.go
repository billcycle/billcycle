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

// Package timekeeping keeps the time staff log: hours on a day, on a project
// or on none, and the timers running, one a person, whose time joins the
// week when they are stopped. It reads the team's week as the Time page
// shows it, from the day Settings › General starts a week on, where the
// business is.
//
// Who may log time is the route group's to say (api/v1/routes.go). Whose
// time somebody may log, change or remove, and whose timer they may stop, is
// the service's, since it turns on the entry: their own, or anyone's when
// their role changes others' time.
//
// Whether time is billable is its project's to say: time on a project billed
// by the hour is, unless it is switched off; a fixed price's always is,
// counted against its budget and in its price; and an internal project's,
// or time on no project, never is.
package timekeeping

import (
	"context"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/settings"
)

// The actions the trail records. Starting a timer is not one: its time is
// recorded as logged when it is stopped.
const (
	ActionLogged  = "time.logged"
	ActionChanged = "time.changed"
	ActionRemoved = "time.removed"
)

// Settings is where the service reads the business's rules: the time zone
// its days are, and the day its weeks start on.
type Settings interface {
	Current() settings.Values
}

// Outbox queues email through the transaction of the change it is about, so
// that the email goes only if the change is kept.
type Outbox interface {
	Queue(ctx context.Context, tx *gorm.DB, m mailer.Message) error
}

// Options configure the service.
type Options struct {
	// Now is the clock; nil means db.Now, the time in UTC.
	Now func() time.Time
	// AdminPage is admin's address, which a project's lead is sent to
	// open the project from.
	AdminPage string
}

// Service keeps the time.
type Service struct {
	db       *gorm.DB
	settings Settings
	outbox   Outbox
	now      func() time.Time
	admin    string
	log      *slog.Logger
}

// New returns the service.
func New(gdb *gorm.DB, st Settings, outbox Outbox, opts Options, log *slog.Logger) *Service {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	return &Service{
		db: gdb, settings: st, outbox: outbox, now: now, admin: opts.AdminPage,
		log: log.With("component", "timekeeping"),
	}
}

// Who is the member of staff doing it, as their session says: whom the
// trail names, and whether their role lets them log, change and remove
// anyone's time and stop anyone's timer, rather than only their own.
type Who struct {
	ID     uint64
	Name   string
	Others bool
}

// actor is who the trail says did it.
func (w Who) actor() audit.Actor { return audit.Staff(w.ID, w.Name) }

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

// billable is whether time on p is: as asked on a project billed by the
// hour, always on a fixed price, whose price it is in, and never on an
// internal project or on none.
func billable(p *models.Project, asked bool) bool {
	switch {
	case p == nil:
		return false
	case p.Billing == models.ProjectHourly:
		return asked
	}
	return p.Billing == models.ProjectFixed
}
