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

package invoices

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/utils"
)

const (
	// ScheduleEvery is how often the worker looks for sends that are due,
	// which is how late after its minute a send goes at most, and what
	// Settings › Server says of the worker.
	ScheduleEvery = time.Minute
	// scheduleBatch is how many sends one look makes at most. The rest go
	// at the next look, a minute later.
	scheduleBatch = 20
	// scheduleAhead is how far ahead a send can be: a draft waiting longer
	// than a year is a draft forgotten.
	scheduleAhead = 366 * 24 * time.Hour
	// LocalTime is how a time where the business is is written, to and from
	// the send window: 2026-12-09T08:00.
	LocalTime = "2006-01-02T15:04"
)

// errNotDue is a scheduled send that is no longer the one to make: called
// off, sent already, scheduled again for later, or its draft deleted, since
// the worker read it.
var errNotDue = errors.New("the scheduled send is no longer due")

// ScheduleInput is the send window as it schedules a draft: its email, the
// number the email was written for, and when it goes, as a day and a time
// where the business is (LocalTime).
type ScheduleInput struct {
	SendInput
	At string
}

// Upcoming is a scheduled send as Emails' Coming up lists it, with the draft
// it sends and who it is to.
type Upcoming struct {
	Send     models.ScheduledSend
	Invoice  models.Invoice
	Customer models.Customer
}

// Local is t as a day and a time where the business is (LocalTime), as when
// a send goes is chosen, whoever chooses it. The pages write it in the zone
// they show times in, which is the business's unless whoever is signed in
// chose another.
func (s *Service) Local(t time.Time) string { return t.In(s.zone()).Format(LocalTime) }

// Schedule sets the draft with id to be sent at in.At, with the email in, and
// returns it, scheduled. One scheduled already is scheduled again.
//
// Nothing is numbered or written to the draft: it takes the next number when
// it goes, which is when its totals are worked out again too, as Send does.
// What sending needs that can be seen now is asked for now, so that a send is
// not left to fail later for what was wrong when it was set: an email with
// every part, a customer still on the lists, a line, the fields required of
// it, and a time that has not passed and comes before the invoice is due.
//
// While it waits, the draft is not changed or deleted: its email was written
// for it as it is. Unschedule calls the send off.
func (s *Service) Schedule(ctx context.Context, by audit.Actor, id uint64, in ScheduleInput) (*Draft, error) {
	e, err := tidyEmail(in.SendInput, s.settings.Current().Invoicing.AttachPDF)
	if err != nil {
		return nil, err
	}
	loc := s.zone()
	at, err := s.sendTime(in.At, loc)
	if err != nil {
		return nil, err
	}
	var out *Draft
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		inv, err := lockedDraft(ctx, tx, id)
		if err != nil {
			return err
		}
		if at.In(loc).Format(time.DateOnly) > inv.DueOn {
			return invalid("at", "That is after the invoice is due, on %s: choose an earlier day, or give it longer to pay.",
				utils.OnLongDay(inv.DueOn))
		}
		c, err := billed(ctx, tx, inv.CustomerID)
		if err != nil {
			return err
		}
		rows, err := linesOf(ctx, tx, id)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return invalid("lines", "Add a line to the invoice before sending it.")
		}
		if err := customfields.Missing(ctx, tx, models.FieldOnInvoice, id, c); err != nil {
			return err
		}
		if err := tx.WithContext(ctx).Where("invoice_id = ?", id).Delete(&models.ScheduledSend{}).Error; err != nil {
			return fmt.Errorf("clear the draft's scheduled send: %w", err)
		}
		now := s.now()
		send := models.ScheduledSend{
			InvoiceID: id, SendAt: at, SendTo: e.to, Subject: e.subject, Message: e.message,
			WrittenFor: strings.TrimSpace(in.Number), ScheduledBy: by.Name, CreatedAt: now, AttachPDF: e.attach,
		}
		if err := tx.WithContext(ctx).Create(&send).Error; err != nil {
			return fmt.Errorf("schedule the send: %w", err)
		}
		ds := details(*inv)
		ds["at"], ds["to"] = at.In(loc).Format(LocalTime), e.to
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionScheduled, Details: ds, About: audit.Invoice(inv.ID, c.ID),
		}); err != nil {
			return err
		}
		out, err = s.read(ctx, tx, inv)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("invoice scheduled", "invoice", id, "at", at, "to", len(e.to), "by", by.Name)
	return out, nil
}

// Unschedule lets the draft with id's scheduled send go, and returns the
// draft, to change or send. A send still waiting is called off, which the
// trail records; one that could not be made is let go, and with it what the
// draft said of it.
func (s *Service) Unschedule(ctx context.Context, by audit.Actor, id uint64) (*Draft, error) {
	var out *Draft
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		inv, err := lockedDraft(ctx, tx, id)
		if err != nil {
			return err
		}
		send, err := scheduleOf(ctx, tx, id)
		if err != nil {
			return err
		}
		if send == nil {
			return apierr.Conflict("This draft is not scheduled to be sent.")
		}
		if err := tx.WithContext(ctx).Delete(send).Error; err != nil {
			return fmt.Errorf("call off the send: %w", err)
		}
		if send.Waiting() {
			ds := details(*inv)
			ds["at"] = s.Local(send.SendAt)
			if err := audit.Record(ctx, tx, s.now(), audit.Event{
				Actor: by, Action: ActionUnscheduled, Details: ds, About: audit.Invoice(inv.ID, inv.CustomerID),
			}); err != nil {
				return err
			}
		}
		out, err = s.read(ctx, tx, inv)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("scheduled send let go", "invoice", id, "by", by.Name)
	return out, nil
}

// ComingUp is the sends waiting to go within the time given from now, the
// soonest first, with their drafts and customers.
func (s *Service) ComingUp(ctx context.Context, within time.Duration) ([]Upcoming, error) {
	var sends []models.ScheduledSend
	if err := s.db.WithContext(ctx).Where("failed_at IS NULL AND send_at <= ?", s.now().Add(within)).
		Order("send_at, id").Find(&sends).Error; err != nil {
		return nil, fmt.Errorf("read the scheduled sends: %w", err)
	}
	out := make([]Upcoming, 0, len(sends))
	if len(sends) == 0 {
		return out, nil
	}
	ids := make([]uint64, 0, len(sends))
	for _, send := range sends {
		ids = append(ids, send.InvoiceID)
	}
	var invs []models.Invoice
	if err := s.db.WithContext(ctx).Where("id IN ?", ids).Find(&invs).Error; err != nil {
		return nil, fmt.Errorf("find the scheduled drafts: %w", err)
	}
	listed, err := s.withCustomers(ctx, invs)
	if err != nil {
		return nil, err
	}
	byID := make(map[uint64]Listed, len(listed))
	for _, l := range listed {
		byID[l.Invoice.ID] = l
	}
	for _, send := range sends {
		l := byID[send.InvoiceID]
		out = append(out, Upcoming{Send: send, Invoice: l.Invoice, Customer: l.Customer})
	}
	return out, nil
}

// RunScheduled makes the scheduled sends as they fall due, looking every
// minute until ctx ends, and records how each look went for Settings ›
// Server.
func (s *Service) RunScheduled(ctx context.Context) {
	tick := time.NewTicker(ScheduleEvery)
	defer tick.Stop()
	for {
		_, err := s.SendDue(ctx)
		if ctx.Err() != nil {
			return
		}
		s.recordLook(ctx, err)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// recordLook keeps how a look at the scheduled sends went: in trouble when
// a send met trouble it will try again, and done otherwise, whether or not
// any was due. A look that met no trouble ends any a look before it met,
// unlike the mail worker's empty run, which proves nothing of a mail server
// that was down: a send that met trouble stays due, so a look that met none
// either made it or found it called off.
func (s *Service) recordLook(ctx context.Context, err error) {
	if err != nil {
		s.log.Error("could not make a scheduled send; trying again in a minute", "error", err)
	}
	switch {
	case s.runs == nil:
	case err != nil:
		s.runs.Failed(ctx, jobs.Sending, err)
	default:
		s.runs.Done(ctx, jobs.Sending)
	}
}

// SendDue makes the scheduled sends that are due, up to a batch, and says how
// many it made: sent, or found they could not be, which is kept with the
// send for its draft to say. A send that meets trouble of the server's own,
// such as the database, is left to try again at the next look, and the
// others still go; the last such trouble is returned.
func (s *Service) SendDue(ctx context.Context) (int, error) {
	var due []models.ScheduledSend
	if err := s.db.WithContext(ctx).Where("failed_at IS NULL AND send_at <= ?", s.now()).
		Order("send_at, id").Limit(scheduleBatch).Find(&due).Error; err != nil {
		return 0, fmt.Errorf("read the scheduled sends: %w", err)
	}
	made := 0
	var trouble error
	for i := range due {
		ok, err := s.sendScheduled(ctx, &due[i])
		if ctx.Err() != nil {
			return made, ctx.Err()
		}
		if err != nil {
			trouble = err
			s.log.Error("scheduled send not made; trying again at the next look", "invoice", due[i].InvoiceID, "error", err)
			continue
		}
		if ok {
			made++
		}
	}
	return made, trouble
}

// sendScheduled makes one scheduled send: the draft sent as Send sends it, by
// BillCycle for whoever scheduled it, with its email written for the number it
// is given. It reports whether the send was made, sent or found it could not
// be: a send refused for what the draft or its customer came to while it
// waited is kept as one that could not be made, with why. One no longer due
// is left alone.
func (s *Service) sendScheduled(ctx context.Context, send *models.ScheduledSend) (bool, error) {
	// The invoice says who sent it: whoever scheduled it, or BillCycle for
	// a run's, which nobody did (scheduleRun).
	sentBy := send.ScheduledBy
	if sentBy == "" {
		sentBy = audit.System.Name
	}
	sent, err := s.send(ctx, send.InvoiceID, sendJob{
		by: audit.System, sentBy: sentBy, scheduled: send,
		// Written from the send as it is once its draft is locked (stillDue):
		// a customer with no address of their own may have nobody left there.
		write: func(number string) (email, error) {
			if len(send.SendTo) == 0 {
				return email{}, invalid("to", "Add who the invoice goes to.")
			}
			written := email{to: send.SendTo, subject: send.Subject, message: send.Message, attach: send.AttachPDF}
			return written.renumbered(send.WrittenFor, number), nil
		},
	})
	if errors.Is(err, errNotDue) {
		return false, nil
	}
	if refusal, ok := apierr.As(err); ok {
		if err := s.notSent(ctx, send, refusal.Message); err != nil {
			return false, err
		}
		s.log.Warn("scheduled invoice not sent", "invoice", send.InvoiceID, "why", refusal.Message)
		return true, nil
	}
	if err != nil {
		return false, err
	}
	s.log.Info("scheduled invoice sent", "invoice", sent.Invoice.ID, "number", *sent.Invoice.Number,
		"scheduled_by", send.ScheduledBy)
	return true, nil
}

// notSent keeps send as one that could not be made, and why, and records it
// on the trail, unless it is no longer the one waiting to be made.
func (s *Service) notSent(ctx context.Context, send *models.ScheduledSend, why string) error {
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var inv models.Invoice
		if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&inv, send.InvoiceID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return fmt.Errorf("find the scheduled draft: %w", err)
		}
		now := s.now()
		problem := utils.Truncate(why, 1000)
		res := tx.WithContext(ctx).Model(&models.ScheduledSend{}).Where("id = ? AND failed_at IS NULL", send.ID).
			Updates(map[string]any{"failed_at": now, "problem": problem})
		if res.Error != nil {
			return fmt.Errorf("keep why the send was not made: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return nil
		}
		ds := details(inv)
		ds["at"], ds["problem"] = s.Local(send.SendAt), problem
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: audit.System, Action: ActionNotSent, Details: ds, About: audit.Invoice(inv.ID, inv.CustomerID),
		})
	})
}

// stillDue refuses (errNotDue) a scheduled send that is no longer the one to
// make, and reads into send where it goes now, as an address let go since the
// look read it is off it (people.LetGo). The draft is locked first, as
// everything that changes a draft's scheduled send locks the draft first, so
// that what is found stands until the send is made.
func stillDue(ctx context.Context, tx *gorm.DB, send *models.ScheduledSend, now time.Time) error {
	var inv models.Invoice
	if err := db.LockForUpdate(tx.WithContext(ctx)).Select("id").Take(&inv, send.InvoiceID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errNotDue
		}
		return fmt.Errorf("find the scheduled draft: %w", err)
	}
	var due []models.ScheduledSend
	if err := tx.WithContext(ctx).Where("id = ? AND failed_at IS NULL AND send_at <= ?", send.ID, now).
		Find(&due).Error; err != nil {
		return fmt.Errorf("find the scheduled send: %w", err)
	}
	if len(due) == 0 {
		return errNotDue
	}
	send.SendTo = due[0].SendTo
	return nil
}

// scheduleOf is the scheduled send of the draft with id, or nil when it has
// none.
func scheduleOf(ctx context.Context, tx *gorm.DB, id uint64) (*models.ScheduledSend, error) {
	var send models.ScheduledSend
	err := tx.WithContext(ctx).Where("invoice_id = ?", id).Take(&send).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find the draft's scheduled send: %w", err)
	}
	return &send, nil
}

// unscheduled refuses to change or delete the draft with id while a send of
// it is waiting: its email was written for it as it is.
func unscheduled(ctx context.Context, tx *gorm.DB, id uint64) error {
	send, err := scheduleOf(ctx, tx, id)
	if err != nil {
		return err
	}
	if send != nil && send.Waiting() {
		return apierr.Conflict("This invoice is scheduled to be sent: cancel the send to change it.")
	}
	return nil
}

// sendTime is when typed, a day and a time where the business is, falls,
// refused unless it is still to come, and within a year.
func (s *Service) sendTime(typed string, loc *time.Location) (time.Time, error) {
	at, err := time.ParseInLocation(LocalTime, strings.TrimSpace(typed), loc)
	if err != nil {
		return time.Time{}, invalid("at", "Choose a day and a time to send it.")
	}
	now := s.now()
	switch {
	case !at.After(now):
		return time.Time{}, invalid("at", "That time has passed: choose a later one.")
	case at.Sub(now) > scheduleAhead:
		return time.Time{}, invalid("at", "Choose a time within a year.")
	}
	return at.UTC(), nil
}

// renumbered is e with was, where its subject or message names it whole,
// written now.
func (e email) renumbered(was, now string) email {
	e.subject, e.message = renumbered(e.subject, was, now), renumbered(e.message, was, now)
	return e
}

// renumbered is text with was, where it is named whole rather than as part of
// a longer number or word, written now: INV-2026-0042 is not part of
// INV-2026-00421. The send window writes a number that changed under it into
// the email the same way, so that an email sent later says what one sent now
// would have.
func renumbered(text, was, now string) string {
	if was == "" || was == now {
		return text
	}
	var b strings.Builder
	from := 0
	for {
		i := strings.Index(text[from:], was)
		if i < 0 {
			break
		}
		i += from
		end := i + len(was)
		before, _ := utf8.DecodeLastRuneInString(text[:i])
		after, _ := utf8.DecodeRuneInString(text[end:])
		if inWord(before) || inWord(after) {
			// Not whole: looked for again from the next character, as a
			// longer number may hold it whole later on.
			_, size := utf8.DecodeRuneInString(text[i:])
			b.WriteString(text[from : i+size])
			from = i + size
			continue
		}
		b.WriteString(text[from:i])
		b.WriteString(now)
		from = end
	}
	b.WriteString(text[from:])
	return b.String()
}

// inWord reports whether r would make a number beside it part of a longer
// one: a letter or a digit, in any script.
func inWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }
