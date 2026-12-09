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

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/utils"
)

// Rest is the rest of what a quote bills once, as Invoice the rest drafts
// it: the quote, by its ID and number; what it is for, which titles the
// invoice; how long the invoice gives to pay it; the quote's one-time lines,
// as it has them; and Deposit, what its deposit invoice billed, which the
// invoice takes off (models.Invoice.Deposit), 0 when there is none to take.
type Rest struct {
	Quote       uint64
	QuoteNumber string
	Name        string
	TermsDays   int
	Lines       []models.InvoiceLine
	Deposit     int64
}

// DraftRest drafts, through tx, by by, the invoice for the rest of what a
// quote bills c once: its one-time lines, taxed by c's rates today, as the
// tax on all of the work comes with them, less the deposit; kept as the
// quote's one-time invoice, which it has one of. It is left a draft, for
// staff to send when the work is done, and is worked out again as it is
// sent. Lines that come to less than the deposit with their tax are
// refused (covered).
func (s *Service) DraftRest(ctx context.Context, tx *gorm.DB, by audit.Actor, c models.Customer, rest Rest,
) (*models.Invoice, error) {
	now := s.now()
	inv, d, worked, err := s.runDraft(ctx, c, Run{
		Name: rest.Name, TermsDays: rest.TermsDays, Lines: rest.Lines, Quote: rest.Quote,
		QuoteNumber: rest.QuoteNumber, Part: models.QuotePartOneTime,
	}, now.In(s.zone()), now)
	if err != nil {
		return nil, err
	}
	inv.CreatedBy, inv.Deposit = by.Name, rest.Deposit
	totals(&inv, worked)
	if err := covered(inv); err != nil {
		return nil, err
	}
	if err := tx.WithContext(ctx).Create(&inv).Error; err != nil {
		return nil, fmt.Errorf("draft the rest of the quote: %w", err)
	}
	if _, err := writeParts(ctx, tx, inv, d, worked, &c); err != nil {
		return nil, err
	}
	ds := details(inv)
	ds["quote"] = rest.QuoteNumber
	if err := audit.Record(ctx, tx, now, audit.Event{
		Actor: by, Action: ActionDraftMade, Details: ds, About: audit.Invoice(inv.ID, c.ID),
	}); err != nil {
		return nil, err
	}
	return &inv, nil
}

// covered refuses inv, which takes a quote's deposit off, when its lines
// come to less than that with their tax: as they are changed, or as the tax
// is worked out again as it is sent, its customer having moved or become
// exempt since.
func covered(inv models.Invoice) error {
	if inv.Total >= 0 {
		return nil
	}
	return invalid("lines", "The lines come to %s with their tax, less than the deposit of %s taken off them.",
		utils.Amount(inv.Total+inv.Deposit, inv.Currency), utils.Amount(inv.Deposit, inv.Currency))
}

// depositTaken is the number of the deposit invoice whose deposit inv takes
// off, as it bills the rest of a quote, which its sheet names beside it; ""
// when it takes none, or the deposit has no number yet.
func depositTaken(ctx context.Context, tx *gorm.DB, inv models.Invoice) (string, error) {
	if inv.Deposit == 0 || inv.QuoteID == nil {
		return "", nil
	}
	var found []models.Invoice
	if err := tx.WithContext(ctx).Select("id", "number").
		Where("quote_id = ? AND quote_part = ?", *inv.QuoteID, models.QuotePartDeposit).Limit(1).Find(&found).
		Error; err != nil {
		return "", fmt.Errorf("find the deposit the invoice takes off: %w", err)
	}
	if len(found) == 0 || found[0].Number == nil {
		return "", nil
	}
	return *found[0].Number, nil
}
