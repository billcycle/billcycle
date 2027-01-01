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
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/utils"
)

// KeepDeposit keeps the draft of the deposit quote q asks for in step with
// it, through tx, the transaction q is saved or sent in: made by the save
// that first asks for one, by by; worked out again from q as it now stands
// by every later one; and thrown away by one that asks for none. c is q's
// customer.
//
// The deposit is an invoice of one untaxed line naming the quote, the tax
// being billed with the rest of the work; due on receipt; dated the day it
// was last kept; and going to every address c's invoices go to. It is held
// for the quote (held): refused to everything else, so that it is never
// sent, changed or thrown away on its own, until the quote is approved and
// it is sent with what the approval starts. Nothing it does is written to
// the trail, which the quote's own entries tell.
func (s *Service) KeepDeposit(ctx context.Context, tx *gorm.DB, by audit.Actor, q models.Quote, c models.Customer,
) error {
	if q.OneTimeAs != models.QuoteOnceDeposit || q.Deposit <= 0 {
		return s.DropDeposit(ctx, tx, q.ID)
	}
	before, err := depositOf(ctx, tx, q.ID)
	if err != nil {
		return err
	}
	now := s.now()
	issued := now.In(s.zone()).Format(time.DateOnly)
	what, says := s.sending.Documents.DepositLine(c.Language, q.Title, q.DepositPercent, q.Number)
	what = utils.Truncate(what, min(maxTitle, maxDescription))
	lines := []line{{InvoiceLine: models.InvoiceLine{
		LineNo: 1, Kind: models.LineItem, Description: what, Details: says, Quantity: 1000, UnitPrice: q.Deposit,
	}}}
	// Untaxed, it comes to the deposit, with no rate to look up: the rates
	// of the day it is sent are worked out as it is (workAgain).
	worked := Worked{Lines: []int64{q.Deposit}, Subtotal: q.Deposit, Total: q.Deposit}
	lines[0].Amount = q.Deposit
	inv := models.Invoice{
		CustomerID: c.ID, Status: models.InvoiceDraft, Title: what, IssuedOn: issued, DueOn: issued,
		Currency: q.Currency, SendTo: invoicedTo(c), CreatedBy: by.Name, CreatedAt: now, UpdatedAt: now,
		QuoteID: &q.ID, QuotePart: models.QuotePartDeposit,
	}
	totals(&inv, worked)
	d := draft{invoice: inv, lines: lines}
	if before == nil {
		if err := tx.WithContext(ctx).Create(&inv).Error; err != nil {
			return fmt.Errorf("draft the quote's deposit: %w", err)
		}
		_, err := writeParts(ctx, tx, inv, d, worked, &c)
		return err
	}
	beforeLines, err := linesOf(ctx, tx, before.ID)
	if err != nil {
		return err
	}
	beforeTaxes, err := taxesOf(ctx, tx, before.ID)
	if err != nil {
		return err
	}
	inv.ID, inv.CreatedBy, inv.CreatedAt = before.ID, before.CreatedBy, before.CreatedAt
	if same(*before, beforeLines, beforeTaxes, inv, lines, worked.Taxes) {
		return nil
	}
	if err := tx.WithContext(ctx).Save(&inv).Error; err != nil {
		return fmt.Errorf("keep the quote's deposit: %w", err)
	}
	if err := clearParts(ctx, tx, inv.ID); err != nil {
		return err
	}
	_, err = writeParts(ctx, tx, inv, d, worked, &c)
	return err
}

// SendDeposit keeps the draft of the deposit quote q asks for, through tx,
// the transaction approving q, dated today, and schedules it to be sent now,
// as a run's invoice is (scheduleRun): the scheduled sends send it within a
// minute, as BillCycle, the customer's yes being what sends it. c is q's
// customer. It is the deposit invoice, or nil when q asks for none.
func (s *Service) SendDeposit(ctx context.Context, tx *gorm.DB, by audit.Actor, q models.Quote, c models.Customer,
) (*models.Invoice, error) {
	if err := s.KeepDeposit(ctx, tx, by, q, c); err != nil {
		return nil, err
	}
	inv, err := depositOf(ctx, tx, q.ID)
	if err != nil || inv == nil {
		return nil, err
	}
	run := Run{Quote: q.ID, QuoteNumber: q.Number, Part: models.QuotePartDeposit}
	return inv, s.scheduleRun(ctx, tx, *inv, c, run, s.now())
}

// DropDeposit throws away, through tx, the draft of the deposit the quote
// with id asked for, its line and its taxes with it, when it has one: the
// quote asks for none now, or was thrown away, or ran out.
func (s *Service) DropDeposit(ctx context.Context, tx *gorm.DB, quote uint64) error {
	inv, err := depositOf(ctx, tx, quote)
	if err != nil || inv == nil {
		return err
	}
	if err := clearParts(ctx, tx, inv.ID); err != nil {
		return err
	}
	if err := tx.WithContext(ctx).Delete(&models.Invoice{}, inv.ID).Error; err != nil {
		return fmt.Errorf("throw away the quote's deposit: %w", err)
	}
	return nil
}

// depositOf is the draft of the deposit the quote with id asks for, its row
// locked for the rest of tx, or nil when it has none.
func depositOf(ctx context.Context, tx *gorm.DB, quote uint64) (*models.Invoice, error) {
	var inv models.Invoice
	err := db.LockForUpdate(tx.WithContext(ctx)).
		Where("quote_id = ? AND quote_part = ? AND status = ?", quote, models.QuotePartDeposit, models.InvoiceDraft).
		Take(&inv).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find the quote's deposit: %w", err)
	}
	return &inv, nil
}

// held refuses inv while the quote whose deposit it is holds it: until the
// quote is approved, it changes with the quote, and is sent with what the
// approval starts.
func held(ctx context.Context, tx *gorm.DB, inv *models.Invoice) error {
	number, err := holder(ctx, tx, inv)
	if err != nil || number == "" {
		return err
	}
	return apierr.Conflict("This is the deposit on %s: it changes with the quote, and is sent when the quote is "+
		"approved.", number)
}

// holder is the number of the quote holding inv, the draft of the deposit
// it asks for, until it is approved; "" for an invoice no quote holds.
func holder(ctx context.Context, tx *gorm.DB, inv *models.Invoice) (string, error) {
	if inv.QuoteID == nil || !inv.IsDraft() {
		return "", nil
	}
	var q models.Quote
	if err := tx.WithContext(ctx).Select("id", "number", "status").Take(&q, *inv.QuoteID).Error; err != nil {
		return "", fmt.Errorf("find the invoice's quote: %w", err)
	}
	if q.Status == models.QuoteApproved {
		return "", nil
	}
	return q.Number, nil
}

// withHolds names, for each draft listed that a quote holds, the quote
// (Listed.HeldBy), where the draft is opened.
func (s *Service) withHolds(ctx context.Context, listed []Listed) error {
	var quotes []uint64
	for i := range listed {
		if inv := &listed[i].Invoice; inv.IsDraft() && inv.QuoteID != nil {
			quotes = append(quotes, *inv.QuoteID)
		}
	}
	if len(quotes) == 0 {
		return nil
	}
	var found []models.Quote
	if err := s.db.WithContext(ctx).Select("id", "number").Where("id IN ? AND status <> ?", quotes,
		models.QuoteApproved).Find(&found).Error; err != nil {
		return fmt.Errorf("find the drafts' quotes: %w", err)
	}
	numbers := make(map[uint64]string, len(found))
	for _, q := range found {
		numbers[q.ID] = q.Number
	}
	for i := range listed {
		if inv := &listed[i].Invoice; inv.IsDraft() && inv.QuoteID != nil {
			listed[i].HeldBy = numbers[*inv.QuoteID]
		}
	}
	return nil
}
