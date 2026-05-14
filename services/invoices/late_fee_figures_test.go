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
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// figures are the late fee figures as they stand, failing the test if they
// cannot be read.
func (w *world) figures(t *testing.T) invoices.LateFeeFigures {
	t.Helper()
	f, err := w.svc.LateFeeFigures(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// exampleSaid is an example as a test compares it: the invoice's number, its
// customer, what a fee is a percent of, and the fee's place, 0 for none.
func exampleSaid(e *invoices.LateFeeExample) string {
	if e == nil {
		return "none"
	}
	fee := 0
	if e.Fee != nil {
		fee = e.Fee.FeeNo
	}
	return fmt.Sprintf("%s %s %d %d", *e.Invoice.Number, e.Customer.Name, e.Base, fee)
}

// Settings › Late fees counts the fees standing that were added this year,
// on invoices not voided, and adds them up in each currency, the business's
// first. Its example is the invoice the latest fee standing was added to,
// with the fee; before any was, the open invoice due the longest that is not
// left out of late fees, with none; and before there is one, there is none.
func TestTheLateFeeFigures(t *testing.T) {
	w := feeing(t)
	if f := w.figures(t); f.Count != 0 || f.Totals == nil || len(f.Totals) != 0 || f.Example != nil {
		t.Fatalf("with no invoices: %d %v %s", f.Count, f.Totals, exampleSaid(f.Example))
	}

	c := w.fields(t)
	to := []string{"billing@kestrel.example"}
	off := false
	w.owing(t, c, "Left out", "2026-11-01", to, func(in *invoices.Input) { in.LateFees = &off })
	hosting := w.owing(t, c, "Hosting", "2026-11-01", to)
	twice := w.owing(t, c, "Billed twice", "2026-11-02", to)
	later := w.owing(t, c, "Later", "2026-12-20", to)
	if f := w.figures(t); f.Count != 0 || exampleSaid(f.Example) != *hosting.Invoice.Number+" Kestrel Law 120000 0" {
		t.Fatalf("before any fee: %d, %s", f.Count, exampleSaid(f.Example))
	}

	// The latest fee is the second of the two added together, which is
	// voided: its fee is then no one's, and the example the first.
	w.addFees(t, 2)
	if f := w.figures(t); f.Count != 2 || said(t, f.Totals) != `[{"Currency":"USD","Total":5000}]` ||
		exampleSaid(f.Example) != *twice.Invoice.Number+" Kestrel Law 120000 1" {
		t.Fatalf("with two fees: %d %s, %s", f.Count, said(t, f.Totals), exampleSaid(f.Example))
	}
	if _, err := w.svc.Void(t.Context(), sam, *twice.Invoice.Number, "Billed twice.", *twice.Invoice.Number); err != nil {
		t.Fatal(err)
	}

	// Billed in euros, the later invoice has a fee from last year, one
	// removed, and one standing from January, which the earlier fee is still
	// later than.
	if err := w.db.Model(&later.Invoice).Update("currency", "EUR").Error; err != nil {
		t.Fatal(err)
	}
	removed := w.clock
	for _, f := range []models.LateFee{
		{FeeNo: 1, AddedOn: "2025-12-31", AddedAt: time.Date(2025, 12, 31, 12, 0, 0, 0, time.UTC), Amount: 1000},
		{FeeNo: 2, AddedOn: today, AddedAt: w.clock, Amount: 2000, RemovedAt: &removed, RemovedBy: "Sam Ortiz"},
		{FeeNo: 3, AddedOn: "2026-01-02", AddedAt: time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC), Amount: 3000},
	} {
		f.InvoiceID, f.Base, f.Rate, f.Smallest, f.Taxes, f.Total = later.Invoice.ID, 100000, 1500, 0,
			[]models.LateFeeTax{}, f.Amount
		if err := w.db.Create(&f).Error; err != nil {
			t.Fatal(err)
		}
	}
	f := w.figures(t)
	if f.Count != 2 || said(t, f.Totals) != `[{"Currency":"USD","Total":2500},{"Currency":"EUR","Total":3000}]` {
		t.Errorf("this year: %d %s", f.Count, said(t, f.Totals))
	}
	if exampleSaid(f.Example) != *hosting.Invoice.Number+" Kestrel Law 120000 1" || f.Example.Fee.AddedOn != today ||
		f.Example.Fee.Rate != 1500 || f.Example.Fee.Smallest != 2500 || f.Example.Invoice.DueOn != "2026-11-01" {
		t.Errorf("the example is %s: %+v", exampleSaid(f.Example), f.Example.Fee)
	}
}

// Every statement the figures read through that fails fails them, with an
// error of the server's own, not the client's.
func TestEveryLateFeeFigureThatFails(t *testing.T) {
	tests := []struct {
		name  string
		fees  bool
		fault testsupport.Fault
		says  string
	}{
		{"this year's fees", true, testsupport.Fault{Op: testsupport.Query, Table: "late_fees"},
			"find this year's late fees"},
		{"the latest fee", true, testsupport.Fault{Op: testsupport.Query, Table: "late_fees", After: 1},
			"find the latest late fee"},
		{"its invoice", true, testsupport.Fault{Op: testsupport.Query, Table: "invoices"},
			"find the invoice to work the late fee out on"},
		{"the invoice due longest", false, testsupport.Fault{Op: testsupport.Query, Table: "invoices"},
			"find the invoice to work the late fee out on"},
		{"its customer", true, testsupport.Fault{Op: testsupport.Query, Table: "customers"},
			"find the customer of the invoice"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := feeing(t)
			w.owing(t, w.fields(t), "Hosting", "2026-11-01", []string{"billing@kestrel.example"})
			if tt.fees {
				w.addFees(t, 1)
			}
			testsupport.Fail(t, w.db, tt.fault)
			_, err := w.svc.LateFeeFigures(t.Context())
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("LateFeeFigures = %v, want it to %s", err, tt.says)
			}
			if _, ok := apierr.As(err); ok {
				t.Errorf("a failing database is the client's fault: %v", err)
			}
		})
	}
}
