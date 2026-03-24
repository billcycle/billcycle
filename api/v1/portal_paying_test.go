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
	"reflect"
	"testing"
	"time"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/testsupport"
)

// triedBody is what came of paying online.
type triedBody struct {
	Reference string `json:"reference"`
	Status    string `json:"status"`
	Number    string `json:"number"`
}

// paidBody is a payment made online, as the page after paying reads it.
type paidBody struct {
	Number     string    `json:"number"`
	Receipt    string    `json:"receipt"`
	Status     string    `json:"status"`
	PaidAt     time.Time `json:"paid_at"`
	Method     string    `json:"method"`
	Card       string    `json:"card"`
	Last4      string    `json:"last4"`
	Amount     int64     `json:"amount"`
	Fee        int64     `json:"fee"`
	FeePercent float64   `json:"fee_percent"`
	FeeFixed   int64     `json:"fee_fixed"`
	Currency   string    `json:"currency"`
	Invoices   []struct {
		Number  string `json:"number"`
		Title   string `json:"title"`
		Amount  int64  `json:"amount"`
		Balance int64  `json:"balance"`
	} `json:"invoices"`
	ReceiptTo []string `json:"receipt_to"`
}

// The development stand-in's test cards, as Stripe's are numbered: one that
// pays, one declined, and one whose bank wants the payment approved first.
const (
	cardPays     = "4242424242424242"
	cardDeclined = "4000000000000002"
	cardApproves = "4000002500003155"
)

// standIn is the API of a development server, whose payments the stand-in
// takes, and which answers for the customer's bank with it.
func standIn(t *testing.T) *api {
	t.Helper()
	return newAPIFor(t, config.Config{App: config.AppConfig{
		PublicURL: "http://localhost:8080", MailSender: config.MailSMTP, BillingProvider: config.ProviderDev,
	}})
}

// paying is what the Pay page sends to pay all of invoice by the card
// numbered number.
func paying(invoice, number string) map[string]any {
	return map[string]any{
		"invoices": []string{invoice}, "amount": 0, "method": models.MethodCard,
		"token": devpay.Token(number, 12, 2030),
	}
}

// payNumber is the n'th payment number of the year.
func payNumber(n string) string { return "PAY-" + time.Now().UTC().Format("2006") + "-" + n }

// A signed-in customer pays an invoice online by card: the payment is made,
// numbered, with the fee Settings › Payments sets on top, worked out by the
// server; the page after paying shows what it paid, how, and where its
// receipt went; and asking after it again answers the same.
func TestPayingOnlineInThePortal(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	sent := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
		body: map[string]any{"card_fee": true, "card_fee_percent": 2.9, "card_fee_fixed": 30}}), http.StatusOK, "")

	rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel,
		body: paying(sent.Number, cardPays)})
	expect(t, rec, http.StatusCreated, "")
	tried := decode[triedBody](t, rec)
	if tried.Status != models.TrySucceeded || tried.Number != payNumber("0001") || len(tried.Reference) < 40 {
		t.Fatalf("paid: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/payments/" + tried.Number, cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	paid := decode[paidBody](t, rec)
	fee := payments.CardFee(a.settings.Current().Payments, sent.Balance)
	if paid.Number != tried.Number || paid.Receipt != "RCT"+tried.Number[3:] || paid.Status != models.PaymentSucceeded ||
		paid.Method != models.MethodCard || paid.Card != "visa" || paid.Last4 != "4242" || paid.Amount != sent.Balance ||
		paid.Fee != fee || fee == 0 || paid.FeePercent != 2.9 || paid.FeeFixed != 30 || paid.Currency != "USD" ||
		len(paid.Invoices) != 1 || paid.Invoices[0].Number != sent.Number || paid.Invoices[0].Title != sent.Title ||
		paid.Invoices[0].Amount != sent.Balance || paid.Invoices[0].Balance != 0 ||
		!reflect.DeepEqual(paid.ReceiptTo, []string{"billing@kestrel.example"}) ||
		time.Since(paid.PaidAt) > time.Minute {
		t.Fatalf("the page after paying: %s", rec.Body)
	}

	// The page asks again, as it does after a bank's approval: the payment
	// it became, without paying again.
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments/" + tried.Reference + "/returns",
		cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	if again := decode[triedBody](t, rec); again != tried {
		t.Fatalf("asked again: %s, want %+v", rec.Body, tried)
	}
	if n := a.rows(&models.Payment{}); n != 1 {
		t.Fatalf("%d payments, want the one", n)
	}
}

// A card the bank declines is refused in the bank's words, with its code for
// the page to say it plainly and the payment's reference; nothing is charged,
// and the try is kept with why.
func TestADeclinedCardInThePortal(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	sent := sentDraft(t, a, sam)

	rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel,
		body: paying(sent.Number, cardDeclined)})
	expect(t, rec, http.StatusPaymentRequired, "payment_failed")
	e := decode[errorBody](t, rec)
	ref, _ := e.Details["reference"].(string)
	if e.Error != "Your card was declined. Nothing was charged." || e.Details["code"] != "card_declined" || ref == "" {
		t.Fatalf("declined: %s", rec.Body)
	}
	if a.rows(&models.Payment{}) != 0 || a.rows(&models.PaymentTry{}, "reference = ? AND status = ?", ref, models.TryFailed) != 1 {
		t.Fatal("a declined card made a payment, or its try was not kept as failed")
	}
	// Asking after it again says the same.
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments/" + ref + "/returns", cookie: kestrel}),
		http.StatusPaymentRequired, "payment_failed")
}

// A card whose bank wants the payment approved is refused with what the
// page opens the bank's window with; the stand-in's bank approves it, or
// refuses it, with no sign-in; and the page then asks after the payment,
// which went through, or failed.
func TestApprovingAPaymentInThePortal(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	first, second := sentDraft(t, a, sam), sentDraft(t, a, sam)

	// approval is a payment of invoice waiting for the bank: its client
	// secret and reference.
	approval := func(invoice string) (secret, ref string) {
		t.Helper()
		rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel,
			body: paying(invoice, cardApproves)})
		expect(t, rec, http.StatusPaymentRequired, "payment_requires_action")
		e := decode[errorBody](t, rec)
		secret, _ = e.Details["client_secret"].(string)
		ref, _ = e.Details["reference"].(string)
		if e.Error != "Your bank wants you to approve this payment." || secret == "" || ref == "" {
			t.Fatalf("waiting for the bank: %s", rec.Body)
		}
		return secret, ref
	}
	bank := func(secret string, approve bool) *httptest.ResponseRecorder {
		return a.do(request{method: http.MethodPost, path: "/api/v1/dev/authentications",
			body: map[string]any{"client_secret": secret, "approve": approve}})
	}
	back := func(ref string) *httptest.ResponseRecorder {
		return a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments/" + ref + "/returns", cookie: kestrel})
	}

	secret, ref := approval(first.Number)
	expect(t, bank(secret, true), http.StatusNoContent, "")
	rec := back(ref)
	expect(t, rec, http.StatusOK, "")
	if got := decode[triedBody](t, rec); got.Status != models.TrySucceeded || got.Number != payNumber("0001") ||
		got.Reference != ref {
		t.Fatalf("approved: %s", rec.Body)
	}
	// The bank answers once; a secret nothing waits with is not found.
	expect(t, bank(secret, true), http.StatusConflict, "conflict")
	expect(t, bank("pi_dev_nobody_secret_nothing", true), http.StatusNotFound, "not_found")

	secret, ref = approval(second.Number)
	expect(t, bank(secret, false), http.StatusNoContent, "")
	rec = back(ref)
	expect(t, rec, http.StatusPaymentRequired, "payment_failed")
	if e := decode[errorBody](t, rec); e.Details["code"] != "payment_intent_authentication_failure" ||
		e.Details["reference"] != ref {
		t.Fatalf("refused: %s", rec.Body)
	}
	if n := a.rows(&models.Payment{}); n != 1 {
		t.Fatalf("%d payments, want only the approved one", n)
	}
}

// Paying online needs a customer signed in and acting for themselves, a
// provider taking payments, the card's details, and open invoices of the
// customer's own; asking after a payment needs one of theirs.
func TestPayingOnlineRefusedInThePortal(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	harbor := a.harborPineSignedIn(sam)
	sent := sentDraft(t, a, sam)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel,
		body: paying(sent.Number, cardApproves)})
	expect(t, rec, http.StatusPaymentRequired, "payment_requires_action")
	waiting, _ := decode[errorBody](t, rec).Details["reference"].(string)

	noToken := paying(sent.Number, cardPays)
	noToken["token"] = " "
	badToken := paying(sent.Number, cardPays)
	badToken["token"] = "ctok_dev_4242424242424241_12_2030"
	tests := []struct {
		name   string
		cookie *http.Cookie
		path   string
		body   any
		status int
		code   string
	}{
		{"nobody pays", nil, "/api/v1/portal/payments", paying(sent.Number, cardPays), http.StatusUnauthorized, "unauthorized"},
		{"staff pay", sam, "/api/v1/portal/payments", paying(sent.Number, cardPays), http.StatusUnauthorized, "unauthorized"},
		{"no card", kestrel, "/api/v1/portal/payments", noToken, http.StatusUnprocessableEntity, "validation_failed"},
		{"a card the provider cannot use", kestrel, "/api/v1/portal/payments", badToken,
			http.StatusUnprocessableEntity, "card_details"},
		{"another customer's invoice", harbor, "/api/v1/portal/payments", paying(sent.Number, cardPays),
			http.StatusUnprocessableEntity, "validation_failed"},
		{"a body that is not one", kestrel, "/api/v1/portal/payments", "pay", http.StatusUnprocessableEntity,
			"validation_failed"},
		{"nobody asks after one", nil, "/api/v1/portal/payments/" + waiting + "/returns", nil,
			http.StatusUnauthorized, "unauthorized"},
		{"another customer asks after it", harbor, "/api/v1/portal/payments/" + waiting + "/returns", nil,
			http.StatusNotFound, "not_found"},
		{"a reference nobody has", kestrel, "/api/v1/portal/payments/nothing-of-the-kind/returns", nil,
			http.StatusNotFound, "not_found"},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodPost, path: c.path, cookie: c.cookie, body: c.body}), c.status, c.code)
		})
	}
	if n := a.rows(&models.Payment{}); n != 0 {
		t.Fatalf("%d payments made by what was refused", n)
	}

	// On a server whose provider is not set up yet, nothing is taken.
	b := newAPI(t, "http://localhost:8080")
	bsam := billing(t, b)
	bsent := sentDraft(t, b, bsam)
	expect(t, b.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: b.kestrelSignedIn(),
		body: paying(bsent.Number, cardPays)}), http.StatusServiceUnavailable, "unavailable")
}

// The stand-in's bank is there only on a development server: anywhere else
// the address is nothing.
func TestTheStandInsBankOnlyInDevelopment(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/dev/authentications",
		body: map[string]any{"client_secret": "pi_dev_1_secret_x", "approve": true}}), http.StatusNotFound, "")

	b := standIn(t)
	expect(t, b.do(request{method: http.MethodPost, path: "/api/v1/dev/authentications", body: "approve"}),
		http.StatusUnprocessableEntity, "validation_failed")
}

// The page after paying is only for a payment the customer made online:
// one staff recorded, another customer's, and a number nobody has are not
// found alike, and nobody signed in sees any.
func TestThePageAfterPayingRefused(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	harbor := a.harborPineSignedIn(sam)
	_, byHand := paidByCheck(t, a, sam)
	sent := sentDraft(t, a, sam)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel,
		body: paying(sent.Number, cardPays)})
	expect(t, rec, http.StatusCreated, "")
	online := decode[triedBody](t, rec).Number

	tests := []struct {
		name   string
		cookie *http.Cookie
		number string
		status int
		code   string
	}{
		{"nobody", nil, online, http.StatusUnauthorized, "unauthorized"},
		{"another customer", harbor, online, http.StatusNotFound, "not_found"},
		{"one staff recorded", kestrel, byHand, http.StatusNotFound, "not_found"},
		{"a number nobody has", kestrel, "PAY-1999-0001", http.StatusNotFound, "not_found"},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/payments/" + c.number, cookie: c.cookie}),
				c.status, c.code)
		})
	}
	// The one staff recorded still has its receipt.
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/payments/" + byHand + "/receipt", cookie: kestrel}),
		http.StatusOK, "")
}

// Paying, asking after a payment and the page after paying, when the
// database fails, answer 500, and say nothing of why.
func TestPayingOnlineWhenTheDatabaseFails(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	first, second := sentDraft(t, a, sam), sentDraft(t, a, sam)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel,
		body: paying(first.Number, cardPays)})
	expect(t, rec, http.StatusCreated, "")
	tried := decode[triedBody](t, rec)

	// Each fault stays until the test ends, so each is added once what
	// comes before it has failed: reading payments fails only the page,
	// writing a try only paying, and reading one asking after it.
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "payments"})
	failed(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/payments/" + tried.Number, cookie: kestrel}))
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Create, Table: "payment_tries"})
	failed(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel,
		body: paying(second.Number, cardPays)}))
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "payment_tries"})
	failed(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments/" + tried.Reference + "/returns",
		cookie: kestrel}))
}
