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
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/utils"
)

// disputeFee records on p, through tx, what the provider kept for the
// disputes of its charge ch, as ch says now (disputeFees): the fees of every
// dispute, each read afresh with its movements of money and added up, so
// that each dispute's fee is counted once, however many disputes the charge
// has (an inquiry the bank escalated, then the chargeback it became) and
// however many events each sends. What a read says replaces what an earlier
// one recorded, so that a fee the provider gave back, as Stripe can when a
// dispute is won, leaves what is left of it.
//
// The fetch that read ch ran before tx began, and another instance may have
// read the charge later and recorded that already: a read with fewer
// movements than were recorded is the older, and is left out, so that
// replays, retries, events delivered out of order and several instances
// all end with the latest read. A read of the same movements writes what
// they say again. The payment's lock, which tx holds, keeps two writes
// apart.
//
// A charge none of whose disputes has moved money records nothing, nor does
// one whose fees cannot be added up, said in more than one currency or not
// at all; the log says so, for staff to see at the provider.
func (s *Service) disputeFee(ctx context.Context, tx *gorm.DB, p models.Payment, ch provider.Charge) error {
	fee, currency, moves, known := disputeFees(ch.Disputes, p.Currency)
	switch {
	case moves == 0 || moves < p.DisputeFeeMoves:
		return nil
	case !known:
		s.log.Warn("what the provider kept for a payment's disputes cannot be added up, so it is not recorded",
			"payment", p.ID, "number", p.Number, "charge", ch.ID)
		return nil
	case p.DisputeFee != nil && *p.DisputeFee == fee && p.DisputeFeeCurrency == currency &&
		p.DisputeFeeMoves == moves:
		return nil
	}
	if err := tx.WithContext(ctx).Model(&models.Payment{}).Where("id = ?", p.ID).Updates(map[string]any{
		"dispute_fee": fee, "dispute_fee_currency": currency, "dispute_fee_moves": moves, "updated_at": s.now(),
	}).Error; err != nil {
		return fmt.Errorf("record what the provider kept for the disputes of %s: %w", p.Number, err)
	}
	s.log.Info("payment dispute fee recorded", "payment", p.ID, "number", p.Number, "fee", fee,
		"currency", currency, "moves", moves)
	return nil
}

// disputeFees adds up what the provider kept for the disputes ds: their
// fees, in the one currency they are in, a fee said without its currency
// being in paid, the payment's; and how many movements of money they were
// read from. It is not known when a dispute that moved money says no fee,
// or when two say theirs in different currencies.
func disputeFees(ds []provider.Dispute, paid string) (fee int64, currency string, moves int, known bool) {
	known = true
	for _, d := range ds {
		moves += d.Moves
		in := strings.ToUpper(d.FeeCurrency)
		if in == "" {
			in = strings.ToUpper(paid)
		}
		switch {
		case d.Moves == 0:
		case d.Fee == nil:
			known = false
		case currency == "":
			currency, fee = utils.Truncate(in, 3), *d.Fee
		case in != currency:
			known = false
		default:
			fee += *d.Fee
		}
	}
	return fee, currency, moves, known
}
