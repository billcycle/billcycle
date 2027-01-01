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

package invoices

import (
	"context"
	"slices"
	"strconv"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
)

// NextFee is the late fee an invoice takes next if it stays unpaid: the day
// it is added (On, as 2006-01-02, where the business is), and what it adds
// to the invoice's total (Amount, in minor units of its currency), worked out
// as it would be were it added today.
type NextFee struct {
	On     string
	Amount int64
}

// nextFee is the late fee inv, sent to c and read as autopay stands with it
// now (autopayStands), takes next if it stays unpaid, by the rule it was sent
// under, as things stand: nil when none is to come.
// fees are all of inv's fees, those removed too, the first added first, from
// which its day is worked out (models.Invoice.NextLateFee).
//
// None comes while Settings › Late fees, in v, adds none; while inv or c is
// left out of them, or c is archived; while autopay or a bank payment
// clearing is collecting inv, as feeable says; nor once inv owes nothing but
// fees. A fee whose day has passed is added by the next day's pass, and
// is said for the day that comes (passDay), as the customer can still pay
// before then.
func (s *Service) nextFee(ctx context.Context, v settings.Values, inv *models.Invoice, c *models.Customer,
	fees []models.LateFee,
) (*NextFee, error) {
	if !v.LateFees.AddFees || inv.LateFeesOff || c.LateFeesOff || c.ArchivedAt != nil || inv.AmountClearing != 0 ||
		slices.Contains(models.AutopayQuietStates, inv.AutopayState) {
		return nil, nil
	}
	day, ok := inv.NextLateFee(fees)
	if !ok {
		return nil, nil
	}
	f, err := s.feeOn(ctx, v, inv, c)
	if err != nil || f.Amount == 0 {
		return nil, err
	}
	return &NextFee{On: max(day, s.passDay(ctx)), Amount: f.Total}, nil
}

// passDay is the day the day's pass that adds late fees comes next, where the
// business is: today until the worker's time, and tomorrow from then, or once
// today's has gone.
func (s *Service) passDay(ctx context.Context) string {
	now := s.now().In(s.zone())
	gone := !now.Before(s.remindAt(now))
	if !gone {
		// Today's may have gone before its time, when that was moved to
		// later today since. What cannot be read is taken as not gone.
		gone, _ = s.reminded(ctx, now.Format(time.DateOnly))
	}
	if gone {
		now = now.AddDate(0, 0, 1)
	}
	return now.Format(time.DateOnly)
}

// lateFeeParams are what a reminder of inv, sent to c, says of its late fees,
// for its email's params, through tx: the fees standing on it, which its
// balance includes, and the one it takes next if it stays unpaid (nextFee).
//
// Of the fees standing: fee_total, what they added to it; fee_on_full and
// fee_on_short, the day the last was added ("November 28, 2026", "Nov 28");
// and, for more than one, fees_many and their number, fees_n, as text, which
// is all a template can compare once the outbox has kept them. Of the next:
// next_fee, what it adds, and its day, next_full for the overdue email and
// next_long for the reminder ("Friday, January 1"), as each says its own due
// date. An invoice with neither has none of them.
func (s *Service) lateFeeParams(ctx context.Context, tx *gorm.DB, v settings.Values, inv *models.Invoice,
	c *models.Customer,
) (map[string]any, error) {
	fees, err := feesOf(ctx, tx, inv.ID)
	if err != nil {
		return nil, err
	}
	out, loc := map[string]any{}, c.Locale()
	var total int64
	standing := 0
	last := ""
	for _, f := range fees {
		if f.Standing() {
			total, last = total+f.Total, f.AddedOn
			standing++
		}
	}
	if standing > 0 {
		out["fee_total"], out["fee_on_full"], out["fee_on_short"] =
			loc.Money(total, inv.Currency), loc.FullDay(last), loc.MonthDay(last)
		if standing > 1 {
			out["fees_many"], out["fees_n"] = true, strconv.Itoa(standing)
		}
	}
	next, err := s.nextFee(ctx, v, inv, c, fees)
	if err != nil {
		return nil, err
	}
	if next != nil {
		out["next_fee"], out["next_full"], out["next_long"] =
			loc.Money(next.Amount, inv.Currency), loc.FullDay(next.On), loc.LongDay(next.On)
	}
	return out, nil
}
