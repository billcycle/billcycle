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
	"maps"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/payments"
)

// AutopayComing are the runs to come whose invoices autopay charges on the
// day on (2006-01-02), for its email a few days before each charge
// (payments.ComingCharges), as AutopayCharges has them.
func (s *Service) AutopayComing(ctx context.Context, on string) ([]payments.ComingCharge, error) {
	return s.AutopayCharges(ctx, on, on)
}

// AutopayCharges are the runs to come whose invoices autopay charges on a
// day from from through through (2006-01-02; from "" for any day through
// it), the soonest charged first, each with that day (ComingCharge.On), for
// its email a few days before each charge, and for Emails' Coming up
// (payments.ComingCharges): of each subscription that sends itself and
// charges itself, whose customer's autopay charges a method of theirs now
// (autopayMethods), each run not yet made whose invoice autopay charges on
// such a day, which is the run's own day for a customer charged on the day an
// invoice is issued, and the day it is due for one charged on the due date,
// as the customer chose or Settings › Autopay fixes. A paused one's runs are
// those from the day it runs again from. Each comes to what its invoice
// would, worked out today (invoices.WorkRun). A customer archived, or paying
// in another currency now, is left out, as their runs wait.
func (s *Service) AutopayCharges(ctx context.Context, from, through string) ([]payments.ComingCharge, error) {
	var subs []models.Subscription
	if err := s.db.WithContext(ctx).
		Where("status IN ? AND send_itself = ? AND charge_itself = ? AND next_run_on <= ?",
			[]string{models.SubscriptionScheduled, models.SubscriptionActive, models.SubscriptionPaused}, true, true,
			through).
		Order("id").Find(&subs).Error; err != nil {
		return nil, fmt.Errorf("find the subscriptions autopay charges: %w", err)
	}
	out := []payments.ComingCharge{}
	if len(subs) == 0 {
		return out, nil
	}
	customers, lines, err := s.billedWith(ctx, subs)
	if err != nil {
		return nil, err
	}
	methods, err := s.autopayMethods(ctx, s.db, slices.Collect(maps.Values(customers))...)
	if err != nil {
		return nil, err
	}
	fixed := s.settings.Current().Autopay.ChargeOn
	for _, sub := range subs {
		c := customers[sub.CustomerID]
		if _, on := methods[c.ID]; !on || c.ArchivedAt != nil || c.Currency != sub.Currency {
			continue
		}
		day, _ := c.AutopayDay(fixed)
		before := ""
		for _, d := range runsThrough(sub, through) {
			charged := d
			if day == models.ChargeOnDue {
				charged = d.AddDate(0, 0, sub.TermsDays)
			}
			on := charged.Format(time.DateOnly)
			runOn := d.Format(time.DateOnly)
			due := BilledAt(lines[sub.ID], runOn, before)
			before = runOn
			// A run before every line starts makes no invoice to charge.
			if on < from || on > through || len(due) == 0 {
				continue
			}
			run := invoices.Run{
				Subscription: sub.ID, Name: sub.Name, On: runOn, Month: monthIn(d, c.Language),
				TermsDays: sub.TermsDays, Lines: filled(due, d, c.Language), Send: true,
			}
			sheet, err := s.invoices.WorkRun(ctx, c, run)
			if err != nil {
				return nil, err
			}
			out = append(out, payments.ComingCharge{
				CustomerID: c.ID, SubscriptionID: sub.ID, Name: sub.Name, RunOn: run.On, Month: run.Month,
				Amount: sheet.Invoice.Total, Currency: sheet.Invoice.Currency, On: on,
			})
		}
	}
	slices.SortStableFunc(out, func(a, b payments.ComingCharge) int { return cmp.Compare(a.On, b.On) })
	return out, nil
}

// AutopayNext is the day customer c's autopay next charges an invoice, read
// through tx, which the email with the receipt of a payment autopay made
// names (payments.ComingCharges): the soonest of the days it charges the
// invoices sent already that wait for their day, and of those it charges the
// next invoice of each of c's subscriptions that sends itself and charges
// itself and is running or to start, in c's currency, on the day the run
// issues it or the day it is due, as AutopayComing has it. A run that bills
// none of the lines, as none has started, makes no invoice, and the next run
// that bills one is taken, among the next few; "" when none is to come. It
// takes c's autopay to charge a method of theirs now, as the payments, which
// ask, have found it does.
func (s *Service) AutopayNext(ctx context.Context, tx *gorm.DB, c models.Customer) (string, error) {
	var waiting []string
	if err := tx.WithContext(ctx).Model(&models.Invoice{}).
		Where("customer_id = ? AND status = ? AND autopay_state = ? AND autopay_on <> ?", c.ID, models.InvoiceDue,
			models.AutopayWaiting, "").Pluck("autopay_on", &waiting).Error; err != nil {
		return "", fmt.Errorf("find the invoices autopay waits to charge: %w", err)
	}
	next := ""
	soonest := func(on string) {
		if next == "" || on < next {
			next = on
		}
	}
	for _, on := range waiting {
		soonest(on)
	}
	var subs []models.Subscription
	if err := tx.WithContext(ctx).
		Where("customer_id = ? AND currency = ? AND status IN ? AND send_itself = ? AND charge_itself = ?", c.ID,
			c.Currency, []string{models.SubscriptionScheduled, models.SubscriptionActive}, true, true).
		Order("id").Find(&subs).Error; err != nil {
		return "", fmt.Errorf("find the subscriptions autopay charges: %w", err)
	}
	if len(subs) == 0 {
		return next, nil
	}
	ids := make([]uint64, len(subs))
	for i, sub := range subs {
		ids[i] = sub.ID
	}
	var ls []models.SubscriptionLine
	if err := tx.WithContext(ctx).Where("subscription_id IN ?", ids).Order("subscription_id").Order("line_no").
		Find(&ls).Error; err != nil {
		return "", fmt.Errorf("read the subscriptions' lines: %w", err)
	}
	lines := map[uint64][]models.SubscriptionLine{}
	for _, l := range ls {
		lines[l.SubscriptionID] = append(lines[l.SubscriptionID], l)
	}
	day, _ := c.AutopayDay(s.settings.Current().Autopay.ChargeOn)
	for _, sub := range subs {
		if sub.NextRunOn == nil {
			continue
		}
		before := ""
		for _, d := range runsFrom(sub, *sub.NextRunOn, nextLooked) {
			runOn := d.Format(time.DateOnly)
			if len(BilledAt(lines[sub.ID], runOn, before)) == 0 {
				before = runOn
				continue
			}
			if day == models.ChargeOnDue {
				d = d.AddDate(0, 0, sub.TermsDays)
			}
			soonest(d.Format(time.DateOnly))
			break
		}
	}
	return next, nil
}

// nextLooked is how many of a subscription's runs to come AutopayNext looks
// through for the first that bills a line: a year's of one billed monthly.
const nextLooked = 12

// AutopayFirst are the first charges of the runs to come of each
// subscription autopay charges, as AutopayComing finds them, the soonest
// first, of which Settings › Server says the soonest that autopay will make
// (payments.ComingCharges): of each, the first of its next few runs
// (nextLooked) that bills a line, from its next run, or for one paused from
// the day it runs again from, charged that day, or on the day it is due for
// a customer charged on the due date. A day gone by is a run the worker has
// yet to catch up, whose invoice is charged once it is made. Their amounts
// are not worked out (invoices.WorkRun), as only their days are asked for.
func (s *Service) AutopayFirst(ctx context.Context) ([]payments.ComingCharge, error) {
	var subs []models.Subscription
	if err := s.db.WithContext(ctx).
		Where("status IN ? AND send_itself = ? AND charge_itself = ?",
			[]string{models.SubscriptionScheduled, models.SubscriptionActive, models.SubscriptionPaused}, true, true).
		Order("id").Find(&subs).Error; err != nil {
		return nil, fmt.Errorf("find the subscriptions autopay charges: %w", err)
	}
	out := []payments.ComingCharge{}
	if len(subs) == 0 {
		return out, nil
	}
	customers, lines, err := s.billedWith(ctx, subs)
	if err != nil {
		return nil, err
	}
	methods, err := s.autopayMethods(ctx, s.db, slices.Collect(maps.Values(customers))...)
	if err != nil {
		return nil, err
	}
	fixed := s.settings.Current().Autopay.ChargeOn
	for _, sub := range subs {
		c := customers[sub.CustomerID]
		if _, on := methods[c.ID]; !on || c.ArchivedAt != nil || c.Currency != sub.Currency ||
			sub.NextRunOn == nil || pausedForGood(sub) {
			continue
		}
		from := *sub.NextRunOn
		if sub.Status == models.SubscriptionPaused && sub.PausedUntil != nil {
			from = *sub.PausedUntil
		}
		day, _ := c.AutopayDay(fixed)
		before := ""
		for _, d := range runsFrom(sub, from, nextLooked) {
			runOn := d.Format(time.DateOnly)
			due := BilledAt(lines[sub.ID], runOn, before)
			before = runOn
			if len(due) == 0 {
				continue
			}
			charged := d
			if day == models.ChargeOnDue {
				charged = d.AddDate(0, 0, sub.TermsDays)
			}
			out = append(out, payments.ComingCharge{
				CustomerID: c.ID, SubscriptionID: sub.ID, Name: sub.Name, RunOn: runOn, Month: monthIn(d, c.Language),
				Currency: sub.Currency, On: charged.Format(time.DateOnly),
			})
			break
		}
	}
	slices.SortStableFunc(out, func(a, b payments.ComingCharge) int { return cmp.Compare(a.On, b.On) })
	return out, nil
}
