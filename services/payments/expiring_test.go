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
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/testsupport"
)

// saved gives c a saved method of kind, kept by prov, that runs out at the
// end of month in year (both 0 for a bank account, which never does).
func (w *world) saved(t *testing.T, c models.Customer, prov, kind, brand string, month, year int) models.PaymentMethod {
	t.Helper()
	var n int64
	if err := w.db.Model(&models.PaymentMethod{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	m := models.PaymentMethod{
		CustomerID: c.ID, Provider: prov, ProviderMethod: fmt.Sprintf("pm_%d", n+1), ProviderCustomer: "cus_" + c.Slug,
		Kind: kind, CardBrand: brand, Last4: fmt.Sprintf("%04d", 4242+n), ExpMonth: month, ExpYear: year,
		SavedBy: c.Name, CreatedAt: now,
	}
	if kind == models.MethodBankAccount {
		m.CardBrand, m.BankName = "", "Ledyard Bank"
	}
	if err := w.db.Create(&m).Error; err != nil {
		t.Fatal(err)
	}
	return m
}

// The cards listed as expiring are those saved with the provider in force
// that stop working, at the end of the month printed on them, between today
// where the business is and the days given from it: soonest first, then by
// customer. A card already run out, one that lasts longer, a bank account,
// a card with no expiry, one another provider keeps, and an archived
// customer's are not among them.
func TestCardsThatExpire(t *testing.T) {
	type listed struct {
		Customer, Last4, EndsOn string
	}
	tests := []struct {
		name string
		// clock is the time it is, in UTC; the business is in New York.
		clock  time.Time
		within int
		want   []listed
	}{
		{"in the next two months", now, 62, []listed{
			{"Atlas Fabrication", "4243", "2026-12-31"},
			{"Harbor Pine Dental", "4242", "2026-12-31"},
			{"Harbor Pine Dental", "4244", "2027-01-31"},
		}},
		// 54 days from December 8 is January 31, the last day January's
		// cards work, and 53 the day before it.
		{"up to the day a month's cards end", now, 54, []listed{
			{"Atlas Fabrication", "4243", "2026-12-31"},
			{"Harbor Pine Dental", "4242", "2026-12-31"},
			{"Harbor Pine Dental", "4244", "2027-01-31"},
		}},
		{"the day before", now, 53, []listed{
			{"Atlas Fabrication", "4243", "2026-12-31"},
			{"Harbor Pine Dental", "4242", "2026-12-31"},
		}},
		// It is still December 31 in New York, where December's cards work
		// to the end of the day, as they do nowhere it is January already.
		{"today where the business is", time.Date(2027, 1, 1, 3, 0, 0, 0, time.UTC), 0, []listed{
			{"Atlas Fabrication", "4243", "2026-12-31"},
			{"Harbor Pine Dental", "4242", "2026-12-31"},
		}},
		{"and none once they have run out", time.Date(2027, 1, 1, 5, 0, 0, 0, time.UTC), 30, []listed{
			{"Harbor Pine Dental", "4244", "2027-01-31"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor := w.customer(t, "Harbor Pine Dental", "USD")
			atlas := w.customer(t, "Atlas Fabrication", "USD")
			gone := w.customer(t, "Gone Fishing", "USD")
			if err := w.db.Model(&gone).Update("archived_at", now).Error; err != nil {
				t.Fatal(err)
			}
			w.saved(t, harbor, devpay.Name, models.MethodCard, "visa", 12, 2026)
			w.saved(t, atlas, devpay.Name, models.MethodCard, "mastercard", 12, 2026)
			w.saved(t, harbor, devpay.Name, models.MethodCard, "visa", 1, 2027)
			// What is never listed: a card that runs out in February and
			// one that ran out in November, a bank account, a card the
			// provider gave no month for (which would otherwise pass for
			// the December before its year), one kept by a provider not in
			// force, and an archived customer's.
			w.saved(t, harbor, devpay.Name, models.MethodCard, "visa", 2, 2027)
			w.saved(t, atlas, devpay.Name, models.MethodCard, "amex", 11, 2026)
			w.saved(t, harbor, devpay.Name, models.MethodBankAccount, "", 0, 0)
			w.saved(t, atlas, devpay.Name, models.MethodCard, "visa", 0, 2027)
			w.saved(t, atlas, "stripe", models.MethodCard, "visa", 12, 2026)
			w.saved(t, gone, devpay.Name, models.MethodCard, "visa", 12, 2026)

			w.clock = tt.clock
			got, err := w.rebuilt(stand()).Expiring(t.Context(), tt.within)
			if err != nil {
				t.Fatal(err)
			}
			said := []listed{}
			for _, e := range got {
				if e.Method.CustomerID != e.Customer.ID {
					t.Errorf("card %d is listed with customer %d's name", e.Method.ID, e.Customer.ID)
				}
				said = append(said, listed{e.Customer.Name, e.Method.Last4, e.EndsOn})
			}
			if !reflect.DeepEqual(said, tt.want) {
				t.Errorf("listed %v, want %v", said, tt.want)
			}
		})
	}
}

// With no payment provider, no card is saved with the one in force, and
// none is listed: the list is empty rather than missing.
func TestNoCardsExpireWithoutAProvider(t *testing.T) {
	w := newWorld(t)
	harbor := w.customer(t, "Harbor Pine Dental", "USD")
	w.saved(t, harbor, devpay.Name, models.MethodCard, "visa", 12, 2026)
	got, err := w.svc.Expiring(t.Context(), 62)
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("got %v, %v, want an empty list", got, err)
	}
	// Nor with a provider, once the card has run out: its customers are not
	// looked for.
	w.clock = time.Date(2027, 3, 1, 17, 0, 0, 0, time.UTC)
	got, err = w.rebuilt(stand()).Expiring(t.Context(), 62)
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("got %v, %v, want an empty list", got, err)
	}
}

// Each read that fails is an error that says what was being read, never the
// client's fault.
func TestCardsThatExpireCannotBeRead(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		want  string
	}{
		{"the cards", testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"}, "list the saved cards that expire"},
		{"their customers", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, "find the expiring cards' customers"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor := w.customer(t, "Harbor Pine Dental", "USD")
			w.saved(t, harbor, devpay.Name, models.MethodCard, "visa", 12, 2026)
			svc := w.rebuilt(stand())
			testsupport.Fail(t, w.db, tt.fault)
			got, err := svc.Expiring(t.Context(), 62)
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.want) || got != nil {
				t.Errorf("got %v, %v, want %q wrapping the fault", got, err, tt.want)
			}
		})
	}
}
