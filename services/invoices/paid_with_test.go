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

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// What paid each invoice, as a list says it, is the latest payment whose
// money came in and still pays it; an invoice nothing pays, or only a
// payment that went back or is still clearing, is not among them, and
// asking about none is asking about nothing.
func TestPaidWith(t *testing.T) {
	w := newWorld(t)
	harbor := w.customer(t, "Harbor & Pine Dental", "Portland", "ME")
	paid := w.kept(t, harbor, 1, "2026-10-01", "2026-10-31", 50000)
	back := w.kept(t, harbor, 2, "2026-11-01", "2026-12-01", 40000)
	clearing := w.kept(t, harbor, 3, "2026-11-01", "2026-12-01", 30000)
	unpaid := w.kept(t, harbor, 4, "2026-11-01", "2026-12-01", 20000)
	w.pay(t, harbor, "2026-11-01", share("INV-2026-0001", 20000))
	rest := w.pay(t, harbor, "2026-11-20", share("INV-2026-0001", 30000))
	gone := w.pay(t, harbor, "2026-11-10", share("INV-2026-0002", 40000))
	w.refund(t, gone.Payment.Number, 40000)
	pending := w.pay(t, harbor, "2026-12-02", share("INV-2026-0003", 30000))
	if err := w.db.Model(&pending.Payment).Update("status", models.PaymentPending).Error; err != nil {
		t.Fatal(err)
	}

	got, err := w.svc.PaidWith(t.Context(), []uint64{paid.ID, back.ID, clearing.ID, unpaid.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[paid.ID].Payment.Number != rest.Payment.Number || got[paid.ID].Amount != 30000 ||
		got[paid.ID].Payment.Method != models.MethodCheck {
		t.Fatalf("paid with %+v", got)
	}
	if none, err := w.svc.PaidWith(t.Context(), nil); err != nil || none == nil || len(none) != 0 {
		t.Errorf("none = %v, %v", none, err)
	}

	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "payment_allocations"})
	if _, err := w.svc.PaidWith(t.Context(), []uint64{paid.ID}); !errors.Is(err, testsupport.ErrInjected) ||
		!strings.Contains(err.Error(), "read the invoices' payments") {
		t.Errorf("= %v, want the failure", err)
	}
}
