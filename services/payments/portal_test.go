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
	"net/http"
	"slices"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
)

// named is the customer at the address name slug.
func (w *world) named(t *testing.T, slug string) models.Customer {
	t.Helper()
	var c models.Customer
	if err := w.db.Where("slug = ?", slug).Take(&c).Error; err != nil {
		t.Fatal(err)
	}
	return c
}

// unpaid adds a payment from c, numbered number, in status, that paid
// nothing: a try that failed, or one still clearing.
func (w *world) unpaid(t *testing.T, c models.Customer, number, status string) {
	t.Helper()
	p := models.Payment{
		Number: number, CustomerID: c.ID, Status: status, Method: "card", Amount: 99900,
		Currency: c.Currency, ReceivedOn: "2026-12-07", Unapplied: 99900, CreatedAt: now, UpdatedAt: now,
	}
	if err := w.db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
}

// listed is each payment's number and the invoices it paid, in order.
func listed(p *payments.Paying) [][]string {
	out := make([][]string, 0, len(p.Payments))
	for _, x := range p.Payments {
		out = append(out, append([]string{x.Payment.Number}, x.Invoices...))
	}
	return out
}

// A customer's payments in the portal are theirs alone, the latest received
// first, each with the invoices it paid in the order it was shared between
// them; a try that failed and one still clearing are left out. This year's
// figure is what they paid in all, a processing fee included, in how many
// payments, how many of them autopay made, and what their card fees came to,
// PayPal's fee not being a card's: last year's check is listed, but not
// counted.
func TestPortal(t *testing.T) {
	w := ledger(t)
	copper := w.named(t, "copperline-logistics")
	w.invoice(t, copper, "INV-2026-0500", 10000, "2026-12-31")
	w.invoice(t, copper, "INV-2026-0501", 20000, "2026-12-31")
	w.record(t, payments.Input{
		Customer: copper.Slug, Amount: 30000, ReceivedOn: "2026-12-07", Method: models.MethodCheck, Reference: "10490",
		Invoices: []payments.Apply{{Number: "INV-2026-0501", Amount: 20000}, {Number: "INV-2026-0500", Amount: 10000}},
	})
	// The check of Dec 6 is made a card payment, with a card fee, and the one
	// of Dec 7 is made autopay's; a PayPal payment of Dec 8 has PayPal's fee.
	if err := w.db.Model(&models.Payment{}).Where("number = ?", "PAY-2026-0005").
		Updates(map[string]any{"fee": 4425, "method": models.MethodCard}).Error; err != nil {
		t.Fatal(err)
	}
	pal := models.Payment{
		Number: "PAY-2026-0007", CustomerID: copper.ID, Status: models.PaymentSucceeded, Method: models.MethodPayPal,
		Amount: 10000, Fee: 350, Currency: copper.Currency, ReceivedOn: "2026-12-08", Unapplied: 10000,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := w.db.Create(&pal).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&models.Payment{}).Where("number = ?", "PAY-2026-0006").Update("autopay", true).
		Error; err != nil {
		t.Fatal(err)
	}
	w.unpaid(t, copper, "PAY-2026-0098", models.PaymentFailed)
	w.unpaid(t, copper, "PAY-2026-0099", models.PaymentPending)
	lark := w.customer(t, "Lark Studio", "")

	tests := []struct {
		name     string
		customer models.Customer
		want     [][]string
		paid     []payments.Sum
		count    int64
		autopay  int64
		fees     []payments.Sum
	}{
		{"Copperline", copper, [][]string{
			{"PAY-2026-0007"}, {"PAY-2026-0006", "INV-2026-0501", "INV-2026-0500"}, {"PAY-2026-0005", "INV-2026-0400"},
			{"PAY-2026-0003", "INV-2026-0200"}, {"PAY-2026-0001", "INV-2025-0090"},
		}, []payments.Sum{{Currency: "USD", Amount: 10000 + 350 + 30000 + 147500 + 4425 + 145000}}, 4, 1,
			[]payments.Sum{{Currency: "USD", Amount: 4425}}},
		{"Kestrel Law", w.named(t, "kestrel-law"), [][]string{{"PAY-2026-0002", "INV-2026-0100"}},
			[]payments.Sum{{Currency: "USD", Amount: 25000}}, 1, 0, []payments.Sum{{Currency: "USD"}}},
		{"in euros", w.named(t, "harbor-euro"), [][]string{{"PAY-2026-0004", "INV-2026-0300"}},
			[]payments.Sum{{Currency: "EUR", Amount: 33300}}, 1, 0, []payments.Sum{{Currency: "EUR"}}},
		{"nothing paid, in the business's currency", lark, [][]string{}, []payments.Sum{{Currency: "USD"}}, 0, 0,
			[]payments.Sum{{Currency: "USD"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := w.svc.Portal(t.Context(), tt.customer)
			if err != nil {
				t.Fatal(err)
			}
			if l := listed(got); !slices.EqualFunc(l, tt.want, slices.Equal) {
				t.Errorf("payments = %v, want %v", l, tt.want)
			}
			if !slices.Equal(got.PaidThisYear, tt.paid) || got.ThisYear != tt.count {
				t.Errorf("this year: %+v in %d, want %+v in %d", got.PaidThisYear, got.ThisYear, tt.paid, tt.count)
			}
			if got.AutopayThisYear != tt.autopay || !slices.Equal(got.FeesThisYear, tt.fees) {
				t.Errorf("by autopay %d, fees %+v, want %d, %+v", got.AutopayThisYear, got.FeesThisYear, tt.autopay,
					tt.fees)
			}
		})
	}
}

// The portal draws a receipt of the customer's own, as staff would, and
// nobody else's: another customer's, a try that failed, one still clearing
// and a number nobody has are not found alike.
func TestPortalReceipt(t *testing.T) {
	w := ledger(t)
	copper := w.named(t, "copperline-logistics")
	w.unpaid(t, copper, "PAY-2026-0098", models.PaymentFailed)
	w.unpaid(t, copper, "PAY-2026-0099", models.PaymentPending)

	f, err := w.svc.PortalReceipt(t.Context(), copper, " PAY-2026-0005 ")
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "RCT-2026-0005.pdf" || len(w.paper.drawn) != 1 || w.paper.drawn[0].Customer.Name != copper.Name ||
		len(w.paper.drawn[0].Lines) != 1 || w.paper.drawn[0].Lines[0].Number != "INV-2026-0400" {
		t.Fatalf("the receipt is %q, drawn %+v", f.Name, w.paper.drawn)
	}

	for _, number := range []string{"PAY-2026-0002", "PAY-2026-0098", "PAY-2026-0099", "PAY-1999-0001"} {
		t.Run(number, func(t *testing.T) {
			_, err := w.svc.PortalReceipt(t.Context(), copper, number)
			if e, ok := apierr.As(err); !ok || e.Status != http.StatusNotFound || e.Message != "There is no payment "+number+"." {
				t.Errorf("got %v, want not found", err)
			}
		})
	}
	if len(w.paper.drawn) != 1 {
		t.Errorf("%d receipts drawn, want only the customer's own", len(w.paper.drawn))
	}
}
