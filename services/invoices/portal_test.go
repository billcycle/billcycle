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
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// A customer opens an invoice sent to them as its link would, with the day it
// was sent where the business is, and recording nothing; anything not theirs
// to open is not found, whatever it is.
func TestPortalInvoice(t *testing.T) {
	w := newWorld(t)
	// Sent at ten at night where the business is, which is the next day in
	// UTC.
	w.clock = time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC)
	d, number := w.sentToKestrel(t)
	c := d.Customer

	before := w.snapshot(t)
	got, err := w.svc.PortalInvoice(t.Context(), c, number)
	if err != nil {
		t.Fatal(err)
	}
	if *got.Invoice.Number != number || got.Invoice.SentAs == nil || len(got.Lines) != 3 || len(got.Taxes) != 2 ||
		got.SentOn != today {
		t.Errorf("opened %v with %d lines and %d taxes, sent on %q", got.Invoice.Number, len(got.Lines), len(got.Taxes),
			got.SentOn)
	}
	if after := w.snapshot(t); after != before {
		t.Errorf("opening it in the portal changed what was there:\nbefore %s\nafter  %s", before, after)
	}

	// One kept without a time of sending, as an invoice brought in from
	// elsewhere may be, was sent on the day it is dated.
	w.kept(t, &c, 7, "2026-11-02", "2026-12-02", 45000, func(inv *models.Invoice) { inv.SentAt = nil })
	if old, err := w.svc.PortalInvoice(t.Context(), c, "INV-2026-0007"); err != nil || old.SentOn != "2026-11-02" ||
		len(old.Lines) != 0 {
		t.Errorf("one kept without a time of sending: %+v, %v", old, err)
	}

	// Another customer's, a number nobody has and a void one are not found
	// alike.
	other := w.customer(t, "Harbor & Pine Dental", "Burlington", "VT")
	if _, err := w.svc.PortalInvoice(t.Context(), *other, number); !coded(err, apierr.CodeNotFound) {
		t.Errorf("another customer's = %v", err)
	}
	if _, err := w.svc.PortalInvoice(t.Context(), c, "INV-2026-9999"); !coded(err, apierr.CodeNotFound) {
		t.Errorf("a number nobody has = %v", err)
	}
	if _, err := w.svc.Void(t.Context(), sam, number, "Billed twice.", number); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.PortalInvoice(t.Context(), c, number); !coded(err, apierr.CodeNotFound) {
		t.Errorf("a void one = %v", err)
	}
}

// The portal's invoice lists the payments towards it whose money came in,
// the first recorded first, each with how much of it went there: one still
// clearing is left out, as it pays nothing the customer can count on yet.
func TestPortalInvoicesPayments(t *testing.T) {
	w := newWorld(t)
	harbor := w.customer(t, "Harbor & Pine Dental", "Portland", "ME")
	w.kept(t, harbor, 1, "2026-10-01", "2026-10-31", 100000)
	w.kept(t, harbor, 2, "2026-11-20", "2026-12-20", 50000)
	w.pay(t, harbor, "2026-11-15", share("INV-2026-0001", 40000), share("INV-2026-0002", 10000))
	second := w.pay(t, harbor, "2026-11-20", share("INV-2026-0001", 25000))
	clearing := w.pay(t, harbor, "2026-11-25", share("INV-2026-0001", 5000))
	if err := w.db.Model(&clearing.Payment).Update("status", models.PaymentPending).Error; err != nil {
		t.Fatal(err)
	}

	got, err := w.svc.PortalInvoice(t.Context(), *harbor, "INV-2026-0001")
	if err != nil {
		t.Fatal(err)
	}
	type paid struct {
		number string
		amount int64
	}
	var list []paid
	for _, p := range got.Payments {
		list = append(list, paid{p.Payment.Number, p.Amount})
	}
	want := []paid{{"PAY-2026-0001", 40000}, {second.Payment.Number, 25000}}
	if !slices.Equal(list, want) {
		t.Errorf("payments %+v, want %+v", list, want)
	}
	if unpaid, err := w.svc.PortalInvoice(t.Context(), *harbor, "INV-2026-0002"); err != nil || len(unpaid.Payments) != 1 ||
		unpaid.Payments[0].Amount != 10000 {
		t.Errorf("the other invoice's payments: %+v, %v", unpaid, err)
	}
}

// A customer's invoice is drawn as staff's is, recording nothing, and only
// what they may open is drawn.
func TestPortalPDF(t *testing.T) {
	w := newWorld(t)
	d, number := w.sentToKestrel(t)
	c := d.Customer
	drawn := w.drawing()

	before := w.snapshot(t)
	f, err := w.svc.PortalPDF(t.Context(), c, number)
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != number+".pdf" || !bytes.HasPrefix(f.Data, []byte("%PDF-")) || *drawn.asked[0].Invoice.Number != number ||
		drawn.asked[0].Standing != models.InvoiceDue {
		t.Errorf("the PDF is %q, of %v", f.Name, drawn.asked[0].Invoice.Number)
	}
	if after := w.snapshot(t); after != before {
		t.Errorf("drawing it for the portal changed what was there:\nbefore %s\nafter  %s", before, after)
	}

	other := w.customer(t, "Harbor & Pine Dental", "Burlington", "VT")
	if _, err := w.svc.PortalPDF(t.Context(), *other, number); !coded(err, apierr.CodeNotFound) {
		t.Errorf("another customer's = %v", err)
	}
	if _, err := w.svc.Void(t.Context(), sam, number, "Billed twice.", number); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.PortalPDF(t.Context(), c, number); !coded(err, apierr.CodeNotFound) {
		t.Errorf("a void one = %v", err)
	}
	if len(drawn.asked) != 1 {
		t.Errorf("drew %d PDFs, want 1", len(drawn.asked))
	}
}

// Each statement the portal's invoice reads, failed, is an error that says
// what was being read.
func TestThePortalsInvoiceWhenTheDatabaseFails(t *testing.T) {
	q := func(table string) testsupport.Fault { return testsupport.Fault{Op: testsupport.Query, Table: table} }
	for _, c := range []struct {
		name  string
		fault testsupport.Fault
		pdf   bool
		says  string
	}{
		{"the invoice", q("invoices"), false, "find the invoice"},
		{"its lines", q("invoice_lines"), false, "read the invoice's lines"},
		{"its taxes", q("invoice_taxes"), false, "read the invoice's taxes"},
		{"its payments", q("payment_allocations"), false, "read the invoice's payments"},
		{"the PDF's invoice", q("invoices"), true, "find the invoice"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			d, number := w.sentToKestrel(t)
			testsupport.Fail(t, w.db, c.fault)
			var err error
			if c.pdf {
				_, err = w.svc.PortalPDF(t.Context(), d.Customer, number)
			} else {
				_, err = w.svc.PortalInvoice(t.Context(), d.Customer, number)
			}
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), c.says) {
				t.Errorf("= %v, want the failure, saying %q", err, c.says)
			}
		})
	}
}
