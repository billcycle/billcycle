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
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// stage is what the sending faults act on: an invoice sent to Kestrel Law's
// billing address, that address's link to it, and a draft not yet sent.
type stage struct {
	w      *world
	number string
	link   models.DocumentLink
	next   *invoices.Draft
}

// Each statement sending, voiding, opening and the rest send, failed in turn,
// is an error that says what was being done, and leaves everything as it
// was: an invoice is never numbered without its emails queued, or a link made
// without its entry.
func TestEverySendingStatementThatFailsChangesNothing(t *testing.T) {
	type call func(t *testing.T, s *stage) error
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	op := func(o testsupport.Op, table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: o, Table: table, After: after}
	}
	send := func(t *testing.T, s *stage) error {
		_, err := s.w.svc.Send(t.Context(), sam, s.next.Invoice.ID, letter("billing@kestrel.example"))
		return err
	}
	again := func(t *testing.T, s *stage) error {
		_, err := s.w.svc.SendAgain(t.Context(), sam, s.number, letter("ap@kestrel.example"))
		return err
	}
	void := func(t *testing.T, s *stage) error {
		_, err := s.w.svc.Void(t.Context(), sam, s.number, "Billed twice.", s.number)
		return err
	}
	makeLink := func(t *testing.T, s *stage) error {
		_, err := s.w.svc.MakeLink(t.Context(), sam, s.number)
		return err
	}
	sent := func(t *testing.T, s *stage) error {
		_, err := s.w.svc.Sent(t.Context(), s.number)
		return err
	}
	outgoing := func(t *testing.T, s *stage) error {
		_, err := s.w.svc.Outgoing(t.Context(), s.next.Invoice.ID)
		return err
	}
	outgoingSent := func(t *testing.T, s *stage) error {
		_, err := s.w.svc.OutgoingSent(t.Context(), s.number)
		return err
	}
	open := func(t *testing.T, s *stage) error {
		_, err := s.w.svc.Open(t.Context(), s.w.links.Token(s.link))
		return err
	}
	// paid records a check towards the invoice sent, before the fault.
	paid := func(t *testing.T, s *stage) {
		s.w.pay(t, s.w.customerOf(t, s.next), "", share(s.number, 100))
	}
	renew := func(t *testing.T, s *stage) error {
		s.w.clock = s.link.ExpiresAt.UTC()
		_, err := s.w.svc.Renew(t.Context(), s.w.links.Token(s.link))
		return err
	}
	overdue := func(t *testing.T, s *stage) error {
		_, err := s.w.svc.Overdue(t.Context())
		return err
	}
	pdf := func(t *testing.T, s *stage) error {
		_, err := s.w.svc.PDF(t.Context(), s.number)
		return err
	}
	linkPDF := func(t *testing.T, s *stage) error {
		_, err := s.w.svc.LinkPDF(t.Context(), s.w.links.Token(s.link))
		return err
	}
	attachment := func(t *testing.T, s *stage) error {
		_, err := s.w.svc.Attachment(t.Context(), models.LinkInvoice, s.link.DocumentID)
		return err
	}
	// moved has the customer move out of town before the draft is sent, so
	// that sending works its tax out again and writes it over.
	moved := func(t *testing.T, s *stage) {
		if err := s.w.db.Model(&models.Customer{}).Where("id = ?", s.next.Customer.ID).Update("city", "Montpelier").Error; err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name   string
		before func(t *testing.T, s *stage)
		fault  testsupport.Fault
		do     call
		says   string
	}{
		{"send: the draft", nil, q("invoices", 0), send, "find the draft"},
		{"send: its customer", nil, q("customers", 0), send, "find the draft's customer"},
		{"send: its lines", nil, q("invoice_lines", 0), send, "read the invoice's lines"},
		{"send: its taxes", nil, q("invoice_taxes", 0), send, "read the invoice's taxes"},
		{"send: the rates", nil, q("tax_regions", 0), send, "find the tax rates"},
		{"send: the count", nil, q("counters", 0), send, "read the invoice count"},
		{"send: moving the count on", nil, op(testsupport.Update, "counters", 0), send, "move the invoice count on"},
		{"send: keeping it as sent", nil, op(testsupport.Update, "invoices", 0), send, "keep the invoice as sent"},
		{"send: who the addresses are", nil, q("customer_people", 0), send, "read the customers' people"},
		{"send: the address's link", nil, op(testsupport.Create, "document_links", 0), send, "make a link to invoice"},
		{"send: the address's email", nil, op(testsupport.Create, "emails", 0), send, "queue the invoice email"},
		{"send: staff's link", nil, op(testsupport.Create, "document_links", 1), send, "make a link to invoice"},
		{"send: the trail", nil, op(testsupport.Create, "activity", 0), send, "record invoices.sent"},
		{"send: reading it back", nil, q("invoice_lines", 1), send, "read the invoice's lines"},
		{"send: reading its links", nil, q("document_links", 0), send, "list the links to invoice"},
		{"send: reading its history", nil, q("activity", 0), send, "read what happened to the invoice"},
		{"send moved: clearing its lines", moved, op(testsupport.Delete, "invoice_lines", 0), send, "clear the draft's lines"},
		{"send moved: clearing its taxes", moved, op(testsupport.Delete, "invoice_taxes", 0), send, "clear the draft's taxes"},
		{"send moved: its lines", moved, op(testsupport.Create, "invoice_lines", 0), send, "write the draft's lines"},
		{"send moved: its taxes", moved, op(testsupport.Create, "invoice_taxes", 0), send, "write the draft's taxes"},

		{"send again: the invoice", nil, q("invoices", 0), again, "find the invoice"},
		{"send again: its customer", nil, q("customers", 0), again, "find the invoice's customer"},
		{"send again: the link", nil, op(testsupport.Create, "document_links", 0), again, "make a link to invoice"},
		{"send again: the email", nil, op(testsupport.Create, "emails", 0), again, "queue the invoice email"},
		{"send again: the trail", nil, op(testsupport.Create, "activity", 0), again, "record invoices.sent_again"},
		{"send again: reading it back", nil, q("invoice_lines", 0), again, "read the invoice's lines"},

		{"void: the invoice", nil, q("invoices", 0), void, "find the invoice"},
		{"void: voiding it", nil, op(testsupport.Update, "invoices", 0), void, "void the invoice"},
		{"void: the trail", nil, op(testsupport.Create, "activity", 0), void, "record invoices.voided"},
		{"void: reading it back", nil, q("invoice_taxes", 0), void, "read the invoice's taxes"},

		{"make a link: the invoice", nil, q("invoices", 0), makeLink, "find the invoice"},
		{"make a link: the link", nil, op(testsupport.Create, "document_links", 0), makeLink, "make a link to invoice"},
		{"make a link: reading it back", nil, q("customers", 0), makeLink, "find the invoice's customer"},

		{"sent: the invoice", nil, q("invoices", 0), sent, "find the invoice"},
		{"sent: its lines", nil, q("invoice_lines", 0), sent, "read the invoice's lines"},
		{"sent: its taxes", nil, q("invoice_taxes", 0), sent, "read the invoice's taxes"},
		{"sent: its customer", nil, q("customers", 0), sent, "find the invoice's customer"},
		{"sent: its products", nil, q("products", 0), sent, "find the invoice's products"},
		{"sent: its links", nil, q("document_links", 0), sent, "list the links to invoice"},
		{"sent: what paid it", nil, q("payment_allocations", 0), sent, "read the invoices' payments"},
		{"sent: the payments", paid, q("payments", 0), sent, "find the invoices' payments"},
		{"sent: what went back of them", paid, testsupport.Fault{Op: testsupport.Row, Table: "refund_allocations"}, sent,
			"read what went back of the invoices' payments"},
		{"sent: where its receipts go", nil, q("customer_people", 0), sent, "read the customers' people"},
		{"sent: its history", nil, q("activity", 0), sent, "read what happened to the invoice"},

		{"outgoing: the draft", nil, q("invoices", 0), outgoing, "find the draft"},
		{"outgoing: the next number", nil, q("counters", 0), outgoing, "read the counts"},
		{"outgoing sent: the invoice", nil, q("invoices", 0), outgoingSent, "find the invoice"},

		{"open: the link", nil, q("document_links", 0), open, "find a link"},
		{"open: the invoice", nil, q("invoices", 0), open, "find the linked invoice"},
		{"open: counting the view", nil, op(testsupport.Update, "document_links", 0), open, "record that a link was opened"},
		{"open: the trail", nil, op(testsupport.Create, "activity", 0), open, "record invoices.viewed"},
		{"open: its lines", nil, q("invoice_lines", 0), open, "read the invoice's lines"},
		{"open: what paid it", nil, q("payment_allocations", 0), open, "read the invoices' payments"},

		{"renew: the link", nil, q("document_links", 0), renew, "find a link"},
		{"renew: the invoice", nil, q("invoices", 0), renew, "find the linked invoice"},
		{"renew: the other links", nil, q("document_links", 1), renew, "list the links to invoice"},
		{"renew: the customer", nil, q("customers", 0), renew, "find the invoice's customer"},
		{"renew: the fresh link", nil, op(testsupport.Create, "document_links", 0), renew, "make a link to invoice"},
		{"renew: its email", nil, op(testsupport.Create, "emails", 0), renew, "queue the invoice email"},
		{"renew: the trail", nil, op(testsupport.Create, "activity", 0), renew, "record invoices.link_renewed"},

		{"overdue", nil, q("invoices", 0), overdue, "find the overdue invoices"},

		{"pdf: the invoice", nil, q("invoices", 0), pdf, "find the invoice"},
		{"pdf: its lines", nil, q("invoice_lines", 0), pdf, "read the invoice's lines"},
		{"pdf: its taxes", nil, q("invoice_taxes", 0), pdf, "read the invoice's taxes"},
		{"link pdf: the link", nil, q("document_links", 0), linkPDF, "find a link"},
		{"link pdf: the invoice", nil, q("invoices", 0), linkPDF, "find the linked invoice"},
		{"link pdf: its lines", nil, q("invoice_lines", 0), linkPDF, "read the invoice's lines"},
		{"attachment: the invoice", nil, q("invoices", 0), attachment, "find invoice"},
		{"attachment: its lines", nil, q("invoice_lines", 0), attachment, "read the invoice's lines"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.vermont(t)
			w.product(t, "design-day", "Design, one day", 120000, false)
			c := w.fields(t)
			d := w.make(t, redesign(c))
			s := &stage{w: w, number: *w.send(t, d, "billing@kestrel.example").Invoice.Number, next: w.make(t, redesign(c))}
			s.link = w.linksOf(t, d.Invoice.ID)[0]
			if tt.before != nil {
				tt.before(t, s)
			}
			before := w.snapshot(t)
			w.clock = now.Add(time.Hour)

			// The fault holds for the subtest alone, so that what is there
			// afterwards can be read.
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(t, s)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.snapshot(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// brokenWords writes every block of a template but the one named, which
// fails, as a template that cannot be written would.
type brokenWords struct{ block string }

// errUnwritten is how brokenWords fails.
var errUnwritten = errors.New("the template cannot be written")

func (b brokenWords) Block(_, _, block string, _ map[string]any) (string, error) {
	if block == b.block {
		return "", errUnwritten
	}
	return "Words", nil
}

// An email whose words cannot be written is not offered, and a fresh link
// that would carry it is not made.
func TestAnEmailThatCannotBeWrittenSendsNothing(t *testing.T) {
	for _, block := range []string{"default_subject", "default_message"} {
		t.Run(block, func(t *testing.T) {
			w, _, ls := sentToKestrel(t)
			sending := w.sending
			sending.Words = brokenWords{block: block}
			svc := invoices.New(w.db, w.rules, w.taxes, sending, invoices.Options{Now: func() time.Time { return w.clock }},
				testsupport.Logger())

			if _, err := svc.OutgoingSent(t.Context(), "INV-2026-0001"); !errors.Is(err, errUnwritten) {
				t.Errorf("offering it: %v, want the template's failure", err)
			}
			w.clock = ls[0].ExpiresAt.UTC()
			before := w.snapshot(t)
			if _, err := svc.Renew(t.Context(), w.links.Token(ls[0])); !errors.Is(err, errUnwritten) {
				t.Errorf("renewing: %v, want the template's failure", err)
			}
			if after := w.snapshot(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}
