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
	"github.com/billcycle/billcycle/services/payments/provider"
)

// A PayPal payment moves no money until BillCycle captures it, once the
// customer is back from approving it on PayPal's page. A customer who
// approves it and closes the tab never comes back, and PayPal sends no event
// of an approval BillCycle has not captured: without a sweep, a payment the
// customer made would be lost. The payment events worker sweeps every
// sweepEvery for PayPal tries left waiting more than sweepAfter, which gives
// a customer still on PayPal's page time to finish there.
const (
	sweepEvery = time.Minute
	sweepAfter = 10 * time.Minute
	// sweepBatch is the most tries one sweep finishes; the next takes the
	// rest.
	sweepBatch = 50
	// approvalLapses is how long PayPal keeps an order nobody approved open
	// for approval; one older is given up. Verify: three hours.
	approvalLapses = 3 * time.Hour
)

// codeLeft is the failure code of a try whose customer left without
// approving it: given up once it would have lapsed at the provider.
const codeLeft = "left"

// Sweep finishes the PayPal payments customers left waiting: each try still
// waiting for its customer after sweepAfter is completed as if they had come
// back (Returned), so that one they approved is captured, and lands with its
// receipt, whoever comes back for it later; and one they never approved is
// called off (canceled, code "left") once PayPal would have let it lapse.
// One still in time is looked at again sweepAfter later, as landing it again
// dates it now. One whose money PayPal was asked for, and never answered, is
// asked after sooner, once askedFor is over; and one whose invoices were paid
// meanwhile is called off, and PayPal not asked (capturing). While PayPal
// takes no payments here, the tries wait. The savings of PayPal accounts
// customers left on PayPal's page are called off as well, once PayPal would
// have let them lapse (lapseSavings). It answers how many tries it landed or
// called off, and savings it called off.
func (s *Service) Sweep(ctx context.Context) (int, error) {
	if s.paypal == nil {
		return 0, nil
	}
	now := s.now()
	var tries []models.PaymentTry
	if s.paypal.Ready() {
		if err := s.db.WithContext(ctx).Where("provider = ? AND provider_payment <> ?", s.paypal.Name(), "").
			Where("((status = ? AND updated_at < ?) OR (status = ? AND updated_at < ?))",
				models.TryRequiresAction, now.Add(-sweepAfter), models.TryStarted, now.Add(-askedFor)).
			Order("id").Limit(sweepBatch).Find(&tries).Error; err != nil {
			return 0, fmt.Errorf("find the payments left waiting at PayPal: %w", err)
		}
	}
	done := 0
	for _, left := range tries {
		try, err := s.capturing(ctx, left.ID)
		if err != nil {
			return done, err
		}
		if try.Settled() {
			done++
			continue
		}
		res, err := s.paypal.Complete(ctx, try.ProviderPayment)
		if err != nil {
			s.log.Warn("could not finish a payment left waiting", "try", try.ID, "error", err)
			continue
		}
		if err := s.landLeft(ctx, try, res); err != nil {
			return done, err
		}
		if res.Status != provider.RequiresAction {
			done++
			continue
		}
		if now.Sub(try.CreatedAt) < approvalLapses {
			continue
		}
		try.Status = models.TryRequiresAction
		called, err := s.giveUp(ctx, try, codeLeft)
		if err != nil {
			return done, err
		}
		if called {
			done++
		}
	}
	lapsed, err := s.lapseSavings(ctx)
	return done + lapsed, err
}
