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

// What autopay charges now is asked here, and nowhere else: by autopay as it
// charges an invoice, and by every page and email that says it will, so that
// none says so of a customer it would not charge. The answer is worked out
// each time and never stored. A customer whose method Settings keeps autopay
// from is paused for as long as it does, and on again as they were once it
// lets autopay charge it, with nothing to put right.

// chargedNow is what the autopay of one customer, stored as on, charges now:
// the saved method it charges their invoices to (method); or, while it
// charges none, why: the method they chose, which Settings keeps autopay from
// (leftOut), or that it is gone, taken off their list since (gone).
type chargedNow struct {
	method  *models.PaymentMethod
	leftOut *models.PaymentMethod
	gone    bool
}

// chargedNow is what the autopay of each of customers cs charges now, by the
// customer's id, read through q. One whose autopay is stored as off or paused
// is not among them, as it charges nothing.
func (s *Service) chargedNow(ctx context.Context, q *gorm.DB, cs ...models.Customer) (map[uint64]chargedNow, error) {
	out := map[uint64]chargedNow{}
	ids := []uint64{}
	for _, c := range cs {
		if c.Autopay == models.AutopayOn && c.AutopayMethodID != nil {
			ids = append(ids, *c.AutopayMethodID)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	var found []models.PaymentMethod
	if err := q.WithContext(ctx).Where("id IN ?", ids).Find(&found).Error; err != nil {
		return nil, fmt.Errorf("find the method autopay charges: %w", err)
	}
	saved := make(map[uint64]models.PaymentMethod, len(found))
	for _, m := range found {
		saved[m.ID] = m
	}
	for _, c := range cs {
		if c.Autopay != models.AutopayOn || c.AutopayMethodID == nil {
			continue
		}
		m, ok := saved[*c.AutopayMethodID]
		switch {
		case !ok || m.CustomerID != c.ID:
			out[c.ID] = chargedNow{gone: true}
		case s.autopayCharges(c, m.Kind):
			out[c.ID] = chargedNow{method: &m}
		default:
			out[c.ID] = chargedNow{leftOut: &m}
		}
	}
	return out, nil
}

// AutopayMethodsIn are the saved methods the autopay of each of customers cs,
// as they are stored now, charges their invoices to, by the customer's id,
// read through q. A customer it charges nothing is not among them: autopay
// is off for them; or it is paused, waiting for them to choose another
// method, as the one it charged is gone, its last try at an invoice was
// declined, or Settings keeps autopay from a method of its kind
// (autopayCharges), which nothing of theirs stores (models.Customer.Autopay
// still says on).
func (s *Service) AutopayMethodsIn(ctx context.Context, q *gorm.DB, cs ...models.Customer,
) (map[uint64]models.PaymentMethod, error) {
	now, err := s.chargedNow(ctx, q, cs...)
	if err != nil {
		return nil, err
	}
	out := make(map[uint64]models.PaymentMethod, len(now))
	for id, at := range now {
		if at.method != nil {
			out[id] = *at.method
		}
	}
	return out, nil
}

// AutopayMethods is AutopayMethodsIn read through the service's own handle,
// for the list of customers.
func (s *Service) AutopayMethods(ctx context.Context, cs ...models.Customer) (map[uint64]models.PaymentMethod, error) {
	return s.AutopayMethodsIn(ctx, s.db, cs...)
}

// AutopayStands has invs, invoices read through q for a page to show, an
// email to tell of or a reminder to go by, say where autopay stands with
// each now. One autopay waits to charge, or is trying again, and will not, as
// it charges its customer nothing now (AutopayMethodsIn), staff took the
// subscription that made it off autopay (takenOff), or the invoice does not
// take the way the method pays (models.Invoice.Takes), reads as one it
// stopped charging (models.AutopayStopped), to be paid by hand, as autopay
// will find it on its day (claimCharge). Each is read with the ids of its
// customer and of its subscription, and the ways turned off for it, as those
// are what say so.
//
// Only what was read is changed, and it must not be saved. The invoice keeps
// its state until its day, so that autopay pays it after all once Settings
// lets it, its customer has chosen another method, or its subscription is
// put back on autopay, before then.
func (s *Service) AutopayStands(ctx context.Context, q *gorm.DB, invs ...*models.Invoice) error {
	ids, subs := []uint64{}, []uint64{}
	for _, inv := range invs {
		if !inv.AutopayTrying() {
			continue
		}
		ids = append(ids, inv.CustomerID)
		if inv.SubscriptionID != nil {
			subs = append(subs, *inv.SubscriptionID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var cs []models.Customer
	if err := q.WithContext(ctx).Where("id IN ?", ids).Find(&cs).Error; err != nil {
		return fmt.Errorf("find whose invoices autopay charges: %w", err)
	}
	methods, err := s.AutopayMethodsIn(ctx, q, cs...)
	if err != nil {
		return err
	}
	off, err := takenOff(ctx, q, subs)
	if err != nil {
		return err
	}
	for _, inv := range invs {
		m, on := methods[inv.CustomerID]
		if inv.AutopayTrying() && (!on || !inv.Takes(m.Kind) || (inv.SubscriptionID != nil && off[*inv.SubscriptionID])) {
			inv.AutopayState = models.AutopayStopped
		}
	}
	return nil
}

// takenOff are those of the subscriptions with ids that staff took off
// autopay, read through q: it charges none of their invoices any more, nor
// one it waited to charge when they did.
func takenOff(ctx context.Context, q *gorm.DB, ids []uint64) (map[uint64]bool, error) {
	out := map[uint64]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	var found []uint64
	if err := q.WithContext(ctx).Model(&models.Subscription{}).Where("id IN ? AND charge_itself = ?", ids, false).
		Pluck("id", &found).Error; err != nil {
		return nil, fmt.Errorf("find the subscriptions taken off autopay: %w", err)
	}
	for _, id := range found {
		out[id] = true
	}
	return out, nil
}
