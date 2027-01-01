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
	"maps"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// feed adds to inv the late fees numbered nos, of $25.00 each, as the
// morning would have; those in removed were taken off since, and inv's
// Total and AmountFees count the rest.
func (w *world) feed(t *testing.T, inv models.Invoice, nos []int, removed ...int) {
	t.Helper()
	var standing int64
	for _, no := range nos {
		f := models.LateFee{
			InvoiceID: inv.ID, FeeNo: no, AddedOn: "2026-11-28", AddedAt: now, Base: inv.Total, Rate: 1500,
			Smallest: 2500, Amount: 2500, Taxes: []models.LateFeeTax{}, Total: 2500,
		}
		for _, r := range removed {
			if r == no {
				f.RemovedAt, f.RemovedBy = &now, "Sam Ortiz"
			}
		}
		if f.RemovedAt == nil {
			standing += f.Total
		}
		if err := w.db.Create(&f).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := w.db.Model(&inv).Updates(map[string]any{
		"total": inv.Total + standing, "amount_fees": standing,
	}).Error; err != nil {
		t.Fatal(err)
	}
}

// Record a payment says how many late fees stand on each open invoice that
// has any, one removed not among them, as the payment pays them with it.
func TestTheLateFeesOfOpenInvoices(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Copperline Logistics", "USD")
	once := w.invoice(t, c, "INV-2026-0358", 145000, "2026-11-14")
	twice := w.invoice(t, c, "INV-2026-0402", 145000, "2026-11-20")
	w.invoice(t, c, "INV-2026-0410", 145000, "2026-12-14")
	w.feed(t, once, []int{1})
	w.feed(t, twice, []int{1, 2, 3}, 2)

	o, err := w.svc.Open(t.Context(), "copperline-logistics")
	if err != nil {
		t.Fatal(err)
	}
	if want := map[uint64]int{once.ID: 1, twice.ID: 2}; !maps.Equal(o.Fees, want) {
		t.Errorf("fees = %v, want %v", o.Fees, want)
	}
	if o.Invoices[0].AmountFees != 2500 || o.Invoices[1].AmountFees != 5000 || o.Invoices[2].AmountFees != 0 {
		t.Errorf("the invoices' fees come to %d, %d and %d", o.Invoices[0].AmountFees, o.Invoices[1].AmountFees,
			o.Invoices[2].AmountFees)
	}

	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Row, Table: "late_fees"})
	_, err = w.svc.Open(t.Context(), "copperline-logistics")
	if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "count the open invoices' late fees") {
		t.Errorf("Open = %v, want the failure", err)
	}
}
