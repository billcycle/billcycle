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

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
)

// mark writes change through tx, the transaction of the change it records,
// to its subscription's history, which Reports › Monthly recurring adds up.
func mark(ctx context.Context, tx *gorm.DB, change models.SubscriptionChange) error {
	if err := tx.WithContext(ctx).Create(&change).Error; err != nil {
		return fmt.Errorf("write the subscription's history: %w", err)
	}
	return nil
}

// marked writes, through tx, the change of kind to sub, as it is after it, on
// the day it is at at where the business is, from adding before to monthly
// recurring to adding what it adds now; ends is a cancellation's last day or
// a pause's end, or nil.
func (s *Service) marked(ctx context.Context, tx *gorm.DB, sub *models.Subscription, kind string, before int64,
	ends *string, at time.Time,
) error {
	return mark(ctx, tx, sub.Change(kind, s.dayOf(at), before, sub.Recurring(), ends, at))
}

// markChange writes, through tx, what a change at at to a subscription, was
// before it and sub after it, did to what it adds to monthly recurring while
// it runs: a new share, of a new amount or schedule; or its share in another
// currency, which its customer pays in now, taken from what the old currency
// adds and added to the new's. A change to one that adds nothing, yet to
// start or paused, writes none: its start, or its resumption, adds its share
// as it is then.
func (s *Service) markChange(ctx context.Context, tx *gorm.DB, was, sub models.Subscription, at time.Time) error {
	if was.Status != models.SubscriptionActive {
		return nil
	}
	on := s.dayOf(at)
	if sub.Currency != was.Currency {
		if err := mark(ctx, tx, was.Change(models.RecurringChanged, on, was.Monthly, 0, nil, at)); err != nil {
			return err
		}
		return mark(ctx, tx, sub.Change(models.RecurringChanged, on, 0, sub.Monthly, nil, at))
	}
	if sub.Monthly == was.Monthly {
		return nil
	}
	return mark(ctx, tx, sub.Change(models.RecurringChanged, on, was.Monthly, sub.Monthly, nil, at))
}

// ended writes, through tx, the end of sub, which added before to monthly
// recurring until it ended at at. One that never started, ended before its
// first run made an invoice, added nothing and never will: there is nothing
// to record.
func (s *Service) ended(ctx context.Context, tx *gorm.DB, sub *models.Subscription, started bool, before int64,
	at time.Time,
) error {
	if !started {
		return nil
	}
	return mark(ctx, tx, sub.Change(models.RecurringEnded, s.dayOf(at), before, 0, nil, at))
}

// dayOf is the day it is at at where the business is, as 2006-01-02, the day
// a change made then happened on.
func (s *Service) dayOf(at time.Time) string { return at.In(s.zone()).Format(time.DateOnly) }
