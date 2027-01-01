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
	"net/http"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/testsupport"
)

// deposit is the draft of the deposit the quote with id asks for, as "line;
// how it was reckoned; total of quantity at price, taxed, tax; dated and due;
// to; made by; held by", or "none".
func (w *world) deposit(t *testing.T, id uint64) string {
	t.Helper()
	var found []models.Invoice
	if err := w.db.Where("quote_id = ?", id).Find(&found).Error; err != nil {
		t.Fatal(err)
	}
	switch len(found) {
	case 0:
		return "none"
	case 1:
	default:
		t.Fatalf("quote %d has %d invoices, want one", id, len(found))
	}
	d, err := w.bills.Get(t.Context(), found[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	inv := d.Invoice
	if len(d.Lines) != 1 || inv.Title != d.Lines[0].Description || inv.TermsDays != 0 ||
		inv.QuotePart != models.QuotePartDeposit {
		t.Fatalf("the deposit is %+v with %+v, want one line naming it, due on receipt", inv, d.Lines)
	}
	l := d.Lines[0]
	return fmt.Sprintf("%s; %s; %d of %d at %d, taxed %t, tax %d; %s due %s; to %s; by %s; held by %s",
		l.Description, l.Details, inv.Total, l.Quantity, l.UnitPrice, l.Taxable, inv.TaxTotal, inv.IssuedOn, inv.DueOn,
		strings.Join(inv.SendTo, " "), inv.CreatedBy, d.HeldBy)
}

// depositRow is the invoice drafting the deposit the quote with id asks for.
func (w *world) depositRow(t *testing.T, id uint64) models.Invoice {
	t.Helper()
	var inv models.Invoice
	if err := w.db.Where("quote_id = ?", id).Take(&inv).Error; err != nil {
		t.Fatal(err)
	}
	return inv
}

// The deposit a quote asks for is drafted by the save that asks for it, as
// an invoice of one untaxed line naming the quote, due on receipt and going
// where the customer's invoices go; worked out again, and dated again, by
// each later save, whoever makes it; thrown away by one that asks for none,
// and drafted again by one that asks again; and thrown away with the quote.
// Nothing of it is written to the trail, which the quote's entries tell.
func TestADepositIsKeptInStepWithItsQuote(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	in := store(c)
	in.OneTimeAs, in.DepositPercent = models.QuoteOnceDeposit, 25
	var number string
	var id uint64
	save := func(by string, edit func(*quotes.Input)) func(t *testing.T) {
		return func(t *testing.T) {
			edit(&in)
			o, err := w.svc.Change(t.Context(), w.as(by), number, in)
			if err != nil {
				t.Fatal(err)
			}
			id = o.Quote.ID
		}
	}
	to := "northwind-cycles@example.com"
	tests := []struct {
		name string
		do   func(t *testing.T)
		want string
	}{
		{"made by the save that asks for one", func(t *testing.T) {
			o := w.create(t, w.as("sam"), in)
			number, id = o.Quote.Number, o.Quote.ID
		}, "Online store, deposit; 25% of the one-time total of QUO-2026-0001; 97504 of 1000 at 97504, taxed false, " +
			"tax 0; 2026-12-08 due 2026-12-08; to " + to + "; by Sam Ortiz; held by QUO-2026-0001"},
		{"worked out again the next day by another", func(t *testing.T) {
			w.clock = now.Add(24 * time.Hour)
			save("lee", func(in *quotes.Input) { in.Title, in.DepositPercent = "Wholesale portal", 50 })(t)
		}, "Wholesale portal, deposit; 50% of the one-time total of QUO-2026-0001; 195008 of 1000 at 195008, taxed " +
			"false, tax 0; 2026-12-09 due 2026-12-09; to " + to + "; by Sam Ortiz; held by QUO-2026-0001"},
		{"left as it is by a save that changes the quote alone", func(t *testing.T) {
			before := w.depositRow(t, id)
			w.clock = now.Add(25 * time.Hour)
			save("sam", func(in *quotes.Input) { in.Note = "Prices hold for two years." })(t)
			if after := w.depositRow(t, id); !after.UpdatedAt.Equal(before.UpdatedAt) {
				t.Errorf("the deposit was written again at %v", after.UpdatedAt)
			}
		}, "Wholesale portal, deposit; 50% of the one-time total of QUO-2026-0001; 195008 of 1000 at 195008, taxed " +
			"false, tax 0; 2026-12-09 due 2026-12-09; to " + to + "; by Sam Ortiz; held by QUO-2026-0001"},
		{"thrown away by a save that asks for none",
			save("sam", func(in *quotes.Input) { in.OneTimeAs = models.QuoteOnceInvoice }), "none"},
		{"drafted again when asked again, for a quote of no title", save("lee", func(in *quotes.Input) {
			in.Title, in.OneTimeAs, in.DepositPercent = "", models.QuoteOnceDeposit, 10
		}), "Deposit on QUO-2026-0001; 10% of the one-time total of QUO-2026-0001; 39002 of 1000 at 39002, taxed " +
			"false, tax 0; 2026-12-09 due 2026-12-09; to " + to + "; by Lee Park; held by QUO-2026-0001"},
		{"thrown away with its quote", func(t *testing.T) {
			if err := w.svc.Delete(t.Context(), w.as("sam"), number); err != nil {
				t.Fatal(err)
			}
		}, "none"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.do(t)
			if got := w.deposit(t, id); got != tt.want {
				t.Errorf("the deposit is\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
	var entries int64
	if err := w.db.Model(&models.Activity{}).Where("subject_kind = ?", models.SubjectInvoice).Count(&entries).Error; err != nil {
		t.Fatal(err)
	}
	if entries != 0 {
		t.Errorf("the trail has %d entries about invoices, want none", entries)
	}
}

// Sending a quote keeps its deposit, dated the day it is sent. The morning's
// pass throws away the deposit of a quote that ran out, and leaves those of
// quotes still waiting, drafts and quotes answered; extending the quote and
// sending it again drafts it again.
func TestADepositGoesWhenItsQuoteRunsOut(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	in := store(c)
	in.OneTimeAs, in.DepositPercent = models.QuoteOnceDeposit, 25
	waiting := w.create(t, w.as("sam"), in).Quote
	lapsing := w.create(t, w.as("sam"), in).Quote
	in.ValidUntil = "2026-12-10"
	short := w.create(t, w.as("sam"), in).Quote
	drafted := w.create(t, w.as("sam"), in).Quote
	w.clock = now.Add(24 * time.Hour)
	for _, q := range []models.Quote{waiting, lapsing, short} {
		w.sent(t, q.Number, "owner@northwind.example")
	}
	if got := w.deposit(t, short.ID); !strings.Contains(got, "2026-12-09 due 2026-12-09") {
		t.Errorf("the deposit of a quote sent is %s, want it dated the day it was sent", got)
	}
	// Its email says it under the totals, as the sheet does.
	if mails := w.outbox(t); len(mails) == 0 || mails[0].Params["deposit"] != "25%, $975.04" {
		t.Errorf("the email says the deposit %v, want 25%%, $975.04", mails)
	}
	// The pass a week on finds short run out; a deposit nobody holds any
	// more stays as it is.
	w.stood(t, lapsing.Number, models.QuoteDeclined, "2026-12-10")
	w.clock = now.Add(7 * 24 * time.Hour)
	t.Run("stopped part way, it stops there", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		const name = "test:stop"
		if err := w.db.Callback().Query().After("gorm:query").Register(name, func(*gorm.DB) { cancel() }); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = w.db.Callback().Query().Remove(name) }()
		if err := w.svc.DropLapsed(ctx); !errors.Is(err, context.Canceled) {
			t.Errorf("DropLapsed = %v, want it stopped", err)
		}
	})
	if got := w.deposit(t, short.ID); got == "none" {
		t.Fatal("a pass stopped before it began threw a deposit away")
	}
	if err := w.svc.DropLapsed(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		q    models.Quote
		kept bool
	}{
		{"still waiting", waiting, true},
		{"declined", lapsing, true},
		{"ran out", short, false},
		{"a draft whose day went by", drafted, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if kept := w.deposit(t, tt.q.ID) != "none"; kept != tt.kept {
				t.Errorf("the deposit kept: %t, want %t", kept, tt.kept)
			}
		})
	}
	t.Run("drafted again by Extend and resend", func(t *testing.T) {
		send := letter("owner@northwind.example")
		send.ValidUntil = "2027-01-15"
		if _, err := w.svc.Send(t.Context(), w.as("sam"), short.Number, send); err != nil {
			t.Fatal(err)
		}
		if got := w.deposit(t, short.ID); !strings.Contains(got, "2026-12-15 due 2026-12-15") {
			t.Errorf("the deposit is %s, want it drafted again today", got)
		}
	})
}

// The deposit is held for its quote: it is not changed, thrown away, sent or
// scheduled on its own, which says where it is changed; the editor and the
// list name the quote, which they open instead. Once the quote is approved,
// it is a draft as any, which keeps the quote whose part it bills.
func TestADepositIsHeldForItsQuote(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	in := store(c)
	in.OneTimeAs, in.DepositPercent = models.QuoteOnceDeposit, 25
	q := w.create(t, w.as("sam"), in).Quote
	var inv models.Invoice
	if err := w.db.Where("quote_id = ?", q.ID).Take(&inv).Error; err != nil {
		t.Fatal(err)
	}
	ctx, sam := t.Context(), w.as("sam")
	edit := invoices.Input{Customer: c.Slug, Title: "Deposit", IssuedOn: today, Lines: []invoices.LineInput{
		{Kind: models.LineItem, Description: "Deposit", Quantity: 1000, UnitPrice: 50000},
	}}
	email := invoices.SendInput{To: []string{"owner@northwind.example"}, Subject: "Your deposit", Message: "Hi."}
	for _, tt := range []struct {
		name string
		do   func() error
	}{
		{"changed", func() error { _, err := w.bills.Change(ctx, sam, inv.ID, edit); return err }},
		{"thrown away", func() error { return w.bills.Delete(ctx, sam, inv.ID) }},
		{"sent", func() error { _, err := w.bills.Send(ctx, sam, inv.ID, email); return err }},
		{"scheduled", func() error {
			_, err := w.bills.Schedule(ctx, sam, inv.ID, invoices.ScheduleInput{SendInput: email, At: "2026-12-09T09:00"})
			return err
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.do()
			if e, ok := apierr.As(err); !ok || e.Status != http.StatusConflict ||
				!strings.Contains(e.Message, "the deposit on "+q.Number) {
				t.Errorf("got %v, want it refused, naming the quote", err)
			}
		})
	}
	t.Run("listed with its quote", func(t *testing.T) {
		list, _, err := w.bills.List(ctx, invoices.ListOptions{Status: invoices.StatusDraft, Limit: 10})
		if err != nil || len(list) != 1 || list[0].HeldBy != q.Number {
			t.Errorf("List = %+v, %v; want the deposit, held by %s", list, err, q.Number)
		}
	})
	t.Run("a draft as any once approved", func(t *testing.T) {
		w.stood(t, q.Number, models.QuoteApproved, q.ValidUntil)
		d, err := w.bills.Change(ctx, sam, inv.ID, edit)
		if err != nil || d.HeldBy != "" || d.Invoice.QuoteID == nil || *d.Invoice.QuoteID != q.ID ||
			d.Invoice.QuotePart != models.QuotePartDeposit || d.Invoice.Total != 50000 {
			t.Fatalf("Change = %+v, %v; want it changed, still billing the quote's deposit", d, err)
		}
		list, _, err := w.bills.List(ctx, invoices.ListOptions{Status: invoices.StatusDraft, Limit: 10})
		if err != nil || len(list) != 1 || list[0].HeldBy != "" {
			t.Errorf("List = %+v, %v; want the deposit held by nobody", list, err)
		}
	})
}

// A deposit the database fails to keep, find or throw away fails what kept
// it, and is not the client's fault; so does a list or a draft whose quote
// cannot be read, and the morning's pass, which says so and leaves the rest
// to go.
func TestWhenTheDatabaseFailsOnADeposit(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	in := store(c)
	in.OneTimeAs, in.DepositPercent = models.QuoteOnceDeposit, 25
	kept := w.create(t, w.as("sam"), in).Quote
	var inv models.Invoice
	if err := w.db.Where("quote_id = ?", kept.ID).Take(&inv).Error; err != nil {
		t.Fatal(err)
	}
	ctx, sam := t.Context(), w.as("sam")
	change := func(percent int) func() error {
		return func() error {
			in := in
			in.DepositPercent = percent
			_, err := w.svc.Change(ctx, sam, kept.Number, in)
			return err
		}
	}
	lapsed := func() error {
		w.clock = now.Add(60 * 24 * time.Hour)
		defer func() { w.clock = now }()
		return w.svc.DropLapsed(ctx)
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    func() error
		want  string
	}{
		{"finding it", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, change(30),
			"find the quote's deposit"},
		{"drafting it", testsupport.Fault{Op: testsupport.Create, Table: "invoices"}, func() error {
			_, err := w.svc.Create(ctx, sam, in)
			return err
		}, "draft the quote's deposit"},
		{"writing its line", testsupport.Fault{Op: testsupport.Create, Table: "invoice_lines"}, func() error {
			_, err := w.svc.Create(ctx, sam, in)
			return err
		}, "write the draft's lines"},
		{"reading its line", testsupport.Fault{Op: testsupport.Query, Table: "invoice_lines"}, change(31),
			"read the invoice's lines"},
		{"reading its taxes", testsupport.Fault{Op: testsupport.Query, Table: "invoice_taxes"}, change(32),
			"read the invoice's taxes"},
		{"keeping it", testsupport.Fault{Op: testsupport.Update, Table: "invoices"}, change(33),
			"keep the quote's deposit"},
		{"clearing its line", testsupport.Fault{Op: testsupport.Delete, Table: "invoice_lines"}, change(34),
			"clear the draft's lines"},
		{"throwing it away", testsupport.Fault{Op: testsupport.Delete, Table: "invoices"}, func() error {
			return w.svc.Delete(ctx, sam, kept.Number)
		}, "throw away the quote's deposit"},
		{"clearing it as it is thrown away", testsupport.Fault{Op: testsupport.Delete, Table: "invoice_lines"},
			func() error { return w.svc.Delete(ctx, sam, kept.Number) }, "clear the draft's lines"},
		{"reading its quote", testsupport.Fault{Op: testsupport.Query, Table: "quotes"}, func() error {
			_, err := w.bills.Get(ctx, inv.ID)
			return err
		}, "find the invoice's quote"},
		{"listing its quote", testsupport.Fault{Op: testsupport.Query, Table: "quotes"}, func() error {
			_, _, err := w.bills.List(ctx, invoices.ListOptions{Limit: 10})
			return err
		}, "find the drafts' quotes"},
		{"finding the quotes that ran out", testsupport.Fault{Op: testsupport.Query, Table: "quotes"}, lapsed,
			"find the quotes that ran out"},
		{"locking one that ran out", testsupport.Fault{Op: testsupport.Query, Table: "quotes", After: 1}, lapsed,
			"that ran out"},
		{"throwing away one that ran out", testsupport.Fault{Op: testsupport.Delete, Table: "invoices"}, lapsed,
			"throw away the quote's deposit"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if strings.Contains(tt.name, "ran out") {
				w.stood(t, kept.Number, models.QuotePending, kept.ValidUntil)
			} else {
				w.stood(t, kept.Number, models.QuoteDraft, kept.ValidUntil)
			}
			testsupport.Fail(t, w.db, tt.fault)
			err := tt.do()
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want the failure to %s", err, tt.want)
			}
			if _, ok := apierr.As(err); ok {
				t.Errorf("the failure %v reads as the client's fault", err)
			}
		})
	}
}
