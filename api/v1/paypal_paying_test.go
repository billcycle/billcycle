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
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/payments/paypal"
	"github.com/billcycle/billcycle/testsupport"
)

// palPayBody is what the portal's Pay page and an invoice's link offer of
// PayPal: the ways, and PayPal's fee.
type palPayBody struct {
	Ready     bool     `json:"ready"`
	Methods   []string `json:"methods"`
	PayPalFee struct {
		Percent float64 `json:"percent"`
		Fixed   int64   `json:"fixed"`
		Wording string  `json:"wording"`
	} `json:"paypal_fee"`
}

// palOrderBody is an order as the stand-in's approval page shows it.
type palOrderBody struct {
	Token       string `json:"token"`
	Amount      int64  `json:"amount"`
	Currency    string `json:"currency"`
	Description string `json:"description"`
	Business    string `json:"business"`
	Open        bool   `json:"open"`
}

// palIntake has PayPal's stand-in send its events to the server's own
// address for them, as PayPal sends its own, where main has it hand them to
// the payments service directly.
func (a *api) palIntake() {
	a.t.Helper()
	a.pal.Attach(func(_ context.Context, header http.Header, body []byte) error {
		r := a.do(request{method: http.MethodPost, path: "/api/v1/webhooks/" + devpaypal.Name, raw: body,
			header: map[string]string{devpaypal.SignatureHeader: header.Get(devpaypal.SignatureHeader)}})
		if r.Code != http.StatusNoContent {
			return fmt.Errorf("the intake answered %d %s", r.Code, r.Body)
		}
		return nil
	})
}

// opensPayPal is what paying by PayPal at path answered: refused until the
// payer approves it on PayPal's page, whose address it gives, with the
// try's reference. It answers the order's token, which the page's address
// ends with, and the reference.
func opensPayPal(t *testing.T, a *api, path string, cookie *http.Cookie, body map[string]any) (token, ref string) {
	t.Helper()
	rec := a.do(request{method: http.MethodPost, path: path, cookie: cookie, body: body})
	expect(t, rec, http.StatusPaymentRequired, "payment_requires_action")
	e := decode[errorBody](t, rec)
	approve, _ := e.Details["approve_url"].(string)
	ref, _ = e.Details["reference"].(string)
	page := "http://localhost:8080" + devpaypal.PagePath
	if e.Error != "PayPal opens, to approve this payment." || !strings.HasPrefix(approve, page) || ref == "" {
		t.Fatalf("paying by PayPal: %s", rec.Body)
	}
	return strings.TrimPrefix(approve, page), ref
}

// answer is the payer's answer on the stand-in's approval page for the order
// token, as payer, and where the page then sends the browser.
func (a *api) answer(token, answer, payer string) *url.URL {
	a.t.Helper()
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/dev/paypal/" + token + "/answers",
		body: map[string]any{"answer": answer, "payer": payer}})
	expect(a.t, rec, http.StatusOK, "")
	back, err := url.Parse(decode[struct {
		To string `json:"to"`
	}](a.t, rec).To)
	if err != nil {
		a.t.Fatal(err)
	}
	return back
}

// order is the order token as the stand-in's approval page shows it.
func (a *api) order(token string) palOrderBody {
	a.t.Helper()
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/dev/paypal/" + token})
	expect(a.t, rec, http.StatusOK, "")
	return decode[palOrderBody](a.t, rec)
}

// A signed-in customer pays an invoice from their PayPal account: the Pay
// page offers PayPal with its fee, paying opens PayPal's page, which shows
// the business, what is paid and the fee in it, and sends them back to the
// Pay page told which payment to ask after; asking captures it, and the page
// after paying names the account it came from. Asking again answers the
// same, and the order waits for nobody any more.
func TestPayingWithPayPalInThePortal(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	a.palIntake()
	kestrel := a.kestrelSignedIn()
	sent := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
		body: map[string]any{"paypal_fee": true, "paypal_fee_percent": 3.5}}), http.StatusOK, "")

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/pay", cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	if got := decode[palPayBody](t, rec); !got.Ready ||
		!slices.Equal(got.Methods, []string{models.MethodCard, models.MethodPayPal, models.MethodBankAccount}) ||
		got.PayPalFee.Percent != 3.5 || got.PayPalFee.Fixed != 0 || got.PayPalFee.Wording != "" {
		t.Fatalf("offered: %s", rec.Body)
	}

	token, ref := opensPayPal(t, a, "/api/v1/portal/payments", kestrel, map[string]any{
		"invoices": []string{sent.Number}, "amount": 0, "method": models.MethodPayPal,
	})
	fee := (sent.Balance*350 + 5_000) / 10_000
	if o := a.order(token); o.Token != token || o.Amount != sent.Balance+fee || o.Currency != "USD" ||
		o.Description != "Invoice "+sent.Number || o.Business != a.settings.Current().General.BusinessName || !o.Open {
		t.Fatalf("PayPal's page shows %+v", o)
	}
	back := a.answer(token, devpaypal.AnswerApprove, "maya@kestrel.example")
	if back.Scheme+"://"+back.Host+back.Path != "http://localhost:8080/pay" || back.Query().Get("paying") != ref ||
		back.Query().Get("token") != token || back.Query().Get("PayerID") == "" || back.Query().Has("cancelled") {
		t.Fatalf("sent back to %s", back)
	}

	returned := func() triedBody {
		t.Helper()
		rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments/" + ref + "/returns", cookie: kestrel})
		expect(t, rec, http.StatusOK, "")
		return decode[triedBody](t, rec)
	}
	if got := returned(); got.Status != models.TrySucceeded || got.Number != payNumber("0001") || got.Reference != ref {
		t.Fatalf("back from PayPal: %+v", got)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/payments/" + payNumber("0001"), cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	paid := decode[struct {
		paidBody
		PayerEmail string `json:"payer_email"`
	}](t, rec)
	if paid.Method != models.MethodPayPal || paid.PayerEmail != "maya@kestrel.example" || paid.Amount != sent.Balance ||
		paid.Fee != fee || paid.FeePercent != 3.5 || paid.Card != "" || paid.Last4 != "" {
		t.Fatalf("the page after paying: %s", rec.Body)
	}
	if got := returned(); got.Status != models.TrySucceeded || got.Number != payNumber("0001") {
		t.Fatalf("asked again: %+v", got)
	}
	if o := a.order(token); o.Open {
		t.Fatalf("an order captured waits: %+v", o)
	}
	// PayPal's word that the capture went through came too, from its
	// stand-in, about the payment it became. It is sent as the capture is
	// made, so it can arrive before the return that made it has kept the
	// payment, as PayPal's can: applied, as the worker would, it finds it.
	if err := a.pal.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	expect(t, a.do(request{method: http.MethodPost, path: devTries, cookie: sam}), http.StatusOK, "")
	var e models.PaymentEvent
	if err := a.db.Where("provider = ? AND event_type = ?", devpaypal.Name, paypal.EventCaptureCompleted).
		Take(&e).Error; err != nil {
		t.Fatal(err)
	}
	if e.Status != models.EventProcessed || e.PaymentID == nil || e.PayerEmail != "maya@kestrel.example" {
		t.Fatalf("the event: %+v", e)
	}

	// Staff find it on Payments by the way it was paid, by the provider it
	// came through, and by PayPal's order or its capture, there and in the
	// search box, which shows what it was found by.
	var p models.Payment
	if err := a.db.Where("number = ?", payNumber("0001")).Take(&p).Error; err != nil || p.ProviderCharge == "" ||
		p.ProviderPayment != token {
		t.Fatalf("the payment: %+v, %v", p, err)
	}
	for _, q := range []string{"?method=paypal", "?provider=dev_paypal", "?q=" + p.ProviderCharge, "?q=" + token} {
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments" + q, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		if got := decode[paymentsBody](t, rec).Items; len(got) != 1 || got[0].Number != p.Number ||
			got[0].Method != models.MethodPayPal {
			t.Errorf("Payments%s lists %+v", q, got)
		}
	}
	for _, q := range []string{"?provider=dev", "?provider=by-hand"} {
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments" + q, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		if got := decode[paymentsBody](t, rec).Items; len(got) != 0 {
			t.Errorf("Payments%s lists %+v", q, got)
		}
	}
	// Above the list, the PayPal fee Kestrel paid is this year's on
	// PayPal, and what the PayPal stand-in kept of it, 3.49% and 49¢, is
	// what it kept this year, beside the Stripe stand-in's nothing; the
	// Provider filter offers the two stand-ins.
	kept := ((sent.Balance+fee)*349+5_000)/10_000 + 49
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	usd := func(n int64) []sumBody { return []sumBody{{Currency: "USD", Amount: n}} }
	if got := decode[paymentsBody](t, rec); !slices.Equal(got.Fees, usd(fee)) || !slices.Equal(got.Kept, usd(kept)) ||
		len(got.FeesBy) != 2 || got.FeesBy[0].Method != models.MethodCard || !slices.Equal(got.FeesBy[0].Sums, usd(0)) ||
		got.FeesBy[1].Method != models.MethodPayPal || !slices.Equal(got.FeesBy[1].Sums, usd(fee)) ||
		len(got.KeptBy) != 2 || got.KeptBy[0].Provider != "dev" || !slices.Equal(got.KeptBy[0].Sums, usd(0)) ||
		got.KeptBy[1].Provider != devpaypal.Name || !slices.Equal(got.KeptBy[1].Sums, usd(kept)) ||
		!slices.Equal(got.Providers, []string{"dev", devpaypal.Name}) {
		t.Errorf("Payments' figures: %s", rec.Body)
	}
	if hits := a.searched(sam, p.ProviderCharge).Payments.Items; len(hits) != 1 || hits[0].Number != p.Number ||
		hits[0].ProviderCharge != p.ProviderCharge || hits[0].ProviderPayment != token {
		t.Errorf("searched: %+v", hits)
	}
	// Its page names the PayPal account it came from, PayPal's capture
	// beside its order, and what PayPal kept of it.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/" + p.Number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[paymentBody](t, rec); got.PayerEmail != "maya@kestrel.example" ||
		got.ProviderCharge != p.ProviderCharge || got.ProviderPayment != token || got.Method != models.MethodPayPal ||
		got.ProviderFee == nil || *got.ProviderFee != kept || got.FeeCurrency != "USD" {
		t.Errorf("its page: %s", rec.Body)
	}
}

// PayPal's page sends a payer who gives up back to the Pay page, told so;
// one PayPal declines as it captures the payment is refused, saying so; and
// one PayPal holds back is on its way until PayPal settles it, which the
// stand-in's dashboard does as PayPal would, after which asking again finds
// it paid.
func TestWhatComesOfPayPal(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	a.palIntake()
	kestrel := a.kestrelSignedIn()
	sent := sentDraft(t, a, sam)
	pays := map[string]any{"invoices": []string{sent.Number}, "amount": 0, "method": models.MethodPayPal}
	returns := func(ref string) *httptest.ResponseRecorder {
		return a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments/" + ref + "/returns", cookie: kestrel})
	}

	t.Run("left", func(t *testing.T) {
		token, ref := opensPayPal(t, a, "/api/v1/portal/payments", kestrel, pays)
		back := a.answer(token, devpaypal.AnswerCancel, "")
		if back.Path != "/pay" || back.Query().Get("paying") != ref || back.Query().Get("cancelled") != "1" ||
			back.Query().Get("token") != token || back.Query().Has("PayerID") {
			t.Fatalf("sent back to %s", back)
		}
		if o := a.order(token); !o.Open {
			t.Fatalf("an order given up on: %+v", o)
		}
	})

	t.Run("declined", func(t *testing.T) {
		token, ref := opensPayPal(t, a, "/api/v1/portal/payments", kestrel, pays)
		a.answer(token, devpaypal.AnswerDecline, "")
		rec := returns(ref)
		expect(t, rec, http.StatusPaymentRequired, "payment_failed")
		if e := decode[errorBody](t, rec); e.Error != "PayPal declined the payment. Nothing was charged." ||
			e.Details["code"] != "instrument_declined" || e.Details["reference"] != ref {
			t.Fatalf("declined: %s", rec.Body)
		}
	})

	t.Run("held back", func(t *testing.T) {
		token, ref := opensPayPal(t, a, "/api/v1/portal/payments", kestrel, pays)
		a.answer(token, devpaypal.AnswerPending, "")
		rec := returns(ref)
		expect(t, rec, http.StatusOK, "")
		if got := decode[triedBody](t, rec); got.Status != models.TryProcessing || got.Number != "" {
			t.Fatalf("held back: %s", rec.Body)
		}
		expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/dev/paypal/" + token + "/events",
			cookie: sam, body: map[string]any{"kind": devpaypal.SimulateComplete}}), http.StatusNoContent, "")
		rec = returns(ref)
		expect(t, rec, http.StatusOK, "")
		if got := decode[triedBody](t, rec); got.Status != models.TrySucceeded || got.Number != payNumber("0001") {
			t.Fatalf("settled: %s", rec.Body)
		}
	})
}

// The stand-in's dashboard says so when a capture it settled cannot be
// handed over or tried: a request that ends while the event is being handed
// over is answered as one the client closed, and a database that fails as
// the events waiting are tried is a failure, said as one. Neither records
// the payment.
func TestSettlingAHeldBackCaptureThatFails(t *testing.T) {
	settles := func(token string, sam *http.Cookie) request {
		return request{method: http.MethodPost, path: "/api/v1/admin/dev/paypal/" + token + "/events", cookie: sam,
			body: map[string]any{"kind": devpaypal.SimulateComplete}}
	}
	for _, tt := range []struct {
		name   string
		settle func(t *testing.T, a *api, req request) *httptest.ResponseRecorder
		status int
		code   string
	}{
		{"handing the event over", func(t *testing.T, a *api, req request) *httptest.ResponseRecorder {
			ctx, hangUp := context.WithCancel(t.Context())
			defer hangUp()
			release := make(chan struct{})
			defer close(release)
			// The webhook takes its time with the event, and the client
			// hangs up meanwhile.
			a.pal.Attach(func(context.Context, http.Header, []byte) error {
				hangUp()
				<-release
				return nil
			})
			return a.doWith(ctx, req)
		}, 499, "client_closed_request"},
		{"trying the events waiting", func(t *testing.T, a *api, req request) *httptest.ResponseRecorder {
			testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "payment_events"})
			return a.do(req)
		}, http.StatusInternalServerError, "internal_error"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := standIn(t)
			sam := billing(t, a)
			kestrel := a.kestrelSignedIn()
			sent := sentDraft(t, a, sam)
			token, ref := opensPayPal(t, a, "/api/v1/portal/payments", kestrel, map[string]any{
				"invoices": []string{sent.Number}, "amount": 0, "method": models.MethodPayPal,
			})
			a.answer(token, devpaypal.AnswerPending, "")
			expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments/" + ref + "/returns",
				cookie: kestrel}), http.StatusOK, "")
			var rec *httptest.ResponseRecorder
			t.Run("failing", func(t *testing.T) {
				rec = tt.settle(t, a, settles(token, sam))
			})
			expect(t, rec, tt.status, tt.code)
			if n := a.rows(&models.Payment{}); n != 0 {
				t.Errorf("%d payments recorded", n)
			}
		})
	}
}

// Whoever has an invoice's link pays it with PayPal: PayPal's page sends
// them back to the link's own page, where asking captures it, and the
// payment is listed as made with PayPal, without the account's address,
// which anybody the link was forwarded to would read. The link finishes only
// a try that paid its invoice alone, as its own do: one the customer started
// in the portal for another invoice too is not found by it.
func TestPayingWithPayPalByALink(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	sent := sentDraft(t, a, sam)
	another := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
		body: map[string]any{"paypal_fee": true, "paypal_fee_percent": 3.5}}), http.StatusOK, "")
	token := tokenOf(t, a.emailed()[0])
	link := "/api/v1/links/" + token

	if got := a.opened(token); got.Pay == nil || got.Pay.PayPalFee.Percent != 3.5 ||
		!slices.Equal(got.Pay.Methods, []string{models.MethodCard, models.MethodPayPal, models.MethodBankAccount}) {
		t.Fatalf("offered: %+v", got.Pay)
	}
	_, elsewhere := opensPayPal(t, a, "/api/v1/portal/payments", kestrel, map[string]any{
		"invoices": []string{sent.Number, another.Number}, "amount": 0, "method": models.MethodPayPal,
	})
	expect(t, a.do(request{method: http.MethodPost, path: link + "/payments/" + elsewhere + "/returns"}),
		http.StatusNotFound, "")

	order, ref := opensPayPal(t, a, link+"/payments", nil, map[string]any{
		"amount": sent.Balance, "method": models.MethodPayPal,
	})
	back := a.answer(order, devpaypal.AnswerApprove, "maya@kestrel.example")
	if back.Path != "/i/"+token || back.Query().Get("paying") != ref {
		t.Fatalf("sent back to %s", back)
	}
	rec := a.do(request{method: http.MethodPost, path: link + "/payments/" + ref + "/returns"})
	expect(t, rec, http.StatusOK, "")
	if got := decode[linkTriedBody](t, rec); got.Status != models.TrySucceeded || got.Number != payNumber("0001") ||
		!slices.Equal(got.ReceiptTo, []string{"billing@kestrel.example"}) {
		t.Fatalf("back from PayPal: %s", rec.Body)
	}
	got := a.opened(token)
	if len(got.Payments) != 1 || got.Payments[0].Method != models.MethodPayPal || got.Pay != nil {
		t.Fatalf("paid: %+v", got)
	}
	if strings.Contains(a.do(request{method: http.MethodGet, path: link}).Body.String(), "maya@kestrel.example") {
		t.Fatal("the link names the PayPal account")
	}
}

// With no card provider taking payments, a link offers PayPal alone, which
// does, and the Pay page still lists every way offered, saying the card
// provider takes nothing yet.
func TestPayPalWithoutTheCardProvider(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	sentDraft(t, a, sam)
	a.online.Set(nil)
	token := tokenOf(t, a.emailed()[0])
	if got := a.opened(token); got.Pay == nil || !slices.Equal(got.Pay.Methods, []string{models.MethodPayPal}) {
		t.Fatalf("offered by the link: %+v", got.Pay)
	}
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/pay", cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	if got := decode[palPayBody](t, rec); got.Ready ||
		!slices.Equal(got.Methods, []string{models.MethodCard, models.MethodPayPal, models.MethodBankAccount}) {
		t.Fatalf("offered on the Pay page: %s", rec.Body)
	}
	// Nor is PayPal offered once PayPal is off in Settings › Payments.
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
		body: map[string]any{"offer_paypal": false}}), http.StatusOK, "")
	if got := a.opened(token); got.Pay != nil {
		t.Fatalf("offered with nothing to take it: %+v", got.Pay)
	}
}

// The stand-in's approval page and dashboard refuse what PayPal would: an
// order it does not have, an answer the page has no button for, and a
// capture that is not held back or something PayPal does not do to one. A
// server whose payments the stand-ins do not take has none of their
// addresses.
func TestThePayPalStandInsRefusals(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	sent := sentDraft(t, a, sam)
	token, _ := opensPayPal(t, a, "/api/v1/portal/payments", kestrel, map[string]any{
		"invoices": []string{sent.Number}, "amount": 0, "method": models.MethodPayPal,
	})
	for _, tt := range []struct {
		name   string
		req    request
		status int
		code   string
	}{
		{"no such order", request{method: http.MethodGet, path: "/api/v1/dev/paypal/PPDEVNOSUCHORDER"},
			http.StatusNotFound, "not_found"},
		{"no such answer", request{method: http.MethodPost, path: "/api/v1/dev/paypal/" + token + "/answers",
			body: map[string]any{"answer": "shrug"}}, http.StatusUnprocessableEntity, "validation_failed"},
		{"an answer for no order", request{method: http.MethodPost, path: "/api/v1/dev/paypal/PPDEVNOSUCHORDER/answers",
			body: map[string]any{"answer": devpaypal.AnswerApprove}}, http.StatusNotFound, "not_found"},
		{"not held back", request{method: http.MethodPost, path: "/api/v1/admin/dev/paypal/" + token + "/events",
			cookie: sam, body: map[string]any{"kind": devpaypal.SimulateComplete}}, http.StatusConflict, "conflict"},
		{"nothing PayPal does", request{method: http.MethodPost, path: "/api/v1/admin/dev/paypal/" + token + "/events",
			cookie: sam, body: map[string]any{"kind": "refund"}}, http.StatusUnprocessableEntity, "validation_failed"},
		{"a body that is none", request{method: http.MethodPost, path: "/api/v1/dev/paypal/" + token + "/answers",
			raw: []byte("{")}, http.StatusUnprocessableEntity, "validation_failed"},
		{"an event with a body that is none", request{method: http.MethodPost,
			path: "/api/v1/admin/dev/paypal/" + token + "/events", cookie: sam, raw: []byte("{")},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"settled by nobody signed in", request{method: http.MethodPost,
			path: "/api/v1/admin/dev/paypal/" + token + "/events", body: map[string]any{"kind": devpaypal.SimulateComplete}},
			http.StatusUnauthorized, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, a.do(tt.req), tt.status, tt.code)
		})
	}

	other := newAPI(t, "http://localhost:8080")
	expect(t, other.do(request{method: http.MethodGet, path: "/api/v1/dev/paypal/" + token}), http.StatusNotFound, "")
}
