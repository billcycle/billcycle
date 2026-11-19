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
	"maps"
	"slices"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// Charges is how autopay pays a subscription's invoices while it charges
// itself: the customer's autopay now, on or paused waiting for another
// method (models.Customer.AutopayStatus); the saved method it charges, nil
// while it is paused; and the day it charges each invoice, with whether
// Settings › Autopay fixes that day for everyone rather than the customer
// choosing it.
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
	methods, err := s.autopayMethods(ctx, tx, slices.Collect(maps.Values(customers))...)
	if err != nil {
		return nil, err
	}
	out := map[uint64]*Charges{}
	for _, sub := range subs {
		if ch := s.charges(sub, customers[sub.CustomerID], methods); ch != nil {
			out[sub.ID] = ch
		}
	}
	return out, nil
}

// charges is how autopay pays the invoices of sub, whose customer is c, given
// the methods it charges now by customer (autopayMethods); nil while they are
// emailed to pay.
func (s *Service) charges(sub models.Subscription, c models.Customer, methods map[uint64]models.PaymentMethod,
) *Charges {
	if !sub.ChargeItself || !c.AutopayCharges() {
		return nil
	}
	day, fixed := c.AutopayDay(s.settings.Current().Autopay.ChargeOn)
	m, on := methods[c.ID]
	ch := &Charges{Status: c.AutopayStatus(on), ChargeOn: day, Fixed: fixed}
	if on {
		ch.Method = &m
	}
	return ch
}

// autopayMethods are the saved methods autopay charges the invoices of each
// of customers cs to now, by the customer's id, read through tx, as the
// payments say (Autopay.AutopayMethodsIn): one whose autopay is off, or paused,
// waiting for another method, for whatever reason, is not among them. Without
// the payments nobody is.
func (s *Service) autopayMethods(ctx context.Context, tx *gorm.DB, cs ...models.Customer,
) (map[uint64]models.PaymentMethod, error) {
	if s.autopay == nil {
		return nil, nil
	}
	return s.autopay.AutopayMethodsIn(ctx, tx, cs...)
}

// autopayStands has invs, read through tx to be shown, say where autopay
// stands with each now, as the payments say (Autopay.AutopayStands): one it
// waits to charge, or tries again, whose customer it charges nothing now
// reads as one to be paid by hand. None of them is to be saved as it then
// reads.
func (s *Service) autopayStands(ctx context.Context, tx *gorm.DB, invs []models.Invoice) error {
	if s.autopay == nil {
		return nil
	}
	return s.autopay.AutopayStands(ctx, tx, utils.Pointers(invs)...)
}

// withCharges fills in one's customer's autopay, and how it pays the
// subscription's invoices, nil while they are emailed to pay, reading through
// tx: a save's, so that a failure leaves nothing saved.
func (s *Service) withCharges(ctx context.Context, tx *gorm.DB, one *One) error {
	methods, err := s.autopayMethods(ctx, tx, one.Customer)
	if err != nil {
		return err
	}
	_, on := methods[one.Customer.ID]
	one.Autopay, one.Charges = one.Customer.AutopayStatus(on), s.charges(one.Subscription, one.Customer, methods)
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
