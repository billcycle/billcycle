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

import "testing"

// A quote stands as it is kept, but a pending one is expired from the day
// after its last day, which nothing writes down: it can be approved
// through the day it is valid until.
func TestWhereAQuoteStands(t *testing.T) {
	tests := []struct {
		name   string
		status string
		today  string
		want   string
	}{
		{"a draft past its date, which is not sent yet", QuoteDraft, "2027-01-05", QuoteDraft},
		{"pending before its last day", QuotePending, "2026-12-29", QuotePending},
		{"pending on its last day", QuotePending, "2026-12-30", QuotePending},
		{"pending the day after", QuotePending, "2026-12-31", QuoteExpired},
		{"approved past its date", QuoteApproved, "2027-01-05", QuoteApproved},
		{"declined past its date", QuoteDeclined, "2027-01-05", QuoteDeclined},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := Quote{Status: tt.status, ValidUntil: "2026-12-30"}
			if got := q.Standing(tt.today); got != tt.want {
				t.Errorf("Standing(%s) = %s, want %s", tt.today, got, tt.want)
			}
			if q.IsDraft() != (tt.status == QuoteDraft) {
				t.Errorf("IsDraft = %v", q.IsDraft())
			}
		})
	}
	if (Quote{}).TableName() != "quotes" || (QuoteLine{}).TableName() != "quote_lines" ||
		(QuoteTax{}).TableName() != "quote_taxes" {
		t.Error("the quote tables are misnamed")
	}
}
