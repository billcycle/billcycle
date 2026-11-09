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
	"reflect"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/payments"
)

// A receipt is the payment drawn from what it paid: each invoice, what it
// was for, its total, what the payment paid of it, and what was left on it
// once the payment had, which a payment recorded after it does not change;
// from the business and the customer as they are, on the paper, with the
// stamps and under the file name Settings gives documents.
func TestReceipt(t *testing.T) {
	w := newWorld(t)
	w.rules.v.General.Address, w.rules.v.General.BillingEmail = "12 Church Street\nBurlington, VT 05401", "billing@fjord.example"
	w.rules.v.Invoicing.PaperSize, w.rules.v.Invoicing.Stamps, w.rules.v.Invoicing.PDFName = "a4", true, "{number} {customer}.pdf"
	c := w.customer(t, "Copperline Logistics", "USD")
	fleet := w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")
	routes := w.invoice(t, c, "INV-2026-0402", 290000, "2026-12-20")
	// An invoice with no title is what its first line was for.
	if err := w.db.Model(&routes).Update("title", "").Error; err != nil {
		t.Fatal(err)
	}
	for i, d := range []string{"Route planning, November", "Depot visits"} {
		l := models.InvoiceLine{InvoiceID: routes.ID, LineNo: i + 1, Kind: models.LineItem, Description: d, Quantity: 1000}
		if err := w.db.Create(&l).Error; err != nil {
			t.Fatal(err)
		}
	}
	w.record(t, check(c, fleet, 1000))
	second := w.record(t, payments.Input{
		Customer: c.Slug, Amount: 291500, ReceivedOn: "2026-12-06", Method: models.MethodCheck, Reference: "10482",
		Invoices: []payments.Apply{{Number: "INV-2026-0358", Amount: 146500}, {Number: "INV-2026-0402", Amount: 145000}},
	})
	w.record(t, check(c, w.reread(t, routes), 5000))

	f, err := w.svc.Receipt(t.Context(), " "+second.Payment.Number+" ")
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "RCT-2026-0002.pdf" || len(w.paper.drawn) != 1 {
		t.Fatalf("the receipt is %q, drawn %d times", f.Name, len(w.paper.drawn))
	}
	r := w.paper.drawn[0]
	want := []documents.ReceiptLine{
		{Number: "INV-2026-0358", Title: "Work for INV-2026-0358", Total: 147500, Paid: 146500, Left: 0},
		{Number: "INV-2026-0402", Title: "Route planning, November", Total: 290000, Paid: 145000, Left: 145000},
	}
	if len(r.Lines) != len(want) || r.Lines[0] != want[0] || r.Lines[1] != want[1] {
		t.Errorf("the receipt's lines are %+v, want %+v", r.Lines, want)
	}
	if r.Payment.Number != "PAY-2026-0002" || r.Payment.Amount != 291500 || r.Language != "en" ||
		r.Business.Name != "Fjord Works" || r.Business.Email != "billing@fjord.example" ||
		r.Customer.Name != "Copperline Logistics" || r.Customer.Email != "copperline-logistics@example.com" {
		t.Errorf("the receipt is %+v", r)
	}
	drawnWith := documents.Options{Paper: "a4", Stamps: true, Name: "{number} {customer}.pdf"}
	if o := w.paper.opts[0]; !reflect.DeepEqual(o, drawnWith) {
		t.Errorf("the receipt is drawn %+v", o)
	}

	// The first payment's receipt says what was left on the invoice then,
	// though the invoice has been paid since.
	if _, err := w.svc.Receipt(t.Context(), "PAY-2026-0001"); err != nil {
		t.Fatal(err)
	}
	first := documents.ReceiptLine{Number: "INV-2026-0358", Title: "Work for INV-2026-0358", Total: 147500, Paid: 1000, Left: 146500}
	if l := w.paper.drawn[1].Lines; len(l) != 1 || l[0] != first {
		t.Errorf("the first receipt's lines are %+v, want %+v", l, first)
	}

	_, err = w.svc.Receipt(t.Context(), "PAY-2026-0009")
	if e, ok := apierr.As(err); !ok || e.Status != http.StatusNotFound {
		t.Errorf("the receipt of no payment is %v, want not found", err)
	}
}

// The receipt opened from the link to one invoice names that one alone of
// those the payment paid, with what it paid of the others in one sum,
// whichever the invoice is; what of the payment became account credit is
// part of neither. The same payment's own receipt, and the one in the
// portal, name each.
func TestTheReceiptFromAnInvoicesLink(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Copperline Logistics", "USD")
	fleet := w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")
	routes := w.invoice(t, c, "INV-2026-0402", 290000, "2026-12-20")
	depot := w.invoice(t, c, "INV-2026-0410", 4000, "2026-12-20")
	paid := w.record(t, payments.Input{
		Customer: c.Slug, Amount: 300000, ReceivedOn: "2026-12-06", Method: models.MethodCheck, Reference: "10482",
		Invoices: []payments.Apply{{Number: "INV-2026-0358", Amount: 147500}, {Number: "INV-2026-0402", Amount: 145000},
			{Number: "INV-2026-0410", Amount: 4000}},
		LeftOver: payments.LeftCredit,
	}).Payment

	drawn := func(f *documents.File, err error) documents.Receipt {
		t.Helper()
		if err != nil || f == nil {
			t.Fatal(err)
		}
		return w.paper.drawn[len(w.paper.drawn)-1]
	}
	for _, tt := range []struct {
		inv    models.Invoice
		line   documents.ReceiptLine
		others int64
	}{
		{fleet, documents.ReceiptLine{Number: "INV-2026-0358", Title: "Work for INV-2026-0358", Total: 147500, Paid: 147500}, 149000},
		{routes, documents.ReceiptLine{Number: "INV-2026-0402", Title: "Work for INV-2026-0402", Total: 290000, Paid: 145000,
			Left: 145000}, 151500},
		{depot, documents.ReceiptLine{Number: "INV-2026-0410", Title: "Work for INV-2026-0410", Total: 4000, Paid: 4000}, 292500},
	} {
		t.Run(tt.line.Number, func(t *testing.T) {
			r := drawn(w.svc.InvoiceReceipt(t.Context(), c, tt.inv.ID, paid.Number))
			if len(r.Lines) != 1 || r.Lines[0] != tt.line || r.Others != tt.others || r.Payment.Amount != 300000 {
				t.Errorf("the receipt names %+v, with %d for others, of %d", r.Lines, r.Others, r.Payment.Amount)
			}
		})
	}
	for name, r := range map[string]documents.Receipt{
		"its own":      drawn(w.svc.Receipt(t.Context(), paid.Number)),
		"the portal's": drawn(w.svc.PortalReceipt(t.Context(), c, paid.Number)),
	} {
		if len(r.Lines) != 3 || r.Others != 0 {
			t.Errorf("%s receipt names %+v, with %d for others", name, r.Lines, r.Others)
		}
	}
}
