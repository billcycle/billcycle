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
