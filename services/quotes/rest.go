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

package quotes

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/invoices"
)

// InvoiceRest drafts, by by, the invoice for the rest of what the approved
// quote numbered number bills once, as the work is done: its one-time
// lines, taxed on the day, less what its deposit invoice billed, unless that
// was voided (invoices.DraftRest). With no deposit, it is all of the
// one-time part. It is left a draft for staff to send. A quote not approved,
// or with nothing left to invoice once (it bills nothing once, its
// subscription bills it, or it is invoiced or drafted already), is a 409, as
// is one whose customer was archived or is billed in another currency now.
// It is the quote's page that answers.
func (s *Service) InvoiceRest(ctx context.Context, by audit.Actor, number string) (*Page, error) {
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		q, err := lockedQuote(ctx, tx, number)
		if err != nil {
			return err
		}
		switch {
		case q.Status != models.QuoteApproved:
			return apierr.Conflict("%s is not approved: what it bills once is invoiced once it is.", q.Number)
		case q.Total <= 0:
			return apierr.Conflict("%s bills nothing once.", q.Number)
		case q.OneTimeAs == models.QuoteOnceSubscription:
			return apierr.Conflict("%s's one-time part is billed with its subscription.", q.Number)
		}
		var made []models.Invoice
		if err := tx.WithContext(ctx).Where("quote_id = ?", q.ID).Find(&made).Error; err != nil {
			return fmt.Errorf("read the invoices the quote started: %w", err)
		}
		var deposit int64
		for _, inv := range made {
			switch {
			case inv.QuotePart == models.QuotePartOneTime:
				return apierr.Conflict("%s's one-time part is invoiced already.", q.Number)
			case inv.QuotePart == models.QuotePartDeposit && inv.Status != models.InvoiceVoid:
				// What it billed of the work: the late fees on it are
				// owed on it alone.
				deposit = inv.Total - inv.AmountFees
			}
		}
		c, err := restFor(ctx, tx, *q)
		if err != nil {
			return err
		}
		lines, _, err := partsOf(ctx, tx, q.ID)
		if err != nil {
			return err
		}
		_, err = s.bills.DraftRest(ctx, tx, by, *c, invoices.Rest{
			Quote: q.ID, QuoteNumber: q.Number, Name: q.Title, TermsDays: c.TermsDays, Lines: onceLines(lines),
			Deposit: deposit,
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.Page(ctx, number)
}

// restFor is the customer of q, approved, as the rest of it is invoiced:
// one archived since is refused, as is one billed in another currency now,
// which the deposit it takes off was not billed in.
func restFor(ctx context.Context, tx *gorm.DB, q models.Quote) (*models.Customer, error) {
	var c models.Customer
	if err := tx.WithContext(ctx).Take(&c, q.CustomerID).Error; err != nil {
		return nil, fmt.Errorf("find the quote's customer: %w", err)
	}
	if c.ArchivedAt != nil {
		return nil, apierr.Conflict("%s is archived: bring them back to invoice the rest of their quote.", c.Name)
	}
	if c.Currency != q.Currency {
		return nil, apierr.Conflict("%s is billed in %s now, and %s is in %s.", c.Name, c.Currency, q.Number,
			q.Currency)
	}
	return &c, nil
}
