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

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// rest drafts, as Sam, in a transaction of its own as Invoice the rest does,
// the rest of a quote for c: a month's website care, taxed, less a deposit
// of $100.00.
func (w *world) rest(t *testing.T, c *models.Customer) (*models.Invoice, error) {
	t.Helper()
	var inv *models.Invoice
	err := db.WithTx(t.Context(), w.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var err error
		inv, err = w.svc.DraftRest(t.Context(), tx, sam, *c, invoices.Rest{
			Quote: 7, QuoteNumber: "QUO-2026-0091", Name: "Website care and setup", TermsDays: 30,
			Lines: careRun().Lines, Deposit: 10000,
		})
		return err
	})
	return inv, err
}

// The rest of a quote is drafted with its lines taxed today, less the
// deposit, by whoever drafted it, and sent by nobody until they do.
func TestTheRestOfAQuote(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	c := w.kestrel(t)
	inv, err := w.rest(t, c)
	if err != nil {
		t.Fatal(err)
	}
	if inv.Subtotal != 50000 || inv.TaxTotal != 3500 || inv.Deposit != 10000 || inv.Total != 43500 ||
		inv.CreatedBy != "Sam Ortiz" || inv.QuoteID == nil || *inv.QuoteID != 7 ||
		inv.QuotePart != models.QuotePartOneTime || inv.SubscriptionID != nil || inv.DueOn != "2027-01-07" {
		t.Fatalf("the rest: %+v", inv)
	}
	if got := w.scheduled(t); len(got) != 0 {
		t.Fatalf("scheduled %+v, want it left to send", got)
	}
}

// The rest of a quote, failed at each statement it sends, is an error that
// says what was being done, and leaves nothing made.
func TestTheRestOfAQuoteThatFails(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"its tax", testsupport.Fault{Op: testsupport.Query, Table: "tax_regions"}, "read the taxes there"},
		{"its lines", testsupport.Fault{Op: testsupport.Create, Table: "invoice_lines"}, "write the draft's lines"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.vermont(t)
			c := w.kestrel(t)
			before := w.snapshot(t)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				_, err := w.rest(t, c)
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
