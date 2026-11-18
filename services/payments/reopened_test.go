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
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/testsupport"
)

// An invoice keeps where it went while it is paid. Refunded, it is due again
// and is sent reminders, which go to nobody who was let go while it was paid:
// whoever no longer reaches the customer and had their link to it closed.
func TestAnInvoiceDueAgainGoesToNobodyLetGo(t *testing.T) {
	const (
		office = "copperline-logistics@example.com"
		gone   = "Lee@Copperline.example"
		typed  = "books@keepers.example"
	)
	type link struct {
		email  string
		closed bool
	}
	tests := []struct {
		name   string
		sendTo []string
		links  []link
		// invoicesTo is where the customer's invoices go, office unless given.
		invoicesTo []string
		amount     int64
		want       []string
	}{
		{"let go", []string{office, gone}, []link{{office, false}, {gone, true}}, nil, 147500, []string{office}},
		{"the only one it went to", []string{gone}, []link{{gone, true}}, nil, 147500, []string{office}},
		{"back among those invoices go to", []string{gone}, []link{{gone, true}},
			[]string{office, strings.ToLower(gone)}, 147500, []string{gone}},
		{"sent it again since", []string{gone}, []link{{gone, true}, {gone, false}}, nil, 147500, []string{gone}},
		{"never one of theirs", []string{office, typed}, []link{{typed, false}}, nil, 147500, []string{office, typed}},
		{"staff's own link closed", []string{gone}, []link{{"", true}}, nil, 147500, []string{gone}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Copperline Logistics", "USD")
			if tt.invoicesTo != nil {
				c.SendTo = tt.invoicesTo
				if err := w.db.Select("send_to").Updates(&c).Error; err != nil {
					t.Fatal(err)
				}
			}
			inv := w.wentTo(t, c, tt.sendTo)
			for _, l := range tt.links {
				made := models.DocumentLink{Kind: models.LinkInvoice, DocumentID: inv.ID, Email: l.email, CreatedAt: now,
					ExpiresAt: now.AddDate(0, 0, 90)}
				if l.closed {
					made.ClosedAt = &now
				}
				if err := w.db.Create(&made).Error; err != nil {
					t.Fatal(err)
				}
			}
			w.record(t, check(c, inv, 147500))
			if got := w.reread(t, inv); got.Status != models.InvoicePaid || !slices.Equal(got.SendTo, tt.sendTo) {
				t.Fatalf("paid, the invoice is %s and goes to %v", got.Status, got.SendTo)
			}
			if _, err := w.svc.Refund(t.Context(), sam, "PAY-2026-0001", payments.RefundInput{
				Amount: tt.amount, Reason: models.RefundCustomerAsked,
			}); err != nil {
				t.Fatal(err)
			}
			if got := w.reread(t, inv); got.Status != models.InvoiceDue || !slices.Equal(got.SendTo, tt.want) {
				t.Errorf("due again, the invoice is %s and goes to %v, want %v", got.Status, got.SendTo, tt.want)
			}
		})
	}
}

// wentTo adds a sent invoice of c's that went to sendTo.
func (w *world) wentTo(t *testing.T, c models.Customer, sendTo []string) models.Invoice {
	t.Helper()
	c.SendTo = sendTo
	return w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")
}

// A refund that cannot find or save where its invoice goes gives nothing
// back.
func TestAnInvoiceDueAgainWhenTheDatabaseFails(t *testing.T) {
	const gone = "lee@copperline.example"
	tests := []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"finding who was let go", testsupport.Fault{Op: testsupport.Query, Table: "document_links"},
			"find the closed links to invoice"},
		{"reading whose it is", testsupport.Fault{Op: testsupport.Query, Table: "customers"},
			"read whose invoice is due again"},
		{"finding whether they still belong", testsupport.Fault{Op: testsupport.Query, Table: "customer_people"},
			"find whether the address is still one of the customer's people's"},
		{"saving where it goes", testsupport.Fault{Op: testsupport.Update, Table: "invoices", After: 1},
			"change where the invoice due again goes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Copperline Logistics", "USD")
			inv := w.wentTo(t, c, []string{gone})
			if err := w.db.Create(&models.DocumentLink{Kind: models.LinkInvoice, DocumentID: inv.ID, Email: gone,
				CreatedAt: now, ExpiresAt: now.AddDate(0, 0, 90), ClosedAt: &now}).Error; err != nil {
				t.Fatal(err)
			}
			w.record(t, check(c, inv, 147500))
			refund := func() error {
				_, err := w.svc.Refund(t.Context(), sam, "PAY-2026-0001", payments.RefundInput{
					Amount: 147500, Reason: models.RefundCustomerAsked,
				})
				return err
			}
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				if err := refund(); !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Errorf("err = %v, want the failure, saying %q", err, tt.says)
				}
			})
			if got := w.reread(t, inv); got.Status != models.InvoicePaid || got.AmountPaid != 147500 {
				t.Errorf("the invoice = %+v, want it paid still", got)
			}
			if err := refund(); err != nil {
				t.Errorf("refunding once the database answers = %v", err)
			}
		})
	}
}
