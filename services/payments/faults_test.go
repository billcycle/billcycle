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
	// paid is the payment each world starts with, and token its receipt's
	// link, which some statements are tried on.
	var (
		paid  uint64
		token string
	)
	record := func(w *world) error {
		c := w.customer(t, "Fault Finders", "USD")
		inv := w.invoice(t, c, "INV-2026-0900", 10000, "2026-12-15")
		_, err := w.svc.Record(t.Context(), sam, check(c, inv, 10000))
		return err
	}
	// mailing records a payment with its receipt emailed; untitled, it pays
	// an invoice with no title, which the email names by its first line.
	mailing := func(untitled bool) func(w *world) error {
		return func(w *world) error {
			c := w.customer(t, "Fault Finders", "USD")
			inv := w.invoice(t, c, "INV-2026-0900", 10000, "2026-12-15")
			if untitled {
				if err := w.db.Model(&inv).Update("title", "").Error; err != nil {
					t.Fatal(err)
				}
			}
			_, err := w.svc.Record(t.Context(), sam, emailed(check(c, inv, 10000)))
			return err
		}
	}
	linked := func(w *world) error {
		_, err := w.svc.Linked(t.Context(), token)
		return err
	}
	linkPDF := func(w *world) error {
		_, err := w.svc.LinkPDF(t.Context(), token)
		return err
	}
	attach := func(w *world) error {
		_, err := w.svc.Attachment(t.Context(), models.LinkReceipt, paid)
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
	through := func(w *world) error {
		_, err := w.svc.ThroughThisYear(t.Context(), "paypal")
		return err
	}
	charged := func(w *world) error {
		_, err := w.svc.AutopayCounts(t.Context())
		return err
	}
	received := func(w *world) error {
		_, err := w.svc.Received(t.Context(), "2026-01-01", "2026-12-31")
		return err
	}
	cameIn := func(w *world) error {
		_, err := w.svc.CameIn(t.Context(), "2026-01-01", "2026-12-31")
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
	// portal is the customer's payments as the portal lists them, and
	// portalReceipt the receipt of theirs it offers.
	toPay := func(w *world) error {
		_, err := w.svc.ToPay(t.Context(), w.named(t, "copperline-logistics"), true)
		return err
	}
	// start writes down a try at paying the invoice each world starts with
	// online.
	start := func(w *world) error {
		svc := paying(t, w, online{name: "dev", ready: true})
		_, err := svc.Start(t.Context(), w.named(t, "copperline-logistics"), payments.Choice{
			Invoices: []string{"INV-2026-0358"}, Method: models.MethodCard,
		})
		return err
	}
	portal := func(w *world) error {
		_, err := w.svc.Portal(t.Context(), w.named(t, "copperline-logistics"))
		return err
	}
	portalReceipt := func(w *world) error {
		_, err := w.svc.PortalReceipt(t.Context(), w.named(t, "copperline-logistics"), "PAY-2026-0001")
		return err
	}
	// refund gives back part of the payment each world starts with.
	refund := func(w *world) error {
		_, err := w.svc.Refund(t.Context(), sam, "PAY-2026-0001", payments.RefundInput{
			Amount: 500, Reason: models.RefundCustomerAsked,
		})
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
		{"record: locking the customer", q("customers", 1), record, "lock the customer"},
		{"record: the number", q("counters", 0), record, "read the payment count"},
		{"record: the payment", testsupport.Fault{Op: testsupport.Create, Table: "payments"}, record, "record the payment"},
		{"record: what it paid", testsupport.Fault{Op: testsupport.Create, Table: "payment_allocations"}, record,
			"record what the payment paid"},
		{"record: the day it was paid", testsupport.Fault{Op: testsupport.Row, Table: "payment_allocations"}, record,
			"find the day INV-2026-0900 was paid"},
		{"record: the invoice", testsupport.Fault{Op: testsupport.Update, Table: "invoices"}, record, "mark INV-2026-0900 paid"},
		{"record: the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, record, "record payments.recorded"},
		{"record: reading back the payment", q("payments", 0), record, "read back the payment"},
		{"record: reading back the customer", q("customers", 2), record, "find the payment's customer"},
		{"record: reading back what it paid", q("payment_allocations", 0), record, "read what the payment paid"},
		{"record: reading back the invoices", q("invoices", 1), record, "find the invoices the payment paid"},
		{"record: reading back the trail", q("activity", 0), record, "read what happened to the payment"},
		{"record: reading back the receipt's emails", q("emails", 0), record, "read the emails of the payment's receipt"},
		{"record: reading back the provider's events", q("payment_events", 0), record,
			"read what the payment provider said of the payment"},
		{"record: what the receipt's invoices were for", q("invoice_lines", 0), mailing(true), "find what the invoices were for"},
		{"record: the receipt's people", q("customer_people", 2), mailing(false), "read the customers' people"},
		{"record: the receipt's link", testsupport.Fault{Op: testsupport.Create, Table: "document_links"}, mailing(false),
			"make a link to receipt"},
		{"record: the receipt's email", testsupport.Fault{Op: testsupport.Create, Table: "emails"}, mailing(false),
			"queue the receipt email"},

		{"list: counting", q("payments", 0), list, "count the payments"},
		{"list: the page", q("payments", 1), list, "list the payments"},
		{"list: the customers", q("customers", 0), list, "find the payments' customers"},
		{"figures: this year's count", q("payments", 0), figures, "count this year's payments"},
		{"figures: what came in this year", q("payments", 1), figures, "find what came in this year"},
		{"figures: the processing fees", testsupport.Fault{Op: testsupport.Row, Table: "payments"}, figures,
			"find this year's processing fees"},
		{"figures: what the providers kept", testsupport.Fault{Op: testsupport.Row, Table: "payments", After: 1}, figures,
			"find what the providers kept this year"},
		{"figures: the customer's currency", q("customers", 0), theirs, "find the customer's currency"},
		{"figures: the last 30 days", q("payments", 2), figures, "find the last 30 days' payments"},
		{"figures: what is clearing", q("payments", 3), figures, "find the payments clearing"},
		{"figures: the refunds", q("refunds", 0), theirs, "count the payments' refunds"},
		{"figures: the money to give back", q("payments", 4), figures, "count the money to give back"},
		{"figures: autopay's failed tries", q("payment_tries", 0), theirs, "count autopay's failed tries"},
		{"through a provider this year", q("payments", 0), through, "count this year's payments through paypal"},
		{"whom autopay charges", testsupport.Fault{Op: testsupport.Row, Table: "customers"}, charged,
			"count the customers autopay charges"},
		{"received", testsupport.Fault{Op: testsupport.Row, Table: "payments"}, received, "find the money received"},
		{"came in", testsupport.Fault{Op: testsupport.Row, Table: "payments"}, cameIn, "find how the money came in"},
		{"get: the payment", q("payments", 0), get, "find the payment"},
		{"get: the receipt's emails", q("emails", 0), get, "read the emails of the payment's receipt"},
		{"get: the provider's events", q("payment_events", 0), get, "read what the payment provider said of the payment"},
		{"open: the customer", q("customers", 0), open, "find the customer"},
		{"open: the invoices", q("invoices", 0), open, "find the customer's open invoices"},
		{"open: the next number", q("counters", 0), open, "read the counts"},
		{"open: where the receipt goes", q("customer_people", 0), open, "read the customers' people"},
		{"open: what a payment must hold", q("custom_fields", 0), open, "read the custom fields on payments"},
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
		{"receipt's link: the link", q("document_links", 0), linked, "find a link"},
		{"receipt's link: the payment", q("payments", 0), linked, "find the linked payment"},
		{"receipt's link: drawing it", q("customers", 0), linkPDF, "find the payment's customer"},
		{"attaching a receipt: the payment", q("payments", 0), attach, "to draw"},
		{"attaching a receipt: drawing it", q("customers", 0), attach, "find the payment's customer"},
		{"the portal: the payments", q("payments", 0), portal, "list the customer's payments"},
		{"paying online: the open invoices", q("invoices", 0), toPay, "find the customer's open invoices"},
		{"paying online: the invoices chosen", q("invoices", 0), start, "find the invoices chosen"},
		{"paying online: the try", testsupport.Fault{Op: testsupport.Create, Table: "payment_tries"}, start,
			"write the try down"},
		{"paying online: what the try is for", testsupport.Fault{Op: testsupport.Create, Table: "payment_try_invoices"},
			start, "write down what the try is for"},
		{"the portal: the invoices they paid", testsupport.Fault{Op: testsupport.Row, Table: "payment_allocations"}, portal,
			"find the invoices the payments paid"},
		{"the portal's receipt: the payment", q("payments", 0), portalReceipt, "find the payment"},
		{"reading a payment: its refunds", q("refunds", 0), get, "read the payment's refunds"},
		{"refund: the payment", q("payments", 0), refund, "find the payment"},
		{"refund: its refunds so far", q("refunds", 0), refund, "read the payment's refunds so far"},
		{"refund: what it paid", q("payment_allocations", 0), refund, "read what the payment paid"},
		{"refund: what went back", q("refund_allocations", 0), refund, "read what went back of the payment"},
		{"refund: the invoices", q("invoices", 0), refund, "find the invoices the payment paid"},
		{"refund: the refund", testsupport.Fault{Op: testsupport.Create, Table: "refunds"}, refund, "record the refund"},
		{"refund: what it came off", testsupport.Fault{Op: testsupport.Create, Table: "refund_allocations"}, refund,
			"record what the refund came off"},
		{"refund: the invoice", testsupport.Fault{Op: testsupport.Update, Table: "invoices"}, refund,
			"mark INV-2026-0358 owed again"},
		{"refund: the payment's state", testsupport.Fault{Op: testsupport.Update, Table: "payments"}, refund,
			"mark PAY-2026-0001 refunded"},
		{"refund: the customer", q("customers", 0), refund, "find the payment's customer"},
		{"refund: the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, refund,
			"record payments.refunded"},
		{"refund: reading back the payment", q("payments", 1), refund, "read back the payment"},
		{"refund: reading back its refunds", q("refund_allocations", 1), refund, "read what the refunds came off"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Copperline Logistics", "USD")
			inv := w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")
			f := w.record(t, emailed(check(c, inv, 1000)))
			paid, token = f.Payment.ID, w.links.Token(w.linksOf(t, f.Payment.ID)[0])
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
				after.activity != before.activity || after.emails != before.emails || after.links != before.links ||
				after.refunds != before.refunds || after.tries != before.tries {
				t.Error("a failed statement left something changed")
			}
			var paid int64
			if err := w.db.Model(&models.Invoice{}).Where("amount_paid > 0").Count(&paid).Error; err != nil || paid != 1 {
				t.Errorf("%d invoices paid, %v, want the first alone", paid, err)
			}
		})
	}
}
