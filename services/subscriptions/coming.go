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

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/utils"
)

// Coming is a day's runs as Emails' Coming up lists them: when their emails
// go, at the run hour where the business is, and the runs, in the order the
// worker makes them, with how many emails they send in all, one to each
// address each invoice goes to.
type Coming struct {
	At     time.Time
	Runs   []ComingRun
	Emails int
}

// ComingRun is a run Coming up lists: the subscription, the customer it
// bills, the day the run is for, and its invoice as it would be made, worked
// out today (invoices.WorkRun).
type ComingRun struct {
	Subscription models.Subscription
	Customer     models.Customer
	On           string
	Invoice      models.Invoice
}

// comingAt is a run to come, when its email goes, and what the run is.
type comingAt struct {
	ComingRun
	at  time.Time
	run invoices.Run
}

// Coming is what the runs will email within the time given from now, as
// things stand today, the soonest first: a Coming for each day with runs of
// subscriptions that send themselves, at the run hour that day. A run the
// worker has yet to make, today's after the run hour or one of a day gone by
// that it has yet to catch up, goes with today's, as the worker makes it at
// its next look. A paused subscription's runs are those from the day it runs
// again from. One whose customer is archived, or pays in another currency
// now, is left out, as its runs wait; so is one that keeps its invoices as
// drafts, which emails nobody.
//
// It is worked out from today's figures, so the days ahead can change: each
// invoice comes to what its lines come to by its customer's rates on its day,
// as they stand.
func (s *Service) Coming(ctx context.Context, within time.Duration) ([]Coming, error) {
	runs, err := s.runsComing(ctx, within, 0)
	if err != nil {
		return nil, err
	}
	out := []Coming{}
	for _, r := range runs {
		if n := len(out); n == 0 || !out[n-1].At.Equal(r.at) {
			out = append(out, Coming{At: r.at})
		}
		day := &out[len(out)-1]
		day.Runs = append(day.Runs, r.ComingRun)
		day.Emails += len(r.Invoice.SendTo)
	}
	return out, nil
}

// ComingRun is the email the run on the day on of the subscription with id
// will send, as Coming up lists it within the time given from now, written
// as the run would write it now (invoices.ComingRun). A run Coming up does
// not list, because the subscription does not run that day, will not run by
// then, or emails nobody, is not found.
func (s *Service) ComingRun(ctx context.Context, id uint64, on string, within time.Duration,
) (invoices.ComingEmail, error) {
	runs, err := s.runsComing(ctx, within, id)
	if err != nil {
		return invoices.ComingEmail{}, err
	}
	for _, r := range runs {
		if r.On == on {
			return s.invoices.ComingRun(ctx, r.Customer, r.run, r.at)
		}
	}
	return invoices.ComingEmail{}, apierr.NotFound("Subscription %d emails no invoice on %s.", id, utils.OnLongDay(on))
}

// runsComing are the runs Coming lists within the time given from now, the
// soonest first, with what each makes worked out; only those of the
// subscription with id when id is not 0. Runs that go at the same time are in
// the order of the days they are for, and then of the subscriptions, as the
// worker makes them.
func (s *Service) runsComing(ctx context.Context, within time.Duration, id uint64) ([]comingAt, error) {
	zone := s.zone()
	now := s.now().In(zone)
	end := now.Add(within)
	today := s.runAt(now)
	// The last day whose runs go within the time: the day it ends, or the
	// day before when it ends before that day's runs are made.
	last := s.runAt(end)
	if last.After(end) {
		last = last.AddDate(0, 0, -1)
	}
	lastDay := last.Format(time.DateOnly)

	q := s.db.WithContext(ctx).
		Where("status IN ? AND send_itself = ? AND next_run_on <= ?",
			[]string{models.SubscriptionScheduled, models.SubscriptionActive, models.SubscriptionPaused}, true, lastDay)
	if id != 0 {
		q = q.Where("id = ?", id)
	}
	var subs []models.Subscription
	if err := q.Order("next_run_on").Order("id").Find(&subs).Error; err != nil {
		return nil, fmt.Errorf("find the subscriptions that run: %w", err)
	}
	if len(subs) == 0 {
		return []comingAt{}, nil
	}
	customers, lines, err := s.billedWith(ctx, subs)
	if err != nil {
		return nil, err
	}

	out := []comingAt{}
	for _, sub := range subs {
		// Its runs wait while its customer is archived, or pays in another
		// currency now than it bills in.
		c := customers[sub.CustomerID]
		if c.ArchivedAt != nil || c.Currency != sub.Currency {
			continue
		}
		before := ""
		for _, d := range runsThrough(sub, lastDay) {
			at := s.runAt(time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, zone))
			if at.Before(today) {
				at = today
			}
			on := d.Format(time.DateOnly)
			due := BilledAt(lines[sub.ID], on, before)
			before = on
			// A run before every line starts makes no invoice.
			if len(due) == 0 {
				continue
			}
			run := invoices.Run{
				Subscription: sub.ID, Name: sub.Name, On: on, Month: monthIn(d, c.Language),
				TermsDays: sub.TermsDays, Lines: filled(due, d, c.Language), Note: sub.Note, Send: true,
			}
			sheet, err := s.invoices.WorkRun(ctx, c, run)
			if err != nil {
				return nil, err
			}
			out = append(out, comingAt{
				ComingRun: ComingRun{Subscription: sub, Customer: c, On: run.On, Invoice: sheet.Invoice}, at: at, run: run,
			})
		}
	}
	slices.SortStableFunc(out, func(a, b comingAt) int {
		return cmp.Or(a.at.Compare(b.at), cmp.Compare(a.On, b.On), cmp.Compare(a.Subscription.ID, b.Subscription.ID))
	})
	return out, nil
}

// billedWith are the customers subs bill, by id, and the lines of each of
// subs, by its id, in their order.
func (s *Service) billedWith(ctx context.Context, subs []models.Subscription,
) (map[uint64]models.Customer, map[uint64][]models.SubscriptionLine, error) {
	ids, customerIDs := make([]uint64, len(subs)), make([]uint64, len(subs))
	for i, sub := range subs {
		ids[i], customerIDs[i] = sub.ID, sub.CustomerID
	}
	var cs []models.Customer
	if err := s.db.WithContext(ctx).Where("id IN ?", customerIDs).Find(&cs).Error; err != nil {
		return nil, nil, fmt.Errorf("find the customers the subscriptions bill: %w", err)
	}
	customers := make(map[uint64]models.Customer, len(cs))
	for _, c := range cs {
		customers[c.ID] = c
	}
	var ls []models.SubscriptionLine
	if err := s.db.WithContext(ctx).Where("subscription_id IN ?", ids).Order("subscription_id").Order("line_no").
		Find(&ls).Error; err != nil {
		return nil, nil, fmt.Errorf("read the subscriptions' lines: %w", err)
	}
	lines := map[uint64][]models.SubscriptionLine{}
	for _, l := range ls {
		lines[l.SubscriptionID] = append(lines[l.SubscriptionID], l)
	}
	return customers, lines, nil
}

// runsThrough are sub's runs from its next, or for one paused from its first
// on or after the day it runs again from, through the day last, stopping at
// its end; none for one paused with no such day (pausedForGood).
func runsThrough(sub models.Subscription, last string) []time.Time {
	if sub.NextRunOn == nil || pausedForGood(sub) {
		return nil
	}
	from := *sub.NextRunOn
	if sub.Status == models.SubscriptionPaused && sub.PausedUntil != nil {
		from = *sub.PausedUntil
	}
	// As many as a day apart fit in the days to come; more only for one that
	// has days gone by to catch up.
	n := 16
	runs := runsFrom(sub, from, n)
	for len(runs) == n && runs[n-1].Format(time.DateOnly) <= last {
		n *= 2
		runs = runsFrom(sub, from, n)
	}
	out := runs[:0]
	for _, d := range runs {
		if d.Format(time.DateOnly) <= last {
			out = append(out, d)
		}
	}
	return out
}
