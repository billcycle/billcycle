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

package quotes_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/testsupport"
)

// A statement the database refuses while a quote is sent, or opened by its
// link or on its page, fails the send or the open, and changes nothing.
func TestWhenTheDatabaseFailsSending(t *testing.T) {
	q, on := queryFault, opFault
	send := func(ctx context.Context, w *world, _ made) error {
		_, err := w.svc.Send(ctx, w.as("sam"), "QUO-2026-0001", letter("owner@northwind-cycles.example"))
		return err
	}
	// By somebody who may not bill the customer, to an address of nobody's.
	sendToRead := func(ctx context.Context, w *world, _ made) error {
		in := letter("owner@northwind-cycles.example")
		in.Bills = false
		_, err := w.svc.Send(ctx, w.as("lee"), "QUO-2026-0001", in)
		return err
	}
	resend := func(ctx context.Context, w *world, _ made) error {
		in := store(models.Customer{Slug: "northwind-cycles"})
		in.Lines = in.Lines[:1]
		_, err := w.svc.Send(ctx, w.as("sam"), "QUO-2026-0002", quotes.SendInput{
			To: []string{"owner@northwind-cycles.example"}, Subject: "Q", Message: "Hi.", Quote: &in,
		})
		return err
	}
	outgoing := func(ctx context.Context, w *world, _ made) error {
		_, err := w.svc.Outgoing(ctx, "QUO-2026-0001", nil)
		return err
	}
	open := func(ctx context.Context, w *world, m made) error {
		_, err := w.svc.Open(ctx, m.token)
		return err
	}
	linkPDF := func(ctx context.Context, w *world, m made) error {
		_, err := w.svc.LinkPDF(ctx, m.token)
		return err
	}
	renew := func(ctx context.Context, w *world, m made) error {
		w.clock = now.AddDate(0, 0, 91)
		_, err := w.svc.Renew(ctx, m.token)
		return err
	}
	page := func(ctx context.Context, w *world, _ made) error {
		_, err := w.svc.Page(ctx, "QUO-2026-0002")
		return err
	}
	attachment := func(ctx context.Context, w *world, m made) error {
		_, err := w.svc.Attachment(ctx, models.LinkQuote, m.quote)
		return err
	}
	failing(t, []sendingFault{
		{"finding the quote to send", q("quotes", 0), send, "find quote QUO-2026-0001"},
		{"locking it", q("quotes", 1), send, "find quote QUO-2026-0001"},
		{"finding its customer", q("customers", 0), send, "find the quote's customer"},
		{"reading its lines to work out", q("quote_lines", 0), send, "read the quote's lines"},
		{"working its lines out", q("products", 1), send, ""},
		{"reading its lines to keep", q("quote_lines", 1), send, "read the quote's lines"},
		{"keeping it sent", on(testsupport.Update, "quotes", 0), send, "keep the quote as sent"},
		{"keeping its deposit in step", q("invoices", 0), send, "find the quote's deposit"},
		{"the trail of sending it", on(testsupport.Create, "activity", 0), send, "record quotes.sent"},
		{"naming its addresses", q("customer_people", 0), send, "read the customers' people"},
		{"making its link", on(testsupport.Create, "document_links", 0), send, "make a link to quote"},
		{"making a link to read it", on(testsupport.Create, "document_links", 0), sendToRead, "make a link to quote"},
		{"keeping the link from answering", on(testsupport.Update, "document_links", 0), sendToRead,
			"keep a link to quote"},
		{"queuing its email", on(testsupport.Create, "emails", 0), send, "queue the quote email"},
		{"finding staff's link", q("document_links", 0), send, "list the links to quote"},
		{"making staff's link", on(testsupport.Create, "document_links", 1), send, "make a link to quote"},
		{"the editor's customer", q("customers", 0), resend, "find the customer"},
		{"clearing its lines", on(testsupport.Delete, "quote_lines", 0), resend, "clear the quote's lines"},
		{"writing its lines again", on(testsupport.Create, "quote_lines", 0), resend, "write the quote's lines"},
		{"the email's customer", q("customers", 0), outgoing, "find the quote's customer"},
		{"the email's quote", q("quotes", 0), outgoing, "find quote QUO-2026-0001"},
		{"finding the link", q("document_links", 0), open, "find a link"},
		{"finding its quote", q("quotes", 0), open, "find the linked quote"},
		{"seeing the link", on(testsupport.Update, "document_links", 0), open, "record that a link was opened"},
		{"keeping the view", on(testsupport.Update, "quotes", 0), open, "keep that the quote was viewed"},
		{"the trail of the view", on(testsupport.Create, "activity", 0), open, "record quotes.viewed"},
		{"reading the linked quote", q("quote_lines", 0), open, "read the quote's lines"},
		{"finding the PDF's link", q("document_links", 0), linkPDF, "find a link"},
		{"reading the PDF's quote", q("quote_lines", 0), linkPDF, "read the quote's lines"},
		{"finding the link to renew", q("document_links", 0), renew, "find a link"},
		{"the links sent before", q("document_links", 1), renew, "list the links to quote"},
		{"the renewal's customer", q("customers", 0), renew, "find the quote's customer"},
		{"the renewal's email", q("quotes", 1), renew, "find quote QUO-2026-0002"},
		{"making the fresh link", on(testsupport.Create, "document_links", 0), renew, "make a link to quote"},
		{"the trail of renewing", on(testsupport.Create, "activity", 0), renew, "record quotes.link_renewed"},
		{"the page's quote", q("quotes", 0), page, "find quote QUO-2026-0002"},
		{"the page's lines", q("quote_lines", 0), page, "read the quote's lines"},
		{"the page's link", q("document_links", 0), page, "list the links to quote"},
		{"where it stands", q("activity", 0), page, "read what happened to the quote"},
		{"the attachment's quote", q("quotes", 0), attachment, "find quote %d to draw"},
		{"the attachment's lines", q("quote_lines", 0), attachment, "read the quote's lines"},
	})
}

// failing runs each test in a world with a draft, QUO-2026-0001, and a quote
// sent to one address, QUO-2026-0002, whose link, customer and ID the test
// is given (made): the statement the test's fault names fails, which is the
// server's failure, said as what was being done, and leaves the quotes,
// their emails, links and trail as they were. What the failure says names
// the sent quote's ID where it holds %d, as the database gave it.
func failing(t *testing.T, tests []sendingFault) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
			w.product(t, "hosting", "Hosting", 15000)
			in := store(c)
			in.Lines[2].Product = "hosting"
			in.ValidUntil = "2027-01-07"
			w.create(t, w.as("sam"), in)
			w.create(t, w.as("sam"), in)
			o := w.sent(t, "QUO-2026-0002", "owner@northwind-cycles.example")
			m := made{token: w.links.Token(w.linksOf(t, o.Quote.ID)[0]), customer: c.ID, quote: o.Quote.ID}
			says := tt.says
			if strings.Contains(says, "%d") {
				says = fmt.Sprintf(says, m.quote)
			}
			before := w.sendRows(t)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(t.Context(), w, m)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), says) {
					t.Fatalf("got %v, want the failure, saying %q", err, says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.sendRows(t); after != before {
				t.Errorf("a failed statement left %s, from %s", after, before)
			}
		})
	}
}

// sendingFault is a statement that fails, what is done when it does, given
// what failing made, and what the failure says.
type sendingFault struct {
	name  string
	fault testsupport.Fault
	do    func(ctx context.Context, w *world, m made) error
	says  string
}

// made is what failing made for each test, as the database gave it: the
// token of the sent quote's link, its customer's ID and its own.
type made struct {
	token           string
	customer, quote uint64
}

// queryFault fails the query on table after as many succeed; opFault, the
// statement op on table after as many succeed.
func queryFault(table string, after int) testsupport.Fault {
	return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
}

func opFault(op testsupport.Op, table string, after int) testsupport.Fault {
	return testsupport.Fault{Op: op, Table: table, After: after}
}

// sendRows counts the quotes, their lines, the trail, the emails and the
// links, and says where each quote stands.
func (w *world) sendRows(t *testing.T) string {
	t.Helper()
	var n [5]int64
	for i, m := range []any{&models.Quote{}, &models.QuoteLine{}, &models.Activity{}, &models.Email{},
		&models.DocumentLink{}} {
		if err := w.db.Model(m).Count(&n[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	var qs []models.Quote
	if err := w.db.Order("id").Find(&qs).Error; err != nil {
		t.Fatal(err)
	}
	out := fmt.Sprint(n)
	for _, q := range qs {
		out += fmt.Sprintf(" %s v%d %v %v", q.Status, q.Version, q.ViewedAt != nil, q.RemindedAt != nil)
	}
	return out
}
