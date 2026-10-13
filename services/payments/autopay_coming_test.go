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

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/testsupport"
)

// Autopay's next try is the soonest of the days set on the invoices it waits
// to charge or is retrying, and of the day it charges a run to come; a day
// gone by is today's. An invoice of a customer whose autopay is off, of a
// subscription it no longer charges, one with no try left, one paid, and
// one a bank payment is clearing for all of, have none: autopay will not
// try them.
func TestAutopaysNextTry(t *testing.T) {
	// The world's invoice waits to be charged today, 2026-12-08, and the days
	// after a declined try are 3, 7 and 14.
	invoice := func(values map[string]any) func(*testing.T, *world, models.Customer, models.Invoice) {
		return func(t *testing.T, w *world, _ models.Customer, inv models.Invoice) {
			if err := w.db.Model(&inv).Updates(values).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	retrying := func(tries int) map[string]any {
		return map[string]any{
			"autopay_state": models.AutopayRetrying, "autopay_tries": tries, "autopay_first_on": "2026-12-08",
			"autopay_last_on": "2026-12-08",
		}
	}
	tests := []struct {
		name   string
		change func(*testing.T, *world, models.Customer, models.Invoice)
		coming coming
		want   string
	}{
		{"an invoice waiting for today", nil, coming{}, "2026-12-08"},
		{"an invoice waiting for its day", invoice(map[string]any{"autopay_on": "2026-12-20"}), coming{}, "2026-12-20"},
		{"a day gone by", invoice(map[string]any{"autopay_on": "2026-12-01"}), coming{}, "2026-12-08"},
		{"an invoice autopay is retrying", invoice(retrying(1)), coming{}, "2026-12-11"},
		{"a run to come charged sooner", invoice(map[string]any{"autopay_on": "2026-12-20"}),
			coming{first: "2026-12-10"}, "2026-12-10"},
		{"a run to come charged later", invoice(map[string]any{"autopay_on": "2026-12-20"}),
			coming{first: "2027-01-01"}, "2026-12-20"},
		{"a run to come alone", invoice(map[string]any{"autopay_state": models.AutopayCharged}),
			coming{first: "2027-01-01"}, "2027-01-01"},
		{"no try left", invoice(retrying(4)), coming{}, ""},
		{"an invoice paid", invoice(map[string]any{"status": models.InvoicePaid}), coming{}, ""},
		{"a bank payment clearing for all of it", invoice(map[string]any{"amount_clearing": 125000}), coming{}, ""},
		{"a subscription autopay no longer charges", func(t *testing.T, w *world, _ models.Customer, inv models.Invoice) {
			if err := w.db.Model(&models.Subscription{}).Where("id = ?", *inv.SubscriptionID).
				Update("charge_itself", false).Error; err != nil {
				t.Fatal(err)
			}
		}, coming{}, ""},
		{"a customer whose autopay is off", func(t *testing.T, w *world, c models.Customer, _ models.Invoice) {
			if err := w.db.Model(&c).Update("autopay", models.AutopayOff).Error; err != nil {
				t.Fatal(err)
			}
		}, coming{}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			svc, harbor, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardPays))
			if tt.change != nil {
				tt.change(t, w, harbor, inv)
			}
			svc.ChargeWith(payments.Charging{Coming: tt.coming})
			got, err := svc.NextTry(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// Autopay's next try that cannot be read fails, saying what was being done.
func TestAutopaysNextTryThatFails(t *testing.T) {
	trouble := errors.New("the runs could not be read")
	tests := []struct {
		name   string
		fault  *testsupport.Fault
		coming coming
		says   string
	}{
		{"the invoices", &testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, coming{},
			"find the invoices autopay charges"},
		{"their customers", &testsupport.Fault{Op: testsupport.Query, Table: "customers"}, coming{},
			"find the customers autopay charges"},
		{"the methods", &testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"}, coming{},
			"find the method autopay charges"},
		{"the runs to come", nil, coming{firstErr: trouble}, trouble.Error()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			svc, _, _, _ := w.autopaid(t, stand(), models.MethodCard, card(cardPays))
			svc.ChargeWith(payments.Charging{Coming: tt.coming})
			if tt.fault != nil {
				testsupport.Fail(t, w.db, *tt.fault)
			}
			if _, err := svc.NextTry(t.Context()); err == nil || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
			}
		})
	}
}
