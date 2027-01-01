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

// Only a failed event nobody has dealt with waits for staff: one pending is
// still being tried, one processed or ignored needs nothing, and one handled
// has been seen to.
func TestPaymentEventUnhandled(t *testing.T) {
	handled := time.Date(2026, 12, 3, 18, 40, 0, 0, time.UTC)
	tests := []struct {
		name  string
		event PaymentEvent
		want  bool
	}{
		{"pending", PaymentEvent{Status: EventPending}, false},
		{"processed", PaymentEvent{Status: EventProcessed}, false},
		{"ignored", PaymentEvent{Status: EventIgnored}, false},
		{"failed", PaymentEvent{Status: EventFailed}, true},
		{"failed and handled", PaymentEvent{Status: EventFailed, HandledAt: &handled}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.event.Unhandled(); got != tt.want {
				t.Fatalf("Unhandled() = %v, want %v", got, tt.want)
			}
		})
	}
}
