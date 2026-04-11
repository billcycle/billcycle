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

// What can still be paid on an invoice is its balance less what bank
// payments still clearing bring to it, and never less than nothing; a draft,
// a paid invoice and a void one take nothing.
func TestInvoicePayable(t *testing.T) {
	tests := []struct {
		name                  string
		status                string
		total, paid, clearing int64
		want                  int64
	}{
		{"due, nothing clearing", InvoiceDue, 145000, 0, 0, 145000},
		{"due, some paid and some clearing", InvoiceDue, 145000, 50000, 45000, 50000},
		{"due, the rest of it clearing", InvoiceDue, 145000, 50000, 95000, 0},
		{"due, more clearing than it is owed", InvoiceDue, 145000, 100000, 60000, 0},
		{"paid", InvoicePaid, 145000, 145000, 0, 0},
		{"a draft", InvoiceDraft, 145000, 0, 0, 0},
		{"void", InvoiceVoid, 145000, 0, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inv := Invoice{Status: tt.status, Total: tt.total, AmountPaid: tt.paid, AmountClearing: tt.clearing}
			if got := inv.Payable(); got != tt.want {
				t.Errorf("Payable() = %d, want %d", got, tt.want)
			}
		})
	}
}
