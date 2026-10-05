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

// A refund is reversed once it has a day its money came back, which only a
// lost dispute's can: a refund staff gave, and a loss that stands, are not.
func TestRefundReversed(t *testing.T) {
	learned := time.Date(2026, 12, 18, 14, 30, 0, 0, time.UTC)
	tests := []struct {
		name   string
		refund Refund
		want   bool
	}{
		{"a refund staff gave", Refund{Reason: RefundCustomerAsked, RefundedOn: "2026-12-04"}, false},
		{"a loss that stands", Refund{Reason: RefundDisputeLost, RefundedOn: "2026-12-04"}, false},
		{"a loss reversed", Refund{Reason: RefundDisputeLost, RefundedOn: "2026-12-04", ReversedOn: "2026-12-18",
			ReversedAt: &learned}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.refund.Reversed(); got != tt.want {
				t.Errorf("Reversed() = %v, want %v", got, tt.want)
			}
		})
	}
}
