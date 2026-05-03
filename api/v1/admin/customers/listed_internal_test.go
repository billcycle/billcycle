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

package customers

import (
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	subsvc "github.com/billcycle/billcycle/services/subscriptions"
)

// The list warns of a card that runs out this month or next, counting the
// months from the business's day; a card that runs out later, one that ran
// out, a bank account and a card whose expiry is not known are no warning.
func TestMonthsLeft(t *testing.T) {
	card := func(month, year int) models.PaymentMethod {
		return models.PaymentMethod{Kind: models.MethodCard, ExpMonth: month, ExpYear: year}
	}
	for _, tt := range []struct {
		name   string
		method models.PaymentMethod
		today  string
		want   int
	}{
		{"this month", card(12, 2026), "2026-12-13", 0},
		{"next month, in the new year", card(1, 2027), "2026-12-13", 1},
		{"next month", card(5, 2026), "2026-04-30", 1},
		{"later", card(2, 2027), "2026-12-13", -1},
		{"run out", card(11, 2026), "2026-12-13", -1},
		{"a bank account", models.PaymentMethod{Kind: models.MethodBankAccount}, "2026-12-13", -1},
		{"an expiry not known", card(0, 0), "2026-12-13", -1},
		{"a day that is no day", card(12, 2026), "today", -1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := monthsLeft(tt.method, tt.today)
			if (got == nil) != (tt.want < 0) || (got != nil && *got != tt.want) {
				t.Errorf("monthsLeft = %v, want %d (-1 for none)", got, tt.want)
			}
		})
	}
}

// The list says the day a cancelled subscription runs to, and the day an
// ended one ended, and neither for one billing as usual.
func TestNewListedSubscriptionResponse(t *testing.T) {
	at := time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)
	ends := "2026-12-31"
	for _, tt := range []struct {
		name             string
		shown            subsvc.Shown
		cancelled, ended string
	}{
		{"billing", subsvc.Shown{Subscription: models.Subscription{Status: models.SubscriptionActive}}, "", ""},
		{"cancelled", subsvc.Shown{Subscription: models.Subscription{
			Status: models.SubscriptionActive, CancelledAt: &at, CancelEndsOn: &ends}}, "2026-12-31", ""},
		{"ended", subsvc.Shown{Subscription: models.Subscription{Status: models.SubscriptionEnded},
			EndedOn: "2026-07-31"}, "", "2026-07-31"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := newListedSubscriptionResponse(tt.shown)
			if cancelled := got.Cancelled; (cancelled == nil) != (tt.cancelled == "") ||
				(cancelled != nil && cancelled.EndsOn != tt.cancelled) {
				t.Errorf("cancelled %+v, want %q", cancelled, tt.cancelled)
			}
			if ended := got.EndedOn; (ended == nil) != (tt.ended == "") || (ended != nil && *ended != tt.ended) {
				t.Errorf("ended on %v, want %q", ended, tt.ended)
			}
		})
	}
}
