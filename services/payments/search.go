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
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
)

// Hits are what admin's search box finds among the payments: the latest few,
// and how many there are in all.
type Hits struct {
	Payments []Hit
	Total    int64
}

// Hit is a payment as the search box shows one: the payment and its customer,
// and the numbers of the invoices it paid, in the order it paid them, which
// say what it was for, as the drawing's results do, and why typing an
// invoice's number found it.
type Hit struct {
	Listed
	Invoices []string
}

// Search finds text among the payments as admin's search box does: in a
// payment's number, its reference (a check's number, a bank's) or the
// provider's IDs for it (Stripe's or PayPal's), in the number of an invoice
// it paid, or as its amount, the latest received first, limit of them. A customer's name is left to the customers the box finds, so
// that typing a name does not list their payments again under them, as the
// drawing's box does not; typing an invoice's number finds the payments
// towards it beside it, as the drawing's does.
func (s *Service) Search(ctx context.Context, text string, limit int) (Hits, error) {
	out := Hits{Payments: []Hit{}}
	text = strings.TrimSpace(text)
	if text == "" {
		return out, nil
	}
	q := s.db.WithContext(ctx).Model(&models.Payment{}).
		Where(s.matching(text, referenced...).Or("payments.id IN (?)", s.towards(text))).
		Session(&gorm.Session{})
	if err := q.Count(&out.Total).Error; err != nil {
		return Hits{}, fmt.Errorf("count the payments found: %w", err)
	}
	var found []models.Payment
	if err := q.Order("payments.received_on DESC").Order("payments.id DESC").Limit(limit).
		Find(&found).Error; err != nil {
		return Hits{}, fmt.Errorf("find the payments: %w", err)
	}
	hits, err := s.hits(ctx, found)
	if err != nil {
		return Hits{}, err
	}
	out.Payments = hits
	return out, nil
}

// ByNumbers is the payments numbered, as the search box shows them, in no
// order: a number no payment has is left out. It says what each payment
// somebody opened lately is now.
func (s *Service) ByNumbers(ctx context.Context, numbers []string) ([]Hit, error) {
	if len(numbers) == 0 {
		return []Hit{}, nil
	}
	var found []models.Payment
	if err := s.db.WithContext(ctx).Where("number IN ?", numbers).Find(&found).Error; err != nil {
		return nil, fmt.Errorf("find the payments opened: %w", err)
	}
	return s.hits(ctx, found)
}

// hits is the payments found, each with its customer and the invoices it
// paid.
func (s *Service) hits(ctx context.Context, found []models.Payment) ([]Hit, error) {
	listed, err := s.withCustomers(ctx, found)
	if err != nil || len(listed) == 0 {
		return []Hit{}, err
	}
	ids := make([]uint64, 0, len(found))
	for _, p := range found {
		ids = append(ids, p.ID)
	}
	var rows []struct {
		PaymentID uint64 `gorm:"column:payment_id"`
		Number    string `gorm:"column:number"`
	}
	if err := s.db.WithContext(ctx).Model(&models.PaymentAllocation{}).
		Select("payment_allocations.payment_id, invoices.number").
		Joins("JOIN invoices ON invoices.id = payment_allocations.invoice_id").
		Where("payment_allocations.payment_id IN ?", ids).Order("payment_allocations.id").
		Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("find what the payments paid: %w", err)
	}
	paid := make(map[uint64][]string, len(found))
	for _, r := range rows {
		paid[r.PaymentID] = append(paid[r.PaymentID], r.Number)
	}
	out := make([]Hit, 0, len(listed))
	for _, l := range listed {
		out = append(out, Hit{Listed: l, Invoices: append([]string{}, paid[l.Payment.ID]...)})
	}
	return out, nil
}
