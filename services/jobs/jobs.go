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

// Package jobs keeps how each worker last fared, for Settings › Server: when
// it last ran, and whether it is in trouble, since when and why.
//
// A worker reports each run as idle (it found nothing to do), done (it did
// its work) or failed (it met trouble it will try again). Only a run that
// gets past the trouble ends it: one that finds nothing to do says nothing of
// whether the trouble is still there, and the outbox waiting on a mail
// server that is down is as much in trouble between its tries as at them.
//
// Recording never stops a worker. A run that cannot be recorded is logged and
// the work goes on: the page then shows the last run that was.
package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// The workers, by the names the table keeps them under. They are API
// contract, which admin has words for: add freely, never repurpose.
const (
	// Mail hands the outbox to the mail server (services/mail).
	Mail = "mail"
	// Cleanup deletes ended sessions and reset links that ran out
	// (services/staff).
	Cleanup = "cleanup"
	// Sending sends the invoices scheduled to be sent later as they fall
	// due (services/invoices).
	Sending = "sending"
	// Reminders adds the late fees and sends the reminders that ask for
	// payment, once a day (services/invoices).
	Reminders = "reminders"
	// PaymentEvents applies the events the payment provider sends, as they
	// arrive (services/payments).
	PaymentEvents = "payment_events"
	// CatchUp asks the card provider every hour for the events it sent, and
	// keeps any that never arrived (services/payments).
	CatchUp = "catch_up"
	// CatchUpPayPal is CatchUp for PayPal's events, whose runs are kept apart
	// from the card provider's (services/payments).
	CatchUpPayPal = "catch_up_paypal"
	// Subscriptions makes the invoices of the subscriptions whose runs fall
	// due, once a day (services/subscriptions).
	Subscriptions = "subscriptions"
	// CardExpiry reminds the customers whose saved card is about to run
	// out, once a day (services/payments).
	CardExpiry = "card_expiry"
	// Autopay charges the invoices autopay pays on their day, and tries
	// again those declined on the days set, once a day, and emails the
	// customers it will charge a few days before (services/payments).
	Autopay = "autopay"
	// Milestones drafts the invoices of the fixed prices' milestones whose
	// days have come, once a day (services/projects). Its runs say which
	// days it has drafted, so that it drafts each milestone once.
	Milestones = "milestones"
	// DomainCheck checks that the domain email is from lets the mail server
	// send for it, by SPF, DKIM and DMARC, as the server starts, once a
	// day and whenever what it checks is saved (services/maildomain).
	// Its runs count what needs a look.
	DomainCheck = "domain_check"
	// Bounces reads the notices about email that could not be delivered from
	// the mailbox they come to, while Settings › Sending mail names one
	// (services/bounces). Its runs count the emails each found news of.
	Bounces = "bounces"
)

// maxProblem is the most of what went wrong that is kept: enough for any
// server's answer, and a limit on what one that says too much can store.
const maxProblem = 1000

// Options configure the runs.
type Options struct {
	// Now is the clock; nil means db.Now.
	Now func() time.Time
}

// Runs records how each worker fared.
type Runs struct {
	db  *gorm.DB
	now func() time.Time
	log *slog.Logger
	// made are the workers whose row this process has made sure of, so that
	// each run after a worker's first is one update.
	made sync.Map
}

// New returns the runs, kept in gdb.
func New(gdb *gorm.DB, opts Options, log *slog.Logger) *Runs {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	return &Runs{db: gdb, now: now, log: log.With("component", "jobs")}
}

// Idle records a run that found nothing to do: only when it ran changes.
func (r *Runs) Idle(ctx context.Context, name string) {
	r.record(ctx, name, map[string]any{"last_run_at": r.now()})
}

// Done records a run that did its work, which ends any trouble the worker
// was in.
func (r *Runs) Done(ctx context.Context, name string) {
	r.record(ctx, name, map[string]any{"last_run_at": r.now(), "failing_since": nil, "problem": ""})
}

// Counted records a run that did its work, and how many things it did,
// which the page says: the reminders sent. It ends any trouble the worker
// was in, as Done does.
func (r *Runs) Counted(ctx context.Context, name string, n int) {
	r.record(ctx, name, map[string]any{"last_run_at": r.now(), "failing_since": nil, "problem": "", "last_count": n})
}

// Went records a run of a worker that runs once a day, which did the work of
// the days through day (2006-01-02, where the business is), and how many
// things it did. It ends any trouble the worker was in, as Done does. A day
// done stays done: a run through an earlier one, as after the worker's time
// was moved to later in the day, does not take it back.
func (r *Runs) Went(ctx context.Context, name, day string, n int) {
	r.record(ctx, name, map[string]any{
		"last_run_at": r.now(), "failing_since": nil, "problem": "", "last_count": n,
		"done_through": gorm.Expr("CASE WHEN done_through > ? THEN done_through ELSE ? END", day, day),
	})
}

// Failed records a run that met trouble it will try again, and what went
// wrong (problem). The trouble is taken to have begun at the first run that
// met it, which a run after keeps.
func (r *Runs) Failed(ctx context.Context, name string, problem error) {
	now := r.now()
	r.record(ctx, name, map[string]any{
		"last_run_at":   now,
		"failing_since": gorm.Expr("COALESCE(failing_since, ?)", now),
		"problem":       utils.Truncate(problem.Error(), maxProblem),
	})
}

// Last is how the worker named name last fared, and false when it has not
// run yet, on any instance: what a worker that runs once a day reads to know
// whether it has run today.
func (r *Runs) Last(ctx context.Context, name string) (models.JobRun, bool, error) {
	var row models.JobRun
	err := r.db.WithContext(ctx).Where("name = ?", name).Limit(1).Find(&row).Error
	if err != nil {
		return models.JobRun{}, false, fmt.Errorf("read the %s worker's last run: %w", name, err)
	}
	return row, row.Name != "", nil
}

// All is how each worker last fared, by name. A worker that has not run yet,
// on any instance, has no entry.
func (r *Runs) All(ctx context.Context) (map[string]models.JobRun, error) {
	var rows []models.JobRun
	if err := r.db.WithContext(ctx).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read the workers' runs: %w", err)
	}
	out := make(map[string]models.JobRun, len(rows))
	for _, row := range rows {
		out[row.Name] = row
	}
	return out, nil
}

// record writes a run to the worker's row, making the row first if this
// process has not yet. A run is recorded even as the server stops: it
// happened, and the page should say so.
func (r *Runs) record(ctx context.Context, name string, updates map[string]any) {
	ctx = context.WithoutCancel(ctx)
	err := r.ensure(ctx, name)
	if err == nil {
		err = r.db.WithContext(ctx).Model(&models.JobRun{}).Where("name = ?", name).Updates(updates).Error
	}
	if err != nil {
		r.log.Warn("could not record a worker's run; Settings › Server shows the one before it",
			"worker", name, "error", err)
	}
}

// ensure makes the worker's row when there is none, which another instance
// may have made first: that one is kept, and the run is written over it.
func (r *Runs) ensure(ctx context.Context, name string) error {
	if _, ok := r.made.Load(name); ok {
		return nil
	}
	row := models.JobRun{Name: name, LastRunAt: r.now()}
	if err := r.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
		return fmt.Errorf("make the row for the %s worker: %w", name, err)
	}
	r.made.Store(name, true)
	return nil
}
