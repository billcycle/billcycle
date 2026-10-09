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
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/testsupport"
)

// A paid invoice's PDF names what paid it when one payment paid it all, as
// its receipt names it; paid by more than one, or with account credit, it
// names nothing, and says when alone. A payment whose money never came in,
// or that all went back from the invoice, paid none of it. Each case pays
// Kestrel's invoice of total its own way, and says the number of the payment
// the PDF names, or "" for none.
func TestAPaidInvoicesPDFNamesWhatPaidIt(t *testing.T) {
	for _, c := range []struct {
		name string
		pay  func(t *testing.T, w *world, kestrel *models.Customer, number string, total int64) string
	}{
		{"one check paid it all", func(t *testing.T, w *world, kestrel *models.Customer, number string, total int64) string {
			return w.pay(t, kestrel, "2026-12-08", share(number, total)).Payment.Number
		}},
		{"two checks paid it", func(t *testing.T, w *world, kestrel *models.Customer, number string, total int64) string {
			w.pay(t, kestrel, "2026-12-07", share(number, total-1000))
			w.pay(t, kestrel, "2026-12-08", share(number, 1000))
			return ""
		}},
		{"account credit paid it", func(t *testing.T, w *world, kestrel *models.Customer, number string, total int64) string {
			svc := payments.New(w.db, w.rules, w.counters, payments.Receipts{},
				payments.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
			if _, err := svc.Record(t.Context(), sam, payments.Input{
				Customer: kestrel.Slug, Amount: total, ReceivedOn: "2026-12-07", Method: models.MethodCheck, Reference: "3134",
				LeftOver: payments.LeftCredit,
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.ApplyCredit(t.Context(), sam, number, total); err != nil {
				t.Fatal(err)
			}
			return ""
		}},
		{"the first check went back", func(t *testing.T, w *world, kestrel *models.Customer, number string, total int64) string {
			first := w.pay(t, kestrel, "2026-12-07", share(number, total))
			w.refund(t, first.Payment.Number, total)
			return w.pay(t, kestrel, "2026-12-08", share(number, total)).Payment.Number
		}},
		{"the bank returned the first", func(t *testing.T, w *world, kestrel *models.Customer, number string, total int64) string {
			w.byBank(t, kestrel, number, "PAY-2026-0901", "2026-12-07", models.PaymentFailed, total)
			return w.pay(t, kestrel, "2026-12-08", share(number, total)).Payment.Number
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			d, number := w.sentToKestrel(t)
			want := c.pay(t, w, w.customerOf(t, d), number, d.Invoice.Total)
			drawn := w.drawing()
			if _, err := w.svc.PDF(t.Context(), number); err != nil {
				t.Fatal(err)
			}
			got := drawn.asked[0]
			if got.Standing != models.InvoicePaid || got.PaidOn != "2026-12-08" {
				t.Fatalf("drew it %q, paid on %q", got.Standing, got.PaidOn)
			}
			named := ""
			if got.PaidBy != nil {
				named = got.PaidBy.Number
			}
			if named != want {
				t.Errorf("the PDF names payment %q, want %q", named, want)
			}
		})
	}

	// Part paid, it names nothing: it says how to pay what is left.
	t.Run("part paid", func(t *testing.T) {
		w := newWorld(t)
		d, number := w.sentToKestrel(t)
		w.pay(t, w.customerOf(t, d), "2026-12-08", share(number, 1000))
		drawn := w.drawing()
		if _, err := w.svc.PDF(t.Context(), number); err != nil || drawn.asked[0].PaidBy != nil {
			t.Errorf("PDF = %v, naming %+v", err, drawn.asked[0].PaidBy)
		}
	})

	// What the database cannot read of the payments is the server's
	// failure, and nothing is drawn.
	t.Run("the payments cannot be read", func(t *testing.T) {
		w := newWorld(t)
		d, number := w.sentToKestrel(t)
		w.pay(t, w.customerOf(t, d), "2026-12-08", share(number, d.Invoice.Total))
		drawn := w.drawing()
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "payment_allocations"})
		if _, err := w.svc.PDF(t.Context(), number); !errors.Is(err, testsupport.ErrInjected) || len(drawn.asked) != 0 {
			t.Errorf("PDF = %v, drew %d", err, len(drawn.asked))
		}
	})
}
