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

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
)

// LateFeeFigures are what Settings › Late fees says of the fees added: how
// many this year, and what they come to, and an invoice to work its rule out
// on.
type LateFeeFigures struct {
	// Count is how many late fees were added this year, where the business
	// is, and still stand on invoices not voided; Totals are what they come
	// to in each currency, the business's first, each fee as its line on the
	// invoice prints it, before any tax on it.
	Count  int64
	Totals []Owed
	// Example is the invoice the page works the rule out on; nil when there
	// is none.
	Example *LateFeeExample
}

// LateFeeExample is an invoice the late fee's rule is worked out on, to its
// customer: the one the latest fee standing was added to, with that fee, the
// page saying what came of it; or else, before any was, the open invoice due
// the longest, with none, the page saying what would. Base is what a fee is
// a percent of: what the invoice owed, less the fees standing then.
type LateFeeExample struct {
	Invoice  models.Invoice
	Customer models.Customer
	Base     int64
	Fee      *models.LateFee
}

// LateFeeFigures are the figures, as they stand.
//
// What the fees come to is read a fee at a time and added up here, as what
// is overdue is (Overdue): the engines add a column of whole numbers up into
// numbers of different kinds. The fees of a voided invoice are left out, as
// nobody owes them, and so are those removed.
func (s *Service) LateFeeFigures(ctx context.Context) (LateFeeFigures, error) {
	today := s.Today()
	var fees []struct {
		Currency string
		Amount   int64
	}
	if err := s.db.WithContext(ctx).Model(&models.LateFee{}).
		Joins("JOIN invoices ON invoices.id = late_fees.invoice_id").
		Where("late_fees.removed_at IS NULL AND invoices.status <> ? AND late_fees.added_on >= ?",
			models.InvoiceVoid, today[:4]+"-01-01").
		Select("invoices.currency", "late_fees.amount").Find(&fees).Error; err != nil {
		return LateFeeFigures{}, fmt.Errorf("find this year's late fees: %w", err)
	}
	sums := map[string]int64{}
	for _, f := range fees {
		sums[f.Currency] += f.Amount
	}
	out := LateFeeFigures{Count: int64(len(fees)), Totals: inOrder(sums, s.settings.Current().General.Currency)}
	example, err := s.lateFeeExample(ctx)
	if err != nil {
		return LateFeeFigures{}, err
	}
	out.Example = example
	return out, nil
}

// lateFeeExample is the figures' Example, nil when there is no invoice to
// work the rule out on: none has taken a fee, and none is open but those
// left out of late fees, which no fee would be added to.
func (s *Service) lateFeeExample(ctx context.Context) (*LateFeeExample, error) {
	var fee models.LateFee
	err := s.db.WithContext(ctx).Model(&models.LateFee{}).
		Joins("JOIN invoices ON invoices.id = late_fees.invoice_id").
		Where("late_fees.removed_at IS NULL AND invoices.status <> ?", models.InvoiceVoid).
		Select("late_fees.*").Order("late_fees.added_at DESC").Order("late_fees.id DESC").Take(&fee).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("find the latest late fee: %w", err)
	}
	var inv models.Invoice
	if err == nil {
		err = s.db.WithContext(ctx).Take(&inv, fee.InvoiceID).Error
	} else {
		err = s.db.WithContext(ctx).Where("status = ? AND late_fees_off = ?", models.InvoiceDue, false).
			Order("due_on").Order("id").Take(&inv).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
	}
	if err != nil {
		return nil, fmt.Errorf("find the invoice to work the late fee out on: %w", err)
	}
	out := &LateFeeExample{Invoice: inv, Base: inv.Balance() - inv.AmountFees}
	if fee.ID != 0 {
		out.Fee, out.Base = &fee, fee.Base
	}
	if err := s.db.WithContext(ctx).Take(&out.Customer, inv.CustomerID).Error; err != nil {
		return nil, fmt.Errorf("find the customer of the invoice to work the late fee out on: %w", err)
	}
	return out, nil
}
