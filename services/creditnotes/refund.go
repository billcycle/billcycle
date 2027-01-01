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

package creditnotes

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments"
)

// ActionRefunded is the trail's entry for a credit note's credit given back
// to its customer as money.
const ActionRefunded = "credit_notes.refunded"

// Refunded is a share of a credit note's credit that went back to its
// customer: how much, the day it went back and the moment, who gave it, by
// name, and the payment it went back through, which says how: to the card
// or bank account paid online, or by hand, outside BillCycle.
type Refunded struct {
	Amount  int64
	On      string
	At      time.Time
	By      string
	Payment models.Payment
}

// Refund gives what is left of the credit note numbered number back to its
// customer as money, as by gives it, and answers the credit note as its page
// then shows it. It goes back through the payment NoteBackFor chooses: the
// latest that paid the invoice the credit note is for, or else the
// customer's latest, with room left; as much as that payment has room for,
// and what it has none for stays credit. It pays back the credit, so no
// invoice is owed anything again; once nothing is left, the credit note is
// refunded.
//
// A credit note with nothing left, or a customer with no payment that can
// take the refund, is refused.
func (s *Service) Refund(ctx context.Context, by audit.Actor, number string) (*One, error) {
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		n, c, err := lockedNote(ctx, tx, number)
		if err != nil {
			return err
		}
		if n.Unused <= 0 || n.Status != models.CreditNoteOpen {
			return apierr.Conflict("Nothing is left of %s to refund.", n.Number)
		}
		back, err := s.needs.Credit.NoteBackFor(ctx, tx, n.CustomerID, n.Currency, n.InvoiceID)
		if err != nil {
			return err
		}
		if back == nil {
			return apierr.Conflict("Nothing %s paid can take a refund now.", c.Name)
		}
		return s.refund(ctx, tx, by, c, &n, back, min(n.Unused, back.Room))
	})
	if err != nil {
		return nil, err
	}
	return s.One(ctx, number)
}

// refund gives amount of credit note n back to customer c through the
// payment back names, through tx, as by gives it: the refund itself
// (payments.RefundNote), what is left of n then, which is refunded once
// nothing is, and the trail's entry, which says how much went back, through
// which payment, and how it was paid.
//
// Both are dated the moment the refund was given, not a moment after it: the
// payment provider's word that the money went back comes while it is given,
// and the history must tell of the refund before that word, not after.
func (s *Service) refund(ctx context.Context, tx *gorm.DB, by audit.Actor, c models.Customer, n *models.CreditNote,
	back *payments.NoteBack, amount int64) error {
	r, p, err := s.needs.Credit.RefundNote(ctx, tx, by, *n, back.Payment.Number, amount)
	if err != nil {
		return err
	}
	now := r.CreatedAt
	n.Unused, n.UpdatedAt = n.Unused-amount, now
	if n.Unused == 0 {
		n.Status = models.CreditNoteRefunded
	}
	if err := tx.WithContext(ctx).Model(&models.CreditNote{}).Where("id = ?", n.ID).
		Updates(map[string]any{"unused": n.Unused, "status": n.Status, "updated_at": now}).Error; err != nil {
		return fmt.Errorf("mark credit note %s refunded: %w", n.Number, err)
	}
	return audit.Record(ctx, tx, now, audit.Event{
		Actor: by, Action: ActionRefunded, About: audit.CreditNote(n.ID, c.ID),
		Details: map[string]any{
			"number": n.Number, "customer": c.Name, "amount": amount, "currency": n.Currency, "left": n.Unused,
			"payment": p.Number, "method": p.Method, "reference": p.Reference, "card": p.CardBrand,
			"bank": p.BankName, "last4": p.Last4, "online": p.Provider != "",
		},
	})
}

// lockedNote is the credit note numbered number, its row locked for the rest
// of tx, and its customer; one nobody has is not found.
func lockedNote(ctx context.Context, tx *gorm.DB, number string) (models.CreditNote, models.Customer, error) {
	var n models.CreditNote
	var c models.Customer
	err := db.LockForUpdate(tx.WithContext(ctx)).Where("number = ?", number).Take(&n).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return n, c, noCreditNote(number)
	case err != nil:
		return n, c, fmt.Errorf("find credit note %s: %w", number, err)
	}
	if err := tx.WithContext(ctx).Take(&c, n.CustomerID).Error; err != nil {
		return n, c, fmt.Errorf("find credit note %s's customer: %w", n.Number, err)
	}
	return n, c, nil
}

// refundsOf are the shares of the credit of the credit notes with ids that
// went back to their customers, by credit note, the first first, each with
// the payment it went back through, read through tx.
func refundsOf(ctx context.Context, tx *gorm.DB, ids []uint64) (map[uint64][]Refunded, error) {
	var rs []models.Refund
	if err := tx.WithContext(ctx).Where("credit_note_id IN ?", ids).Order("created_at").Order("id").Find(&rs).
		Error; err != nil {
		return nil, fmt.Errorf("find the credit notes' refunds: %w", err)
	}
	out := map[uint64][]Refunded{}
	if len(rs) == 0 {
		return out, nil
	}
	pids := make([]uint64, len(rs))
	for i, r := range rs {
		pids[i] = r.PaymentID
	}
	var ps []models.Payment
	if err := tx.WithContext(ctx).Where("id IN ?", unique(pids)).Find(&ps).Error; err != nil {
		return nil, fmt.Errorf("find the payments the credit went back through: %w", err)
	}
	byID := make(map[uint64]models.Payment, len(ps))
	for _, p := range ps {
		byID[p.ID] = p
	}
	for _, r := range rs {
		out[*r.CreditNoteID] = append(out[*r.CreditNoteID], Refunded{
			Amount: r.Amount, On: r.RefundedOn, At: r.CreatedAt, By: r.RefundedBy, Payment: byID[r.PaymentID],
		})
	}
	return out, nil
}
