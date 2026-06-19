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
	"time"

	"github.com/billcycle/billcycle/models"
)

// Disputed is a payment the card holder's bank disputed, or whose payer
// asked PayPal for it back, as Home lists it for staff to answer at the
// provider: its number, whose it is, what was charged, who took it, and when
// the provider told BillCycle of the dispute.
type Disputed struct {
	Number   string
	Slug     string
	Customer string
	Currency string
	// Amount is what was charged, the card or PayPal fee with it: a dispute
	// asks for the whole charge back.
	Amount     int64
	Provider   string
	DisputedAt time.Time
}

// disputedRow is a Disputed as the query reads it, the charge in its two
// parts.
type disputedRow struct {
	Number     string
	Slug       string
	Customer   string
	Currency   string
	Amount     int64
	Fee        int64
	Provider   string
	DisputedAt time.Time
}

// Disputed lists the payments whose disputes arrived at since or later and
// are disputed still, the latest dispute first. They are found from the
// trail's entries (applyDispute), which say when each dispute came, as the
// payment itself does not.
func (s *Service) Disputed(ctx context.Context, since time.Time) ([]Disputed, error) {
	var rows []disputedRow
	if err := s.db.WithContext(ctx).Table("activity").
		Select("payments.number, customers.slug, customers.name AS customer, payments.currency, payments.amount, "+
			"payments.fee, payments.provider, activity.occurred_at AS disputed_at").
		Joins("JOIN payments ON payments.id = activity.subject_id").
		Joins("JOIN customers ON customers.id = payments.customer_id").
		Where("activity.action = ? AND activity.subject_kind = ? AND activity.occurred_at >= ? AND payments.status = ?",
			ActionDisputed, models.SubjectPayment, since.UTC(), models.PaymentDisputed).
		Order("activity.occurred_at DESC").Order("activity.id DESC").
		Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("find the payments disputed lately: %w", err)
	}
	out := make([]Disputed, 0, len(rows))
	for _, r := range rows {
		out = append(out, Disputed{
			Number: r.Number, Slug: r.Slug, Customer: r.Customer, Currency: r.Currency, Amount: r.Amount + r.Fee,
			Provider: r.Provider, DisputedAt: r.DisputedAt.UTC(),
		})
	}
	return out, nil
}
