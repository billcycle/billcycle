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
	"fmt"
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
// Nothing that keeps the daily reminders from an invoice keeps this one, as a
// person chose to send it: not the invoice's opt-out or its customer's, nor
// a reminder having gone today already, nor the customer being archived,
// whom Send again sends to as well. The daily one does not follow it the
// same day, as that one goes only to invoices nothing reminded that day.
// Only an open invoice is reminded: a void one is owed nothing.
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
			return apierr.Conflict("%s is %s, so it is sent no reminder.", number, inv.Status)
		}
		if r, err = reminderOn(inv.DueOn, today); err != nil {
			return err
		}
		var c models.Customer
		if err := tx.WithContext(ctx).Take(&c, inv.CustomerID).Error; err != nil {
			return fmt.Errorf("find the invoice's customer: %w", err)
		}
		// Each is keyed by its link, which is new, as the invoice email is:
		// however many are sent, none is taken for one sent before.
		key := func(_ int, l models.DocumentLink) string { return fmt.Sprintf("reminder:%d:link:%d", inv.ID, l.ID) }
		if err := s.queueReminder(ctx, tx, inv, c, r, key); err != nil {
			return err
		}
		if err := s.recordReminder(ctx, tx, by, inv, r); err != nil {
			return err
		}
		out, err = s.sent(ctx, tx, inv)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("reminder sent", "invoice", out.Invoice.ID, "number", number, "step", r.step, "days", r.days,
		"to", len(out.Invoice.SendTo), "by", by.Name)
	return out, nil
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
		return reminder{step: stepBefore, days: days, dueOn: dueOn}, nil
	}
	return reminder{step: stepAfter, days: -days, dueOn: dueOn}, nil
}
