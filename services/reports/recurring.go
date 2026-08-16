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

package reports

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/billcycle/billcycle/models"
)

// StatusCancelled is the status a change's subscription is listed in when
// its customer cancelled it and it runs to its last day: active still, but
// as good as lost.
const StatusCancelled = "cancelled"

// Recurring is monthly recurring over a period, in one currency: what the
// subscriptions added up to at the end of each month, and what changed it.
// It is worked out from the subscriptions' history (models.SubscriptionChange),
// as a month gone by cannot be read from the subscriptions as they are now.
type Recurring struct {
	Of
	// Monthly is monthly recurring at the end of the period, or today while
	// the period runs, and Subscriptions how many subscriptions add to it.
	Monthly       int64
	Subscriptions int
	// Autopay is how many of those charge themselves, which only today's
	// subscriptions can say: nil for a period that ended before today.
	Autopay *int
	// Gained is what started, resumed or grew in the period, and Lost what
	// was paused, ended or shrank, each with how many subscriptions it came
	// from. A cancellation is lost once it ends.
	Gained, Lost Sum
	// Ending is how many subscriptions their customers cancelled still run
	// at the end of the period, or today, to be lost once they end, and
	// EndsBy the last day the last of them runs to; nil while none does.
	Ending int
	EndsBy *string
	// Base is monthly recurring the day before the period began, from how
	// many subscriptions, and Churn what the period lost of it, as a
	// percentage to the tenth; nil when there was nothing to lose.
	Base  Sum
	Churn *float64
	// Months are each month's figures, the first first.
	Months []RecurringMonth
	// Changes are the changes in the period, the oldest first.
	Changes []RecurringChange
}

// RecurringMonth is one month of monthly recurring, as 2006-01: its figure
// at the month's end, or today in this month, from how many subscriptions,
// both nil for a month to come; and what it gained and lost.
type RecurringMonth struct {
	Month         string
	Monthly       *int64
	Subscriptions *int
	Gained, Lost  int64
}

// RecurringChange is one change to a subscription's monthly recurring: the
// day it happened, its kind (models.RecurringStarted and the rest), what it
// gained each month, or lost below zero, a cancellation's what it will lose
// once it ends, and a cancellation's last day or a pause's end. Its
// subscription and customer are as they are now: the subscription's name
// and status, StatusCancelled for one cancelled that runs to its end, and
// the customer's name.
type RecurringChange struct {
	On             string
	Kind           string
	Amount         int64
	EndsOn         *string
	SubscriptionID uint64
	Name           string
	Status         string
	Customer       string
}

// Recurring adds up monthly recurring over the period named, in currency,
// as the Monthly recurring tab shows it.
func (s *Service) Recurring(ctx context.Context, name, currency string) (Recurring, error) {
	of, err := s.of(ctx, name, currency)
	if err != nil {
		return Recurring{}, err
	}
	p, cur := of.Period, of.Currency
	// Nothing has happened after today, so the period's figures stop there.
	until := min(p.To, of.Today)
	var rows []models.SubscriptionChange
	if err := s.db.WithContext(ctx).Where("currency = ? AND happened_on <= ?", cur, until).
		Order("happened_on").Order("id").Find(&rows).Error; err != nil {
		return Recurring{}, fmt.Errorf("read the subscriptions' history: %w", err)
	}
	out := Recurring{Of: of, Months: make([]RecurringMonth, len(p.Months)), Changes: []RecurringChange{}}
	h := history{shares: map[uint64]int64{}, ending: map[uint64]string{}}
	next := 0
	// through applies every change on or before the day.
	through := func(day string, each func(models.SubscriptionChange, int64)) {
		for ; next < len(rows) && rows[next].HappenedOn <= day; next++ {
			each(rows[next], h.apply(rows[next]))
		}
	}
	through(dayBefore(p.From), func(models.SubscriptionChange, int64) {})
	out.Base = Sum{Amount: h.total, Count: h.count()}
	gained, lost := map[uint64]bool{}, map[uint64]bool{}
	for i, m := range p.Months {
		month := &out.Months[i]
		month.Month = m
		if m+"-01" > until {
			continue
		}
		through(min(lastDay(m), until), func(r models.SubscriptionChange, change int64) {
			switch {
			case change > 0:
				month.Gained += change
				gained[r.SubscriptionID] = true
			case change < 0:
				month.Lost -= change
				lost[r.SubscriptionID] = true
			}
			amount := change
			if r.Kind == models.RecurringCancelled {
				amount = -r.MonthlyBefore
			}
			out.Changes = append(out.Changes, RecurringChange{
				On: r.HappenedOn, Kind: r.Kind, Amount: amount, EndsOn: r.EndsOn, SubscriptionID: r.SubscriptionID,
			})
		})
		total, n := h.total, h.count()
		month.Monthly, month.Subscriptions = &total, &n
		out.Gained.Amount += month.Gained
		out.Lost.Amount += month.Lost
	}
	out.Gained.Count, out.Lost.Count = len(gained), len(lost)
	out.Monthly, out.Subscriptions = h.total, h.count()
	out.Ending, out.EndsBy = h.ends()
	if out.Base.Amount > 0 {
		churn := math.Round(float64(out.Lost.Amount)/float64(out.Base.Amount)*1000) / 10
		out.Churn = &churn
	}
	if p.To >= of.Today {
		var n int64
		if err := s.db.WithContext(ctx).Model(&models.Subscription{}).
			Where("status = ? AND currency = ? AND charge_itself = ?", models.SubscriptionActive, cur, true).
			Count(&n).Error; err != nil {
			return Recurring{}, fmt.Errorf("count the subscriptions on autopay: %w", err)
		}
		autopay := int(n)
		out.Autopay = &autopay
	}
	if err := s.whose(ctx, out.Changes); err != nil {
		return Recurring{}, err
	}
	return out, nil
}

// history is the subscriptions' history as it is applied, the oldest change
// first: what each subscription adds to monthly recurring, by its ID, and
// what they add up to; and the last day each subscription cancelled and
// still running runs to.
type history struct {
	shares map[uint64]int64
	total  int64
	ending map[uint64]string
}

// apply applies r, and is what it changed monthly recurring by.
func (h *history) apply(r models.SubscriptionChange) int64 {
	change := r.MonthlyAfter - r.MonthlyBefore
	h.shares[r.SubscriptionID] += change
	h.total += change
	switch r.Kind {
	case models.RecurringCancelled:
		if r.EndsOn != nil {
			h.ending[r.SubscriptionID] = *r.EndsOn
		}
	case models.RecurringEnded:
		delete(h.ending, r.SubscriptionID)
	}
	return change
}

// count is how many subscriptions add anything to monthly recurring.
func (h *history) count() int {
	n := 0
	for _, share := range h.shares {
		if share > 0 {
			n++
		}
	}
	return n
}

// ends is how many subscriptions cancelled are still running, and the last
// day the last of them runs to; nil while none is.
func (h *history) ends() (int, *string) {
	var last *string
	for _, day := range h.ending {
		if last == nil || day > *last {
			last = &day
		}
	}
	return len(h.ending), last
}

// whose fills in each change's subscription, as it is now, and its
// customer's name.
func (s *Service) whose(ctx context.Context, changes []RecurringChange) error {
	if len(changes) == 0 {
		return nil
	}
	ids := make([]uint64, 0, len(changes))
	for _, c := range changes {
		ids = append(ids, c.SubscriptionID)
	}
	var subs []models.Subscription
	if err := s.db.WithContext(ctx).Select("id", "name", "status", "customer_id", "cancelled_at").
		Where("id IN ?", ids).Find(&subs).Error; err != nil {
		return fmt.Errorf("find the subscriptions that changed: %w", err)
	}
	byID := make(map[uint64]models.Subscription, len(subs))
	customerIDs := make([]uint64, 0, len(subs))
	for _, sub := range subs {
		byID[sub.ID] = sub
		customerIDs = append(customerIDs, sub.CustomerID)
	}
	var customers []models.Customer
	if err := s.db.WithContext(ctx).Select("id", "name").Where("id IN ?", customerIDs).Find(&customers).
		Error; err != nil {
		return fmt.Errorf("find the customers of the subscriptions that changed: %w", err)
	}
	names := make(map[uint64]string, len(customers))
	for _, c := range customers {
		names[c.ID] = c.Name
	}
	for i := range changes {
		sub := byID[changes[i].SubscriptionID]
		changes[i].Name, changes[i].Status, changes[i].Customer = sub.Name, sub.Status, names[sub.CustomerID]
		if sub.Cancelled() {
			changes[i].Status = StatusCancelled
		}
	}
	return nil
}

// lastDay is the last day of month, as 2006-01, as 2006-01-02.
func lastDay(month string) string {
	first, _ := time.Parse("2006-01", month)
	return first.AddDate(0, 1, -1).Format(time.DateOnly)
}

// dayBefore is the day before day, both as 2006-01-02.
func dayBefore(day string) string {
	d, _ := time.Parse(time.DateOnly, day)
	return d.AddDate(0, 0, -1).Format(time.DateOnly)
}
