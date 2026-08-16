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

package models

import "time"

// The kinds of change a subscription's history keeps: each a step in what it
// adds to monthly recurring (Subscription.Recurring).
const (
	// RecurringStarted is its first run that made an invoice, on the day it
	// started, from which it adds its monthly share.
	RecurringStarted = "started"
	// RecurringPaused is a pause, from which it adds nothing, and
	// RecurringResumed its end, from which it adds its share again.
	RecurringPaused  = "paused"
	RecurringResumed = "resumed"
	// RecurringChanged is a new amount, or a new schedule, while it runs.
	RecurringChanged = "changed"
	// RecurringCancelled is its customer cancelling it, which changes
	// nothing yet: it runs to the day it ends, and adds its share until then.
	RecurringCancelled = "cancelled"
	// RecurringEnded is its end, from which it adds nothing for good.
	RecurringEnded = "ended"
)

// SubscriptionChange is one change to what a subscription adds to monthly
// recurring, on the day it happened, where the business is: what it added
// before and what it adds after. Reports › Monthly recurring is worked out
// from them, so that the figure at the end of any month is what the
// subscriptions running then added, which the subscriptions as they are now
// cannot say.
//
// Each is written in the transaction of the change it records, as the trail
// is. A change while a subscription adds nothing, scheduled or paused, writes
// none: its start, or its resumption, carries the amount it adds from then.
// It has no foreign keys: it outlives what it is about.
type SubscriptionChange struct {
	ID             uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	SubscriptionID uint64 `gorm:"column:subscription_id;not null;index:idx_subscription_changes_subscription_id"`
	// CustomerID is its subscription's customer, whose name the report
	// shows beside it.
	CustomerID uint64 `gorm:"column:customer_id;not null;index:idx_subscription_changes_customer_id"`
	// HappenedOn is the day it changed, where the business is, as
	// 2006-01-02: for a start, the day of its first run.
	HappenedOn string `gorm:"column:happened_on;size:10;not null;index:idx_subscription_changes_happened_on"`
	// Kind is one of the Recurring kinds above.
	Kind string `gorm:"column:kind;size:16;not null"`
	// MonthlyBefore and MonthlyAfter are what it added to monthly recurring
	// before the change and after it, in minor units of Currency: the
	// difference is what the change gained or lost.
	MonthlyBefore int64 `gorm:"column:monthly_before;not null"`
	MonthlyAfter  int64 `gorm:"column:monthly_after;not null"`
	// Currency is its subscription's, which the amounts are in.
	Currency string `gorm:"column:currency;size:3;not null"`
	// EndsOn is the last day a cancelled subscription runs to, or the day a
	// pause lasts until, as 2006-01-02; nil for every other change, and for
	// a pause with no day to end, which autopay's is.
	EndsOn    *string   `gorm:"column:ends_on;size:10"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
}

// TableName is the subscription_changes table.
func (SubscriptionChange) TableName() string { return "subscription_changes" }

// Recurring is what s adds to monthly recurring as it is: its monthly share
// while it is active, a cancelled one's too until it ends, and nothing while
// it is yet to start, paused or ended.
func (s Subscription) Recurring() int64 {
	if s.Status != SubscriptionActive {
		return 0
	}
	return s.Monthly
}

// Change is the change of kind to s on the day on (2006-01-02), made at at,
// from adding before to monthly recurring to adding after, in s's currency;
// ends is a cancellation's last day or a pause's end, or nil.
func (s Subscription) Change(kind, on string, before, after int64, ends *string, at time.Time) SubscriptionChange {
	return SubscriptionChange{
		SubscriptionID: s.ID, CustomerID: s.CustomerID, HappenedOn: on, Kind: kind, MonthlyBefore: before,
		MonthlyAfter: after, Currency: s.Currency, EndsOn: ends, CreatedAt: at,
	}
}
