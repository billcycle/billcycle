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
)

// Charges is how autopay pays a subscription's invoices while it charges
// itself: the customer's autopay, on or paused waiting for another method;
// the saved card or bank account it charges, nil while it is paused; and the
// day it charges each invoice, with whether Settings › Autopay fixes that day
// for everyone rather than the customer choosing it.
type Charges struct {
	Status   string
	Method   *models.PaymentMethod
	ChargeOn string
	Fixed    bool
}

// chargesOf is how autopay pays the invoices of each of subs, by the
// subscription's ID, their customers in customers by theirs. Only those that
// charge themselves while their customer's autopay is on or paused are among
// them: the rest are emailed to pay. The methods autopay charges are read
// through tx in one go.
func (s *Service) chargesOf(ctx context.Context, tx *gorm.DB, subs []models.Subscription,
	customers map[uint64]models.Customer,
) (map[uint64]*Charges, error) {
	out := map[uint64]*Charges{}
	charged := func(sub models.Subscription) (models.Customer, bool) {
		c := customers[sub.CustomerID]
		return c, sub.ChargeItself && c.AutopayCharges()
	}
	var ids []uint64
	for _, sub := range subs {
		if c, ok := charged(sub); ok && c.AutopayMethodID != nil {
			ids = append(ids, *c.AutopayMethodID)
		}
	}
	methods := map[uint64]models.PaymentMethod{}
	if len(ids) > 0 {
		var found []models.PaymentMethod
		if err := tx.WithContext(ctx).Where("id IN ?", ids).Find(&found).Error; err != nil {
			return nil, fmt.Errorf("read the methods autopay charges: %w", err)
		}
		for _, m := range found {
			methods[m.ID] = m
		}
	}
	fixed := s.settings.Current().Autopay.ChargeOn
	for _, sub := range subs {
		c, ok := charged(sub)
		if !ok {
			continue
		}
		day, isFixed := c.AutopayDay(fixed)
		ch := &Charges{Status: c.Autopay, ChargeOn: day, Fixed: isFixed}
		if c.AutopayMethodID != nil {
			if m, ok := methods[*c.AutopayMethodID]; ok {
				ch.Method = &m
			}
		}
		out[sub.ID] = ch
	}
	return out, nil
}

// withCharges fills in how autopay pays one's invoices, nil while they are
// emailed to pay, reading through tx: a save's, so that a failure leaves
// nothing saved.
func (s *Service) withCharges(ctx context.Context, tx *gorm.DB, one *One) error {
	charges, err := s.chargesOf(ctx, tx, []models.Subscription{one.Subscription},
		map[uint64]models.Customer{one.Customer.ID: one.Customer})
	if err != nil {
		return err
	}
	one.Charges = charges[one.Subscription.ID]
	return nil
}

// Billing are customer c's subscriptions that have not ended, as the portal
// shows them (Portal) and in its order, each with the invoice its next run
// will make: those autopay may pay, which staff's view of the customer's
// autopay names, and whose next invoices it charges.
func (s *Service) Billing(ctx context.Context, c models.Customer) ([]Portal, error) {
	all, err := s.Portal(ctx, c)
	if err != nil {
		return nil, err
	}
	out := make([]Portal, 0, len(all))
	for _, p := range all {
		if p.Subscription.Status != models.SubscriptionEnded {
			out = append(out, p)
		}
	}
	return out, nil
}
