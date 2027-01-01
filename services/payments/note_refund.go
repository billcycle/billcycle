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

package payments

import (
	"context"
	"fmt"
	"slices"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/utils"
)

// A credit note's credit can go back to its customer as money: through one
// of their payments, the way it was paid, as a refund of the payment would.
// It pays back the credit, not the payment's invoices, so each of them stays
// paid, and only what of the payment paid invoices can go back so: what it
// holds as account credit, or marked to give back, is the customer's money
// still, which a refund of the payment itself gives back.

// NoteBack is a payment a credit note's credit can go back through, and how
// much of the credit can go back through it now (Room): what of the payment
// paid invoices that has not gone back yet.
type NoteBack struct {
	Payment models.Payment
	Room    int64
}

// NoteBackFor is the payment a credit note's credit goes back through now,
// read through tx: of the customer with customerID, in currency, the latest
// with room left that paid the invoice with invoiceID, the one the credit
// note is for, and otherwise the customer's latest with room left, by the day
// it came in; nil when none has room. Only a payment this server can give
// back counts: one recorded by hand, which is given back outside BillCycle
// and recorded, or one made through a payment provider it takes payments
// through now.
func (s *Service) NoteBackFor(ctx context.Context, tx *gorm.DB, customerID uint64, currency string,
	invoiceID *uint64) (*NoteBack, error) {
	var ps []models.Payment
	if err := tx.WithContext(ctx).Where("customer_id = ? AND currency = ? AND status IN ?", customerID, currency,
		models.HoldingCredit).Order("received_on DESC").Order("id DESC").Find(&ps).Error; err != nil {
		return nil, fmt.Errorf("find the payments a refund can go back through: %w", err)
	}
	ps = slices.DeleteFunc(ps, func(p models.Payment) bool {
		return p.Provider != "" && s.named(p.Provider) == nil
	})
	if len(ps) == 0 {
		return nil, nil
	}
	ids := make([]uint64, len(ps))
	for i, p := range ps {
		ids[i] = p.ID
	}
	var rs []models.Refund
	if err := tx.WithContext(ctx).Where("payment_id IN ?", ids).Find(&rs).Error; err != nil {
		return nil, fmt.Errorf("read what went back of the payments: %w", err)
	}
	rooms := make([]int64, len(ps))
	for i, p := range ps {
		rooms[i] = noteRoom(p, slices.DeleteFunc(slices.Clone(rs), func(r models.Refund) bool {
			return r.PaymentID != p.ID
		}))
	}
	if invoiceID != nil {
		var paid []uint64
		if err := tx.WithContext(ctx).Model(&models.PaymentAllocation{}).Where("invoice_id = ?", *invoiceID).
			Pluck("payment_id", &paid).Error; err != nil {
			return nil, fmt.Errorf("find the payments that paid the invoice: %w", err)
		}
		for i, p := range ps {
			if rooms[i] > 0 && slices.Contains(paid, p.ID) {
				return &NoteBack{Payment: p, Room: rooms[i]}, nil
			}
		}
	}
	for i, p := range ps {
		if rooms[i] > 0 {
			return &NoteBack{Payment: p, Room: rooms[i]}, nil
		}
	}
	return nil, nil
}

// noteRoom is how much of a credit note's credit can go back through p once
// the refunds rs have: what can still go back of what it paid, less what it
// holds as account credit or marked to give back.
func noteRoom(p models.Payment, rs []models.Refund) int64 {
	amountLeft, _ := left(p, rs)
	return max(amountLeft-p.Unapplied, 0)
}

// notesBack is what of the refunds rs gave back credit notes' credit rather
// than the payment's own money: it came off none of the parts a refund of the
// payment comes off (partsOf), which reckon it in again.
func notesBack(rs []models.Refund) int64 {
	var out int64
	for _, r := range rs {
		if r.CreditNoteID != nil {
			out += r.Amount
		}
	}
	return out
}

// RefundNote gives amount of credit note n's credit back to its customer
// through their payment numbered number, through tx, the transaction the
// credit note changes in, as by gives it, and answers the refund and the
// payment as they are then.
//
// The payment is locked for the rest of tx, and must still have room for
// amount, in the credit note's currency. One made online goes back through
// the payment provider it came through, to the card or account it was paid
// with, before the refund is recorded, so that a refund the provider refused
// is never recorded; one recorded by hand is given back outside BillCycle,
// and this records that it was. The refund names the credit note, whose
// reason is its note; no invoice is owed anything again. The payment is part
// refunded, or refunded once all of it has gone back.
func (s *Service) RefundNote(ctx context.Context, tx *gorm.DB, by audit.Actor, n models.CreditNote, number string,
	amount int64) (models.Refund, models.Payment, error) {
	var p models.Payment
	if err := db.LockForUpdate(tx.WithContext(ctx)).Where("number = ? AND customer_id = ?", number, n.CustomerID).
		Take(&p).Error; err != nil {
		return models.Refund{}, p, fmt.Errorf("find payment %s: %w", number, err)
	}
	if err := canGoBack(p); err != nil {
		return models.Refund{}, p, err
	}
	// The refunds are read locked, as the payment is: tx has read the credit
	// note's customer already, and on MySQL and MariaDB a plain read goes on
	// seeing the database as it stood then, without a refund recorded while
	// this one waited for the payment.
	var before []models.Refund
	if err := db.LockForUpdate(tx.WithContext(ctx)).Where("payment_id = ?", p.ID).Find(&before).Error; err != nil {
		return models.Refund{}, p, fmt.Errorf("read the payment's refunds so far: %w", err)
	}
	if room := noteRoom(p, before); amount > room || p.Currency != n.Currency {
		return models.Refund{}, p, apierr.Conflict("No more than %s can go back through %s now.",
			utils.Amount(room, p.Currency), p.Number)
	}
	now := s.now()
	r := models.Refund{
		PaymentID: p.ID, Amount: amount, Reason: models.RefundCreditNote, Note: utils.Truncate(n.Reason, maxNote),
		RefundedOn: s.Today(), RefundedBy: utils.Truncate(by.Name, 255), CreatedAt: now, CreditNoteID: &n.ID,
	}
	amountLeft, feeLeft := left(p, before)
	if p.Provider != "" {
		given, err := s.giveBack(ctx, p, amount, p.Gross()-amountLeft-feeLeft)
		if err != nil {
			return models.Refund{}, p, err
		}
		if given.ID != "" && slices.ContainsFunc(before, func(b models.Refund) bool {
			return b.ProviderRefund == given.ID
		}) {
			return models.Refund{}, p, apierr.Conflict("The payment provider gave back this money already, which "+
				"is recorded as a refund of %s itself: see the payment's page.", p.Number)
		}
		r.ProviderRefund = utils.Truncate(given.ID, 255)
	}
	if err := tx.WithContext(ctx).Create(&r).Error; err != nil {
		return models.Refund{}, p, fmt.Errorf("record the refund of %s: %w", n.Number, err)
	}
	p.Status, p.UpdatedAt = models.PaymentPartRefunded, now
	if amount == amountLeft+feeLeft {
		p.Status = models.PaymentRefunded
	}
	if err := tx.WithContext(ctx).Model(&models.Payment{}).Where("id = ?", p.ID).
		Updates(map[string]any{"status": p.Status, "updated_at": now}).Error; err != nil {
		return models.Refund{}, p, fmt.Errorf("mark %s refunded: %w", p.Number, err)
	}
	s.log.Info("credit note refunded", "credit_note", n.Number, "payment", p.Number, "amount", amount,
		"by", by.Name)
	return r, p, nil
}
