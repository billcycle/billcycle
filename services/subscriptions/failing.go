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

	"github.com/billcycle/billcycle/models"
)

// Retrying is an invoice a subscription made that autopay is retrying, as
// the subscriptions list and a subscription's page say it beside the
// subscription: its number and the day it was issued; whose it is; how many
// of autopay's tries the bank declined; the day of the next try; and the
// day of the try after that, "" when the next is the last.
type Retrying struct {
	Invoice    string
	IssuedOn   string
	CustomerID uint64
	Tries      int
	Next       string
	Then       string
}

// retrying are the invoices autopay is retrying, by the id of the
// subscription that made each. Should one subscription have two, it is the
// one tried next (sooner): autopay fails for the subscription until both
// are paid.
// Only a subscription that runs again is failing: one cancelled, or ended,
// makes no invoice for autopay to fail at again, while the last it made is
// still owed and still tried, which that invoice's own page tells. Nor is one
// taken off autopay, or whose customer autopay charges nothing now, as it
// will not try again (autopayStands): the invoice is theirs to pay.
// The days come from the retry days Settings › Autopay & retries sets now,
// as autopay's own do.
func (s *Service) retrying(ctx context.Context) (map[uint64]Retrying, error) {
	var invs []models.Invoice
	if err := s.db.WithContext(ctx).Joins("JOIN subscriptions ON subscriptions.id = invoices.subscription_id").
		Where("invoices.autopay_state = ? AND invoices.status = ?", models.AutopayRetrying, models.InvoiceDue).
		Where("subscriptions.status <> ? AND subscriptions.cancelled_at IS NULL", models.SubscriptionEnded).
		Order("invoices.id").Find(&invs).Error; err != nil {
		return nil, fmt.Errorf("find the invoices autopay is retrying: %w", err)
	}
	if err := s.autopayStands(ctx, s.db, invs); err != nil {
		return nil, err
	}
	retries := s.settings.Current().Autopay.Retries()
	out := make(map[uint64]Retrying, len(invs))
	for _, inv := range invs {
		if inv.AutopayState != models.AutopayRetrying {
			continue
		}
		r := Retrying{IssuedOn: inv.IssuedOn, CustomerID: inv.CustomerID, Tries: inv.AutopayTries}
		if inv.Number != nil {
			r.Invoice = *inv.Number
		}
		if next, ok := inv.NextAutopayTry(retries); ok {
			r.Next = next
			after := inv
			after.AutopayTries, after.AutopayLastOn = inv.AutopayTries+1, next
			r.Then, _ = after.NextAutopayTry(retries)
		}
		if had, ok := out[*inv.SubscriptionID]; !ok || sooner(r, had) {
			out[*inv.SubscriptionID] = r
		}
	}
	return out, nil
}

// sooner reports whether autopay tries a before b. A try with no day, which
// retry days cut short since leave, comes after every try with one.
func sooner(a, b Retrying) bool {
	if (a.Next == "") != (b.Next == "") {
		return b.Next == ""
	}
	return a.Next < b.Next || a.Next == b.Next && a.Invoice < b.Invoice
}

// idsOf are the ids of the subscriptions in by.
func idsOf(by map[uint64]Retrying) []uint64 {
	out := make([]uint64, 0, len(by))
	for id := range by {
		out = append(out, id)
	}
	return out
}

// Failing is how many subscriptions autopay is failing for, which admin's
// rail counts beside Subscriptions: those with an invoice autopay is
// retrying.
func (s *Service) Failing(ctx context.Context) (int, error) {
	by, err := s.retrying(ctx)
	if err != nil {
		return 0, err
	}
	return len(by), nil
}

// failingFigure puts the Failing figure in out: how many subscriptions
// autopay is failing for, and the one it tries next, with whose it is.
func (s *Service) failingFigure(ctx context.Context, out *Figures) error {
	failing, err := s.retrying(ctx)
	if err != nil {
		return err
	}
	out.Failing = len(failing)
	for _, r := range failing {
		if out.Soonest == nil || sooner(r, *out.Soonest) {
			out.Soonest = &r
		}
	}
	if out.Soonest == nil {
		return nil
	}
	var c models.Customer
	if err := s.db.WithContext(ctx).Select("id", "name").Take(&c, out.Soonest.CustomerID).Error; err != nil {
		return fmt.Errorf("find whose subscription autopay is failing for: %w", err)
	}
	out.SoonestCustomer = c.Name
	return nil
}

// RetryingOf is the invoice of the subscription with id that autopay is
// retrying, as its page says it, or nil while it is retrying none.
func (s *Service) RetryingOf(ctx context.Context, id uint64) (*Retrying, error) {
	by, err := s.retrying(ctx)
	if err != nil {
		return nil, err
	}
	if r, ok := by[id]; ok {
		return &r, nil
	}
	return nil, nil
}
