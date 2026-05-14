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

	"github.com/billcycle/billcycle/models"
)

// FeeAdded is a late fee added lately to an invoice still owed, as Home's
// Needs attention says it: the invoice, whose it is, what the fee added to
// its Total and the day it was added.
type FeeAdded struct {
	ID       uint64
	Number   string
	Currency string
	DueOn    string
	// Customer and Slug are the customer's name and the slug their page is
	// at, as they are now.
	Customer string
	Slug     string
	Total    int64
	AddedOn  string
}

// FeesAdded reads the late fees added on since or later that still stand on
// invoices still owed, the newest first, and of those added the same day the
// last added first. Only the newest of each invoice is in the answer, as one
// row says the invoice is late and what it now costs: a fee removed, or an
// invoice paid or void, has nothing left to deal with.
func (s *Service) FeesAdded(ctx context.Context, since string) ([]FeeAdded, error) {
	var all []FeeAdded
	if err := s.db.WithContext(ctx).Model(&models.LateFee{}).
		Joins("JOIN invoices ON invoices.id = late_fees.invoice_id").
		Joins("JOIN customers ON customers.id = invoices.customer_id").
		Where("late_fees.removed_at IS NULL AND late_fees.added_on >= ? AND invoices.status = ?", since,
			models.InvoiceDue).
		Select("invoices.id, invoices.number, invoices.currency, invoices.due_on, " +
			"customers.name AS customer, customers.slug, late_fees.total, late_fees.added_on").
		Order("late_fees.added_on DESC").Order("late_fees.id DESC").Scan(&all).Error; err != nil {
		return nil, fmt.Errorf("find the late fees added: %w", err)
	}
	out := []FeeAdded{}
	seen := map[uint64]bool{}
	for _, f := range all {
		if !seen[f.ID] {
			seen[f.ID] = true
			out = append(out, f)
		}
	}
	return out, nil
}
