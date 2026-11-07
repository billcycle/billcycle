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
	"bytes"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// linkBody is an invoice as its link opens it, with the payments towards it
// and what can be paid of it online, or signed in.
type linkBody struct {
	sheetBody
	Payments []struct {
		Number     string `json:"number"`
		Receipt    string `json:"receipt"`
		ReceivedOn string `json:"received_on"`
		Method     string `json:"method"`
		Card       string `json:"card"`
		Last4      string `json:"last4"`
		Amount     int64  `json:"amount"`
	} `json:"payments"`
	Pay *struct {
		Provider       string   `json:"provider"`
		PublishableKey string   `json:"publishable_key"`
		Currency       string   `json:"currency"`
		Owed           int64    `json:"owed"`
		Methods        []string `json:"methods"`
		CardFee        struct {
			Percent float64 `json:"percent"`
			Fixed   int64   `json:"fixed"`
			Wording string  `json:"wording"`
		} `json:"card_fee"`
		PayPalFee struct {
			Percent float64 `json:"percent"`
			Fixed   int64   `json:"fixed"`
			Wording string  `json:"wording"`
		} `json:"paypal_fee"`
		Least   int64 `json:"least"`
		FeesOff bool  `json:"fees_off"`
	} `json:"pay"`
	SignInToPay bool `json:"sign_in_to_pay"`
}

// linkTriedBody is what came of paying by a link, with where the receipt
// went.
type linkTriedBody struct {
	triedBody
	ReceiptTo []string `json:"receipt_to"`
	ClearsOn  string   `json:"clears_on"`
}

// opened is the invoice the link token opens.
func (a *api) opened(token string) linkBody {
	a.t.Helper()
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/links/" + token})
	expect(a.t, rec, http.StatusOK, "")
	return decode[linkBody](a.t, rec)
}

// payingByLink is what the link's page sends to pay amount by the card
// numbered number.
func payingByLink(amount int64, number string) map[string]any {
	return map[string]any{"amount": amount, "method": models.MethodCard, "token": devpay.Token(number, 12, 2030)}
}

// Whoever has an invoice's emailed link pays it online without signing in:
// the page offers what is owed with the card fee, the payment is made as the
// customer, by the name the link was sent to, its receipt goes where the
// customer's receipts go, and the page then says how it was paid and offers
// that receipt, and nothing more to pay.
func TestPayingAnInvoiceByItsLink(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
		body: map[string]any{"card_fee": true, "card_fee_percent": 3, "card_fee_fixed": 0}}), http.StatusOK, "")
	token := tokenOf(t, a.emailed()[0])

	got := a.opened(token)
	if p := got.Pay; p == nil || p.Provider != devpay.Name || p.PublishableKey != "" || p.Currency != "USD" ||
		p.Owed != sent.Balance ||
		!slices.Equal(p.Methods, []string{models.MethodCard, models.MethodPayPal, models.MethodBankAccount}) ||
		p.CardFee.Percent != 3 || p.PayPalFee.Percent != 0 ||
		p.Least != 0 || len(got.Payments) != 0 {
		t.Fatalf("offered: %+v", got)
	}

	rec := a.do(request{method: http.MethodPost, path: "/api/v1/links/" + token + "/payments",
		body: payingByLink(sent.Balance, cardPays)})
	expect(t, rec, http.StatusCreated, "")
	tried := decode[linkTriedBody](t, rec)
	if tried.Status != models.TrySucceeded || tried.Number != payNumber("0001") || len(tried.Reference) < 40 ||
		!slices.Equal(tried.ReceiptTo, []string{"billing@kestrel.example"}) {
		t.Fatalf("paid: %s", rec.Body)
	}
	var paid models.Activity
	if err := a.db.Where("action = ?", "payments.paid_online").Take(&paid).Error; err != nil {
		t.Fatal(err)
	}
	if paid.ActorKind != models.ActorCustomer || paid.ActorName != "Maya Brooks" {
		t.Errorf("paid by %s %q, want the customer by the name the link was sent to", paid.ActorKind, paid.ActorName)
	}
	// The trail says it was paid from the emailed link, not in the portal.
	if !strings.Contains(paid.Details, `"through":"link"`) {
		t.Errorf("the trail says %s", paid.Details)
	}

	got = a.opened(token)
	if got.Status != "paid" || got.Pay != nil || len(got.Payments) != 1 {
		t.Fatalf("once paid: %+v", got)
	}
	if x := got.Payments[0]; x.Number != tried.Number || x.Receipt != "RCT"+tried.Number[3:] ||
		x.ReceivedOn != time.Now().UTC().Format(time.DateOnly) || x.Method != models.MethodCard || x.Card != "visa" ||
		x.Last4 != "4242" || x.Amount != sent.Balance {
		t.Fatalf("paid by %+v", x)
	}
	for _, c := range []struct{ query, kind string }{{"", "inline"}, {"?download=1", "attachment"}} {
		rec = a.do(request{method: http.MethodGet, path: "/api/v1/links/" + token + "/receipts/" + tried.Number + c.query})
		expect(t, rec, http.StatusOK, "")
		h := rec.Header()
		receipt := got.Payments[0].Receipt
		if h.Get("Content-Type") != "application/pdf" ||
			h.Get("Content-Disposition") != c.kind+`; filename="`+receipt+` Kestrel Law.pdf"; filename*=UTF-8''`+receipt+`%20Kestrel%20Law.pdf` ||
			!bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) {
			t.Errorf("the receipt by the invoice's link%s is %v", c.query, h)
		}
	}

	// Paid, it is owed nothing more.
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/links/" + token + "/payments",
		body: payingByLink(sent.Balance, cardPays)}), http.StatusUnprocessableEntity, "validation_failed")
}

// The link of an invoice to a customer whose processing fees are waived
// offers paying by card and with PayPal at no fee, whatever Settings ›
// Payments adds, and a card pays what is owed and no more.
func TestPayingByTheLinkOfAWaivedCustomer(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
		body: map[string]any{"card_fee": true, "card_fee_percent": 3, "paypal_fee": true, "paypal_fee_percent": 3.5}}),
		http.StatusOK, "")
	token := tokenOf(t, a.emailed()[0])
	if p := a.opened(token).Pay; p == nil || p.FeesOff || p.CardFee.Percent != 3 || p.PayPalFee.Percent != 3.5 {
		t.Fatalf("offered before the waiver: %+v", p)
	}
	if err := a.db.Model(&models.Customer{}).Where("slug = ?", "kestrel-law").Update("fees_off", true).Error; err != nil {
		t.Fatal(err)
	}

	got := a.opened(token)
	if p := got.Pay; p == nil || !p.FeesOff || p.CardFee.Percent != 0 || p.CardFee.Fixed != 0 ||
		p.PayPalFee.Percent != 0 ||
		!slices.Equal(p.Methods, []string{models.MethodCard, models.MethodPayPal, models.MethodBankAccount}) {
		t.Fatalf("offered: %+v", got.Pay)
	}
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/links/" + token + "/payments",
		body: payingByLink(sent.Balance, cardPays)})
	expect(t, rec, http.StatusCreated, "")
	var paid models.Payment
	if err := a.db.Take(&paid).Error; err != nil {
		t.Fatal(err)
	}
	if paid.Amount != sent.Balance || paid.Fee != 0 || paid.FeeRate != 0 {
		t.Errorf("paid %+v", paid)
	}
}

// Whoever has an invoice's link pays it from a bank account: the payment is
// made at once, with no fee, and clears days later, so the page is told the
// day it should clear by, and no receipt; the invoice still owes all of it
// until then, which it says is clearing, and nothing is left to pay online.
// Once the bank clears it, the invoice is paid, by the bank account.
func TestPayingByBankByALink(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	a.intake()
	sent := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
		body: map[string]any{"card_fee": true, "card_fee_percent": 3}}), http.StatusOK, "")
	token := tokenOf(t, a.emailed()[0])

	rec := a.do(request{method: http.MethodPost, path: "/api/v1/links/" + token + "/payments",
		body: map[string]any{
			"amount": sent.Balance, "method": models.MethodBankAccount,
			"token": devpay.BankToken("110000000", "000123456789"),
		}})
	expect(t, rec, http.StatusCreated, "")
	tried := decode[linkTriedBody](t, rec)
	today := time.Now().UTC().Format(time.DateOnly)
	if tried.Status != models.TryProcessing || tried.Number != payNumber("0001") || len(tried.ReceiptTo) != 0 ||
		tried.ClearsOn != utils.BusinessDaysAfter(today, payments.BankDays) {
		t.Fatalf("paid: %s", rec.Body)
	}
	got := a.opened(token)
	if got.Status != "due" || got.Balance != sent.Balance || got.Clearing != sent.Balance || got.Pay != nil ||
		len(got.Payments) != 0 {
		t.Fatalf("while it clears: %+v", got)
	}

	expect(t, a.do(request{method: http.MethodPost, path: devPayments + tried.Number + "/events", cookie: sam,
		body: map[string]any{"kind": devpay.SimulateClear}}), http.StatusNoContent, "")
	got = a.opened(token)
	if got.Status != "paid" || got.Balance != 0 || got.Clearing != 0 || got.Pay != nil || len(got.Payments) != 1 ||
		got.Payments[0].Method != models.MethodBankAccount || got.Payments[0].Amount != sent.Balance {
		t.Fatalf("once cleared: %+v", got)
	}
}

// A payment by a link the bank wants approved is asked after by the link once
// it is, and pays as the customer by name when the link was staff's own,
// which may have been passed to anyone; a declined card is refused in the
// bank's words.
func TestApprovingAPaymentByALink(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	token := tokenOf(t, sent.StaffLink)
	pay := func(number string) *httptest.ResponseRecorder {
		return a.do(request{method: http.MethodPost, path: "/api/v1/links/" + token + "/payments",
			body: payingByLink(sent.Balance, number)})
	}

	rec := pay(cardDeclined)
	expect(t, rec, http.StatusPaymentRequired, "payment_failed")
	if e := decode[errorBody](t, rec); e.Details["code"] != "card_declined" || e.Details["reference"] == "" {
		t.Fatalf("declined: %s", rec.Body)
	}

	rec = pay(cardApproves)
	expect(t, rec, http.StatusPaymentRequired, "payment_requires_action")
	e := decode[errorBody](t, rec)
	secret, _ := e.Details["client_secret"].(string)
	ref, _ := e.Details["reference"].(string)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/dev/authentications",
		body: map[string]any{"client_secret": secret, "approve": true}}), http.StatusNoContent, "")
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/links/" + token + "/payments/" + ref + "/returns"})
	expect(t, rec, http.StatusOK, "")
	if got := decode[linkTriedBody](t, rec); got.Status != models.TrySucceeded || got.Number != payNumber("0001") ||
		got.Reference != ref || !slices.Equal(got.ReceiptTo, []string{"billing@kestrel.example"}) {
		t.Fatalf("approved: %s", rec.Body)
	}
	var paid models.Activity
	if err := a.db.Where("action = ?", "payments.paid_online").Take(&paid).Error; err != nil {
		t.Fatal(err)
	}
	if paid.ActorKind != models.ActorCustomer || paid.ActorName != "Kestrel Law" {
		t.Errorf("paid by %s %q, want the customer by name", paid.ActorKind, paid.ActorName)
	}
}

// A link pays its own invoice, while it is owed something, the link still
// opens it and a provider takes payments; and it opens only the receipts of
// what paid that invoice.
func TestPayingByALinkRefused(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	first, second := sentDraft(t, a, sam), sentDraft(t, a, sam)
	links := a.emailed()
	token, other := tokenOf(t, links[0]), tokenOf(t, links[1])
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel,
		body: paying(second.Number, cardPays)})
	expect(t, rec, http.StatusCreated, "")
	elsewhere := decode[triedBody](t, rec).Number

	noToken := payingByLink(first.Balance, cardPays)
	noToken["token"] = " "
	tests := []struct {
		name   string
		method string
		path   string
		body   any
		status int
		code   string
	}{
		{"a link that opens nothing", http.MethodPost, "/api/v1/links/nothing/payments",
			payingByLink(first.Balance, cardPays), http.StatusNotFound, "not_found"},
		{"no card", http.MethodPost, "/api/v1/links/" + token + "/payments", noToken,
			http.StatusUnprocessableEntity, "validation_failed"},
		{"more than it owes", http.MethodPost, "/api/v1/links/" + token + "/payments",
			payingByLink(first.Balance+1, cardPays), http.StatusUnprocessableEntity, "validation_failed"},
		{"a body that is not one", http.MethodPost, "/api/v1/links/" + token + "/payments", "pay",
			http.StatusUnprocessableEntity, "validation_failed"},
		{"an invoice paid already", http.MethodPost, "/api/v1/links/" + other + "/payments",
			payingByLink(second.Balance, cardPays), http.StatusUnprocessableEntity, "validation_failed"},
		{"a reference nobody has", http.MethodPost, "/api/v1/links/" + token + "/payments/nothing-of-the-kind/returns",
			nil, http.StatusNotFound, "not_found"},
		{"asked after by a link that opens nothing", http.MethodPost, "/api/v1/links/nothing/payments/x/returns",
			nil, http.StatusNotFound, "not_found"},
		{"the receipt of what paid another invoice", http.MethodGet,
			"/api/v1/links/" + token + "/receipts/" + elsewhere, nil, http.StatusNotFound, "not_found"},
		{"a receipt by a link that opens nothing", http.MethodGet, "/api/v1/links/nothing/receipts/" + elsewhere,
			nil, http.StatusNotFound, "not_found"},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			expect(t, a.do(request{method: c.method, path: c.path, body: c.body}), c.status, c.code)
		})
	}
	if got := a.opened(other); got.Pay != nil || len(got.Payments) != 1 || got.Payments[0].Number != elsewhere {
		t.Fatalf("the invoice paid in the portal, by its link: %+v", got)
	}

	// A void invoice is owed nothing, and offers nothing to pay.
	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/admin/invoices/" + first.Number + "/void", cookie: sam,
		body: map[string]any{"reason": "Billed twice.", "confirm": first.Number}}), http.StatusOK, "")
	if got := a.opened(token); got.Status != "void" || got.Pay != nil {
		t.Fatalf("void, it offers %+v", got.Pay)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/links/" + token + "/payments",
		body: payingByLink(first.Balance, cardPays)}), http.StatusUnprocessableEntity, "validation_failed")

	// A link that has run out pays nothing and opens no receipt.
	if err := a.db.Model(&models.DocumentLink{}).Where("1 = 1").
		Update("expires_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/links/" + other + "/payments",
		body: payingByLink(1, cardPays)}), http.StatusGone, "link_expired")
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/links/" + other + "/receipts/" + elsewhere}),
		http.StatusGone, "link_expired")
	if n := a.rows(&models.Payment{}); n != 1 {
		t.Fatalf("%d payments, want only the one made in the portal", n)
	}

	// On a server whose provider is not set up yet, a link offers nothing to
	// pay, and takes nothing.
	b := newAPI(t, "http://localhost:8080")
	bsam := billing(t, b)
	bsent := sentDraft(t, b, bsam)
	btoken := tokenOf(t, b.emailed()[0])
	if got := b.opened(btoken); got.Pay != nil {
		t.Fatalf("with no provider, it offers %+v", got.Pay)
	}
	expect(t, b.do(request{method: http.MethodPost, path: "/api/v1/links/" + btoken + "/payments",
		body: payingByLink(bsent.Balance, cardPays)}), http.StatusServiceUnavailable, "unavailable")
}

// A check that paid two invoices has, by the link to one of them, a receipt
// that names that one, with what the other was paid in one sum; the page the
// link opens says nothing of the other either. The customer signed in reads
// the receipt whole.
func TestAnInvoicesLinkTellsOfThatInvoiceAlone(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	first, second := sentDraft(t, a, sam), sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam,
		body: checkBody(first.Total+5000, first.Number, first.Total, second.Number, 5000)}), http.StatusCreated, "")
	var p models.Payment
	if err := a.db.Take(&p).Error; err != nil {
		t.Fatal(err)
	}
	theirs := "/api/v1/links/" + tokenOf(t, a.emailed()[0])
	rec := a.do(request{method: http.MethodGet, path: theirs})
	expect(t, rec, http.StatusOK, "")
	if body := rec.Body.String(); !strings.Contains(body, first.Number) || strings.Contains(body, second.Number) {
		t.Fatalf("the link to %s opens %s", first.Number, body)
	}
	receipt := func(path string, cookie *http.Cookie) string {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: path, cookie: cookie})
		expect(t, rec, http.StatusOK, "")
		return pdfText(t, rec.Body.Bytes())
	}
	if said := receipt(theirs+"/receipts/"+p.Number, nil); !strings.Contains(said, first.Number) ||
		strings.Contains(said, second.Number) || !strings.Contains(said, "Other invoices") || !strings.Contains(said, "$50.00") {
		t.Errorf("by the link to %s, the receipt says %q", first.Number, said)
	}
	if said := receipt("/api/v1/portal/payments/"+p.Number+"/receipt", a.kestrelSignedIn()); !strings.Contains(said, first.Number) ||
		!strings.Contains(said, second.Number) || strings.Contains(said, "Other invoices") {
		t.Errorf("signed in, the receipt says %q", said)
	}
}

// A link whose customer cannot be read pays nothing, and says only that
// something went wrong.
func TestPayingByALinkWhenTheDatabaseFails(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	token := tokenOf(t, a.emailed()[0])
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "customers"})
	failed(t, a.do(request{method: http.MethodPost, path: "/api/v1/links/" + token + "/payments",
		body: payingByLink(sent.Balance, cardPays)}))
}

// Cards declined in the portal and by a link count against the network they
// came from alike: past five within an hour, the next card from there is
// refused, by either, before anything is tried.
func TestCardsDeclinedOverAndOver(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	kestrel := a.kestrelSignedIn()
	token := tokenOf(t, sent.StaffLink)
	inPortal := func(number string) *httptest.ResponseRecorder {
		return a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel,
			body: paying(sent.Number, number)})
	}
	byLink := func(number string) *httptest.ResponseRecorder {
		return a.do(request{method: http.MethodPost, path: "/api/v1/links/" + token + "/payments",
			body: payingByLink(sent.Balance, number)})
	}

	for i, pay := range []func(string) *httptest.ResponseRecorder{inPortal, byLink, inPortal, byLink, inPortal} {
		if rec := pay(cardDeclined); rec.Code != http.StatusPaymentRequired {
			t.Fatalf("decline %d: %d %s", i+1, rec.Code, rec.Body)
		}
	}
	for _, pay := range []func(string) *httptest.ResponseRecorder{byLink, inPortal} {
		rec := pay(cardPays)
		expect(t, rec, http.StatusTooManyRequests, "rate_limited")
		if e := decode[errorBody](t, rec); e.Error !=
			"Too many cards have been declined from your network. Try again in an hour." || e.Details["until"] == nil {
			t.Errorf("refused: %s", rec.Body)
		}
	}
}
