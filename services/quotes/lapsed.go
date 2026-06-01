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

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
)

// DropLapsed throws away the deposit drafts of the quotes that ran out
// unanswered, as the reminders worker's morning pass: a deposit is drafted to
// go out the moment its quote is approved, which one that ran out cannot be.
// Extend and resend drafts it again.
//
// Each is its own transaction, with the quote locked and looked at again, so
// that one extended since the pass looked keeps its draft. One that meets
// trouble is left to the next pass, and the others still go; the last such
// trouble is returned.
func (s *Service) DropLapsed(ctx context.Context) error {
	today := s.Today()
	var ids []uint64
	if err := s.db.WithContext(ctx).Model(&models.Quote{}).
		Joins("JOIN invoices ON invoices.quote_id = quotes.id").
		Where("quotes.status = ? AND quotes.valid_until < ? AND invoices.status = ?", models.QuotePending, today,
			models.InvoiceDraft).
		Order("quotes.id").Pluck("quotes.id", &ids).Error; err != nil {
		return fmt.Errorf("find the quotes that ran out: %w", err)
	}
	var trouble error
	for _, id := range ids {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := s.dropLapsed(ctx, id, today); err != nil {
			s.log.Error("could not throw away the deposit of a quote that ran out; the next pass tries again",
				"quote", id, "error", err)
			trouble = err
		}
	}
	return trouble
}

// dropLapsed throws away the deposit draft of the quote with id, as
// DropLapsed does, once it is locked and found still to have run out today.
func (s *Service) dropLapsed(ctx context.Context, id uint64, today string) error {
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var q models.Quote
		if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&q, id).Error; err != nil {
			return fmt.Errorf("find quote %d that ran out: %w", id, err)
		}
		if q.Standing(today) != models.QuoteExpired {
			return nil
		}
		return s.bills.DropDeposit(ctx, tx, q.ID)
	})
}
