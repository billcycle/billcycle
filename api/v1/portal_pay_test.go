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

package v1_test

import (
	"net/http"
	"reflect"
	"testing"

	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/testsupport"
)

// payBody is what the portal's Pay page starts from.
type payBody struct {
	Ready          bool   `json:"ready"`
	Provider       string `json:"provider"`
	PublishableKey string `json:"publishable_key"`
	Currency       string `json:"currency"`
	Owed           int64  `json:"owed"`
	Invoices       []struct {
		Number string `json:"number"`
		Title  string `json:"title"`
		DueOn  string `json:"due_on"`
		Owed   int64  `json:"owed"`
	} `json:"invoices"`
	Methods []string `json:"methods"`
	CardFee struct {
		Percent float64 `json:"percent"`
		Fixed   int64   `json:"fixed"`
		Wording string  `json:"wording"`
	} `json:"card_fee"`
	Least int64 `json:"least"`
}

// A customer's contact sees what they owe and may pay online, how, and what a
// card costs them more, before anything is charged; whether the provider
// takes payments yet; and only with a portal session.
func TestWhatTheCustomerCanPayOnline(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	cookie := a.kestrelSignedIn()

	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/pay"}), http.StatusUnauthorized, "")

	// Nothing sent yet, Stripe's keys not saved, and Settings › Payments as it
	// starts: cards and bank accounts, no fee, all of it paid at once. Bank
	// accounts are not taken online yet, so cards alone are offered.
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/pay", cookie: cookie})
	expect(t, rec, http.StatusOK, "")
	fresh := decode[payBody](t, rec)
	if fresh.Ready || fresh.Provider != "stripe" || fresh.Currency != "USD" || fresh.Owed != 0 ||
		fresh.Invoices == nil || len(fresh.Invoices) != 0 || !reflect.DeepEqual(fresh.Methods, []string{"card"}) ||
		fresh.CardFee.Percent != 0 || fresh.Least != 0 {
		t.Fatalf("before anything is sent: %s", rec.Body)
	}

	// An invoice sent, a fee and part payments turned on, and a provider
	// taking payments.
	sent := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
		body: map[string]any{
			"card_fee": true, "card_fee_percent": 2.9, "card_fee_fixed": 30, "part_payments": true,
			"part_payment_least": 5000, "offer_bank_accounts": false,
		}}), http.StatusOK, "")
	a.online.Set(devpay.New(devpay.Options{}, testsupport.Logger()))
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/pay", cookie: cookie})
	expect(t, rec, http.StatusOK, "")
	got := decode[payBody](t, rec)
	if !got.Ready || got.Owed != sent.Balance || len(got.Invoices) != 1 || got.Invoices[0].Number != sent.Number ||
		got.Invoices[0].Title != sent.Title || got.Invoices[0].DueOn != sent.DueOn ||
		got.Invoices[0].Owed != sent.Balance || !reflect.DeepEqual(got.Methods, []string{"card"}) ||
		got.CardFee.Percent != 2.9 || got.CardFee.Fixed != 30 || got.CardFee.Wording != "" || got.Least != 5000 ||
		got.PublishableKey != "" {
		t.Fatalf("with an invoice sent and a provider: %s", rec.Body)
	}

	// Invoices that cannot be read are the server's fault, and said so.
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "invoices"})
	failed(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/pay", cookie: cookie}))
}
