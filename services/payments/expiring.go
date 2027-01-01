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
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/billcycle/billcycle/models"
)

// ExpiringCard is a saved card that stops working soon, and whose it is.
type ExpiringCard struct {
	Method   models.PaymentMethod
	Customer models.Customer
	// EndsOn is the last day the card works, as 2006-01-02: a card runs to
	// the end of the month printed on it.
	EndsOn string
}

// Expiring are the saved cards, kept by the card provider this server takes
// payments through, that stop working within the next within days where the
// business is, today included, the soonest first: Settings › Autopay & retries lists them, as
// the cards whose customers are about to be asked for the new one. A card
// of an archived customer is left out, as nothing charges it, and so is one
// whose expiry the provider never gave.
func (s *Service) Expiring(ctx context.Context, within int) ([]ExpiringCard, error) {
	out := []ExpiringCard{}
	if s.cards == nil {
		return out, nil
	}
	at := s.now().In(s.zone())
	today := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC)
	last := today.AddDate(0, 0, within)
	// A card runs to the end of its month, so every card that ends by last
	// is printed with a month from this one to last's, which the database
	// picks out; which of those in last's month end in time is counted
	// below, where a month's length is known. A month outside 1 to 12 is no
	// expiry, and would otherwise pass for the December before its year.
	var methods []models.PaymentMethod
	if err := s.db.WithContext(ctx).
		Where("provider = ? AND kind = ? AND exp_month BETWEEN 1 AND 12", s.cards.Name(), models.MethodCard).
		Where("exp_year * 100 + exp_month BETWEEN ? AND ?", printed(today), printed(last)).
		Find(&methods).Error; err != nil {
		return nil, fmt.Errorf("list the saved cards that expire: %w", err)
	}
	if len(methods) == 0 {
		return out, nil
	}
	ids := make([]uint64, 0, len(methods))
	for _, m := range methods {
		ids = append(ids, m.CustomerID)
	}
	var found []models.Customer
	if err := s.db.WithContext(ctx).Where("id IN ?", ids).Find(&found).Error; err != nil {
		return nil, fmt.Errorf("find the expiring cards' customers: %w", err)
	}
	byID := make(map[uint64]models.Customer, len(found))
	for _, c := range found {
		byID[c.ID] = c
	}
	for _, m := range methods {
		ends := time.Date(m.ExpYear, time.Month(m.ExpMonth)+1, 0, 0, 0, 0, 0, time.UTC)
		c, ok := byID[m.CustomerID]
		if ends.After(last) || !ok || c.Archived() {
			continue
		}
		out = append(out, ExpiringCard{Method: m, Customer: c, EndsOn: ends.Format(time.DateOnly)})
	}
	// The soonest first, as the page lists them; cards that end together go
	// by their customer, and a customer's own by when each was saved.
	slices.SortFunc(out, func(a, b ExpiringCard) int {
		return cmp.Or(cmp.Compare(a.EndsOn, b.EndsOn), cmp.Compare(a.Customer.Name, b.Customer.Name),
			cmp.Compare(a.Method.ID, b.Method.ID))
	})
	return out, nil
}

// printed is day's month as a card's expiry is compared in the database:
// its year and month as one number, 202612 for December 2026.
func printed(day time.Time) int { return day.Year()*100 + int(day.Month()) }
