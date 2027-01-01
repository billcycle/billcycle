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
	"slices"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/utils"
)

// startOf is the day of the first run billing what the quote with id added
// to sub, of lines, sub's: a subscription of its own's start, or the start
// of the lines the quote added to one, "" for lines that start with its
// next run; false when the quote added none.
func startOf(sub models.Subscription, lines []models.SubscriptionLine, quote uint64) (string, bool) {
	if sub.QuoteID != nil && *sub.QuoteID == quote {
		return sub.StartsOn, true
	}
	for _, l := range lines {
		if l.QuoteID != nil && *l.QuoteID == quote {
			if l.StartsOn == nil {
				return "", true
			}
			return *l.StartsOn, true
		}
	}
	return "", false
}

// Moves are the runs to come of sub, with lines, that the start of what
// the quote with id added to it can be moved to: each later than the start,
// among the year of runs to come, while no run has billed what it added. A
// subscription of its own has billed nothing while it is scheduled; lines
// added to one, while their start is not before its next run. There are
// none once a run has, nor for a quote that added nothing.
func Moves(sub models.Subscription, lines []models.SubscriptionLine, quote uint64) []string {
	start, added := startOf(sub, lines, quote)
	runs := Next(sub, startRuns)
	own := sub.QuoteID != nil && *sub.QuoteID == quote
	if !added || len(runs) == 0 || own && sub.Status != models.SubscriptionScheduled {
		return nil
	}
	if start == "" {
		start = runs[0].On
	}
	if start < runs[0].On {
		return nil
	}
	var out []string
	for _, r := range runs {
		if r.On > start {
			out = append(out, r.On)
		}
	}
	return out
}

// MoveStart moves the start of what the quote q added to the subscription
// with id, through tx, the transaction holding q, to the run on the day on,
// one of its Moves, as the new work starts later: for a subscription of its
// own, its start and next run, and for one it grew, the start of the
// quote's lines, those billed once with them too. Its trail says from what
// day to what, and nothing changes when on is its start already. Nobody is
// emailed: what is billed is what was approved, from a later run.
func (s *Service) MoveStart(ctx context.Context, tx *gorm.DB, by audit.Actor, id uint64, q models.Quote,
	on string,
) error {
	sub, err := locked(ctx, tx, id)
	if err != nil {
		return err
	}
	lines, err := linesOf(ctx, tx, id)
	if err != nil {
		return err
	}
	from, _ := startOf(*sub, lines, q.ID)
	if runs := Next(*sub, 1); from == "" && len(runs) > 0 {
		from = runs[0].On
	}
	if from == on {
		return nil
	}
	moves := Moves(*sub, lines, q.ID)
	if len(moves) == 0 {
		// A run has billed it, the subscription runs no more, or its editor
		// has taken the quote's lines off: the page offers no move then.
		return apierr.Conflict("The start of what %s started on %s can no longer move.", q.Number, sub.Name)
	}
	if !slices.Contains(moves, on) {
		return apierr.Validation("%s is not one of the runs of %s it can start on.", utils.OnFullDay(on), sub.Name).
			WithDetails(map[string]any{"field": "on"})
	}
	now := s.now()
	if sub.QuoteID != nil && *sub.QuoteID == q.ID {
		sub.StartsOn, sub.NextRunOn, sub.UpdatedAt = on, &on, now
		if err := tx.WithContext(ctx).Model(sub).Select("starts_on", "next_run_on", "updated_at").Updates(sub).
			Error; err != nil {
			return fmt.Errorf("move the subscription's start: %w", err)
		}
	} else if err := tx.WithContext(ctx).Model(&models.SubscriptionLine{}).
		Where("subscription_id = ? AND quote_id = ?", id, q.ID).Update("starts_on", on).Error; err != nil {
		return fmt.Errorf("move the start of the quote's lines: %w", err)
	}
	return audit.Record(ctx, tx, now, audit.Event{
		Actor: by, Action: ActionStartMoved, About: audit.Subscription(sub.ID, sub.CustomerID),
		Details: map[string]any{"name": sub.Name, "number": q.Number, "from": from, "starts_on": on},
	})
}
