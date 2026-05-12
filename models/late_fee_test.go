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

// The drawing's rule: 1.5% of what is owed, at least 25.00, from 14 days
// after the due date, every 30 days, 3 at most.
var drawnRule = SentLateFee{Rate: 1500, Smallest: 2500, After: 14, Every: 30, Most: 3}

// A fee is the rule's percent of what is owed, rounded half up to the cent,
// and never less than the smallest fee; nothing owed takes none.
func TestTheLateFeeOnWhatIsOwed(t *testing.T) {
	tests := []struct {
		name string
		rule SentLateFee
		base int64
		want int64
	}{
		{"the drawing's, below the smallest", drawnRule, 145000, 2500},
		{"the reminder's, above it", drawnRule, 233730, 3506},
		{"half a cent up", SentLateFee{Rate: 1500}, 100, 2},
		{"under half a cent down", SentLateFee{Rate: 1500}, 33, 0},
		{"a percent alone", SentLateFee{Rate: 2000}, 145000, 2900},
		{"a smallest fee alone", SentLateFee{Smallest: 2500}, 145000, 2500},
		{"nothing owed", drawnRule, 0, 0},
		{"less than nothing owed", drawnRule, -500, 0},
		{"the most an invoice comes to, at the most a rule takes", SentLateFee{Rate: 25_000},
			1_000_000_000_000, 250_000_000_000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.rule.Fee(tt.base); got != tt.want {
				t.Errorf("Fee(%d) = %d, want %d", tt.base, got, tt.want)
			}
		})
	}
}

// The first fee is due the rule's days after the due date, and each next the
// rule's days after the last added, a fee removed counting for when the next
// comes but not towards the most. None is due on an invoice sent with no
// rule, one not due, or one with the most standing.
func TestWhenTheNextLateFeeIsDue(t *testing.T) {
	removed := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	fee := func(on string, gone bool) LateFee {
		f := LateFee{AddedOn: on}
		if gone {
			f.RemovedAt = &removed
		}
		return f
	}
	sent := func(rule *SentLateFee, status string) *Invoice {
		return &Invoice{Status: status, DueOn: "2026-11-14", SentAs: &SentAs{LateFee: rule}}
	}
	tests := []struct {
		name string
		inv  *Invoice
		fees []LateFee
		want string // "" when none is due
	}{
		{"the first", sent(&drawnRule, InvoiceDue), nil, "2026-11-28"},
		{"the second", sent(&drawnRule, InvoiceDue), []LateFee{fee("2026-11-28", false)}, "2026-12-28"},
		{"after one caught up late", sent(&drawnRule, InvoiceDue),
			[]LateFee{fee("2026-11-28", false), fee("2027-01-05", false)}, "2027-02-04"},
		{"after one removed", sent(&drawnRule, InvoiceDue), []LateFee{fee("2026-11-28", true)}, "2026-12-28"},
		{"the most standing", sent(&drawnRule, InvoiceDue), []LateFee{
			fee("2026-11-28", false), fee("2026-12-28", false), fee("2027-01-27", false),
		}, ""},
		{"the most, one removed", sent(&drawnRule, InvoiceDue), []LateFee{
			fee("2026-11-28", false), fee("2026-12-28", true), fee("2027-01-27", false),
		}, "2027-02-26"},
		{"sent with no rule", sent(nil, InvoiceDue), nil, ""},
		{"a draft", &Invoice{Status: InvoiceDraft, DueOn: "2026-11-14"}, nil, ""},
		{"paid", sent(&drawnRule, InvoicePaid), nil, ""},
		{"void", sent(&drawnRule, InvoiceVoid), nil, ""},
		{"a day that is not one", &Invoice{
			Status: InvoiceDue, DueOn: "soon", SentAs: &SentAs{LateFee: &drawnRule},
		}, nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			day, ok := tt.inv.NextLateFee(tt.fees)
			if day != tt.want || ok != (tt.want != "") {
				t.Errorf("NextLateFee = %q, %t; want %q", day, ok, tt.want)
			}
		})
	}
	if f := fee("2026-11-28", true); f.Standing() {
		t.Error("a fee removed stands")
	}
}
