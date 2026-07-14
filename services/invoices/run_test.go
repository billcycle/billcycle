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

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// careRun is the run on December 1 of a subscription billing website care
// each month, $500.00 and taxed, which sends itself.
func careRun() invoices.Run {
	return invoices.Run{
		Subscription: 4, Name: "Managed IT & website care", On: "2026-12-01", Month: "December", TermsDays: 15,
		Lines: []models.InvoiceLine{{
			ID: 9, InvoiceID: 3, LineNo: 1, Kind: models.LineItem, Description: "Website care, December 2026",
			Quantity: 1000, UnitPrice: 50000, Taxable: true,
		}},
		Send: true,
	}
}

// makeRun makes run's draft for c in a transaction of its own, as a
// subscription's run does.
func (w *world) makeRun(t *testing.T, svc *invoices.Service, c *models.Customer, run invoices.Run) (*models.Invoice, error) {
	t.Helper()
	var inv *models.Invoice
	err := db.WithTx(t.Context(), w.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var err error
		inv, err = svc.MakeRun(t.Context(), tx, *c, run)
		return err
	})
	return inv, err
}

// A run's draft is issued today whatever day the run was for, due on the
// run's terms and taxed by the customer's rates today; it goes to the
// customer's email when no other address is kept for their invoices. Sent
// by itself, its send waits for now, written for the number it would take,
// its subject naming the run's month, and scheduled by nobody.
func TestARunsDraft(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	c := w.kestrel(t)
	inv, err := w.makeRun(t, w.svc, c, careRun())
	if err != nil {
		t.Fatal(err)
	}
	if inv.Status != models.InvoiceDraft || inv.Number != nil || inv.IssuedOn != today || inv.DueOn != "2026-12-23" ||
		inv.RunOn == nil || *inv.RunOn != "2026-12-01" || inv.SubscriptionID == nil || *inv.SubscriptionID != 4 ||
		strings.Join(inv.SendTo, ",") != "kestrel-law@example.com" || inv.Subtotal != 50000 || inv.TaxTotal != 3500 ||
		inv.Total != 53500 || inv.CreatedBy != "BillCycle" {
		t.Fatalf("the draft: %+v", inv)
	}
	var lines []models.InvoiceLine
	if err := w.db.Where("invoice_id = ?", inv.ID).Find(&lines).Error; err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || lines[0].ID == 9 || lines[0].Amount != 50000 {
		t.Fatalf("its lines: %+v", lines)
	}
	var send models.ScheduledSend
	if err := w.db.Where("invoice_id = ?", inv.ID).Take(&send).Error; err != nil {
		t.Fatal(err)
	}
	if send.Subject != "Your December invoice" || send.WrittenFor != "INV-2026-0001" || !send.SendAt.Equal(now) ||
		strings.Join(send.SendTo, ",") != "kestrel-law@example.com" || send.ScheduledBy != "" ||
		!strings.Contains(send.Message, "INV-2026-0001") {
		t.Fatalf("its send: %+v", send)
	}
	e := w.last(t)
	if e.Action != invoices.ActionDraftMade || e.Actor != "BillCycle" || e.Details["subscription"] != "Managed IT & website care" ||
		e.Details["run_on"] != "2026-12-01" {
		t.Errorf("its trail: %+v", e)
	}

	// One kept as a draft waits for staff, to every address the
	// customer's invoices go to.
	run := careRun()
	run.Send, run.On = false, "2026-12-02"
	c.SendTo = []string{"ap@kestrel.example", "books@kestrel.example"}
	inv, err = w.makeRun(t, w.svc, c, run)
	if err != nil {
		t.Fatal(err)
	}
	var waiting int64
	if err := w.db.Model(&models.ScheduledSend{}).Where("invoice_id = ?", inv.ID).Count(&waiting).Error; err != nil {
		t.Fatal(err)
	}
	if waiting != 0 || strings.Join(inv.SendTo, ",") != "ap@kestrel.example,books@kestrel.example" {
		t.Errorf("kept as a draft: %d sends, to %v", waiting, inv.SendTo)
	}
}

// A run's draft saved in the editor stays its subscription's, for the day it
// ran, whatever the editor changed; moved to another customer, it is
// refused, as it bills its own customer's subscription.
func TestARunsDraftChanged(t *testing.T) {
	tests := []struct {
		name  string
		other bool
		field string
	}{
		{"saved", false, ""},
		{"moved to another customer", true, "customer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.vermont(t)
			c := w.kestrel(t)
			w.product(t, "design-day", "Design, one day", 120000, false)
			run := careRun()
			run.Send = false
			made, err := w.makeRun(t, w.svc, c, run)
			if err != nil {
				t.Fatal(err)
			}
			in := redesign(c)
			if tt.other {
				in.Customer = w.customer(t, "Harbor Dental", "Burlington", "VT").Slug
			}
			_, err = w.svc.Change(t.Context(), sam, made.ID, in)
			if tt.field != "" {
				if _, field := refusal(t, err); field != tt.field {
					t.Fatalf("refused on %q, want %q", field, tt.field)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			var kept models.Invoice
			if err := w.db.Take(&kept, made.ID).Error; err != nil {
				t.Fatal(err)
			}
			if kept.SubscriptionID == nil || *kept.SubscriptionID != 4 || kept.RunOn == nil ||
				*kept.RunOn != "2026-12-01" || kept.CustomerID != c.ID {
				t.Errorf("the draft kept: subscription %v, run on %v, customer %d", kept.SubscriptionID, kept.RunOn,
					kept.CustomerID)
			}
			if wantTitle := map[bool]string{false: "Website redesign", true: run.Name}[tt.other]; kept.Title != wantTitle {
				t.Errorf("title %q, want %q", kept.Title, wantTitle)
			}
		})
	}
}

// Each statement a run's draft sends, and each email word it writes, failed
// in turn, is an error that says what was being done, and leaves nothing
// made.
func TestARunsDraftThatFails(t *testing.T) {
	q := func(table string) testsupport.Fault { return testsupport.Fault{Op: testsupport.Query, Table: table} }
	create := func(table string) testsupport.Fault { return testsupport.Fault{Op: testsupport.Create, Table: table} }
	tests := []struct {
		name  string
		fault *testsupport.Fault
		words string
		says  string
		want  error
	}{
		{"its tax", new(q("tax_regions")), "", "read the state's tax", testsupport.ErrInjected},
		{"the draft", new(create("invoices")), "", "make the run's invoice", testsupport.ErrInjected},
		{"its lines", new(create("invoice_lines")), "", "write the draft's lines", testsupport.ErrInjected},
		{"its taxes", new(create("invoice_taxes")), "", "write the draft's taxes", testsupport.ErrInjected},
		{"its trail", new(create("activity")), "", "record invoices.draft_made", testsupport.ErrInjected},
		{"the number", new(q("counters")), "", "read the counts", testsupport.ErrInjected},
		{"its send", new(create("scheduled_sends")), "", "schedule the run's invoice to be sent", testsupport.ErrInjected},
		{"the email's words", nil, "default_message", "cannot be written", errUnwritten},
		{"the run's subject", nil, "run_subject", "cannot be written", errUnwritten},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.vermont(t)
			c := w.kestrel(t)
			svc := w.svc
			if tt.words != "" {
				sending := w.sending
				sending.Words = brokenWords{block: tt.words}
				svc = invoices.New(w.db, w.rules, w.taxes, sending, invoices.Options{Now: func() time.Time { return w.clock }},
					testsupport.Logger())
			}
			before := w.snapshot(t)
			t.Run("failing", func(t *testing.T) {
				if tt.fault != nil {
					testsupport.Fail(t, w.db, *tt.fault)
				}
				_, err := w.makeRun(t, svc, c, careRun())
				if !errors.Is(err, tt.want) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			var waiting int64
			if err := w.db.Model(&models.ScheduledSend{}).Count(&waiting).Error; err != nil {
				t.Fatal(err)
			}
			if after := w.snapshot(t); after != before || waiting != 0 {
				t.Errorf("the failure changed what was there (%d sends):\nbefore %s\nafter  %s", waiting, before, after)
			}
		})
	}
}

// A run Coming up lists opens its email as the run would write it now: the
// invoice as it would be made on the run's day, issued then and due on its
// terms from it, numbered as it would be now, less the account credit that
// would come off it now, to the first address it goes to, with the run's
// subject; carrying its PDF, drawn so, when Settings attach it. Nothing is
// kept, numbered or spent. A run of a day gone by is issued today, as the
// worker would make it.
func TestAComingRunsEmail(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	drawn := w.drawing()
	pay := w.credit(t, invoices.Options{})
	c := w.kestrel(t)
	credited(t, pay, c, 10000, "2026-12-01")
	run := careRun()
	run.On = "2026-12-15"
	at := time.Date(2026, 12, 15, 11, 0, 0, 0, time.UTC)

	got, err := w.svc.ComingRun(t.Context(), *c, run, at)
	if err != nil {
		t.Fatal(err)
	}
	m := got.Message
	if m.Template != "invoice" || m.To.Address != "kestrel-law@example.com" ||
		m.Params["subject"] != "Your December invoice" || m.Params["number"] != "INV-2026-0001" ||
		m.Params["credit"] != "$100.00" || m.Params["amount"] != "$435.00" || m.Params["link"] != "" ||
		got.Addresses != 1 || !got.At.Equal(at) || got.Invoice.IssuedOn != "2026-12-15" ||
		got.Invoice.DueOn != "2026-12-30" || got.Invoice.Total != 53500 || got.Attached != nil {
		t.Fatalf("the coming run's email: %+v", got)
	}

	w.rules.v.Invoicing.AttachPDF = true
	got, err = w.svc.ComingRun(t.Context(), *c, run, at)
	if err != nil {
		t.Fatal(err)
	}
	if a := drawn.asked[len(drawn.asked)-1].Invoice; got.Attached == nil || !got.Message.Document.AttachPDF ||
		a.Number == nil || *a.Number != "INV-2026-0001" || a.AmountCredit != 10000 {
		t.Fatalf("the PDF it carries: %+v, drawn from %+v", got.Attached, a)
	}
	var made int64
	if err := w.db.Model(&models.Invoice{}).Count(&made).Error; err != nil || made != 0 {
		t.Fatalf("%d invoices made (%v)", made, err)
	}
	if next, err := w.counters.NextNumber(t.Context(), "invoice"); err != nil || next != "INV-2026-0001" {
		t.Fatalf("the next number after: %q, %v", next, err)
	}
	if have := left(t, pay, c); have != 10000 {
		t.Fatalf("Coming up spent the credit: %d left", have)
	}

	run.On = "2026-12-01"
	got, err = w.svc.ComingRun(t.Context(), *c, run, at)
	if err != nil || got.Invoice.IssuedOn != today || got.Invoice.DueOn != "2026-12-23" {
		t.Fatalf("a run of a day gone by: %+v, %v", got.Invoice, err)
	}

	t.Run("the PDF not drawn", func(t *testing.T) {
		drawn.err = errors.New("out of ink")
		t.Cleanup(func() { drawn.err = nil })
		if _, err := w.svc.ComingRun(t.Context(), *c, run, at); err == nil || err.Error() != "out of ink" {
			t.Fatalf("err = %v", err)
		}
	})
	for _, tt := range []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"its tax", testsupport.Fault{Op: testsupport.Query, Table: "tax_regions"}, "read the state's tax"},
		{"the number", testsupport.Fault{Op: testsupport.Query, Table: "counters"}, "read the counts"},
		{"the account credit", testsupport.Fault{Op: testsupport.Query, Table: "payments"}, "find Kestrel Law's account credit"},
		{"who it goes to", testsupport.Fault{Op: testsupport.Query, Table: "customer_people"}, "read the customers' people"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, w.db, tt.fault)
			if _, err := w.svc.ComingRun(t.Context(), *c, run, at); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), tt.says) {
				t.Fatalf("err = %v, want one saying %q", err, tt.says)
			}
		})
	}
	t.Run("the run's subject", func(t *testing.T) {
		sending := w.sending
		sending.Words = brokenWords{block: "run_subject"}
		svc := invoices.New(w.db, w.rules, w.taxes, sending, invoices.Options{Now: func() time.Time { return w.clock }},
			testsupport.Logger())
		if _, err := svc.ComingRun(t.Context(), *c, run, at); !errors.Is(err, errUnwritten) {
			t.Fatalf("err = %v", err)
		}
	})
}
