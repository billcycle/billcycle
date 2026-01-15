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

package mail

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"sync/atomic"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/secrets"
)

const (
	// batch is how many emails one pass looks at.
	batch = 20
	// claimFor holds an email for the instance sending it, so that two
	// instances never send it twice. One that stops mid-send lets it go
	// after this long.
	claimFor = 5 * time.Minute
	// poll is how often the outbox is looked at when nothing nudges it,
	// which is how long a try again waits beyond its time at most.
	poll = 10 * time.Second
	// settle is how long a nudge waits before looking, so that the
	// transaction that queued the email has committed by then.
	settle = 250 * time.Millisecond
	// The waits before trying again: a minute after the first try, for a
	// server that was restarting, then every five minutes until Settings ›
	// Sending mail's "keep trying" runs out.
	firstRetry = time.Minute
	retryEvery = 5 * time.Minute
)

// Delivery is how email leaves: by what, from whom, where replies go, and for
// how long an email the server will not take is tried again.
type Delivery struct {
	// Sender hands email to the mail server. Nil holds the outbox, untried,
	// until there is one: a server not set up yet is not a reason to give up
	// on anything.
	Sender     Sender
	From       mail.Address
	ReplyTo    string
	KeepTrying time.Duration
}

// ready reports whether email can leave: there is a sender, and an address
// to send from, which first start gives the business.
func (d *Delivery) ready() bool { return d.Sender != nil && d.From.Address != "" }

// WorkerOptions configure the worker.
type WorkerOptions struct {
	// Now is the clock; nil means db.Now.
	Now func() time.Time
}

// Worker hands the outbox to the mail server.
type Worker struct {
	db       *gorm.DB
	secrets  *secrets.Secrets
	renderer *Renderer
	now      func() time.Time
	log      *slog.Logger
	nudge    chan struct{}
	// live is what the settings change while the server runs, swapped
	// whole, so that one email is sent with one set.
	live atomic.Pointer[Delivery]
}

// NewWorker returns a worker that holds the outbox until Configure gives it
// a way to send.
func NewWorker(gdb *gorm.DB, s *secrets.Secrets, r *Renderer, opts WorkerOptions, log *slog.Logger) *Worker {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	w := &Worker{db: gdb, secrets: s, renderer: r, now: now,
		log: log.With("component", "mail"), nudge: make(chan struct{}, 1)}
	w.live.Store(&Delivery{})
	return w
}

// Configure changes how email leaves, from the next email, and looks at the
// outbox at once: what was held for want of a server goes now there is one.
func (w *Worker) Configure(d Delivery) {
	w.live.Store(&d)
	w.Nudge()
}

// Held reports whether the outbox is held, untried, for want of a mail server
// or of an address to send from.
func (w *Worker) Held() bool { return !w.live.Load().ready() }

// Nudge asks the worker to look at the outbox now rather than at its next
// look. A reset link should not wait ten seconds.
func (w *Worker) Nudge() {
	select {
	case w.nudge <- struct{}{}:
	default:
	}
}

// Run sends email until ctx ends.
func (w *Worker) Run(ctx context.Context) {
	for {
		for {
			more, err := w.RunOnce(ctx)
			if err != nil && ctx.Err() == nil {
				w.log.Error("could not look at the outbox", "error", err)
			}
			if !more || ctx.Err() != nil {
				break
			}
		}
		timer := time.NewTimer(poll)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		case <-w.nudge:
			timer.Stop()
			select {
			case <-ctx.Done():
				return
			case <-time.After(settle):
			}
		}
	}
}

// RunOnce gives up on what can no longer be sent, then sends what is due, up
// to a batch. more reports a full batch sent with the server answering, so
// that there may be more due now.
func (w *Worker) RunOnce(ctx context.Context) (more bool, err error) {
	now := w.now().UTC()
	// A link that ran out is no use whether or not there is a server.
	if err := w.expire(ctx, now); err != nil {
		return false, err
	}
	d := w.live.Load()
	if !d.ready() {
		return false, nil
	}
	var due []models.Email
	if err := w.db.WithContext(ctx).
		Where("status = ? AND next_attempt_at <= ?", models.EmailQueued, now).
		Order("next_attempt_at, id").Limit(batch).Find(&due).Error; err != nil {
		return false, fmt.Errorf("read the outbox: %w", err)
	}
	for i := range due {
		down, err := w.send(ctx, d, &due[i], now)
		if err != nil {
			return false, err
		}
		if down {
			// The server itself is the trouble, which the rest would only
			// meet too. Each takes its turn at the next look.
			return false, nil
		}
	}
	return len(due) == batch, nil
}

// expire gives up on the emails whose link ran out before they could go.
func (w *Worker) expire(ctx context.Context, now time.Time) error {
	var gone []models.Email
	if err := w.db.WithContext(ctx).
		Where("status = ? AND expires_at IS NOT NULL AND expires_at <= ?", models.EmailQueued, now).
		Limit(batch).Find(&gone).Error; err != nil {
		return fmt.Errorf("read the outbox: %w", err)
	}
	for i := range gone {
		cause := errors.New("the link in it ran out before it could be sent, so it was not")
		if err := w.finish(ctx, &gone[i], models.EmailFailed, Receipt{}, cause, now); err != nil {
			return err
		}
		w.log.Warn("email given up on: its link ran out before it could be sent",
			"id", gone[i].ID, "template", gone[i].Template)
	}
	return nil
}

// send tries one email, and reports whether the server itself was the
// trouble.
func (w *Worker) send(ctx context.Context, d *Delivery, m *models.Email, now time.Time) (down bool, err error) {
	claim := w.db.WithContext(ctx).Model(&models.Email{}).
		Where("id = ? AND status = ? AND next_attempt_at <= ?", m.ID, models.EmailQueued, now).
		Updates(map[string]any{"next_attempt_at": now.Add(claimFor), "attempts": gorm.Expr("attempts + 1"), "updated_at": now})
	if claim.Error != nil {
		return false, fmt.Errorf("claim email %d: %w", m.ID, claim.Error)
	}
	if claim.RowsAffected == 0 {
		return false, nil // another instance has it
	}
	m.Attempts++
	// What happened is recorded even when the server is stopping: an email
	// sent but not marked would go again once the claim ran out.
	record := context.WithoutCancel(ctx)

	var receipt Receipt
	env, err := w.prepare(d, m)
	if err == nil {
		receipt, err = d.Sender.Send(ctx, env)
	}
	switch {
	case err == nil:
		return false, w.finish(record, m, models.EmailSent, receipt, nil, now)
	case ctx.Err() != nil:
		// Stopped mid-send: not a try, so it is let go as it was.
		return false, w.db.WithContext(record).Model(&models.Email{}).Where("id = ?", m.ID).
			Updates(map[string]any{"next_attempt_at": now, "attempts": gorm.Expr("attempts - 1")}).Error
	case isPermanent(err):
		w.log.Error("email refused for good", "id", m.ID, "template", m.Template, "error", err)
		return false, w.finish(record, m, models.EmailFailed, Receipt{}, err, now)
	case !now.Before(m.CreatedAt.Add(d.KeepTrying)):
		cause := fmt.Errorf("gave up after trying for %s: %w", formatSpan(d.KeepTrying), err)
		w.log.Error("email given up on", "id", m.ID, "template", m.Template, "attempts", m.Attempts, "error", err)
		return isServerError(err), w.finish(record, m, models.EmailFailed, Receipt{}, cause, now)
	}
	next := now.Add(retryEvery)
	if m.Attempts == 1 {
		next = now.Add(firstRetry)
	}
	w.log.Warn("email not sent; it is tried again", "id", m.ID, "template", m.Template,
		"attempts", m.Attempts, "next", next, "error", err)
	return isServerError(err), db.WithTx(record, w.db, db.DefaultRetries, func(tx *gorm.DB) error {
		if err := tx.Model(&models.Email{}).Where("id = ?", m.ID).
			Updates(map[string]any{"next_attempt_at": next, "last_error": truncate(err.Error()), "updated_at": now}).Error; err != nil {
			return fmt.Errorf("record email %d's try: %w", m.ID, err)
		}
		return tx.Create(&models.EmailAttempt{
			EmailID: m.ID, AttemptedAt: now, Result: models.AttemptRetry, Reply: truncate(err.Error()),
		}).Error
	})
}

// prepare opens the email's parameters and writes it. Neither goes better
// for trying again, so either failing is for good.
func (w *Worker) prepare(d *Delivery, m *models.Email) (Envelope, error) {
	params := map[string]any{}
	if m.ParamsSealed != "" {
		raw, err := w.secrets.OpenParams(m.ParamsSealed)
		if err != nil {
			return Envelope{}, permanent(err)
		}
		if err := json.Unmarshal(raw, &params); err != nil {
			return Envelope{}, permanent(fmt.Errorf("read its parameters: %w", err))
		}
	}
	r, err := w.renderer.Render(m.Language, m.Template, params)
	if err != nil {
		return Envelope{}, permanent(err)
	}
	return Envelope{
		From: d.From, ReplyTo: d.ReplyTo, To: mail.Address{Name: m.ToName, Address: m.ToAddress},
		// The subject as queued, which is what Emails lists it by.
		Subject: m.Subject, Text: r.Text, HTML: r.HTML,
	}, nil
}

// finish records the end of an email, sent or given up on, with its last
// try, and clears its parameters: nothing an email carried stays at rest
// once it is done with.
func (w *Worker) finish(ctx context.Context, m *models.Email, status string, r Receipt, cause error, now time.Time) error {
	updates := map[string]any{"status": status, "params_sealed": "", "next_attempt_at": nil, "updated_at": now}
	attempt := models.EmailAttempt{EmailID: m.ID, AttemptedAt: now}
	if status == models.EmailSent {
		updates["sent_at"], updates["message_id"], updates["last_error"] = now, r.MessageID, ""
		attempt.Result, attempt.Reply = models.AttemptSent, truncate(r.Reply)
	} else {
		updates["last_error"] = truncate(cause.Error())
		attempt.Result, attempt.Reply = models.AttemptFailed, truncate(cause.Error())
	}
	return db.WithTx(ctx, w.db, db.DefaultRetries, func(tx *gorm.DB) error {
		if err := tx.Model(&models.Email{}).Where("id = ?", m.ID).Updates(updates).Error; err != nil {
			return fmt.Errorf("record email %d as %s: %w", m.ID, status, err)
		}
		return tx.Create(&attempt).Error
	})
}

// truncate keeps what a server said to a length worth keeping.
func truncate(s string) string {
	if len(s) > 1000 {
		return s[:1000]
	}
	return s
}

// formatSpan is a length of time as the setting's choices say it.
func formatSpan(d time.Duration) string {
	switch {
	case d%(24*time.Hour) == 0 && d >= 48*time.Hour:
		return fmt.Sprintf("%d days", d/(24*time.Hour))
	case d%time.Hour == 0 && d > time.Hour:
		return fmt.Sprintf("%d hours", d/time.Hour)
	case d == time.Hour:
		return "an hour"
	}
	return d.String()
}
