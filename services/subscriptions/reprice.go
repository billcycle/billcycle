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

package subscriptions

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/invoices"
)

// A line filled in from a product keeps the price it was given when the
// product's changes, so that a new price reaches the invoices already
// promised only when whoever changes it asks: the product's window asks
// whether the subscriptions that bill it change with it. Those are the ones
// that bill it at its price. A line priced apart from the product was a price
// agreed for that customer, and keeps it.

// ThatBill is how many subscriptions bill p at its price: those its window
// asks whether to change with a new one.
func (s *Service) ThatBill(ctx context.Context, p models.Product) (int64, error) {
	ids, err := s.billing(ctx, s.db, p)
	if err != nil {
		return 0, err
	}
	return int64(len(ids)), nil
}

// Repricer changes, in the transaction a product's new price is saved in, the
// subscriptions that billed it at the price it had to the one it has, as an
// edit of each would: from its next run, its customer emailed the new amount
// first. by is who changed the price.
func (s *Service) Repricer(by audit.Actor) func(ctx context.Context, tx *gorm.DB, before, after models.Product) error {
	return func(ctx context.Context, tx *gorm.DB, before, after models.Product) error {
		if after.Price == before.Price {
			return nil
		}
		ids, err := s.billing(ctx, tx, before)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := s.repriceOne(ctx, tx, by, id, before, after); err != nil {
				return err
			}
		}
		return nil
	}
}

// billing are the subscriptions that bill p at its price, by ID, in order:
// those that run again, in its currency, for a customer on the lists who pays
// in it, with a line filled in from it at what it costs. One paused that ends
// before it runs again bills nobody any more; one autopay paused with no day
// to run again from bills from the run it would resume with (billsFrom).
func (s *Service) billing(ctx context.Context, tx *gorm.DB, p models.Product) ([]uint64, error) {
	priced := tx.WithContext(ctx).Model(&models.SubscriptionLine{}).Select("subscription_id").
		Where("product_id = ? AND kind = ? AND unit_price = ?", p.ID, models.LineItem, p.Price)
	listed := tx.WithContext(ctx).Model(&models.Customer{}).Select("id").
		Where("archived_at IS NULL AND currency = ?", p.Currency)
	var subs []models.Subscription
	if err := tx.WithContext(ctx).
		Where("status IN ? AND cancelled_at IS NULL AND currency = ?",
			[]string{models.SubscriptionScheduled, models.SubscriptionActive, models.SubscriptionPaused}, p.Currency).
		Where("id IN (?) AND customer_id IN (?)", priced, listed).Order("id").Find(&subs).Error; err != nil {
		return nil, fmt.Errorf("find the subscriptions that bill the product: %w", err)
	}
	ids := []uint64{}
	for _, sub := range subs {
		if s.billsFrom(sub) != nil {
			ids = append(ids, sub.ID)
		}
	}
	return ids, nil
}

// repriceOne gives the lines of the subscription with id that bill before at
// its price after's, and works out again what each invoice comes to. Locked,
// it is read again, as it may have changed since it was found: one that runs
// no more, or no longer bills the product at that price, is left as it is.
func (s *Service) repriceOne(ctx context.Context, tx *gorm.DB, by audit.Actor, id uint64,
	before, after models.Product,
) error {
	was, err := locked(ctx, tx, id)
	if err != nil {
		return err
	}
	kept, err := linesOf(ctx, tx, id)
	if err != nil {
		return err
	}
	// A line billed once is what a quote's customer approved, at its price
	// then: only the lines billed at each run follow the product.
	lines := Recurring(kept)
	in, priced := repriced(lines, before, after)
	if !priced || s.billsFrom(*was) == nil || was.Currency != before.Currency {
		return nil
	}
	// The lines were checked when they were saved, so each is kept, in its
	// order. They name no product by slug, so none is looked up again: each
	// keeps the one it names by ID.
	checked, err := s.invoices.CheckLines(ctx, in)
	if err != nil {
		return err
	}
	var c models.Customer
	if err := tx.WithContext(ctx).Take(&c, was.CustomerID).Error; err != nil {
		return fmt.Errorf("find the subscription's customer: %w", err)
	}
	now := s.now()
	sub := *was
	sub.Amount, sub.Monthly, sub.UpdatedAt = checked.Subtotal, EveryOf(sub).Monthly(checked.Subtotal), now
	if err := tx.WithContext(ctx).Model(&sub).Select("amount", "monthly", "updated_at").Updates(&sub).Error; err != nil {
		return fmt.Errorf("change what the subscription bills: %w", err)
	}
	for i, l := range checked.Lines {
		if l.UnitPrice == lines[i].UnitPrice && l.Amount == lines[i].Amount {
			continue
		}
		lines[i].UnitPrice, lines[i].Amount = l.UnitPrice, l.Amount
		if err := tx.WithContext(ctx).Model(&lines[i]).Select("unit_price", "amount").Updates(&lines[i]).Error; err != nil {
			return fmt.Errorf("change the subscription's lines: %w", err)
		}
	}
	if err := s.markChange(ctx, tx, *was, sub, now); err != nil {
		return err
	}
	ds := details(sub)
	ds["amount_before"], ds["product"] = was.Amount, after.Name
	if err := audit.Record(ctx, tx, now, audit.Event{
		Actor: by, Action: ActionChanged, Details: ds, About: audit.Subscription(sub.ID, c.ID),
	}); err != nil {
		return err
	}
	// A discount of all of it comes to nothing at either price: there is no
	// new amount to tell of.
	if sub.Amount == was.Amount {
		return nil
	}
	return s.tellAmount(ctx, tx, c, sub, *was)
}

// repriced are lines as they are checked, those that bill before at its price
// given after's, and whether any did.
func repriced(lines []models.SubscriptionLine, before, after models.Product) ([]invoices.LineInput, bool) {
	out := make([]invoices.LineInput, 0, len(lines))
	priced := false
	for _, l := range lines {
		price := l.UnitPrice
		if l.Kind == models.LineItem && l.ProductID != nil && *l.ProductID == before.ID && l.UnitPrice == before.Price {
			price, priced = after.Price, true
		}
		out = append(out, invoices.LineInput{
			Kind: l.Kind, Description: l.Description, Details: l.Details, Quantity: l.Quantity, UnitPrice: price,
			Taxable: l.Taxable, DiscountPercent: l.DiscountPercent, DiscountAmount: l.DiscountAmount,
		})
	}
	return out, priced
}
