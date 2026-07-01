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
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/stripe"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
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
	Bank       string    `json:"bank"`
	ClearsOn   string    `json:"clears_on"`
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

// A signed-in customer pays an invoice from a US bank account: the payment
// starts at once, numbered, with no fee, and the page after paying says it
// is on its way, from which bank, and the day it should clear about, naming
// nobody its receipt went to, as none has gone yet. Once the bank confirms
// it, the page says where the receipt went. Another the bank returns paid
// nothing, and has no page.
func TestPayingFromABankAccountInThePortal(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	a.intake()
	kestrel := a.kestrelSignedIn()
	sent := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
		body: map[string]any{"card_fee": true, "card_fee_percent": 3}}), http.StatusOK, "")
	byBank := func(account string) triedBody {
		t.Helper()
		rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel,
			body: map[string]any{
				"invoices": []string{sent.Number}, "amount": 0, "method": models.MethodBankAccount,
				"token": devpay.BankToken("110000000", account),
			}})
		expect(t, rec, http.StatusCreated, "")
		return decode[triedBody](t, rec)
	}
	page := func(number string) *httptest.ResponseRecorder {
		return a.do(request{method: http.MethodGet, path: "/api/v1/portal/payments/" + number, cookie: kestrel})
	}
	answer := func(number, kind string) {
		t.Helper()
		expect(t, a.do(request{method: http.MethodPost, path: devPayments + number + "/events", cookie: sam,
			body: map[string]any{"kind": kind}}), http.StatusNoContent, "")
	}
	// clearing is what of the invoice the overview and its page say is
	// clearing.
	clearing := func(number string) (listed, shown int64) {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/overview", cookie: kestrel})
		expect(t, rec, http.StatusOK, "")
		listed = -1
		for _, o := range decode[overviewBody](t, rec).Open {
			if o.Number == number {
				listed = o.Clearing
			}
		}
		rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/invoices/" + number, cookie: kestrel})
		expect(t, rec, http.StatusOK, "")
		return listed, decode[portalInvoiceBody](t, rec).Clearing
	}

	tried := byBank("000123456789")
	if tried.Status != models.TryProcessing || tried.Number != payNumber("0001") {
		t.Fatalf("paid: %+v", tried)
	}
	rec := page(tried.Number)
	expect(t, rec, http.StatusOK, "")
	paid := decode[paidBody](t, rec)
	today := time.Now().UTC().Format(time.DateOnly)
	if paid.Status != models.PaymentPending || paid.Method != models.MethodBankAccount || paid.Bank != "TEST BANK" ||
		paid.Last4 != "6789" || paid.Card != "" || paid.Amount != sent.Balance || paid.Fee != 0 ||
		paid.FeePercent != 0 || paid.ClearsOn != utils.BusinessDaysAfter(today, payments.BankDays) ||
		len(paid.Invoices) != 1 || paid.Invoices[0].Balance != sent.Balance || len(paid.ReceiptTo) != 0 {
		t.Fatalf("while it clears: %s", rec.Body)
	}
	if listed, shown := clearing(sent.Number); listed != sent.Balance || shown != sent.Balance {
		t.Fatalf("the invoice clearing is listed with %d clearing and shown with %d, want %d", listed, shown, sent.Balance)
	}

	answer(tried.Number, devpay.SimulateClear)
	rec = page(tried.Number)
	expect(t, rec, http.StatusOK, "")
	if paid := decode[paidBody](t, rec); paid.Status != models.PaymentSucceeded || paid.ClearsOn != "" ||
		paid.Invoices[0].Balance != 0 || !reflect.DeepEqual(paid.ReceiptTo, []string{"billing@kestrel.example"}) {
		t.Fatalf("once cleared: %s", rec.Body)
	}
	// Paid, it is no longer open, and its page says nothing is clearing.
	if listed, shown := clearing(sent.Number); listed != -1 || shown != 0 {
		t.Fatalf("once cleared, the invoice is listed with %d clearing and shown with %d", listed, shown)
	}

	// byBank pays the invoice sent last.
	sent = sentDraft(t, a, sam)
	returned := byBank("000222222227")
	answer(returned.Number, devpay.SimulateReturn)
	expect(t, page(returned.Number), http.StatusNotFound, "not_found")
}

// A signed-in customer pays an invoice online by card: the payment is made,
// numbered, with the fee Settings › Payments sets on top, worked out by the
// server; the page after paying shows what it paid, how, and where its
// receipt went; asking after it again answers the same; and its trail says
// it was paid in the portal.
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
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/" + tried.Number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if p := decode[paymentBody](t, rec); len(p.Trail) == 0 || p.Trail[len(p.Trail)-1].Action != "payments.paid_online" ||
		p.Trail[len(p.Trail)-1].Details["through"] != models.TryThroughPortal {
		t.Errorf("its trail: %+v", p.Trail)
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

// cardBody is how a list or a page names a payment paid online: the provider
// it came through and the card, and on the payment's own page the provider's
// ID for it, the fee's terms and its page at the provider; on an invoice's,
// the fee on top when it paid that invoice alone.
type cardBody struct {
	Number          string  `json:"number"`
	RecordedBy      string  `json:"recorded_by"`
	Provider        string  `json:"provider"`
	Card            string  `json:"card"`
	Last4           string  `json:"last4"`
	Fee             int64   `json:"fee"`
	ProviderPayment string  `json:"provider_payment"`
	FeePercent      float64 `json:"fee_percent"`
	FeeFixed        int64   `json:"fee_fixed"`
	DashboardURL    string  `json:"dashboard_url"`
}

// A payment Stripe took links to its own page in Stripe's dashboard, where
// staff answer a dispute, once Stripe's keys are saved; one recorded by hand
// links nowhere. The stand-in has no such page (TestACardPaymentIsNamedByItsCard).
func TestAPaymentLinksToItsPageAtTheProvider(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam,
		body: checkBody(5000, sentDraft(t, a, sam).Number, 5000)})
	expect(t, rec, http.StatusCreated, "")
	number := decode[paymentBody](t, rec).Number
	dashboard := func() string {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/" + number, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[struct {
			DashboardURL string `json:"dashboard_url"`
		}](t, rec).DashboardURL
	}
	if got := dashboard(); got != "" {
		t.Fatalf("the payment recorded by hand links to %q", got)
	}

	// The same payment as Stripe would have taken it, written in here: it
	// links to Stripe once the keys are saved.
	if err := a.db.Model(&models.Payment{}).Where("number = ?", number).
		Updates(map[string]any{"provider": stripe.Name, "provider_payment": "pi_3Q8q08sfbz3gay"}).Error; err != nil {
		t.Fatal(err)
	}
	if got := dashboard(); got != "" {
		t.Fatalf("with no keys saved, the payment links to %q", got)
	}
	keyed, err := stripe.New(stripe.Options{SecretKey: "sk_test_51Example", WebhookSecret: "whsec_example"},
		testsupport.Logger())
	if err != nil {
		t.Fatal(err)
	}
	a.online.Set(keyed)
	if got := dashboard(); got != "https://dashboard.stripe.com/test/payments/pi_3Q8q08sfbz3gay" {
		t.Fatalf("the payment links to %q", got)
	}
}

// A payment made online is named by its card wherever it is listed, in admin
// and in the portal, and says it came through the provider, not from staff.
// The invoice's own list, in admin and in the portal, adds the card fee to a
// payment that paid it alone, the portal with its terms, and none to one that
// paid others with it: that fee was for them all; its history says the
// customer paid it. The stand-in has no page of its own for a payment.
func TestACardPaymentIsNamedByItsCard(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	alone, first, second := sentDraft(t, a, sam), sentDraft(t, a, sam), sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
		body: map[string]any{"card_fee": true, "card_fee_percent": 3, "card_fee_fixed": 0}}), http.StatusOK, "")

	pay := func(body map[string]any) string {
		t.Helper()
		rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel, body: body})
		expect(t, rec, http.StatusCreated, "")
		return decode[triedBody](t, rec).Number
	}
	number := pay(paying(alone.Number, cardPays))
	both := paying(first.Number, cardPays)
	both["invoices"] = []string{first.Number, second.Number}
	together := pay(both)
	fee := payments.CardFee(a.settings.Current().Payments, alone.Balance)

	get := func(cookie *http.Cookie, path string) *httptest.ResponseRecorder {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: path, cookie: cookie})
		expect(t, rec, http.StatusOK, "")
		return rec
	}
	visa := func(b cardBody) bool { return b.Card == "visa" && b.Last4 == "4242" }

	page := decode[cardBody](t, get(sam, "/api/v1/admin/payments/"+number))
	if !visa(page) || page.Provider != devpay.Name || page.RecordedBy != "" || page.ProviderPayment == "" ||
		page.FeePercent != 3 || page.FeeFixed != 0 || page.Fee != fee || page.DashboardURL != "" {
		t.Errorf("the payment's page: %+v", page)
	}
	listed := decode[struct {
		Items []cardBody `json:"items"`
	}](t, get(sam, "/api/v1/admin/payments"))
	if len(listed.Items) != 2 || !visa(listed.Items[0]) || listed.Items[0].Provider != devpay.Name {
		t.Errorf("the list: %+v", listed.Items)
	}
	type payingInvoice struct {
		Payments []cardBody `json:"payments"`
		History  []struct {
			Action string `json:"action"`
		} `json:"history"`
	}
	for _, c := range []struct {
		name, invoice, payment string
		fee                    int64
	}{
		{"paid alone", alone.Number, number, fee},
		{"paid with another", first.Number, together, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv := decode[payingInvoice](t, get(sam, "/api/v1/admin/invoices/"+c.invoice))
			if got := inv.Payments; len(got) != 1 || got[0].Number != c.payment || !visa(got[0]) ||
				got[0].Provider != devpay.Name || got[0].Fee != c.fee {
				t.Errorf("the invoice's payments: %+v, want %s with a fee of %d", got, c.payment, c.fee)
			}
			// Its history says the customer paid it, the latest first.
			if len(inv.History) == 0 || inv.History[0].Action != payments.ActionPaidOnline {
				t.Errorf("the invoice's history: %+v", inv.History)
			}
			theirs := decode[payingInvoice](t, get(kestrel, "/api/v1/portal/invoices/"+c.invoice)).Payments
			percent := 3.0
			if c.fee == 0 {
				percent = 0
			}
			if len(theirs) != 1 || !visa(theirs[0]) || theirs[0].Fee != c.fee || theirs[0].FeePercent != percent ||
				theirs[0].FeeFixed != 0 {
				t.Errorf("the portal's invoice: %+v, want a fee of %d at %v%%", theirs, c.fee, percent)
			}
		})
	}
	mine := decode[payingInvoice](t, get(kestrel, "/api/v1/portal/payments")).Payments
	if len(mine) != 2 || !visa(mine[0]) || !visa(mine[1]) {
		t.Errorf("the portal's payments: %+v", mine)
	}
	if hits := a.searched(sam, number).Payments.Items; len(hits) != 1 || hits[0].Card != "visa" ||
		hits[0].Last4 != "4242" {
		t.Errorf("searched: %+v", hits)
	}
}

// An invoice says how it can be paid online as it could be when it was sent:
// the editor previews a draft as one sent now would say it, PayPal and its
// fee among the ways, as Settings › Invoices & quotes shows it, and a sent
// invoice keeps what it said, on its page and in the portal, once Settings ›
// Payments has changed since.
func TestAnInvoiceSaysHowItCanBePaidOnline(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	set := func(body map[string]any) {
		t.Helper()
		expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam, body: body}),
			http.StatusOK, "")
	}
	previewed := func() *payingBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/choices", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[invoiceChoicesBody](t, rec).Paying
	}
	// Settings › Invoices & quotes says it for the business's currency,
	// which is the one a bank account pays in here.
	shown := func() *payingBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[settingsBody](t, rec).Paying
	}

	set(map[string]any{
		"card_fee": true, "card_fee_percent": 3, "card_fee_fixed": 0, "paypal_fee": true, "paypal_fee_percent": 3.49,
		"paypal_fee_fixed": 49,
	})
	want := payingBody{
		Site: "localhost:8080", Methods: []string{models.MethodCard, models.MethodPayPal, models.MethodBankAccount},
		FeePercent: 3, PayPalFeePercent: 3.49, PayPalFeeFixed: 49,
	}
	if got := previewed(); got == nil || !reflect.DeepEqual(*got, want) {
		t.Fatalf("the editor previews %+v, want %+v", got, want)
	}
	if got := shown(); got == nil || !reflect.DeepEqual(*got, want) {
		t.Errorf("Settings says %+v, want %+v", got, want)
	}
	// The send window's email offers to pay it by the ways the editor names,
	// as its button does, the draft's and the one sent alike.
	offered := func(path string) []string {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: path + "/email", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[offeredBody](t, rec).Paying
	}
	d := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))
	if got := offered(fmt.Sprintf("/api/v1/admin/invoices/drafts/%d", d.ID)); !slices.Equal(got, want.Methods) {
		t.Errorf("the draft's email pays by %v, want %v", got, want.Methods)
	}
	sent := sentDraft(t, a, sam)
	if got := offered("/api/v1/admin/invoices/" + sent.Number); !slices.Equal(got, want.Methods) {
		t.Errorf("sent again, its email pays by %v, want %v", got, want.Methods)
	}
	set(map[string]any{"card_fee": false, "paypal_fee": false})
	if got := previewed(); got == nil || got.FeePercent != 0 || got.FeeFixed != 0 || got.PayPalFeePercent != 0 ||
		got.PayPalFeeFixed != 0 {
		t.Fatalf("with no fee, the editor previews %+v", got)
	}
	for _, at := range []struct {
		cookie *http.Cookie
		path   string
	}{
		{sam, "/api/v1/admin/invoices/" + sent.Number},
		{kestrel, "/api/v1/portal/invoices/" + sent.Number},
	} {
		rec := a.do(request{method: http.MethodGet, path: at.path, cookie: at.cookie})
		expect(t, rec, http.StatusOK, "")
		if got := decode[sheetBody](t, rec).SentAs.Paying; got == nil || !reflect.DeepEqual(*got, want) {
			t.Errorf("%s says %+v, want %+v, as it was sent", at.path, got, want)
		}
	}

	// Offering no way to pay online, a draft would be sent saying none, and
	// an email only shows the invoice.
	set(map[string]any{"offer_cards": false, "offer_bank_accounts": false, "offer_paypal": false})
	if got := previewed(); got != nil {
		t.Fatalf("with no way offered, the editor previews %+v", got)
	}
	if got := shown(); got != nil {
		t.Errorf("with no way offered, Settings says %+v", got)
	}
	if got := offered("/api/v1/admin/invoices/" + sent.Number); got == nil || len(got) != 0 {
		t.Errorf("with no way offered, its email pays by %#v, want none", got)
	}
}
