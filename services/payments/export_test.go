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

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
)

// LookForExpiring is the card expiry worker's look, for its tests to take one
// at a time, at the times they choose, without waiting on the worker's
// ticker.
func (s *Service) LookForExpiring(ctx context.Context, done string) string {
	return s.lookForExpiring(ctx, done)
}

// RemindExpiry is the reminder of one card, for a test to give it a card as
// another server's run would have read it.
func (s *Service) RemindExpiry(ctx context.Context, card ExpiringCard) error {
	return s.remindExpiry(ctx, card)
}

// AutopayNext is the day the email with p's receipt says autopay next
// charges customer c an invoice the same way, for a test to ask it of a
// customer whose autopay changed after p was charged, as no charge leaves
// one in the moment its receipt is queued.
func (s *Service) AutopayNext(ctx context.Context, tx *gorm.DB, p models.Payment, c models.Customer,
) (string, error) {
	return s.autopayNext(ctx, tx, p, c)
}
