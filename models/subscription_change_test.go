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

import (
	"testing"
	"time"
)

// A subscription adds its monthly share to monthly recurring while it runs,
// cancelled or not, and nothing before it starts, while it is paused, or
// once it has ended.
func TestSubscriptionRecurring(t *testing.T) {
	cancelled := time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		status    string
		cancelled *time.Time
		want      int64
	}{
		{"scheduled", SubscriptionScheduled, nil, 0},
		{"active", SubscriptionActive, nil, 95000},
		{"active and cancelled, running to its end", SubscriptionActive, &cancelled, 95000},
		{"paused", SubscriptionPaused, nil, 0},
		{"ended", SubscriptionEnded, nil, 0},
		{"ended as cancelled", SubscriptionEnded, &cancelled, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sub := Subscription{Status: tt.status, Monthly: 95000, CancelledAt: tt.cancelled}
			if got := sub.Recurring(); got != tt.want {
				t.Errorf("Recurring() = %d, want %d", got, tt.want)
			}
		})
	}
}

// A change names its subscription, its customer and its currency, with the
// rest as it is given.
func TestSubscriptionChange(t *testing.T) {
	at := time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)
	ends := "2026-12-31"
	sub := Subscription{ID: 7, CustomerID: 3, Currency: "CAD", Status: SubscriptionActive, Monthly: 95000}
	got := sub.Change(RecurringCancelled, "2026-12-04", 95000, 95000, &ends, at)
	want := SubscriptionChange{
		SubscriptionID: 7, CustomerID: 3, HappenedOn: "2026-12-04", Kind: RecurringCancelled, MonthlyBefore: 95000,
		MonthlyAfter: 95000, Currency: "CAD", EndsOn: &ends, CreatedAt: at,
	}
	if got != want {
		t.Errorf("Change() = %+v, want %+v", got, want)
	}
	if name := (SubscriptionChange{}).TableName(); name != "subscription_changes" {
		t.Errorf("TableName() = %q, want subscription_changes", name)
	}
}
