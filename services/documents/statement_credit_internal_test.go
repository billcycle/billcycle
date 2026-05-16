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

package documents

import "testing"

// A credit note lowers the balance as a payment does, under Payments, by its
// number and what it was given for, and counts among the period's payments.
func TestStatementCreditNotes(t *testing.T) {
	st := statement()
	st.Lines = append(st.Lines, StatementLine{
		Day: "2026-12-05", Number: "CN-2026-0007", Title: "Community website down Nov 12–14", Amount: -15000,
		CreditNote: true,
	})
	got := saidOn(statementPages(t, st, stamped))
	for _, want := range [][]string{
		{"Dec 5", "Credit note CN-2026-0007", "Community website down Nov 12–14", "$150.00", "$6,044.80"},
		{"Invoices and fees", "$6,194.80", "Payments", "-$150.00", "Balance due", "$6,044.80"},
	} {
		if !follows(got, want...) {
			t.Errorf("the statement does not say %q in\n%q", want, got)
		}
	}
}
