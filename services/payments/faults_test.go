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

package payments_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/testsupport"
)

// Each statement the service sends, failed in turn, is an error that says
// what was being done, never the client's fault, and leaves everything as it
// was: a payment is recorded whole or not at all.
func TestEveryStatementThatFailsChangesNothing(t *testing.T) {
	record := func(w *world) error {
		c := w.customer(t, "Fault Finders", "USD")
		inv := w.invoice(t, c, "INV-2026-0900", 10000, "2026-12-15")
		_, err := w.svc.Record(t.Context(), sam, check(c, inv, 10000))
		return err
	}
	list := func(w *world) error {
		_, _, err := w.svc.List(t.Context(), payments.ListOptions{Query: "copper", Limit: 50})
		return err
	}
	figures := func(w *world) error {
		_, err := w.svc.Figures(t.Context(), "")
		return err
	}
	theirs := func(w *world) error {
		_, err := w.svc.Figures(t.Context(), "copperline-logistics")
		return err
	}
	received := func(w *world) error {
		_, err := w.svc.Received(t.Context(), "2026-01-01", "2026-12-31")
		return err
	}
	get := func(w *world) error {
		_, err := w.svc.Get(t.Context(), "PAY-2026-0001")
		return err
	}
	open := func(w *world) error {
		_, err := w.svc.Open(t.Context(), "copperline-logistics")
		return err
	}
	search := func(w *world) error {
		_, err := w.svc.Search(t.Context(), "PAY-2026", 3)
		return err
	}
	byNumbers := func(w *world) error {
		_, err := w.svc.ByNumbers(t.Context(), []string{"PAY-2026-0001"})
		return err
	}
	payers := func(w *world) error {
		_, err := w.svc.Payers(t.Context())
		return err
	}
	receipt := func(w *world) error {
		_, err := w.svc.Receipt(t.Context(), "PAY-2026-0001")
		return err
	}
	// An invoice with no title is what its first line was for, which the
	// receipt looks for.
	untitled := func(w *world) error {
		if err := w.db.Model(&models.Invoice{}).Where("number = ?", "INV-2026-0358").Update("title", "").Error; err != nil {
			t.Fatal(err)
		}
		return receipt(w)
	}
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    func(*world) error
		says  string
	}{
		{"record: finding the customer", q("customers", 0), record, "find the customer"},
		{"record: finding the invoices", q("invoices", 0), record, "find the invoices it pays"},
		{"record: the number", q("counters", 0), record, "read the payment count"},
		{"record: the payment", testsupport.Fault{Op: testsupport.Create, Table: "payments"}, record, "record the payment"},
		{"record: what it paid", testsupport.Fault{Op: testsupport.Create, Table: "payment_allocations"}, record,
			"record what the payment paid"},
		{"record: the invoice", testsupport.Fault{Op: testsupport.Update, Table: "invoices"}, record, "mark INV-2026-0900 paid"},
		{"record: the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, record, "record payments.recorded"},
		{"record: reading back the payment", q("payments", 0), record, "read back the payment"},
		{"record: reading back the customer", q("customers", 1), record, "find the payment's customer"},
		{"record: reading back what it paid", q("payment_allocations", 0), record, "read what the payment paid"},
		{"record: reading back the invoices", q("invoices", 1), record, "find the invoices the payment paid"},
		{"record: reading back the trail", q("activity", 0), record, "read what happened to the payment"},

		{"list: counting", q("payments", 0), list, "count the payments"},
		{"list: the page", q("payments", 1), list, "list the payments"},
		{"list: the customers", q("customers", 0), list, "find the payments' customers"},
		{"figures: this year", q("payments", 0), figures, "find this year's payments"},
		{"figures: the customer's currency", q("customers", 0), theirs, "find the customer's currency"},
		{"figures: the last 30 days", q("payments", 1), figures, "find the last 30 days' payments"},
		{"received", testsupport.Fault{Op: testsupport.Row, Table: "payments"}, received, "find the money received"},
		{"get: the payment", q("payments", 0), get, "find the payment"},
		{"open: the customer", q("customers", 0), open, "find the customer"},
		{"open: the invoices", q("invoices", 0), open, "find the customer's open invoices"},
		{"open: the next number", q("counters", 0), open, "read the counts"},
		{"payers", q("customers", 0), payers, "list the customers on the lists"},
		{"search: counting", q("payments", 0), search, "count the payments found"},
		{"search: the payments", q("payments", 1), search, "find the payments"},
		{"search: the customers", q("customers", 0), search, "find the payments' customers"},
		{"search: what they paid", testsupport.Fault{Op: testsupport.Row, Table: "payment_allocations"}, search,
			"find what the payments paid"},
		{"opened: the payments", q("payments", 0), byNumbers, "find the payments opened"},
		{"opened: the customers", q("customers", 0), byNumbers, "find the payments' customers"},
		{"receipt: the payment", q("payments", 0), receipt, "find the payment"},
		{"receipt: the customer", q("customers", 0), receipt, "find the payment's customer"},
		{"receipt: what it paid", q("payment_allocations", 0), receipt, "read what the payment paid"},
		{"receipt: the invoices", q("invoices", 0), receipt, "find the invoices the payment paid"},
		{"receipt: what they had been paid", testsupport.Fault{Op: testsupport.Row, Table: "payment_allocations"}, receipt,
			"find what the invoices had been paid"},
		{"receipt: what they were for", q("invoice_lines", 0), untitled, "find what the invoices were for"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Copperline Logistics", "USD")
			inv := w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")
			w.record(t, check(c, inv, 1000))
			before := w.snapshot(t)

			// The fault holds for the subtest alone, so that what is there
			// afterwards can be read.
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(w)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			after := w.snapshot(t)
			// What the test itself added beside the payment (the customer
			// and invoice record makes) is not the service's doing.
			after.invoices, before.invoices = "", ""
			if after.payments != before.payments || after.shares != before.shares || after.counts != before.counts ||
				after.activity != before.activity {
				t.Error("a failed statement left something changed")
			}
			var paid int64
			if err := w.db.Model(&models.Invoice{}).Where("amount_paid > 0").Count(&paid).Error; err != nil || paid != 1 {
				t.Errorf("%d invoices paid, %v, want the first alone", paid, err)
			}
		})
	}
}
