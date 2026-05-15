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

package invoices_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// A statement raises the balance by each invoice as it was sent and by each
// late fee standing, on the day it was added, a line of its own under the
// rule it came by, or in the opening balance when it came before the period;
// a fee removed is not on it. Each open invoice tells the notes its fees and
// the next to come.
func TestAStatementOfLateFees(t *testing.T) {
	w := feeing(t)
	drawn := w.drawing()
	c := w.fields(t)
	to := []string{"billing@kestrel.example"}
	w.on(t, "2026-10-15")
	late := w.owing(t, c, "Hosting", "2026-10-01", to, func(in *invoices.Input) { in.IssuedOn = "2026-09-15" })
	w.addFees(t, 1)
	w.on(t, "2026-11-14")
	w.addFees(t, 1)
	w.on(t, "2026-12-04")
	removed := w.owing(t, c, "Support", "2026-11-20", to)
	w.addFees(t, 1)
	if _, err := w.svc.RemoveLateFee(t.Context(), sam, *removed.Invoice.Number, 1); err != nil {
		t.Fatal(err)
	}
	w.on(t, today)

	if _, err := w.svc.Statement(t.Context(), c.Slug, ""); err != nil {
		t.Fatal(err)
	}
	st := drawn.statements[0]
	number, other := *late.Invoice.Number, *removed.Invoice.Number
	if st.Opening != 122500 || len(st.Lines) != 2 {
		t.Fatalf("opening %d, lines %+v", st.Opening, st.Lines)
	}
	if l := st.Lines[0]; l.Day != "2026-11-01" || l.Number != other || l.Amount != 120000 || l.Fee {
		t.Errorf("the first line is %+v", l)
	}
	if l := st.Lines[1]; l.Day != "2026-11-14" || l.Number != number || l.Amount != 2500 || !l.Fee || l.Rule == nil ||
		*l.Rule != drawnRule {
		t.Errorf("the fee's line is %+v", l)
	}
	want := []documents.OpenInvoice{
		{Number: number, DueOn: "2026-10-01", Owed: 125000, Fees: 2, FeesTotal: 5000, FeeOn: "2026-11-14",
			NextOn: "2026-12-14", Next: 2500, Every: 30, Most: 3},
		{Number: other, DueOn: "2026-11-20", Owed: 120000, NextOn: "2027-01-03", Next: 2500, Every: 30, Most: 3},
	}
	if len(st.Open) != 2 || st.Open[0] != want[0] || st.Open[1] != want[1] {
		t.Errorf("open %+v, want %+v", st.Open, want)
	}
}

// A statement whose late fees cannot be read, or whose next fee's tax cannot
// be worked out, fails, saying so.
func TestAStatementOfLateFeesTheDatabaseFails(t *testing.T) {
	for _, c := range []struct {
		table string
		says  string
	}{
		{"late_fees", "read the invoices' late fees"},
		{"tax_regions", "find the tax rates"},
	} {
		t.Run(c.table, func(t *testing.T) {
			w := feeing(t)
			w.vermont(t)
			w.rules.v.Taxes.LateFees = true
			customer := w.fields(t)
			w.owing(t, customer, "Hosting", "2026-12-01", []string{"billing@kestrel.example"})
			testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: c.table})
			if _, err := w.svc.Statement(t.Context(), customer.Slug, ""); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), c.says) {
				t.Errorf("Statement = %v, want the failure, saying %q", err, c.says)
			}
		})
	}
}
