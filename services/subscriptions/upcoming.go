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
	"maps"
	"slices"

	"github.com/billcycle/billcycle/models"
)

// Day is a day subscriptions run on, as Home's Next runs lists it: how many
// invoices their runs make that day, what those come to before tax in each
// currency, the business's first, and how many of them autopay charges.
type Day struct {
	On      string
	Count   int
	Amounts []Sum
	Charged int
}

// Upcoming are the next n days subscriptions run on, the soonest first, with
// every run each makes on them: a paused one's from the day it runs again
// from, which a pause that ends in time brings in. A run the worker has yet
// to make, today's or one of a day gone by that it has yet to catch up, goes
// with today's, as the worker makes it at its next look. One whose customer
// is archived, or pays in another currency now than it bills in, is left
// out, as its runs wait.
//
// Each run counts at what it bills before tax, as the list's next run does.
// Autopay charges its invoice, as things stand today, when the run sends the
// invoice by itself and the subscription charges itself while its customer's
// autopay charges a method of theirs (autopayMethods): a draft is charged
// only once it is sent, and autopay paused, waiting for another method,
// charges nothing.
func (s *Service) Upcoming(ctx context.Context, n int) ([]Day, error) {
	running := []string{models.SubscriptionScheduled, models.SubscriptionActive, models.SubscriptionPaused}
	var subs []models.Subscription
	if err := s.db.WithContext(ctx).Where("status IN ? AND next_run_on IS NOT NULL", running).Order("id").
		Find(&subs).Error; err != nil {
		return nil, fmt.Errorf("find the subscriptions that run: %w", err)
	}
	customers, err := s.customersOf(ctx, subs)
	if err != nil {
		return nil, err
	}
	methods, err := s.autopayMethods(ctx, s.db, slices.Collect(maps.Values(customers))...)
	if err != nil {
		return nil, err
	}
	currency, today := s.settings.Current().General.Currency, s.Today()
	days := map[string]*Day{}
	sums := map[string]map[string]int64{}
	for _, sub := range subs {
		c := customers[sub.CustomerID]
		// A pause with no day to end on waits for somebody to resume it.
		if c.ArchivedAt != nil || c.Currency != sub.Currency ||
			(sub.Status == models.SubscriptionPaused && sub.PausedUntil == nil) {
			continue
		}
		for _, run := range ahead(sub, today, n) {
			on := max(run.On, today)
			day := days[on]
			if day == nil {
				day, sums[on] = &Day{On: on}, map[string]int64{}
				days[on] = day
			}
			day.Count++
			sums[on][sub.Currency] += sub.Amount
			if _, on := methods[c.ID]; on && sub.SendItself && sub.ChargeItself {
				day.Charged++
			}
		}
	}
	out := []Day{}
	for _, on := range slices.Sorted(maps.Keys(days)) {
		if len(out) == n {
			break
		}
		day := days[on]
		day.Amounts = []Sum{}
		// The business's currency first, as the list's next run says it.
		for _, code := range slices.Sorted(maps.Keys(sums[on])) {
			sum := Sum{Currency: code, Amount: sums[on][code]}
			if code == currency {
				day.Amounts = append([]Sum{sum}, day.Amounts...)
			} else {
				day.Amounts = append(day.Amounts, sum)
			}
		}
		out = append(out, *day)
	}
	return out, nil
}

// ahead are sub's runs on the first n days it runs on from today, with
// those of days gone by before them, which the worker has yet to make. Its
// runs after those fall after n days with runs already, so that none of them
// can be among the first n days of any subscription's.
func ahead(sub models.Subscription, today string, n int) []Run {
	m := n
	runs := Next(sub, m)
	for len(runs) == m && runs[m-n].On < today {
		m *= 2
		runs = Next(sub, m)
	}
	return runs
}

// Ending is a subscription its customer cancelled that is yet to end, as
// Home's Needs attention lists it: the subscription, its customer, and the
// newest invoice it issued that is still to pay, nil when each is paid.
type Ending struct {
	Subscription models.Subscription
	Customer     models.Customer
	Owed         *Owed
}

// Endings are the subscriptions their customers cancelled that are yet to
// end, the soonest to end first, and of those ending together the first
// cancelled.
func (s *Service) Endings(ctx context.Context) ([]Ending, error) {
	var subs []models.Subscription
	if err := cancelled(s.db.WithContext(ctx).Model(&models.Subscription{})).Order("cancel_ends_on").
		Order("cancelled_at").Order("id").Find(&subs).Error; err != nil {
		return nil, fmt.Errorf("find the cancelled subscriptions: %w", err)
	}
	out := []Ending{}
	if len(subs) == 0 {
		return out, nil
	}
	customers, err := s.customersOf(ctx, subs)
	if err != nil {
		return nil, err
	}
	ids := make([]uint64, len(subs))
	for i, sub := range subs {
		ids[i] = sub.ID
	}
	owed, err := owedBy(ctx, s.db, ids)
	if err != nil {
		return nil, fmt.Errorf("find what the cancelled subscriptions leave owed: %w", err)
	}
	for _, sub := range subs {
		out = append(out, Ending{Subscription: sub, Customer: customers[sub.CustomerID], Owed: owed[sub.ID]})
	}
	return out, nil
}

// customersOf are the customers subs bill, by their IDs.
func (s *Service) customersOf(ctx context.Context, subs []models.Subscription) (map[uint64]models.Customer, error) {
	out := map[uint64]models.Customer{}
	if len(subs) == 0 {
		return out, nil
	}
	ids := map[uint64]bool{}
	for _, sub := range subs {
		ids[sub.CustomerID] = true
	}
	var found []models.Customer
	if err := s.db.WithContext(ctx).Where("id IN ?", slices.Sorted(maps.Keys(ids))).Find(&found).Error; err != nil {
		return nil, fmt.Errorf("find the subscriptions' customers: %w", err)
	}
	for _, c := range found {
		out[c.ID] = c
	}
	return out, nil
}
