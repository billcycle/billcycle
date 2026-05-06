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
	"fmt"
	"net/http"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/testsupport"
)

// cardShort is the stand-in provider's card that saves, and then has
// insufficient funds for every payment.
const cardShort = "4000000000009995"

// triesPath is where autopay's failed tries are.
const triesPath = "/api/v1/admin/payments/tries"

// autopayTryBody is a try autopay made at an invoice.
type autopayTryBody struct {
	Attempt int    `json:"attempt"`
	Status  string `json:"status"`
	Amount  int64  `json:"amount"`
	Card    string `json:"card"`
	Last4   string `json:"last4"`
	Code    string `json:"code"`
	Reason  string `json:"reason"`
	By      string `json:"by"`
}

// failedTryBody is a try of autopay's the bank declined, as Payments'
// Failed tab lists it.
type failedTryBody struct {
	autopayTryBody
	Invoice  string `json:"invoice"`
	Customer struct {
		Slug string `json:"slug"`
	} `json:"customer"`
	Next string `json:"next"`
}

// failedTriesBody is a page of autopay's failed tries.
type failedTriesBody struct {
	Items []failedTryBody `json:"items"`
	Total int64           `json:"total"`
}

// invoiceAutopayBody is where autopay is with an invoice, and the card
// autopay charges for its customer now.
type invoiceAutopayBody struct {
	Invoice string           `json:"invoice"`
	State   string           `json:"state"`
	On      string           `json:"on"`
	Next    string           `json:"next"`
	Of      int              `json:"of"`
	Tries   []autopayTryBody `json:"tries"`
	Method  *struct {
		Method   string `json:"method"`
		Brand    string `json:"brand"`
		Last4    string `json:"last4"`
		ExpMonth int    `json:"exp_month"`
		ExpYear  int    `json:"exp_year"`
	} `json:"method"`
	Paused bool `json:"paused"`
}

// kestrelAutopaysWith has Kestrel Law's contact save the card numbered
// number in the portal, for autopay on the issue date, in the words the
// portal showed them.
func (a *api) kestrelAutopaysWith(t *testing.T, number string) {
	t.Helper()
	kestrel := a.kestrelSignedIn()
	rec := a.do(request{method: http.MethodGet, path: autopayPath, cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	words := decode[autopayBody](t, rec).Words["either"][models.ChargeOnIssued]
	expect(t, a.do(request{method: http.MethodPost, path: methodsPath, cookie: kestrel, body: map[string]any{
		"method": models.MethodCard, "token": devpay.Token(number, 12, 2030),
		"autopay": map[string]any{"charge_on": models.ChargeOnIssued, "words": words},
	}}), http.StatusCreated, "")
}

// Staff see where autopay is with an invoice it charges, and the tries the
// bank declined, the latest first with the day of the next. Whoever may
// charge a saved card tries again now, which counts as a try, and a decline
// is refused in the bank's words; whoever may turn autopay on asks the
// customer for a new card, by email; a try now with a card that pays
// charges the invoice. A Viewer sees the tries and does neither. An invoice
// that is not there is not found, and a read that meets trouble says so.
func TestAutopayTriesThroughTheAPI(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	sent := sentDraft(t, a, sam)
	a.kestrelAutopaysWith(t, cardShort)
	if err := a.db.Model(&models.Invoice{}).Where("number = ?", sent.Number).Updates(map[string]any{
		"autopay_state": models.AutopayWaiting, "autopay_on": "2026-01-02",
	}).Error; err != nil {
		t.Fatal(err)
	}
	invoicePath := triesPath + "/" + sent.Number
	autopay := func() invoiceAutopayBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: invoicePath, cookie: kim})
		expect(t, rec, http.StatusOK, "")
		return decode[invoiceAutopayBody](t, rec)
	}
	failed := func() failedTriesBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: triesPath, cookie: kim})
		expect(t, rec, http.StatusOK, "")
		return decode[failedTriesBody](t, rec)
	}

	if got := autopay(); got.Invoice != sent.Number || got.State != models.AutopayWaiting || got.On != "2026-01-02" ||
		got.Next != "" || got.Of != 4 || len(got.Tries) != 0 || got.Paused || got.Method == nil ||
		got.Method.Method != models.MethodCard || got.Method.Brand != "visa" || got.Method.Last4 != "9995" ||
		got.Method.ExpMonth != 12 || got.Method.ExpYear != 2030 {
		t.Fatalf("waiting: %+v", got)
	}
	if got := failed(); got.Total != 0 || len(got.Items) != 0 {
		t.Fatalf("failed before a try: %+v", got)
	}

	expect(t, a.do(request{method: http.MethodPost, path: devAutopay, cookie: sam}), http.StatusOK, "")
	retrying := autopay()
	if retrying.State != models.AutopayRetrying || retrying.Next == "" || len(retrying.Tries) != 1 {
		t.Fatalf("retrying: %+v", retrying)
	}
	if first := retrying.Tries[0]; first.Attempt != 1 || first.Status != models.TryFailed || first.Card != "visa" ||
		first.Last4 != "9995" || first.Code != "insufficient_funds" ||
		first.Reason != "Your card has insufficient funds." || first.By != "" || first.Amount != sent.Total {
		t.Errorf("the first try: %+v", first)
	}

	for _, path := range []string{invoicePath, invoicePath + "/card-requests"} {
		expect(t, a.do(request{method: http.MethodPost, path: path, cookie: kim}), http.StatusForbidden, "forbidden")
	}
	expect(t, a.do(request{method: http.MethodPost, path: invoicePath, cookie: sam}), http.StatusPaymentRequired,
		"payment_failed")
	got := failed()
	if got.Total != 2 || len(got.Items) != 2 || got.Items[0].Attempt != 2 || got.Items[0].By != "Sam Ortiz" ||
		got.Items[0].Invoice != sent.Number || got.Items[0].Customer.Slug != "kestrel-law" ||
		got.Items[0].Next == "" || got.Items[1].Next != "" {
		t.Errorf("failed: %+v", got)
	}

	expect(t, a.do(request{method: http.MethodPost, path: invoicePath + "/card-requests", cookie: sam}),
		http.StatusNoContent, "")
	if n := a.rows(&models.Email{}, "template = ?", "autopay_new_card"); n != 1 {
		t.Errorf("%d emails asked for a new card", n)
	}

	visa := a.kestrelSaves(t, cardPays)
	if err := a.db.Model(&models.Customer{}).Where("slug = ?", "kestrel-law").
		Update("autopay_method_id", visa.ID).Error; err != nil {
		t.Fatal(err)
	}
	rec := a.do(request{method: http.MethodPost, path: invoicePath, cookie: sam})
	expect(t, rec, http.StatusCreated, "")
	if paid := decode[chargedBody](t, rec); paid.Status != models.TrySucceeded || paid.Payment == nil {
		t.Errorf("tried now: %s", rec.Body)
	}
	if got := autopay(); got.State != models.AutopayCharged || got.Next != "" || len(got.Tries) != 3 ||
		got.Method == nil || got.Method.Last4 != "4242" {
		t.Errorf("charged: %+v", got)
	}
	// The invoice's page says autopay charged it, and so does its payment.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/" + sent.Number, cookie: kim})
	expect(t, rec, http.StatusOK, "")
	if page := decode[sentBody](t, rec); page.Autopay != models.AutopayCharged || len(page.Payments) != 1 ||
		!page.Payments[0].Autopay {
		t.Errorf("the invoice's page: autopay %q, payments %+v", page.Autopay, page.Payments)
	}
	// Made by a subscription, its page lists the invoice as paid by autopay.
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam,
		body: careBody("kestrel-law", firstOfMonths(2))})
	expect(t, rec, http.StatusCreated, "")
	made := decode[subscriptionBody](t, rec)
	if err := a.db.Model(&models.Invoice{}).Where("number = ?", sent.Number).Updates(map[string]any{
		"subscription_id": made.ID, "run_on": "2026-01-01",
	}).Error; err != nil {
		t.Fatal(err)
	}
	rec = a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/subscriptions/%d", made.ID),
		cookie: kim})
	expect(t, rec, http.StatusOK, "")
	issued := decode[struct {
		Invoices []struct {
			Autopay  string `json:"autopay"`
			NextTry  string `json:"next_try"`
			PaidWith *struct {
				Autopay bool `json:"autopay"`
			} `json:"paid_with"`
		} `json:"invoices"`
	}](t, rec).Invoices
	if len(issued) != 1 || issued[0].Autopay != models.AutopayCharged || issued[0].NextTry != "" ||
		issued[0].PaidWith == nil || !issued[0].PaidWith.Autopay {
		t.Errorf("the subscription's page: %s", rec.Body)
	}

	for _, r := range []request{
		{method: http.MethodGet, path: triesPath + "/INV-0000", cookie: sam},
		{method: http.MethodPost, path: triesPath + "/INV-0000", cookie: sam},
		{method: http.MethodPost, path: triesPath + "/INV-0000/card-requests", cookie: sam},
	} {
		expect(t, a.do(r), http.StatusNotFound, "not_found")
	}
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "payment_tries"})
	expect(t, a.do(request{method: http.MethodGet, path: triesPath, cookie: sam}), http.StatusInternalServerError,
		"internal_error")
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "invoices"})
	expect(t, a.do(request{method: http.MethodGet, path: invoicePath, cookie: sam}), http.StatusInternalServerError,
		"internal_error")
}
