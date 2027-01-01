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
	"fmt"
	"log/slog"
	"net/mail"
	"sync/atomic"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/utils"
)

const (
	// batch is how many emails one pass looks at.
	batch = 20
	// claimFor holds an email for the instance sending it, so that two
	// instances never send it twice. One that stops mid-send lets it go
	// after this long.
	claimFor = 5 * time.Minute
	// Poll is how often the outbox is looked at when nothing nudges it,
	// which is how long a try again waits beyond its time at most, and what
	// Settings › Server says of the worker.
	Poll = 10 * time.Second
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
	Sender  Sender
	From    mail.Address
	ReplyTo string
	// BounceTo is where notices of email that could not be delivered go;
	// empty, to the from address.
	BounceTo string
	// CopyTo is sent a blind copy of each email to a customer (staffcopy.go);
	// empty, nobody is.
	CopyTo     string
	KeepTrying time.Duration
}

// ready reports whether email can leave: there is a sender, and an address
// to send from, which first start gives the business.
func (d *Delivery) ready() bool { return d.Sender != nil && d.From.Address != "" }

// Runs keeps how the worker fared at each look at the outbox, for Settings ›
// Server (services/jobs).
type Runs interface {
	Idle(ctx context.Context, name string)
	Done(ctx context.Context, name string)
	Failed(ctx context.Context, name string, problem error)
}

// WorkerOptions configure the worker.
type WorkerOptions struct {
	// Now is the clock; nil means db.Now.
	Now func() time.Time
	// Runs records each look at the outbox; nil records nothing.
	Runs Runs
	// AdminPage is where admin's pages are, with no trailing slash, which
	// the links in a copy to staff open.
	AdminPage string
}

// Pass is what one look at the outbox came to.
type Pass struct {
	// More is a full batch tried with the server answering, so that there
	// may be more due now.
	More bool
	// Tried is how many emails were handed to the server, whatever it
	// answered: one it refused for good is the server answering too.
	Tried int
	// Down is what the server said when it was itself the trouble, which
	// ended the look; nil when it was not.
	Down error
	// Empty is a look that found nothing waiting at all, made only while the
	// worker is in trouble: with nothing to send, there is no trouble to be
	// in, whatever the server would say.
	Empty bool
}

// Worker hands the outbox to the mail server.
type Worker struct {
	db       *gorm.DB
	secrets  *secrets.Secrets
	renderer *Renderer
	now      func() time.Time
	log      *slog.Logger
	nudge    chan struct{}
	runs     Runs
	admin    string
	// live is what the settings change while the server runs, swapped
	// whole, so that one email is sent with one set.
	live atomic.Pointer[Delivery]
	// troubled is whether this instance last found the server down, which
	// only a look that gets past it, or finds nothing waiting, ends.
	troubled atomic.Bool
	// documents draws the PDFs emails carry (DrawWith).
	documents Documents
}

// Documents draws the document an email is about as the file it carries:
// the invoices service, for an invoice's PDF, and the payments service, for
// a receipt's.
type Documents interface {
	Attachment(ctx context.Context, kind string, id uint64) (*Attachment, error)
}

// Drawers are what draws each kind of document, by the kind an email names
// (models.LinkInvoice, models.LinkReceipt): the Documents the worker draws
// with when several services draw documents.
type Drawers map[string]Documents

// Attachment is the document of kind with id, drawn by what draws that kind.
func (d Drawers) Attachment(ctx context.Context, kind string, id uint64) (*Attachment, error) {
	draw, ok := d[kind]
	if !ok {
		return nil, fmt.Errorf("draw a %q: nothing draws one", kind)
	}
	return draw.Attachment(ctx, kind, id)
}

// DrawWith gives the worker what draws the PDFs emails carry. main builds
// that after the worker, as the invoices and the payments are built after
// the email that sends them, and gives it before the worker runs.
func (w *Worker) DrawWith(d Documents) { w.documents = d }

// NewWorker returns a worker that holds the outbox until Configure gives it
// a way to send.
func NewWorker(gdb *gorm.DB, s *secrets.Secrets, r *Renderer, opts WorkerOptions, log *slog.Logger) *Worker {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	w := &Worker{db: gdb, secrets: s, renderer: r, now: now, runs: opts.Runs, admin: opts.AdminPage,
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

// From is who email leaves from now, as Sending mail says: who an email not
// tried yet will be from.
func (w *Worker) From() mail.Address { return w.live.Load().From }

// Nudge asks the worker to look at the outbox now rather than at its next
// look. A reset link should not wait ten seconds.
func (w *Worker) Nudge() {
	select {
	case w.nudge <- struct{}{}:
	default:
	}
}

// Run sends email until ctx ends, and records how each look at the outbox
// went.
func (w *Worker) Run(ctx context.Context) {
	for {
		for {
			pass, err := w.RunOnce(ctx)
			if ctx.Err() != nil {
				break
			}
			w.record(ctx, pass, err)
			if !pass.More {
				break
			}
		}
		timer := time.NewTimer(Poll)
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

// record keeps how a look at the outbox went, for Settings › Server: in
// trouble while the server is down or the outbox cannot be read, and out of
// it once the server answers, or once nothing waits.
func (w *Worker) record(ctx context.Context, p Pass, err error) {
	if err != nil {
		w.log.Error("could not look at the outbox", "error", err)
	}
	if w.runs == nil {
		return
	}
	switch {
	case err != nil:
		w.troubled.Store(true)
		w.runs.Failed(ctx, jobs.Mail, err)
	case p.Down != nil:
		w.troubled.Store(true)
		w.runs.Failed(ctx, jobs.Mail, p.Down)
	case p.Tried > 0 || p.Empty:
		w.troubled.Store(false)
		w.runs.Done(ctx, jobs.Mail)
	default:
		w.runs.Idle(ctx, jobs.Mail)
	}
}

// RunOnce gives up on what can no longer be sent, then sends what is due, up
// to a batch, and says what it came to.
func (w *Worker) RunOnce(ctx context.Context) (Pass, error) {
	now := w.now().UTC()
	// A link that ran out is no use whether or not there is a server.
	if err := w.expire(ctx, now); err != nil {
		return Pass{}, err
	}
	d := w.live.Load()
	if !d.ready() {
		return Pass{}, nil
	}
	var due []models.Email
	if err := w.db.WithContext(ctx).
		Where("status = ? AND next_attempt_at <= ?", models.EmailQueued, now).
		Order("next_attempt_at, id").Limit(batch).Find(&due).Error; err != nil {
		return Pass{}, fmt.Errorf("read the outbox: %w", err)
	}
	if len(due) == 0 && w.troubled.Load() {
		// Asked only in trouble, so a quiet outbox costs one query a look.
		var waiting int64
		if err := w.db.WithContext(ctx).Model(&models.Email{}).
			Where("status = ?", models.EmailQueued).Count(&waiting).Error; err != nil {
			return Pass{}, fmt.Errorf("count the outbox: %w", err)
		}
		return Pass{Empty: waiting == 0}, nil
	}
	var p Pass
	for i := range due {
		tried, down, err := w.send(ctx, d, &due[i], now)
		if err != nil {
			return p, err
		}
		if tried {
			p.Tried++
		}
		if down != nil {
			// The server itself is the trouble, which the rest would only
			// meet too. Each takes its turn at the next look.
			p.Down = down
			return p, nil //nolint:nilerr // the server's trouble is the pass's to report (Down), not a failure to look
		}
	}
	p.More = len(due) == batch
	return p, nil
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
		cause := wrong("the link in it ran out before it could be sent, so it was not")
		if err := w.finish(ctx, &gone[i], models.EmailFailed, mail.Address{}, Receipt{}, cause, now); err != nil {
			return err
		}
		w.log.Warn("email given up on: its link ran out before it could be sent",
			"id", gone[i].ID, "template", gone[i].Template)
	}
	return nil
}

// send tries one email. It reports whether it was handed to the server
// (tried), and what the server said when the server itself was the trouble
// (down).
func (w *Worker) send(ctx context.Context, d *Delivery, m *models.Email, now time.Time) (tried bool, down, err error) {
	claim := w.db.WithContext(ctx).Model(&models.Email{}).
		Where("id = ? AND status = ? AND next_attempt_at <= ?", m.ID, models.EmailQueued, now).
		Updates(map[string]any{"next_attempt_at": now.Add(claimFor), "attempts": gorm.Expr("attempts + 1"), "updated_at": now})
	if claim.Error != nil {
		return false, nil, fmt.Errorf("claim email %d: %w", m.ID, claim.Error)
	}
	if claim.RowsAffected == 0 {
		return false, nil, nil // another instance has it
	}
	m.Attempts++
	// What happened is recorded even when the server is stopping: an email
	// sent but not marked would go again once the claim ran out.
	record := context.WithoutCancel(ctx)

	var receipt Receipt
	sender := fromFor(d.From, m.Template)
	env, err := w.prepare(ctx, d, m)
	prepared := err == nil
	if prepared {
		receipt, err = d.Sender.Send(ctx, env)
	}
	switch {
	case err == nil:
		if len(env.Attachments) > 0 {
			a := env.Attachments[0]
			m.AttachedName, m.AttachedPages = utils.Truncate(a.Name, models.MaxAttachedName), a.Pages
		}
		if err := w.finish(record, m, models.EmailSent, sender, receipt, nil, now); err != nil {
			return true, nil, err
		}
		return true, nil, w.copyToStaff(ctx, d, m, env, now)
	case ctx.Err() != nil:
		// Stopped mid-send: not a try, so it is let go as it was.
		return false, nil, w.db.WithContext(record).Model(&models.Email{}).Where("id = ?", m.ID).
			Updates(map[string]any{"next_attempt_at": now, "attempts": gorm.Expr("attempts - 1")}).Error
	case isPermanent(err):
		w.log.Error("email refused for good", "id", m.ID, "template", m.Template, "error", err)
		return prepared, nil, w.finish(record, m, models.EmailFailed, sender, Receipt{}, err, now)
	case !now.Before(m.CreatedAt.Add(d.KeepTrying)):
		cause := wrong("gave up after trying for %s: %w", formatSpan(d.KeepTrying), err)
		w.log.Error("email given up on", "id", m.ID, "template", m.Template, "attempts", m.Attempts, "error", err)
		return prepared, serverTrouble(err), w.finish(record, m, models.EmailFailed, sender, Receipt{}, cause, now)
	}
	next := now.Add(retryEvery)
	if m.Attempts == 1 {
		next = now.Add(firstRetry)
	}
	w.log.Warn("email not sent; it is tried again", "id", m.ID, "template", m.Template,
		"attempts", m.Attempts, "next", next, "error", err)
	// An email whose PDF could not be drawn was not handed to the server.
	return prepared, serverTrouble(err), db.WithTx(record, w.db, db.DefaultRetries, func(tx *gorm.DB) error {
		updates := map[string]any{"next_attempt_at": next, "last_error": clipped(err.Error()), "updated_at": now}
		if err := tx.Model(&models.Email{}).Where("id = ?", m.ID).Updates(from(updates, sender)).Error; err != nil {
			return fmt.Errorf("record email %d's try: %w", m.ID, err)
		}
		if err := tx.Create(&models.EmailAttempt{
			EmailID: m.ID, AttemptedAt: now, Result: models.AttemptRetry, Reply: clipped(err.Error()),
		}).Error; err != nil {
			return fmt.Errorf("record email %d's try in its history: %w", m.ID, err)
		}
		return nil
	})
}

// prepare opens the email as it was written when it was queued, and draws
// the PDF it carries. An email queued before emails were written is written
// now, from its parameters, looking as the business does now. Opening and
// writing go no better for trying again, so either failing is for good;
// reading the look and drawing the PDF read the database, which may answer
// the next time.
func (w *Worker) prepare(ctx context.Context, d *Delivery, m *models.Email) (Envelope, error) {
	r, err := w.written(ctx, m)
	if err != nil {
		return Envelope{}, err
	}
	env := Envelope{
		From: fromFor(d.From, m.Template), ReplyTo: d.ReplyTo, BounceTo: d.BounceTo,
		To: mail.Address{Name: m.ToName, Address: m.ToAddress},
		// The subject as queued, which is what Emails lists it by.
		Subject: m.Subject, Text: r.Text, HTML: r.HTML,
	}
	if !m.AttachPDF {
		return env, nil
	}
	if w.documents == nil || m.DocumentID == nil {
		return Envelope{}, permanent(wrong("it carries its document's PDF, and nothing here draws one"))
	}
	a, err := w.documents.Attachment(ctx, m.DocumentKind, *m.DocumentID)
	if err != nil {
		return Envelope{}, fmt.Errorf("draw its PDF: %w", err)
	}
	env.Attachments = []Attachment{*a}
	return env, nil
}

// written is m as it goes: as it was written when it was queued, or, for an
// email from before, written now from its parameters.
func (w *Worker) written(ctx context.Context, m *models.Email) (sent, error) {
	if m.Written != nil && *m.Written != "" {
		r, err := openWritten(w.secrets, *m.Written)
		if err != nil {
			return sent{}, permanent(err)
		}
		return r, nil
	}
	params := map[string]any{}
	if m.ParamsSealed != "" {
		raw, err := w.secrets.OpenParams(m.ParamsSealed)
		if err != nil {
			return sent{}, permanent(err)
		}
		if err := json.Unmarshal(raw, &params); err != nil {
			return sent{}, permanent(fmt.Errorf("read its parameters: %w", err))
		}
	}
	b, err := w.renderer.Brand(ctx)
	if err != nil {
		return sent{}, err
	}
	s := Shared{Business: w.renderer.business(), Brand: b, Language: m.Language, ToName: m.ToName}
	r, err := w.renderer.write(s, m.Template, params)
	if err != nil {
		return sent{}, permanent(err)
	}
	return sent{HTML: r.HTML, Text: r.Text}, nil
}

// finish records the end of an email, sent or given up on, with its last
// try and who it was from, when it was tried, and clears its parameters and
// the copy it went as: nothing an email carried that opens anything stays at
// rest once it is done with.
func (w *Worker) finish(ctx context.Context, m *models.Email, status string, sender mail.Address, r Receipt, cause error,
	now time.Time,
) error {
	updates := from(map[string]any{"status": status, "params_sealed": "", "written": nil, "next_attempt_at": nil,
		"updated_at": now}, sender)
	attempt := models.EmailAttempt{EmailID: m.ID, AttemptedAt: now}
	if status == models.EmailSent {
		updates["sent_at"], updates["message_id"], updates["last_error"] = now, r.MessageID, ""
		attempt.Result, attempt.Reply = models.AttemptSent, clipped(r.Reply)
		if m.AttachedName != "" {
			updates["attached_name"], updates["attached_pages"] = m.AttachedName, m.AttachedPages
		}
	} else {
		updates["last_error"] = clipped(cause.Error())
		attempt.Result, attempt.Reply = models.AttemptFailed, clipped(cause.Error())
	}
	return db.WithTx(ctx, w.db, db.DefaultRetries, func(tx *gorm.DB) error {
		if err := tx.Model(&models.Email{}).Where("id = ?", m.ID).Updates(updates).Error; err != nil {
			return fmt.Errorf("record email %d as %s: %w", m.ID, status, err)
		}
		if err := tx.Create(&attempt).Error; err != nil {
			return fmt.Errorf("record email %d's last try in its history: %w", m.ID, err)
		}
		return nil
	})
}

// from adds who an email was from to updates, the row's changes at a try,
// so that its message shows the From it went with. An email given up on
// without a try (its link ran out) keeps the From of its last one. Each is
// cut to its column, as the address to send to is not: a record a byte
// short is better than a row refused, and a sent email tried again.
func from(updates map[string]any, sender mail.Address) map[string]any {
	if sender.Address != "" {
		updates["from_name"] = utils.Truncate(sender.Name, models.MaxToName)
		updates["from_address"] = utils.Truncate(sender.Address, models.MaxToAddress)
	}
	return updates
}

// serverTrouble is err when the mail server itself was the trouble, which
// every email would meet, and nil when it was this email's alone.
func serverTrouble(err error) error {
	if isServerError(err) {
		return err
	}
	return nil
}

// maxReply is the most of what a server said that is kept: enough for any
// reply worth reading, and never a page of HTML an error carried.
const maxReply = 1000

// clipped is what a server said, kept to maxReply bytes and cut at a
// character, as PostgreSQL refuses half of one, and the try would go
// unrecorded.
func clipped(s string) string { return utils.Truncate(s, maxReply) }

// formatSpan is a length of time as the setting's choices say it.
func formatSpan(d time.Duration) string {
	switch {
	case d%(24*time.Hour) == 0 && d >= 48*time.Hour:
		return apierr.English("%d days", d/(24*time.Hour))
	case d%time.Hour == 0 && d > time.Hour:
		return apierr.English("%d hours", d/time.Hour)
	case d == time.Hour:
		return apierr.English("an hour")
	}
	return d.String()
}
