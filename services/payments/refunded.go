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

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
)

// RefundListed is money given back from a payment as Payments' Refunds tab
// lists it: the refund, the payment it came from, whose payment it was, and
// for a credit note's credit that went back through it, the credit note's
// number, which the tab lists it by ("" for any other refund).
type RefundListed struct {
	Refund     models.Refund
	Payment    models.Payment
	Customer   models.Customer
	CreditNote string
}

// RefundPage is a page of refunds, how many there are in all, and what this
// year's came to in each currency, the business's first and there even at
// nothing, as the tab's card says it over them. ToGiveBack are the payments
// with money marked to give back that no refund has taken yet, the one
// waiting longest first, which the tab lists over the refunds, and GiveBack
// what that money comes to in each currency, the business's first.
type RefundPage struct {
	Items      []RefundListed
	Total      int64
	ThisYear   []Sum
	ToGiveBack []Listed
	GiveBack   []Sum
}

// Refunds is a page of every refund, the latest given back first, and the
// last recorded first of those given back on the same day, with every
// payment that has money marked to give back, however many there are: each
// is something staff are still to do. A lost dispute's money that came
// back is no refund the tab lists or adds up (standingRefunds): it is the
// business's again, and its payment's page tells of it.
func (s *Service) Refunds(ctx context.Context, limit, offset int) (*RefundPage, error) {
	out := &RefundPage{Items: []RefundListed{}}
	if err := s.db.WithContext(ctx).Model(&models.Refund{}).Scopes(standingRefunds).Count(&out.Total).
		Error; err != nil {
		return nil, fmt.Errorf("count the refunds: %w", err)
	}
	var found []models.Refund
	if err := s.db.WithContext(ctx).Scopes(standingRefunds).Order("refunded_on DESC").Order("id DESC").
		Limit(limit).Offset(offset).Find(&found).Error; err != nil {
		return nil, fmt.Errorf("list the refunds: %w", err)
	}
	if len(found) > 0 {
		ids := make([]uint64, 0, len(found))
		for _, r := range found {
			ids = append(ids, r.PaymentID)
		}
		var ps []models.Payment
		if err := s.db.WithContext(ctx).Where("id IN ?", ids).Find(&ps).Error; err != nil {
			return nil, fmt.Errorf("find the refunds' payments: %w", err)
		}
		listed, err := s.withCustomers(ctx, ps)
		if err != nil {
			return nil, err
		}
		byID := make(map[uint64]Listed, len(listed))
		for _, l := range listed {
			byID[l.Payment.ID] = l
		}
		notes, err := s.notesOf(ctx, found)
		if err != nil {
			return nil, err
		}
		for _, r := range found {
			l := byID[r.PaymentID]
			out.Items = append(out.Items, RefundListed{Refund: r, Payment: l.Payment, Customer: l.Customer})
			if r.CreditNoteID != nil {
				out.Items[len(out.Items)-1].CreditNote = notes[*r.CreditNoteID]
			}
		}
	}
	// This year's are added up here, a refund at a time in its payment's
	// currency, as Figures adds up payments: the database's sums are a
	// different type on each engine.
	year, _ := s.since(WhenThisYear)
	var rows []struct {
		Currency string
		Amount   int64
	}
	if err := s.db.WithContext(ctx).Model(&models.Refund{}).Select("payments.currency, refunds.amount").
		Joins("JOIN payments ON payments.id = refunds.payment_id").
		Where("refunds.refunded_on >= ? AND refunds.refunded_on <= ?", year[0], year[1]).Scopes(standingRefunds).
		Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("find this year's refunds: %w", err)
	}
	sums := map[string]int64{}
	for _, r := range rows {
		sums[r.Currency] += r.Amount
	}
	first := s.settings.Current().General.Currency
	out.ThisYear = inOrder(sums, first)
	var marked []models.Payment
	if err := s.db.WithContext(ctx).Scopes(toGiveBack).Order("received_on").Order("id").Find(&marked).Error; err != nil {
		return nil, fmt.Errorf("find the money to give back: %w", err)
	}
	listed, err := s.withCustomers(ctx, marked)
	if err != nil {
		return nil, err
	}
	back := map[string]int64{}
	for _, l := range listed {
		back[l.Payment.Currency] += l.Payment.GiveBack
	}
	out.ToGiveBack, out.GiveBack = listed, inOrder(back, first)
	return out, nil
}

// notesOf are the numbers of the credit notes whose credit went back with
// refunds rs, by their ids.
func (s *Service) notesOf(ctx context.Context, rs []models.Refund) (map[uint64]string, error) {
	var ids []uint64
	for _, r := range rs {
		if r.CreditNoteID != nil {
			ids = append(ids, *r.CreditNoteID)
		}
	}
	out := map[uint64]string{}
	if len(ids) == 0 {
		return out, nil
	}
	var ns []models.CreditNote
	if err := s.db.WithContext(ctx).Select("id", "number").Where("id IN ?", ids).Find(&ns).Error; err != nil {
		return nil, fmt.Errorf("find the credit notes the refunds were of: %w", err)
	}
	for _, n := range ns {
		out[n.ID] = n.Number
	}
	return out, nil
}

// toGiveBack narrows a query of payments to those with money marked to give
// back that no refund has taken yet, while their money is in hand.
func toGiveBack(q *gorm.DB) *gorm.DB {
	return q.Where("payments.give_back > 0 AND payments.status IN ?", models.HoldingCredit)
}

// standingRefunds narrows a query of refunds to the money that stays given
// back: every refund but a lost dispute's money that came back, once the
// card holder's bank decided for the business after all (lossReversed).
func standingRefunds(q *gorm.DB) *gorm.DB {
	return q.Where("refunds.reversed_on = ?", "")
}
