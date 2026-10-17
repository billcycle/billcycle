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
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
)

// Shown is the subscription a list of customers shows for one of them, as
// its Subscription column has room for one: the one that bills them now, and
// how many others of theirs have not ended, which the column counts.
type Shown struct {
	Subscription models.Subscription
	// More is how many other subscriptions of theirs have not ended.
	More int
	// EndedOn is the day an ended one ended, where the business is, as its
	// trail records it; "" for any other.
	EndedOn string
}

// OfCustomers are the subscriptions a list of customers shows for the
// customers with ids, by the customer's ID; a customer with none is left out.
// Of a customer's, the one shown is the one billing them now, a cancelled one
// among them until it ends; else one paused, which bills again; else one
// still to start; and one that ended only when nothing else is left. Of two
// alike it is the larger share of monthly recurring, then the first made.
func (s *Service) OfCustomers(ctx context.Context, ids []uint64) (map[uint64]Shown, error) {
	return s.OfCustomersIn(ctx, s.db, ids)
}

// OfCustomersIn is OfCustomers read through q: an export of everything's
// transaction, which reads every record as one moment had them.
func (s *Service) OfCustomersIn(ctx context.Context, q *gorm.DB, ids []uint64) (map[uint64]Shown, error) {
	out := map[uint64]Shown{}
	if len(ids) == 0 {
		return out, nil
	}
	var subs []models.Subscription
	if err := q.WithContext(ctx).Where("customer_id IN ?", ids).Order("id").Find(&subs).Error; err != nil {
		return nil, fmt.Errorf("find the customers' subscriptions: %w", err)
	}
	theirs := map[uint64][]models.Subscription{}
	for _, sub := range subs {
		theirs[sub.CustomerID] = append(theirs[sub.CustomerID], sub)
	}
	var ended []uint64
	for id, all := range theirs {
		slices.SortStableFunc(all, func(a, b models.Subscription) int {
			return cmp.Or(cmp.Compare(rank(a.Status), rank(b.Status)), cmp.Compare(b.Monthly, a.Monthly),
				cmp.Compare(a.ID, b.ID))
		})
		shown := Shown{Subscription: all[0]}
		for _, other := range all[1:] {
			if other.Status != models.SubscriptionEnded {
				shown.More++
			}
		}
		if shown.Subscription.Status == models.SubscriptionEnded {
			ended = append(ended, shown.Subscription.ID)
		}
		out[id] = shown
	}
	if len(ended) == 0 {
		return out, nil
	}
	days, err := s.endedOn(ctx, q, ended)
	if err != nil {
		return nil, err
	}
	for id, shown := range out {
		if day, ok := days[shown.Subscription.ID]; ok {
			shown.EndedOn = day
			out[id] = shown
		}
	}
	return out, nil
}

// NextInvoiceOn is the day customer c's next invoice is made, which account
// credit they hold comes off on its own: the first of their subscriptions to
// run next, a paused one from the day it runs again, and a run the worker
// has yet to make today, as Account credit says it (services/creditnotes).
// It is "" when none of theirs will make one: none runs, they are archived,
// or each bills in another currency than they are billed in now.
func (s *Service) NextInvoiceOn(ctx context.Context, c models.Customer) (string, error) {
	if c.ArchivedAt != nil {
		return "", nil
	}
	var subs []models.Subscription
	if err := s.db.WithContext(ctx).Where("customer_id = ? AND currency = ? AND status IN ? AND next_run_on IS NOT NULL",
		c.ID, c.Currency, []string{models.SubscriptionScheduled, models.SubscriptionActive, models.SubscriptionPaused}).
		Find(&subs).Error; err != nil {
		return "", fmt.Errorf("find the customer's next invoice: %w", err)
	}
	out := ""
	for _, sub := range subs {
		if on := NextOn(sub); on != nil && (out == "" || *on < out) {
			out = *on
		}
	}
	if out == "" {
		return "", nil
	}
	return max(out, s.Today()), nil
}

// rank is where a subscription in status comes among a customer's, as a list
// of customers chooses the one to show: billing now first, ended last.
func rank(status string) int {
	switch status {
	case models.SubscriptionActive:
		return 0
	case models.SubscriptionPaused:
		return 1
	case models.SubscriptionScheduled:
		return 2
	default:
		return 3
	}
}

// endedOn are the days the subscriptions with ids ended, where the business
// is, by their IDs: the day of the latest end their trails record, whether
// a run, staff or the end of a cancellation ended them. The subscription
// keeps no day of its own for it.
func (s *Service) endedOn(ctx context.Context, q *gorm.DB, ids []uint64) (map[uint64]string, error) {
	var entries []models.Activity
	if err := q.WithContext(ctx).Select("subject_id", "occurred_at").
		Where("subject_kind = ? AND action = ? AND subject_id IN ?", models.SubjectSubscription, ActionEnded, ids).
		Order("occurred_at").Order("id").Find(&entries).Error; err != nil {
		return nil, fmt.Errorf("find when the subscriptions ended: %w", err)
	}
	zone := s.zone()
	out := map[uint64]string{}
	for _, e := range entries {
		if e.SubjectID != nil {
			// The latest comes last, and is the one kept.
			out[*e.SubjectID] = e.OccurredAt.In(zone).Format(time.DateOnly)
		}
	}
	return out, nil
}
