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
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// payPage and methodsPage are the portal's Pay and Payment methods pages,
// which a bank's own approval page sends the customer back to, and subsPage
// its Subscriptions, under which PayPal's page sends a customer back to the
// subscription they saved an account for autopay on.
const (
	payPage     = "https://billing.example/pay"
	methodsPage = "https://billing.example/payment-methods"
	subsPage    = "https://billing.example/subscriptions"
)

// paying is a world whose payment service takes payments online, through
// prov, with Settings › Payments offering cards and bank accounts, a card
// fee of 3% and 30¢, and parts of $50.00 or more.
func paying(t *testing.T, w *world, prov payments.Online) *payments.Service {
	t.Helper()
	w.rules.v.Payments = settings.Payments{
		OfferCards: true, OfferBankAccounts: true, CardFee: true, CardFeePercent: 3, CardFeeFixed: 30,
		PartPayments: true, PartPaymentLeast: 5000,
	}
	return payments.New(w.db, w.rules, w.counts, w.receipts,
		payments.Options{
			Cards: prov, PayPage: payPage, MethodsPage: methodsPage, Now: func() time.Time { return w.clock },
		}, testsupport.Logger())
}

// tryOf is what was written down for the try with reference ref: the try,
// and how much of it is for each invoice, by the invoice's ID.
func (w *world) tryOf(t *testing.T, ref string) (models.PaymentTry, map[uint64]int64) {
	t.Helper()
	var try models.PaymentTry
	if err := w.db.Where("reference = ?", ref).Take(&try).Error; err != nil {
		t.Fatal(err)
	}
	var rows []models.PaymentTryInvoice
	if err := w.db.Where("try_id = ?", try.ID).Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	shares := make(map[uint64]int64, len(rows))
	for _, r := range rows {
		shares[r.InvoiceID] = r.Amount
	}
	return try, shares
}

// A try is written down before the provider is asked: for all that is owed
// or a part, shared out soonest due first, with the fee a card costs worked
// out by the server, and none for a bank account.
func TestStartingATry(t *testing.T) {
	w := newWorld(t)
	harbor := w.customer(t, "Harbor Pine Dental", "USD")
	later := w.invoice(t, harbor, "INV-2026-0435", 195750, "2027-01-02")
	sooner := w.invoice(t, harbor, "INV-2026-0406", 233730, "2026-12-18")
	if err := w.db.Model(&sooner).Update("amount_paid", 10000).Error; err != nil {
		t.Fatal(err)
	}
	svc := paying(t, w, online{name: "dev", ready: true})

	tests := []struct {
		name   string
		in     payments.Choice
		amount int64
		fee    int64
		shares map[uint64]int64
	}{
		{
			"all of both, by card",
			payments.Choice{Invoices: []string{"INV-2026-0435", " INV-2026-0406 "}, Method: " card "},
			223730 + 195750, payments.CardFee(w.rules.v.Payments, 223730+195750),
			map[uint64]int64{sooner.ID: 223730, later.ID: 195750},
		},
		{
			"all of it named by its amount",
			payments.Choice{Invoices: []string{"INV-2026-0406"}, Amount: 223730, Method: models.MethodCard},
			223730, payments.CardFee(w.rules.v.Payments, 223730), map[uint64]int64{sooner.ID: 223730},
		},
		{
			"a part, the sooner first",
			payments.Choice{Invoices: []string{"INV-2026-0435", "INV-2026-0406"}, Amount: 250000, Method: models.MethodCard},
			250000, payments.CardFee(w.rules.v.Payments, 250000), map[uint64]int64{sooner.ID: 223730, later.ID: 26270},
		},
		{
			"the least part, by card",
			payments.Choice{Invoices: []string{"INV-2026-0435", "INV-2026-0406"}, Amount: 5000, Method: models.MethodCard},
			5000, 180, map[uint64]int64{sooner.ID: 5000},
		},
		{
			"a part, from a bank account",
			payments.Choice{
				Invoices: []string{"INV-2026-0435", "INV-2026-0406"}, Amount: 250000, Method: models.MethodBankAccount,
			},
			250000, 0, map[uint64]int64{sooner.ID: 223730, later.ID: 26270},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := svc.Start(t.Context(), harbor, tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Reference) != 43 {
				t.Errorf("reference %q, want 43 characters of a random token", got.Reference)
			}
			kept, shares := w.tryOf(t, got.Reference)
			// A card's try keeps the terms its fee was worked out by: 3%, in
			// thousandths of one, and 30¢; a bank account's, none.
			method, rate, fixed := models.MethodCard, 3000, int64(30)
			if tt.in.Method == models.MethodBankAccount {
				method, rate, fixed = models.MethodBankAccount, 0, 0
			}
			want := models.PaymentTry{
				ID: got.ID, Reference: got.Reference, CustomerID: harbor.ID, Status: models.TryStarted,
				Method: method, Amount: tt.amount, Fee: tt.fee, FeeRate: rate, FeeFixed: fixed, Currency: "USD",
				Provider: "dev", CreatedAt: now, UpdatedAt: now,
			}
			if !kept.CreatedAt.Equal(now) || !kept.UpdatedAt.Equal(now) {
				t.Errorf("try made %v and changed %v, want both %v", kept.CreatedAt, kept.UpdatedAt, now)
			}
			kept.CreatedAt, kept.UpdatedAt, want.CreatedAt, want.UpdatedAt = time.Time{}, time.Time{}, time.Time{}, time.Time{}
			if !reflect.DeepEqual(kept, want) {
				t.Errorf("try kept as\n%+v, want\n%+v", kept, want)
			}
			if got.Amount != want.Amount || got.Fee != want.Fee || got.Gross() != tt.amount+tt.fee {
				t.Errorf("Start answered %d + %d, want %d + %d", got.Amount, got.Fee, want.Amount, want.Fee)
			}
			if !reflect.DeepEqual(shares, tt.shares) {
				t.Errorf("shares %v, want %v", shares, tt.shares)
			}
			// It is over before the next begins, as an invoice has one
			// payment on its way at a time.
			if err := w.db.Model(&got).Update("status", models.TryFailed).Error; err != nil {
				t.Fatal(err)
			}
		})
	}
}

// What cannot be paid is refused, saying which field is wrong, and nothing
// is written down; with no provider taking payments, nothing is tried.
func TestWhatAStartRefuses(t *testing.T) {
	w := newWorld(t)
	harbor := w.customer(t, "Harbor Pine Dental", "USD")
	w.invoice(t, harbor, "INV-2026-0406", 233730, "2026-12-18")
	paid := w.invoice(t, harbor, "INV-2026-0300", 5000, "2026-11-01")
	if err := w.db.Model(&paid).Update("status", models.InvoicePaid).Error; err != nil {
		t.Fatal(err)
	}
	euros := w.invoice(t, harbor, "INV-2026-0410", 9000, "2026-12-20")
	if err := w.db.Model(&euros).Update("currency", "EUR").Error; err != nil {
		t.Fatal(err)
	}
	other := w.customer(t, "Copperline Logistics", "USD")
	w.invoice(t, other, "INV-2026-0358", 147500, "2026-11-14")
	ready := online{name: "dev", ready: true}
	one := []string{"INV-2026-0406"}

	tests := []struct {
		name   string
		online payments.Online
		pay    func(*settings.Payments)
		in     payments.Choice
		field  string
	}{
		{"no provider", nil, nil, payments.Choice{Invoices: one, Method: models.MethodCard}, ""},
		{"a provider not ready", online{name: "stripe"}, nil, payments.Choice{Invoices: one, Method: models.MethodCard}, ""},
		{"cards not offered", ready, func(p *settings.Payments) { p.OfferCards = false },
			payments.Choice{Invoices: one, Method: models.MethodCard}, "method"},
		{"bank accounts not offered", ready, func(p *settings.Payments) { p.OfferBankAccounts = false },
			payments.Choice{Invoices: one, Method: models.MethodBankAccount}, "method"},
		{"a bank account, for an invoice in euros", ready, nil,
			payments.Choice{Invoices: []string{"INV-2026-0410"}, Method: models.MethodBankAccount}, "method"},
		{"a way paid by hand", ready, nil, payments.Choice{Invoices: one, Method: models.MethodCheck}, "method"},
		{"no invoices", ready, nil, payments.Choice{Method: models.MethodCard}, "invoices"},
		{"one twice", ready, nil,
			payments.Choice{Invoices: []string{"INV-2026-0406", "INV-2026-0406 "}, Method: models.MethodCard}, "invoices"},
		{"somebody else's", ready, nil,
			payments.Choice{Invoices: []string{"INV-2026-0406", "INV-2026-0358"}, Method: models.MethodCard}, "invoices"},
		{"a paid one", ready, nil, payments.Choice{Invoices: []string{"INV-2026-0300"}, Method: models.MethodCard}, "invoices"},
		{"two currencies", ready, nil,
			payments.Choice{Invoices: []string{"INV-2026-0406", "INV-2026-0410"}, Method: models.MethodCard}, "invoices"},
		{"less than nothing", ready, nil, payments.Choice{Invoices: one, Amount: -1, Method: models.MethodCard}, "amount"},
		{"more than is owed", ready, nil, payments.Choice{Invoices: one, Amount: 233731, Method: models.MethodCard}, "amount"},
		{"a part, where parts are off", ready, func(p *settings.Payments) { p.PartPayments = false },
			payments.Choice{Invoices: one, Amount: 100000, Method: models.MethodCard}, "amount"},
		{"less than the least", ready, nil, payments.Choice{Invoices: one, Amount: 4999, Method: models.MethodCard}, "amount"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := paying(t, w, tt.online)
			if tt.pay != nil {
				tt.pay(&w.rules.v.Payments)
			}
			_, err := svc.Start(t.Context(), harbor, tt.in)
			e, field := refusal(t, err)
			if tt.field == "" {
				if e.Status != http.StatusServiceUnavailable {
					t.Errorf("got %v, want 503", err)
				}
			} else if field != tt.field {
				t.Errorf("got %v on %q, want a refusal of %q", err, field, tt.field)
			}
			var tries int64
			if err := w.db.Model(&models.PaymentTry{}).Count(&tries).Error; err != nil || tries != 0 {
				t.Errorf("%d tries written down, %v, want none", tries, err)
			}
		})
	}
}
