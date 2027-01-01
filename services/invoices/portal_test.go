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
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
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

// The portal's invoice says where the receipt of each payment autopay made
// towards it was emailed, each address once, from the receipts sent: not
// the emails that told of a bank payment, filed with its receipt, and not
// any of another payment's, whose page says nothing of its receipt. One
// that failed to read is an error that says so.
func TestThePortalSaysWhereAutopaysReceiptWent(t *testing.T) {
	w := newWorld(t)
	harbor := w.customer(t, "Harbor & Pine Dental", "Portland", "ME")
	w.kept(t, harbor, 1, "2026-10-01", "2026-10-31", 100000)
	byHand := w.pay(t, harbor, "2026-11-15", share("INV-2026-0001", 40000))
	auto := w.pay(t, harbor, "2026-11-20", share("INV-2026-0001", 60000))
	if err := w.db.Model(&auto.Payment).Update("autopay", true).Error; err != nil {
		t.Fatal(err)
	}
	for _, e := range []struct {
		payment  uint64
		template string
		to       string
	}{
		{auto.Payment.ID, mail.TemplateReceipt, "office@harborpine.example"},
		{auto.Payment.ID, mail.TemplateBankStarted, "dana@harborpine.example"},
		{auto.Payment.ID, mail.TemplateReceipt, "billing@harborpine.example"},
		{auto.Payment.ID, mail.TemplateReceipt, "office@harborpine.example"},
		{byHand.Payment.ID, mail.TemplateReceipt, "office@harborpine.example"},
	} {
		if err := w.db.Create(&models.Email{
			Template: e.template, Language: "en", ToAddress: e.to, Status: "sent", DocumentKind: models.LinkReceipt,
			DocumentID: &e.payment, CreatedAt: now, UpdatedAt: now,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}

	got, err := w.svc.PortalInvoice(t.Context(), *harbor, "INV-2026-0001")
	if err != nil {
		t.Fatal(err)
	}
	want := map[uint64][]string{auto.Payment.ID: {"office@harborpine.example", "billing@harborpine.example"}}
	if !reflect.DeepEqual(got.ReceiptTo, want) {
		t.Errorf("the receipts went to %v, want %v", got.ReceiptTo, want)
	}

	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "emails"})
	if _, err := w.svc.PortalInvoice(t.Context(), *harbor, "INV-2026-0001"); !errors.Is(err, testsupport.ErrInjected) ||
		!strings.Contains(err.Error(), "read where autopay's receipts went") {
		t.Errorf("= %v, want the failure, saying so", err)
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
		{"its payments", q("payment_allocations"), false, "read the invoices' payments"},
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

// The portal lists a customer's paid invoices, the latest paid first and, of
// those paid on one day, the latest sent first; each with the payments that
// paid it, the first first. A payment still clearing, and one whose share all
// went back, paid it nothing, though another paid it since. An invoice paid
// in part, one a refund made due again, a void one and another customer's
// are not listed.
func TestPortalPaid(t *testing.T) {
	w := newWorld(t)
	harbor := w.customer(t, "Harbor & Pine Dental", "Portland", "ME")
	kestrel := w.customer(t, "Kestrel Labs", "Burlington", "VT")
	w.kept(t, harbor, 1, "2026-09-01", "2026-10-01", 100000)
	w.kept(t, harbor, 2, "2026-10-01", "2026-10-31", 50000)
	w.kept(t, harbor, 3, "2026-11-01", "2026-12-01", 30000)
	w.kept(t, harbor, 4, "2026-11-01", "2026-12-01", 20000)
	w.kept(t, harbor, 5, "2025-12-01", "2025-12-31", 10000)
	w.kept(t, harbor, 6, "2026-11-01", "2026-12-01", 5000, voidedAt(now))
	w.kept(t, kestrel, 7, "2026-11-01", "2026-12-01", 70000)
	w.kept(t, harbor, 8, "2026-10-01", "2026-10-31", 40000)
	w.kept(t, harbor, 9, "2026-11-01", "2026-12-01", 60000)
	w.kept(t, harbor, 10, "2026-09-15", "2026-10-15", 15000)

	one := w.pay(t, harbor, "2026-10-15", share("INV-2026-0001", 100000))
	first := w.pay(t, harbor, "2026-11-01", share("INV-2026-0002", 20000))
	rest := w.pay(t, harbor, "2026-11-20", share("INV-2026-0002", 30000))
	w.pay(t, harbor, "2026-11-25", share("INV-2026-0003", 10000))
	given := w.pay(t, harbor, "2026-11-02", share("INV-2026-0004", 20000))
	w.refund(t, given.Payment.Number, 5000)
	before := w.pay(t, harbor, "2025-12-20", share("INV-2026-0005", 10000))
	w.pay(t, kestrel, "2026-11-30", share("INV-2026-0007", 70000))
	back := w.pay(t, harbor, "2026-11-10", share("INV-2026-0008", 40000))
	w.refund(t, back.Payment.Number, 40000)
	again := w.pay(t, harbor, "2026-12-01", share("INV-2026-0008", 40000))
	clearing := w.pay(t, harbor, "2026-12-02", share("INV-2026-0009", 20000))
	cleared := w.pay(t, harbor, "2026-12-03", share("INV-2026-0009", 40000))
	if err := w.db.Model(&clearing.Payment).Update("status", models.PaymentPending).Error; err != nil {
		t.Fatal(err)
	}
	sameDay := w.pay(t, harbor, "2026-10-15", share("INV-2026-0010", 15000))

	got, err := w.svc.PortalPaid(t.Context(), *harbor)
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		number, paidOn string
		total          int64
		payments       string
	}
	rows := make([]row, len(got))
	for i, p := range got {
		numbers := make([]string, len(p.Payments))
		for j, x := range p.Payments {
			numbers[j] = x.Payment.Number
		}
		rows[i] = row{*p.Invoice.Number, p.Invoice.PaidOn, p.Invoice.Total, strings.Join(numbers, " ")}
	}
	want := []row{
		{"INV-2026-0009", "2026-12-03", 60000, cleared.Payment.Number},
		{"INV-2026-0008", "2026-12-01", 40000, again.Payment.Number},
		{"INV-2026-0002", "2026-11-20", 50000, first.Payment.Number + " " + rest.Payment.Number},
		{"INV-2026-0010", "2026-10-15", 15000, sameDay.Payment.Number},
		{"INV-2026-0001", "2026-10-15", 100000, one.Payment.Number},
		{"INV-2026-0005", "2025-12-20", 10000, before.Payment.Number},
	}
	if !slices.Equal(rows, want) {
		t.Errorf("paid:\n got %+v\nwant %+v", rows, want)
	}
	if p := got[0].Payments[0].Payment; p.Method != models.MethodCheck || p.Reference != "3134" || got[0].Invoice.Title !=
		"Invoice INV-2026-0009" || got[0].Invoice.Currency != "USD" {
		t.Errorf("the first is %+v, paid by %+v", got[0].Invoice, p)
	}

	// A customer who has paid nothing has nothing listed, rather than nothing
	// at all.
	none := w.customer(t, "Maple Street Bakery", "Montpelier", "VT")
	if paid, err := w.svc.PortalPaid(t.Context(), *none); err != nil || paid == nil || len(paid) != 0 {
		t.Errorf("nothing paid = %v, %v", paid, err)
	}
}

// What the customer's account credit paid of an invoice is told apart in the
// portal, with the day it was applied, as the payment it was held on paid
// the invoice nothing as it came: on the invoice's page, among the payments
// towards it, and in the paid list, as the first that paid it.
func TestThePortalTellsAccountCreditApart(t *testing.T) {
	w := newWorld(t)
	harbor := w.customer(t, "Harbor & Pine Dental", "Portland", "ME")
	w.kept(t, harbor, 1, "2026-10-01", "2026-10-31", 100000)
	w.kept(t, harbor, 2, "2026-11-01", "2026-12-01", 30000)
	svc := payments.New(w.db, w.rules, w.counters, payments.Receipts{},
		payments.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
	kept, err := svc.Record(t.Context(), sam, payments.Input{
		Customer: harbor.Slug, Amount: 60000, ReceivedOn: "2026-11-15", Method: models.MethodCheck, Reference: "3134",
		LeftOver: payments.LeftCredit,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []payments.Apply{share("INV-2026-0001", 30000), share("INV-2026-0002", 30000)} {
		if _, err := svc.ApplyCredit(t.Context(), sam, a.Number, a.Amount); err != nil {
			t.Fatal(err)
		}
	}
	rest := w.pay(t, harbor, "2026-12-01", share("INV-2026-0001", 70000))

	got, err := w.svc.PortalInvoice(t.Context(), *harbor, "INV-2026-0001")
	if err != nil {
		t.Fatal(err)
	}
	type paid struct {
		number    string
		amount    int64
		credit    bool
		appliedOn string
	}
	var list []paid
	for _, p := range got.Payments {
		list = append(list, paid{p.Payment.Number, p.Amount, p.Credit, p.AppliedOn})
	}
	want := []paid{{kept.Payment.Number, 30000, true, today}, {rest.Payment.Number, 70000, false, ""}}
	if !slices.Equal(list, want) {
		t.Errorf("payments %+v, want %+v", list, want)
	}

	all, err := w.svc.PortalPaid(t.Context(), *harbor)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || *all[0].Invoice.Number != "INV-2026-0002" || len(all[0].Payments) != 1 ||
		!all[0].Payments[0].Credit || all[0].Payments[0].Payment.Number != kept.Payment.Number ||
		len(all[1].Payments) != 2 || !all[1].Payments[0].Credit || all[1].Payments[1].Credit {
		t.Errorf("paid = %+v", all)
	}
}

// Each statement the portal's paid invoices read, failed, is an error that
// says what was being read.
func TestThePortalsPaidInvoicesWhenTheDatabaseFails(t *testing.T) {
	q := func(table string) testsupport.Fault { return testsupport.Fault{Op: testsupport.Query, Table: table} }
	for _, c := range []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"the invoices", q("invoices"), "list the customer's paid invoices"},
		{"what paid them", q("payment_allocations"), "read the invoices' payments"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			harbor := w.customer(t, "Harbor & Pine Dental", "Portland", "ME")
			w.kept(t, harbor, 1, "2026-10-01", "2026-10-31", 100000)
			w.pay(t, harbor, "2026-10-15", share("INV-2026-0001", 100000))
			testsupport.Fail(t, w.db, c.fault)
			if _, err := w.svc.PortalPaid(t.Context(), *harbor); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), c.says) {
				t.Errorf("= %v, want the failure, saying %q", err, c.says)
			}
		})
	}
}
