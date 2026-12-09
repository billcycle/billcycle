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
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
)

// Remind sends the invoice numbered number a reminder now, as by chose to,
// to each address it goes to, each with a fresh link: the reminder while it
// is not late yet, which on its due date says it is due today, and the
// overdue email once it is.
//
// What staff chose does not keep this one from going, as a person on staff
// chose to send it: not the invoice's opt-out or its customer's, nor a
// reminder having gone today already, nor the customer being archived, whom
// Send again sends to as well. What each of the customer's people chose for
// themselves does: one who turned their reminders off is no more sent this
// one than the daily ones (models.Invoice.RemindersTo), as nobody but they
// may turn them back on; so an invoice everybody it goes to left themselves
// out of is refused, saying why. The daily one does not follow it the same
// day, as that one goes only to invoices nothing reminded that day. Only an
// open invoice is reminded: a void one is owed nothing.
func (s *Service) Remind(ctx context.Context, by audit.Actor, number string) (*Sent, error) {
	today := s.midnight()
	var out *Sent
	var r reminder
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		inv, err := lockedSent(ctx, tx, number)
		if err != nil {
			return err
		}
		if inv.Status != models.InvoiceDue {
			return apierr.Conflict("%s is not waiting to be paid, so it is sent no reminder.", number)
		}
		if r, err = reminderOn(inv.DueOn, today); err != nil {
			return err
		}
		if err := s.autopayStands(ctx, tx, inv); err != nil {
			return err
		}
		var c models.Customer
		if err := tx.WithContext(ctx).Take(&c, inv.CustomerID).Error; err != nil {
			return fmt.Errorf("find the invoice's customer: %w", err)
		}
		to, err := remindersTo(ctx, tx, inv)
		if err != nil {
			return err
		}
		if len(to) == 0 {
			return apierr.Conflict("Everybody %s goes to turned their reminders off, so it is sent no reminder.", number)
		}
		if err := s.queueReminder(ctx, tx, inv, c, r, to, byLink(inv.ID)); err != nil {
			return err
		}
		if err := s.recordReminder(ctx, tx, by, inv, r, to); err != nil {
			return err
		}
		out, err = s.sent(ctx, tx, inv)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("reminder sent", "invoice", out.Invoice.ID, "number", number, "step", r.step, "days", r.days,
		"to", len(out.RemindersTo), "by", by.Name)
	return out, nil
}

// byLink keys each email of a reminder somebody sent of the invoice with id
// by its link, which is new, as the invoice email is: however many are sent,
// none is taken for one sent before.
func byLink(id uint64) func(int, models.DocumentLink) string {
	return func(_ int, l models.DocumentLink) string { return fmt.Sprintf("reminder:%d:link:%d", id, l.ID) }
}

// MaxChosen is how many invoices may be reminded at once by choosing them:
// more than the list shows on a page, so that a page is never too many.
const MaxChosen = 100

// Reminded is what reminding several invoices at once came to: how many were
// sent a reminder, and how many were passed over, by why. LeftOut were left
// out of reminders, on their own or with their customer, or by everybody
// they go to, or their customer is archived; Today were reminded already
// that day; NotOpen were not owed when it came to them, being drafts, void,
// or deleted.
type Reminded struct {
	Sent, LeftOut, Today, NotOpen int
}

// The outcomes of reminding one invoice of several.
const (
	outcomeSent = iota
	outcomeLeftOut
	outcomeToday
	outcomeNotOpen
)

// RemindChosen sends each of the invoices with ids a reminder now, as by
// chose to, as Remind does: the email that fits the day, to the addresses
// the daily ones go to (models.Invoice.RemindersTo). Unlike one sent from
// an invoice's page, choosing several does not look at each, so the
// reminders go as the daily ones do, passing over an invoice left out of
// reminders, or with none of its addresses left, or reminded already that
// day, which the answer counts.
//
// Each is its own transaction, so that a reminder sent stays sent whatever
// meets the next. Trouble stops the rest, and is returned; sending them
// again then passes over those already reminded.
func (s *Service) RemindChosen(ctx context.Context, by audit.Actor, ids []uint64) (Reminded, error) {
	if len(ids) == 0 {
		return Reminded{}, invalid("ids", "Choose the invoices to remind.")
	}
	if len(ids) > MaxChosen {
		return Reminded{}, invalid("ids", "Choose at most %d invoices to remind at once.", MaxChosen)
	}
	return s.remindEach(ctx, by, slices.Compact(slices.Sorted(slices.Values(ids))))
}

// RemindOverdue sends every overdue invoice a reminder now, as by chose to,
// as RemindChosen does, the longest overdue first: the Overdue tab's Remind
// all now. Those left out of reminders and those reminded already that day
// are passed over, so that the customers the morning's reminders wrote to
// hear nothing more that day.
func (s *Service) RemindOverdue(ctx context.Context, by audit.Actor) (Reminded, error) {
	var ids []uint64
	if err := s.ofStatus(s.db.WithContext(ctx).Model(&models.Invoice{}), StatusOverdue).
		Order("due_on").Order("id").Pluck("id", &ids).Error; err != nil {
		return Reminded{}, fmt.Errorf("find the overdue invoices to remind: %w", err)
	}
	return s.remindEach(ctx, by, ids)
}

// remindEach sends each of the invoices with ids a reminder as by chose to,
// as RemindChosen says, and says what that came to.
func (s *Service) remindEach(ctx context.Context, by audit.Actor, ids []uint64) (Reminded, error) {
	today := s.midnight()
	var out Reminded
	for _, id := range ids {
		outcome, err := s.remindOne(ctx, by, id, today)
		if err != nil {
			return out, err
		}
		switch outcome {
		case outcomeSent:
			out.Sent++
		case outcomeLeftOut:
			out.LeftOut++
		case outcomeToday:
			out.Today++
		default:
			out.NotOpen++
		}
	}
	s.log.Info("reminders sent", "sent", out.Sent, "left_out", out.LeftOut, "today", out.Today,
		"not_open", out.NotOpen, "by", by.Name)
	return out, nil
}

// remindOne sends the invoice with id a reminder as by chose to, in a
// transaction of its own, unless it is not open, is left out of reminders, or
// was reminded today already; and says which. The invoice is locked first,
// and the trail read for a reminder since today began, as the worker reads
// it: so neither sends one the other did.
func (s *Service) remindOne(ctx context.Context, by audit.Actor, id uint64, today time.Time) (int, error) {
	var outcome int
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		outcome = outcomeNotOpen
		var inv models.Invoice
		err := db.LockForUpdate(tx.WithContext(ctx)).Take(&inv, id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("find the invoice to remind: %w", err)
		}
		if inv.Status != models.InvoiceDue {
			return nil
		}
		if err := s.autopayStands(ctx, tx, &inv); err != nil {
			return err
		}
		var c models.Customer
		if err := tx.WithContext(ctx).Take(&c, inv.CustomerID).Error; err != nil {
			return fmt.Errorf("find the invoice's customer: %w", err)
		}
		if inv.RemindersOff || c.RemindersOff || c.ArchivedAt != nil {
			outcome = outcomeLeftOut
			return nil
		}
		to, err := remindersTo(ctx, tx, &inv)
		if err != nil {
			return err
		}
		if len(to) == 0 {
			outcome = outcomeLeftOut
			return nil
		}
		n, err := remindersSince(ctx, tx, &inv, today)
		if err != nil {
			return err
		}
		if n > 0 {
			outcome = outcomeToday
			return nil
		}
		r, err := reminderOn(inv.DueOn, today)
		if err != nil {
			return err
		}
		if err := s.queueReminder(ctx, tx, &inv, c, r, to, byLink(inv.ID)); err != nil {
			return err
		}
		if err := s.recordReminder(ctx, tx, by, &inv, r, to); err != nil {
			return err
		}
		outcome = outcomeSent
		return nil
	})
	return outcome, err
}

// reminderOn is the step of reminding that an invoice due on dueOn, kept as
// 2026-12-09, is at on today, a midnight where the business is: before, the
// days until it is due, which are none on the day itself; after, the days
// since.
func reminderOn(dueOn string, today time.Time) (reminder, error) {
	due, err := time.Parse(time.DateOnly, dueOn)
	if err != nil {
		return reminder{}, fmt.Errorf("read the invoice's due date: %w", err)
	}
	// Both are midnights in UTC, which never changes its clocks, so the hours
	// between them are whole days.
	days := int(due.Sub(time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)).Hours() / 24)
	if days >= 0 {
		return reminder{step: StepBefore, days: days, dueOn: dueOn}, nil
	}
	return reminder{step: StepAfter, days: -days, dueOn: dueOn}, nil
}
