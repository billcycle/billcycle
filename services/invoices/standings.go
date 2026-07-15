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
	"time"

	"github.com/billcycle/billcycle/models"
)

// Standing is where a customer stands, as a list of somebody's customers
// says it beside each: the portal's Choose an account, and the switcher
// between them. Owed is what is left to pay of the open invoices in each
// currency they are in, the customer's own first, and empty when nothing
// is owed; Overdue is how many of them are late, by the business's day; and
// Clearing is whether a bank payment is still clearing towards any, which
// still owes until the bank answers.
type Standing struct {
	Owed     []Owed
	Overdue  int
	Clearing bool
}

// Standings are where each customer of cs stands. One who owes nothing is
// not in the answer, and stands as the zero Standing does. Each open
// invoice is read and added up here, rather than by the database, whose
// sums are a different type on each engine; somebody's customers never owe
// on so many that it matters.
func (s *Service) Standings(ctx context.Context, cs []models.Customer) (map[uint64]Standing, error) {
	out := map[uint64]Standing{}
	if len(cs) == 0 {
		return out, nil
	}
	own := make(map[uint64]string, len(cs))
	ids := make([]uint64, 0, len(cs))
	for _, c := range cs {
		own[c.ID] = c.Currency
		ids = append(ids, c.ID)
	}
	var open []models.Invoice
	if err := s.db.WithContext(ctx).
		Select("id", "customer_id", "status", "currency", "total", "amount_paid", "amount_clearing", "due_on").
		Where("status = ? AND customer_id IN ?", models.InvoiceDue, ids).Find(&open).Error; err != nil {
		return nil, fmt.Errorf("find what the customers owe: %w", err)
	}
	today := s.now().In(s.zone()).Format(time.DateOnly)
	owed := map[uint64]map[string]int64{}
	for _, inv := range open {
		st := out[inv.CustomerID]
		if owed[inv.CustomerID] == nil {
			owed[inv.CustomerID] = map[string]int64{}
		}
		owed[inv.CustomerID][inv.Currency] += inv.Balance()
		if inv.DueOn < today {
			st.Overdue++
		}
		st.Clearing = st.Clearing || inv.AmountClearing > 0
		out[inv.CustomerID] = st
	}
	for id, sums := range owed {
		st := out[id]
		st.Owed = inOrder(sums, own[id])
		out[id] = st
	}
	return out, nil
}
