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
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/payments"
)

// AutopayComing are the runs to come whose invoices autopay charges on the
// day on (2006-01-02), for its email a few days before each charge
// (payments.ComingCharges): of each subscription that sends itself and
// charges itself, whose customer's autopay is on with a method, each run not
// yet made whose invoice autopay charges that day, which is the run's own day
// for a customer charged on the day an invoice is issued, and the day it is
// due for one charged on the due date, as the customer chose or Settings ›
// Autopay fixes. A paused one's runs are those from the day it runs again
// from. Each comes to what its invoice would, worked out today
// (invoices.WorkRun). A customer archived, or paying in another currency
// now, is left out, as their runs wait.
func (s *Service) AutopayComing(ctx context.Context, on string) ([]payments.ComingCharge, error) {
	var subs []models.Subscription
	if err := s.db.WithContext(ctx).
		Where("status IN ? AND send_itself = ? AND charge_itself = ? AND next_run_on <= ?",
			[]string{models.SubscriptionScheduled, models.SubscriptionActive, models.SubscriptionPaused}, true, true, on).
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
	fixed := s.settings.Current().Autopay.ChargeOn
	for _, sub := range subs {
		c := customers[sub.CustomerID]
		if c.ArchivedAt != nil || c.Currency != sub.Currency || c.Autopay != models.AutopayOn ||
			c.AutopayMethodID == nil {
			continue
		}
		day, _ := c.AutopayDay(fixed)
		before := ""
		for _, d := range runsThrough(sub, on) {
			charged := d
			if day == models.ChargeOnDue {
				charged = d.AddDate(0, 0, sub.TermsDays)
			}
			runOn := d.Format(time.DateOnly)
			due := BilledAt(lines[sub.ID], runOn, before)
			before = runOn
			// A run before every line starts makes no invoice to charge.
			if charged.Format(time.DateOnly) != on || len(due) == 0 {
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
				Amount: sheet.Invoice.Total, Currency: sheet.Invoice.Currency,
			})
		}
	}
	return out, nil
}
