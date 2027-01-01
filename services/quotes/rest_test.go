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
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/testsupport"
)

// part is the invoice of the quote with id for its part, failing the test
// when it has none.
func (w *world) part(t *testing.T, id uint64, part string) models.Invoice {
	t.Helper()
	var inv models.Invoice
	if err := w.db.Where("quote_id = ? AND quote_part = ?", id, part).Take(&inv).Error; err != nil {
		t.Fatalf("the %s invoice of quote %d: %v", part, id, err)
	}
	return inv
}

// deposited is a quote for c asking a deposit of percent, approved, which
// sends the deposit invoice.
func (w *world) deposited(t *testing.T, c models.Customer, percent int) models.Quote {
	t.Helper()
	q := w.offered(t, c, func(in *quotes.Input) { in.OneTimeAs, in.DepositPercent = models.QuoteOnceDeposit, percent })
	w.approve(t, q.Number, yes)
	return q
}

// Invoice the rest drafts the quote's one-time lines, taxed on the day, less
// what the deposit invoice billed, which its sheet names: the draft is the
// quote's one-time invoice, made by whoever drafted it, for them to send
// when the work is done. It is drafted once.
func TestInvoicingTheRestOfAQuote(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	q := w.deposited(t, c, 25)
	deposit := w.part(t, q.ID, models.QuotePartDeposit)
	if deposit.Number == nil || deposit.Total != 97504 {
		t.Fatalf("deposit %+v, want 25%% of $3,900.15, sent", deposit)
	}
	w.clock = now.AddDate(0, 1, 0)
	p, err := w.svc.InvoiceRest(t.Context(), w.as("sam"), q.Number)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Invoices) != 2 || p.Invoices[1].QuotePart != models.QuotePartOneTime || len(p.Scheduled) != 0 {
		t.Fatalf("started %+v, scheduled %v, want the deposit and the rest, left to send", p.Invoices, p.Scheduled)
	}
	rest := w.part(t, q.ID, models.QuotePartOneTime)
	if !rest.IsDraft() || rest.Subtotal != 364500 || rest.TaxTotal != 25515 || rest.Deposit != 97504 ||
		rest.Total != 364500+25515-97504 || rest.CreatedBy != "Sam Ortiz" || rest.IssuedOn != "2027-01-08" ||
		rest.Title != "Online store" || rest.TermsDays != 30 {
		t.Fatalf("rest %+v, want $3,900.15 less the deposit, drafted today by Sam", rest)
	}
	var lines []models.InvoiceLine
	if err := w.db.Where("invoice_id = ?", rest.ID).Order("line_no").Find(&lines).Error; err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0].Description != "Web development" || lines[1].Amount != -40500 {
		t.Fatalf("lines %+v, want the one-time lines", lines)
	}
	a, ds := w.entry(t, invoices.ActionDraftMade)
	if a.ActorName != "Sam Ortiz" || ds["quote"] != q.Number || ds["total"] != float64(rest.Total) {
		t.Fatalf("entry %+v %v, want Sam's draft of the rest", a, ds)
	}
	d, err := w.bills.Get(t.Context(), rest.ID)
	if err != nil || d.DepositNumber != *deposit.Number {
		t.Fatalf("Get = %+v, %v, want it naming %s", d, err, *deposit.Number)
	}
	_, err = w.svc.InvoiceRest(t.Context(), w.as("sam"), q.Number)
	if e, ok := apierr.As(err); !ok || e.Status != http.StatusConflict ||
		e.Message != q.Number+"'s one-time part is invoiced already." {
		t.Fatalf("again: %v, want it refused", err)
	}

	// Scheduled, it is among the drafts a send waits for.
	if err := w.db.Create(&models.ScheduledSend{
		InvoiceID: rest.ID, SendAt: w.clock.AddDate(0, 0, 7), SendTo: []string{"owner@northwind-cycles.example"},
		Subject: "Your invoice", Message: "Thanks.", WrittenFor: "INV-2026-0002", ScheduledBy: "Sam Ortiz",
		CreatedAt: w.clock,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if p, err := w.svc.Page(t.Context(), q.Number); err != nil || len(p.Scheduled) != 1 || p.Scheduled[0] != rest.ID {
		t.Fatalf("Page = %+v, %v, want the rest scheduled", p, err)
	}

	// Sent, it is still the rest, and so are its PDF and the portal's page.
	sent, err := w.bills.Send(t.Context(), w.as("sam"), rest.ID, invoices.SendInput{
		To: []string{"owner@northwind-cycles.example"}, Subject: "Your invoice", Message: "Thanks.",
	})
	if err != nil || sent.Invoice.Total != rest.Total || sent.Deposit != *deposit.Number {
		t.Fatalf("Send = %+v, %v, want the rest sent", sent, err)
	}
	if _, err := w.bills.Attachment(t.Context(), models.LinkInvoice, rest.ID); err != nil {
		t.Fatal(err)
	}
	o, err := w.bills.PortalInvoice(t.Context(), c, *sent.Invoice.Number)
	if err != nil || o.DepositNumber != *deposit.Number {
		t.Fatalf("PortalInvoice = %+v, %v, want it naming the deposit", o, err)
	}
}

// With no deposit to take off, Invoice the rest drafts all of what the quote
// bills once: as it was left to staff, or as the deposit invoice was voided.
func TestInvoicingAOneTimePartWithNoDeposit(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	later := w.offered(t, c, func(in *quotes.Input) { in.OneTimeAs = models.QuoteOnceLater })
	w.approve(t, later.Number, yes)
	voided := w.deposited(t, c, 25)
	if err := w.db.Model(&models.Invoice{}).Where("quote_id = ? AND quote_part = ?", voided.ID,
		models.QuotePartDeposit).Update("status", models.InvoiceVoid).Error; err != nil {
		t.Fatal(err)
	}
	for _, q := range []models.Quote{later, voided} {
		if _, err := w.svc.InvoiceRest(t.Context(), w.as("sam"), q.Number); err != nil {
			t.Fatal(err)
		}
		rest := w.part(t, q.ID, models.QuotePartOneTime)
		if rest.Deposit != 0 || rest.Total != 390015 {
			t.Fatalf("%s's rest %+v, want all of $3,900.15", q.Number, rest)
		}
		if d, err := w.bills.Get(t.Context(), rest.ID); err != nil || d.DepositNumber != "" {
			t.Fatalf("Get = %+v, %v, want no deposit named", d, err)
		}
	}

	// A deposit still being sent has no number for the rest to name.
	sending := w.deposited(t, c, 25)
	if _, err := w.svc.InvoiceRest(t.Context(), w.as("sam"), sending.Number); err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&models.Invoice{}).Where("quote_id = ? AND quote_part = ?", sending.ID,
		models.QuotePartDeposit).Update("number", nil).Error; err != nil {
		t.Fatal(err)
	}
	rest := w.part(t, sending.ID, models.QuotePartOneTime)
	if d, err := w.bills.Get(t.Context(), rest.ID); err != nil || d.DepositNumber != "" || d.Invoice.Deposit == 0 {
		t.Fatalf("Get = %+v, %v, want the deposit taken off, unnamed", d, err)
	}
}

// The rest bills no less than the deposit it takes off: a 99% deposit on a
// customer who has moved where there is no tax leaves the lines short, as
// they are drafted, changed or sent. Nor does the rest go to another
// customer.
func TestTheRestCoversItsDeposit(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	q := w.deposited(t, c, 99)
	moved := func(region string) {
		t.Helper()
		if err := w.db.Model(&models.Customer{}).Where("id = ?", c.ID).Update("region", region).Error; err != nil {
			t.Fatal(err)
		}
	}
	moved("NY")
	short := "The lines come to $3,645.00 with their tax, less than the deposit of $3,861.15 taken off them."
	_, err := w.svc.InvoiceRest(t.Context(), w.as("sam"), q.Number)
	if e, ok := apierr.As(err); !ok || e.Status != http.StatusUnprocessableEntity || e.Message != short {
		t.Fatalf("drafted: %v, want it refused", err)
	}

	moved("VT")
	if _, err := w.svc.InvoiceRest(t.Context(), w.as("sam"), q.Number); err != nil {
		t.Fatal(err)
	}
	rest := w.part(t, q.ID, models.QuotePartOneTime)
	in := invoices.Input{
		Customer: c.Slug, SendTo: c.SendTo, Title: rest.Title, IssuedOn: rest.IssuedOn, TermsDays: rest.TermsDays,
		Lines: []invoices.LineInput{
			{Kind: models.LineItem, Description: "Web development", Quantity: 30000, UnitPrice: 13500, Taxable: true},
			{Kind: models.LineDiscount, Description: "Launch discount", DiscountPercent: 10000},
		},
	}
	if _, err := w.bills.Change(t.Context(), w.as("sam"), rest.ID, in); err != nil {
		t.Fatal(err)
	}
	in.Lines[0].Quantity = 20000
	_, err = w.bills.Change(t.Context(), w.as("sam"), rest.ID, in)
	if e, ok := apierr.As(err); !ok || e.Details["field"] != "lines" ||
		!strings.HasPrefix(e.Message, "The lines come to $2,600.10 with their tax") {
		t.Fatalf("changed: %v, want it refused", err)
	}
	other := w.customer(t, "Juniper Bakery", "Burlington", "USD")
	in.Customer, in.Lines[0].Quantity = other.Slug, 30000
	_, err = w.bills.Change(t.Context(), w.as("sam"), rest.ID, in)
	if e, ok := apierr.As(err); !ok || e.Details["field"] != "customer" {
		t.Fatalf("moved: %v, want it refused", err)
	}

	moved("NY")
	_, err = w.bills.Send(t.Context(), w.as("sam"), rest.ID, invoices.SendInput{
		To: []string{"owner@northwind-cycles.example"}, Subject: "Your invoice", Message: "Thanks.",
	})
	if e, ok := apierr.As(err); !ok || e.Details["field"] != "lines" {
		t.Fatalf("sent: %v, want it refused", err)
	}
}

// What is not approved, or has nothing left to invoice once, has no rest to
// draft; nor has a quote whose customer was archived since, or is billed in
// another currency now.
func TestInvoicingTheRestIsRefused(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	waiting := w.offered(t, c, nil)
	monthly := w.offered(t, c, func(in *quotes.Input) { in.Lines = in.Lines[2:] })
	w.approve(t, monthly.Number, yes)
	billed := w.offered(t, c, func(in *quotes.Input) { in.OneTimeAs = models.QuoteOnceSubscription })
	w.approve(t, billed.Number, yes)
	invoiced := w.offered(t, c, nil)
	w.approve(t, invoiced.Number, yes)
	gone := w.customer(t, "Juniper Bakery", "Burlington", "USD")
	archived := w.deposited(t, gone, 25)
	euros := w.customer(t, "Harbor Dental", "Burlington", "USD")
	moved := w.deposited(t, euros, 25)
	if err := w.db.Model(&models.Customer{}).Where("id = ?", gone.ID).Update("archived_at", now).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&models.Customer{}).Where("id = ?", euros.ID).Update("currency", "EUR").Error; err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		quote models.Quote
		says  string
	}{
		{"not approved", waiting, " is not approved: what it bills once is invoiced once it is."},
		{"billing nothing once", monthly, " bills nothing once."},
		{"billed with its subscription", billed, "'s one-time part is billed with its subscription."},
		{"invoiced as it was approved", invoiced, "'s one-time part is invoiced already."},
		{"for a customer archived", archived, "Juniper Bakery is archived"},
		{"in another currency", moved, "Harbor Dental is billed in EUR now, and "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := w.svc.InvoiceRest(t.Context(), w.as("sam"), tt.quote.Number)
			if e, ok := apierr.As(err); !ok || e.Status != http.StatusConflict || !strings.Contains(e.Message, tt.says) {
				t.Fatalf("got %v, want it refused saying %q", err, tt.says)
			}
		})
	}
}

// When the database fails as the rest is drafted, nothing is drafted, and
// the failure is the server's; so it is as the deposit it takes off is
// named on its pages and its PDF.
func TestWhenTheDatabaseFailsInvoicingTheRest(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	q := w.deposited(t, c, 25)
	tests := []struct {
		name  string
		fault testsupport.Fault
		want  string
	}{
		{"finding the quote", testsupport.Fault{Op: testsupport.Query, Table: "quotes"}, "find quote"},
		{"reading its invoices", testsupport.Fault{Op: testsupport.Query, Table: "invoices"},
			"read the invoices the quote started"},
		{"finding its customer", testsupport.Fault{Op: testsupport.Query, Table: "customers"},
			"find the quote's customer"},
		{"reading its lines", testsupport.Fault{Op: testsupport.Query, Table: "quote_lines"}, "read the quote's lines"},
		{"drafting it", testsupport.Fault{Op: testsupport.Create, Table: "invoices"}, "draft the rest of the quote"},
		{"recording it", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, "record"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, w.db, tt.fault)
			_, err := w.svc.InvoiceRest(t.Context(), w.as("sam"), q.Number)
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want the failure to %s", err, tt.want)
			}
		})
	}
	var drafted int64
	w.db.Model(&models.Invoice{}).Where("quote_id = ? AND quote_part = ?", q.ID, models.QuotePartOneTime).
		Count(&drafted)
	if drafted != 0 {
		t.Fatalf("%d drafted, want none", drafted)
	}

	t.Run("reading the page", func(t *testing.T) {
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "quote_decisions"})
		if _, err := w.svc.InvoiceRest(t.Context(), w.as("sam"), q.Number); !errors.Is(err, testsupport.ErrInjected) {
			t.Fatalf("got %v, want the failure to read the page", err)
		}
	})
	t.Run("reading the sends its drafts wait for", func(t *testing.T) {
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "scheduled_sends"})
		_, err := w.svc.Page(t.Context(), q.Number)
		if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "read the sends the quote's drafts") {
			t.Fatalf("got %v, want the failure to read the sends", err)
		}
	})
	rest := w.part(t, q.ID, models.QuotePartOneTime)
	named := testsupport.Fault{Op: testsupport.Query, Table: "invoices", After: 1}
	t.Run("naming the deposit on the draft", func(t *testing.T) {
		testsupport.Fail(t, w.db, named)
		if _, err := w.bills.Get(t.Context(), rest.ID); !errors.Is(err, testsupport.ErrInjected) {
			t.Fatalf("got %v, want the failure to find the deposit", err)
		}
	})
	sent, err := w.bills.Send(t.Context(), w.as("sam"), rest.ID, invoices.SendInput{
		To: []string{"owner@northwind-cycles.example"}, Subject: "Your invoice", Message: "Thanks.",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Run("naming the deposit on the PDF", func(t *testing.T) {
		testsupport.Fail(t, w.db, named)
		if _, err := w.bills.Attachment(t.Context(), models.LinkInvoice, rest.ID); !errors.Is(err,
			testsupport.ErrInjected) {
			t.Fatalf("got %v, want the failure to find the deposit", err)
		}
	})
	t.Run("naming the deposit in the portal", func(t *testing.T) {
		testsupport.Fail(t, w.db, named)
		if _, err := w.bills.PortalInvoice(t.Context(), c, *sent.Invoice.Number); !errors.Is(err,
			testsupport.ErrInjected) {
			t.Fatalf("got %v, want the failure to find the deposit", err)
		}
	})
}
