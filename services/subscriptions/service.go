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

// Package subscriptions keeps the subscriptions: an invoice made again and
// again on a schedule, from the same lines, for one customer, in their
// currency, sent by itself as it is made or kept as a draft for staff to
// check and send.
//
// A subscription's lines are checked as an invoice's are (services/invoices),
// so that each invoice made from them is one saving it would take, and keep
// no tax: each invoice takes its customer's rates on the day it is made. Its
// schedule is kept with the day of its next run, which each run moves on, so
// that a change to the schedule takes effect from the next run and invoices
// already made stay as they are.
//
// Who may do what is the route groups' to say (api/v1/routes.go); the
// service takes who did it, for the trail.
package subscriptions

import (
	"context"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/settings"
)

// The actions the trail records, each about the subscription and concerning
// its customer, whose page lists them, and the subscription's History.
const (
	ActionMade    = "subscriptions.made"
	ActionChanged = "subscriptions.changed"
	// ActionEnded is a subscription's end: by its run, after its last
	// invoice, or by a change that leaves it no run to come.
	ActionEnded = "subscriptions.ended"
	// ActionRan is a pass of the runs that made invoices, about no
	// subscription in particular: how many it made, sent and kept as drafts.
	ActionRan = "subscriptions.ran"
	// ActionRanNow is a run made by hand ahead of its day, and
	// ActionStartedNow a scheduled one's first run made by hand, which
	// starts it today.
	ActionRanNow     = "subscriptions.ran_now"
	ActionStartedNow = "subscriptions.started_now"
	// ActionPaused is a pause until a day, and ActionResumed its end: by
	// hand, or by BillCycle when the day comes.
	ActionPaused  = "subscriptions.paused"
	ActionResumed = "subscriptions.resumed"
	// ActionSkipped is a run skipped by hand, which made no invoice.
	ActionSkipped = "subscriptions.skipped"
	// ActionEndSet is an end set by hand for later: after the next run, or
	// on a day.
	ActionEndSet = "subscriptions.end_set"
	// ActionStartMoved is the start of what a quote's approval added to a
	// subscription, or of one it made, moved by hand to a later run, as the
	// new work starts later.
	ActionStartMoved = "subscriptions.start_moved"
)

// Settings is where the service reads where the business is, whose time zone
// says what day it is.
type Settings interface {
	Current() settings.Values
}

// Invoices are the invoices as subscriptions use them (services/invoices):
// a subscription's lines are checked as an invoice's are, with what they come
// to before tax; a run makes its invoice, in the run's transaction; the
// invoices a run made to be sent at once are sent; a subscription's page
// says how each invoice it issued was paid; Emails' Coming up says what a
// run to come will come to, and opens the email it will send; and the portal
// shows a customer the invoice their subscription's next run will make.
type Invoices interface {
	CheckLines(ctx context.Context, in []invoices.LineInput) (invoices.Checked, error)
	MakeRun(ctx context.Context, tx *gorm.DB, c models.Customer, run invoices.Run) (*models.Invoice, error)
	SendDue(ctx context.Context) (int, error)
	PaidWith(ctx context.Context, ids []uint64) (map[uint64]invoices.PaidBy, error)
	WorkRun(ctx context.Context, c models.Customer, run invoices.Run) (invoices.RunSheet, error)
	ComingRun(ctx context.Context, c models.Customer, run invoices.Run, at time.Time) (invoices.ComingEmail, error)
}

// Runs records how each pass of the worker went, for Settings › Server
// (services/jobs).
type Runs interface {
	Went(ctx context.Context, name, day string, n int)
	Failed(ctx context.Context, name string, problem error)
	Last(ctx context.Context, name string) (models.JobRun, bool, error)
}

// Mailer queues the emails a subscription's customer is sent when staff
// skip a run or end it, or they cancel it, and those staff are sent when a
// customer cancels one or asks for a change (services/mail), in the
// transaction that does it.
type Mailer interface {
	Queue(ctx context.Context, tx *gorm.DB, m mailer.Message) error
}

// Autopay says what autopay charges now (services/payments), which no
// subscription works out for itself: AutopayMethodsIn is the saved method it
// charges the invoices of each customer it charges at all, and AutopayStands
// has invoices read say where it stands with each.
type Autopay interface {
	AutopayMethodsIn(ctx context.Context, q *gorm.DB, cs ...models.Customer) (map[uint64]models.PaymentMethod, error)
	AutopayStands(ctx context.Context, q *gorm.DB, invs ...*models.Invoice) error
}

// Options configure the service.
type Options struct {
	// Now is the clock; nil means db.Now, the time in UTC.
	Now func() time.Time
	// Runs keeps how the runs went; nil keeps nothing.
	Runs Runs
	// Mailer queues the customer's emails; nil sends none, as though
	// nobody asked for one.
	Mailer Mailer
	// Autopay says what autopay charges now; nil means nothing.
	Autopay Autopay
	// PortalPage is the portal's address, which the email telling a
	// customer their subscription is cancelled opens it at, to keep it;
	// AdminPage is admin's, which the emails to staff open it at.
	PortalPage string
	AdminPage  string
}

// Service keeps the subscriptions.
type Service struct {
	db       *gorm.DB
	settings Settings
	invoices Invoices
	runs     Runs
	mailer   Mailer
	autopay  Autopay
	now      func() time.Time
	log      *slog.Logger
	// portalPage and adminPage are where the emails' links lead from
	// (Options).
	portalPage, adminPage string
}

// New returns the service.
func New(gdb *gorm.DB, st Settings, inv Invoices, opts Options, log *slog.Logger) *Service {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	return &Service{
		db: gdb, settings: st, invoices: inv, runs: opts.Runs, mailer: opts.Mailer, autopay: opts.Autopay, now: now,
		log: log.With("component", "subscriptions"), portalPage: opts.PortalPage, adminPage: opts.AdminPage,
	}
}

// Today is the date it is now where the business is, as 2006-01-02: the
// earliest a subscription can start.
func (s *Service) Today() string { return s.now().In(s.zone()).Format(time.DateOnly) }

// zone is where the business is, as Settings › General says, whose day the
// runs keep; UTC when it names no zone this server knows.
func (s *Service) zone() *time.Location {
	loc, err := time.LoadLocation(s.settings.Current().General.TimeZone)
	if err != nil {
		return time.UTC
	}
	return loc
}
