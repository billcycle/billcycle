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
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/testsupport"
)

// methodBody is a saved card or bank account as the portal shows it.
type methodBody struct {
	ID       uint64    `json:"id"`
	Method   string    `json:"method"`
	Brand    string    `json:"brand"`
	Bank     string    `json:"bank"`
	Last4    string    `json:"last4"`
	ExpMonth int       `json:"exp_month"`
	ExpYear  int       `json:"exp_year"`
	SavedAt  time.Time `json:"saved_at"`
}

// methodsBody is what Payment methods shows.
type methodsBody struct {
	Saved          []methodBody `json:"saved"`
	Ready          bool         `json:"ready"`
	Provider       string       `json:"provider"`
	PublishableKey string       `json:"publishable_key"`
	Currency       string       `json:"currency"`
	Methods        []string     `json:"methods"`
	CardFee        struct {
		Percent float64 `json:"percent"`
		Fixed   int64   `json:"fixed"`
	} `json:"card_fee"`
	CardFees int64 `json:"card_fees"`
}

// methodsPath is where a customer's saved methods are.
const methodsPath = "/api/v1/portal/payment-methods"

// shownAs is what each of ms shows, the first first.
func shownAs(ms []methodBody) []string {
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		if m.Method == models.MethodBankAccount {
			out = append(out, m.Bank+" ••"+m.Last4)
			continue
		}
		out = append(out, m.Brand+" ••"+m.Last4)
	}
	return out
}

// A signed-in customer saves a card and a bank account on Payment methods,
// which lists them, the newest first, with what saving another takes; pays
// an invoice with the saved card on the Pay page, which offers both; replaces
// the card with another; and removes the bank account. Their card fees this
// year are what the saved card's payment cost them.
func TestSavingPaymentMethodsInThePortal(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	sent := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
		body: map[string]any{"card_fee": true, "card_fee_percent": 3}}), http.StatusOK, "")
	methods := func() methodsBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: methodsPath, cookie: kestrel})
		expect(t, rec, http.StatusOK, "")
		return decode[methodsBody](t, rec)
	}
	save := func(body map[string]any) methodBody {
		t.Helper()
		rec := a.do(request{method: http.MethodPost, path: methodsPath, cookie: kestrel, body: body})
		expect(t, rec, http.StatusCreated, "")
		return decode[methodBody](t, rec)
	}

	if got := methods(); len(got.Saved) != 0 || !got.Ready || got.Provider != devpay.Name || got.Currency != "USD" ||
		!slices.Equal(got.Methods, []string{models.MethodCard, models.MethodPayPal, models.MethodBankAccount}) ||
		got.CardFee.Percent != 3 ||
		got.CardFees != 0 {
		t.Fatalf("before anything is saved: %+v", got)
	}
	visa := save(map[string]any{"method": models.MethodCard, "token": devpay.Token(cardPays, 12, 2030)})
	if visa.ID == 0 || visa.Method != models.MethodCard || visa.Brand != "visa" || visa.Last4 != "4242" ||
		visa.ExpMonth != 12 || visa.ExpYear != 2030 || visa.SavedAt.IsZero() {
		t.Fatalf("saved %+v", visa)
	}
	acct := save(map[string]any{"method": models.MethodBankAccount, "token": devpay.BankToken("110000000", "000123456789")})
	if acct.Method != models.MethodBankAccount || acct.Bank != "TEST BANK" || acct.Last4 != "6789" || acct.Brand != "" {
		t.Fatalf("saved %+v", acct)
	}
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/pay", cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Saved []methodBody `json:"saved"`
	}](t, rec); !slices.Equal(shownAs(got.Saved), []string{"TEST BANK ••6789", "visa ••4242"}) {
		t.Fatalf("Pay offers %+v", got.Saved)
	}

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel,
		body: map[string]any{"invoices": []string{sent.Number}, "amount": 0, "saved": visa.ID}})
	expect(t, rec, http.StatusCreated, "")
	if got := decode[triedBody](t, rec); got.Status != models.TrySucceeded || got.Number != payNumber("0001") {
		t.Fatalf("paid with the saved card: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/payments/" + payNumber("0001"), cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	paid := decode[paidBody](t, rec)
	if paid.Card != "visa" || paid.Last4 != "4242" || paid.Fee == 0 {
		t.Fatalf("the payment: %s", rec.Body)
	}
	if got := methods(); got.CardFees != paid.Fee {
		t.Errorf("card fees this year %d, want %d", got.CardFees, paid.Fee)
	}

	save(map[string]any{
		"method": models.MethodCard, "token": devpay.Token("5555555555554444", 1, 2031), "replaces": visa.ID,
	})
	if got := methods(); !slices.Equal(shownAs(got.Saved), []string{"mastercard ••4444", "TEST BANK ••6789"}) {
		t.Fatalf("after replacing the card: %v", shownAs(got.Saved))
	}
	remove := func(id string) *httptest.ResponseRecorder {
		return a.do(request{method: http.MethodDelete, path: methodsPath + "/" + id, cookie: kestrel})
	}
	expect(t, remove(strconv.FormatUint(acct.ID, 10)), http.StatusNoContent, "")
	expect(t, remove(strconv.FormatUint(acct.ID, 10)), http.StatusNotFound, "not_found")
	expect(t, remove("nothing"), http.StatusBadRequest, "bad_request")
	if got := methods(); !slices.Equal(shownAs(got.Saved), []string{"mastercard ••4444"}) {
		t.Fatalf("after removing the bank account: %v", shownAs(got.Saved))
	}
}

// What a customer sends that is no request is refused before anything is
// asked of the provider or the database: saving a method, finishing the
// saving of one, and using their account credit. A database that fails
// reading their saved methods is a failure, said as one.
func TestPaymentMethodsAndCreditRefusedInThePortal(t *testing.T) {
	a := standIn(t)
	billing(t, a)
	kestrel := a.kestrelSignedIn()
	for _, tt := range []struct{ name, path string }{
		{"saving a method", methodsPath},
		{"finishing the saving of one", methodsPath + "/setups/seti_dev_1"},
		{"using account credit", "/api/v1/portal/payments/credit"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodPost, path: tt.path, cookie: kestrel, raw: []byte("{")}),
				http.StatusUnprocessableEntity, "validation_failed")
		})
	}
	if n := a.rows(&models.PaymentMethod{}); n != 0 {
		t.Errorf("%d methods saved", n)
	}

	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"})
	failed(t, a.do(request{method: http.MethodGet, path: methodsPath, cookie: kestrel}))
}

// A card whose bank wants it approved is refused with what the page opens
// the bank's window with, and saved once the customer approves it there and
// the page asks again, however often; refused by the bank, it is not saved,
// in the bank's words. A setup that is not the customer's is not found, and
// a card the bank declines is refused with its code.
func TestApprovingACardSavedInThePortal(t *testing.T) {
	a := standIn(t)
	billing(t, a)
	kestrel := a.kestrelSignedIn()
	start := func(number string) (secret, setup string) {
		t.Helper()
		rec := a.do(request{method: http.MethodPost, path: methodsPath, cookie: kestrel,
			body: map[string]any{"method": models.MethodCard, "token": devpay.Token(number, 12, 2030)}})
		expect(t, rec, http.StatusPaymentRequired, "payment_requires_action")
		e := decode[errorBody](t, rec)
		secret, _ = e.Details["client_secret"].(string)
		setup, _ = e.Details["setup"].(string)
		if e.Error != "Your bank wants you to approve this card." || secret == "" || setup == "" {
			t.Fatalf("waiting for the bank: %s", rec.Body)
		}
		return secret, setup
	}
	bank := func(secret string, approve bool) {
		t.Helper()
		expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/dev/authentications",
			body: map[string]any{"client_secret": secret, "approve": approve}}), http.StatusNoContent, "")
	}
	back := func(setup string) *httptest.ResponseRecorder {
		return a.do(request{method: http.MethodPost, path: methodsPath + "/setups/" + setup, cookie: kestrel,
			body: map[string]any{"replaces": 0}})
	}

	secret, setup := start(cardApproves)
	bank(secret, true)
	rec := back(setup)
	expect(t, rec, http.StatusOK, "")
	approved := decode[methodBody](t, rec)
	if approved.Brand != "visa" || approved.Last4 != "3155" {
		t.Fatalf("approved: %s", rec.Body)
	}
	rec = back(setup)
	expect(t, rec, http.StatusOK, "")
	if again := decode[methodBody](t, rec); again.ID != approved.ID {
		t.Fatalf("asked again: %s", rec.Body)
	}

	secret, setup = start("4000002760003184")
	bank(secret, false)
	rec = back(setup)
	expect(t, rec, http.StatusPaymentRequired, "payment_failed")
	if e := decode[errorBody](t, rec); e.Details["code"] != "payment_intent_authentication_failure" {
		t.Fatalf("refused: %s", rec.Body)
	}
	expect(t, back("seti_dev_nothing"), http.StatusNotFound, "not_found")

	rec = a.do(request{method: http.MethodPost, path: methodsPath, cookie: kestrel,
		body: map[string]any{"method": models.MethodCard, "token": devpay.Token(cardDeclined, 12, 2030)}})
	expect(t, rec, http.StatusPaymentRequired, "payment_failed")
	if e := decode[errorBody](t, rec); e.Error != "Your card was declined. Nothing was saved." ||
		e.Details["code"] != "card_declined" {
		t.Fatalf("declined: %s", rec.Body)
	}
	if n := a.rows(&models.PaymentMethod{}); n != 1 {
		t.Errorf("%d saved, want the approved card alone", n)
	}
}

// Staff viewing the portal as the customer see their saved methods, and save
// and remove none; nobody signed in sees nothing.
func TestPaymentMethodsWhileStaffViewThePortal(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	rec := a.do(request{method: http.MethodPost, path: methodsPath, cookie: kestrel,
		body: map[string]any{"method": models.MethodCard, "token": devpay.Token(cardPays, 12, 2030)}})
	expect(t, rec, http.StatusCreated, "")
	visa := decode[methodBody](t, rec)
	view := a.view(sam, "kestrel-law")

	rec = a.do(request{method: http.MethodGet, path: methodsPath, cookie: view})
	expect(t, rec, http.StatusOK, "")
	if got := decode[methodsBody](t, rec); len(got.Saved) != 1 {
		t.Fatalf("the view shows %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPost, path: methodsPath, cookie: view,
		body: map[string]any{"method": models.MethodCard, "token": devpay.Token(cardPays, 12, 2030)}}),
		http.StatusForbidden, "viewing_only")
	expect(t, a.do(request{method: http.MethodPost, path: methodsPath + "/setups/seti_dev_any", cookie: view,
		body: map[string]any{}}), http.StatusForbidden, "viewing_only")
	expect(t, a.do(request{method: http.MethodDelete, path: methodsPath + "/" + strconv.FormatUint(visa.ID, 10),
		cookie: view}), http.StatusForbidden, "viewing_only")
	expect(t, a.do(request{method: http.MethodGet, path: methodsPath}), http.StatusUnauthorized, "")
	if n := a.rows(&models.PaymentMethod{}); n != 1 {
		t.Errorf("%d saved, want the one", n)
	}
}
