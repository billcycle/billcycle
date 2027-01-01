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
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
)

// Found is what admin's search box finds of the invoices: up to its limit of
// them, how many there are in all, and Of, the customer whose invoices they
// all are when they are every one of that customer's, or nil. The box then
// leads to that customer's own list of their invoices rather than to the
// list searched, and says so in the drawing's words: "All 14 invoices for
// Harbor & Pine Dental".
type Found struct {
	Invoices []Listed
	Total    int64
	Of       *models.Customer
}

// Find is up to limit of the invoices text is found in, as the list finds
// them with When "Any time": in the number, what the invoice is for, the
// customer's name, or the total when text reads as an amount. Those whose
// number holds text come first, so that "0434" finds INV-2026-0434 before an
// invoice of $434.00; each part the latest dated first.
func (s *Service) Find(ctx context.Context, text string, limit int) (Found, error) {
	text = strings.TrimSpace(text)
	// Any time is no period at all: the list's filter, and its search alone.
	q := s.joined(ctx).Where(s.matching(text)).Session(&gorm.Session{})
	out := Found{Invoices: []Listed{}}
	if err := q.Count(&out.Total).Error; err != nil {
		return Found{}, fmt.Errorf("count the invoices found: %w", err)
	}
	if out.Total == 0 {
		return out, nil
	}
	var found []models.Invoice
	if err := db.Search(q, text, "invoices.number").Select("invoices.*").
		Order("invoices.issued_on DESC").Order("invoices.id DESC").Limit(limit).Find(&found).Error; err != nil {
		return Found{}, fmt.Errorf("find the invoices whose numbers hold what was typed: %w", err)
	}
	// Fewer than limit have text in their numbers, so every one that does is
	// in found, and the rest are what else text is found in.
	if len(found) < limit {
		rest := q
		if len(found) > 0 {
			ids := make([]uint64, 0, len(found))
			for _, inv := range found {
				ids = append(ids, inv.ID)
			}
			rest = rest.Where("invoices.id NOT IN ?", ids)
		}
		var more []models.Invoice
		if err := rest.Select("invoices.*").Order("invoices.issued_on DESC").Order("invoices.id DESC").
			Limit(limit - len(found)).Find(&more).Error; err != nil {
			return Found{}, fmt.Errorf("find the invoices found: %w", err)
		}
		found = append(found, more...)
	}
	var err error
	if out.Invoices, err = s.withCustomers(ctx, found); err != nil {
		return Found{}, err
	}
	if err := s.withSchedules(ctx, out.Invoices); err != nil {
		return Found{}, err
	}
	// Whose they are: one customer's, when no second customer has any of
	// them, and then all of that customer's when they have no more.
	var whose []uint64
	if err := q.Distinct().Limit(2).Pluck("invoices.customer_id", &whose).Error; err != nil {
		return Found{}, fmt.Errorf("find whose the invoices found are: %w", err)
	}
	if len(whose) == 1 {
		var theirs int64
		if err := s.db.WithContext(ctx).Model(&models.Invoice{}).Where("customer_id = ?", whose[0]).
			Count(&theirs).Error; err != nil {
			return Found{}, fmt.Errorf("count the customer's invoices: %w", err)
		}
		if theirs == out.Total {
			of := out.Invoices[0].Customer
			out.Of = &of
		}
	}
	return out, nil
}

// Owed is what each of the customers whose IDs are given owes: their sent
// invoices not voided, in each currency, the currencies in order. Until
// payments are taken, an invoice sent owes its total. A customer who owes
// nothing is left out. Each total is read and added up here, as Overdue's
// are, rather than by the database, whose sums are a different type on each
// engine.
func (s *Service) Owed(ctx context.Context, customers []uint64) (map[uint64][]Owed, error) {
	out := map[uint64][]Owed{}
	if len(customers) == 0 {
		return out, nil
	}
	var rows []struct {
		CustomerID uint64
		Currency   string
		Total      int64
	}
	if err := s.db.WithContext(ctx).Model(&models.Invoice{}).Select("customer_id", "currency", leftToPay).
		Where("status = ? AND customer_id IN ?", models.InvoiceDue, customers).
		Order("customer_id").Order("currency").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("find what the customers owe: %w", err)
	}
	for _, r := range rows {
		owed := out[r.CustomerID]
		if n := len(owed); n > 0 && owed[n-1].Currency == r.Currency {
			owed[n-1].Total += r.Total
			continue
		}
		out[r.CustomerID] = append(owed, Owed{Currency: r.Currency, Total: r.Total})
	}
	return out, nil
}

// ByIDs is the invoices whose IDs are among ids, with whom each is to and, for
// a draft, its scheduled send, in no order. An ID no invoice has is left out.
func (s *Service) ByIDs(ctx context.Context, ids []uint64) ([]Listed, error) {
	if len(ids) == 0 {
		return []Listed{}, nil
	}
	var found []models.Invoice
	if err := s.db.WithContext(ctx).Where("id IN ?", ids).Find(&found).Error; err != nil {
		return nil, fmt.Errorf("find the invoices: %w", err)
	}
	out, err := s.withCustomers(ctx, found)
	if err != nil {
		return nil, err
	}
	if err := s.withSchedules(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}
