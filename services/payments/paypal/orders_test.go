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

package paypal

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/payments/provider"
)

// The order the tests pay, as PayPal names its objects, and the pages
// BillCycle has PayPal send the customer back to.
const (
	orderID   = "5O190127TN364715T"
	captureID = "7KX40912TB3385519"
	webhookID = "6RJ48233NP3374032"
	approve   = "https://www.paypal.com/checkoutnow?token=" + orderID
	returnTo  = "https://billing.example.com/pay?paying=ref-1"
	cancelTo  = "https://billing.example.com/pay?paying=ref-1&cancelled=1"
	payerMail = "office@harborpine.example"
)

// testProvider is PayPal with the fake as its live API, never waiting to
// send a request again, its token bought from the fake.
func testProvider(t *testing.T, f *fake) *Provider {
	t.Helper()
	f.on(http.MethodPost, tokenPath, tokens(""))
	opts := f.options()
	opts.WebhookID, opts.Live, opts.Retries = webhookID, true, 1
	p, err := New(opts, logger())
	if err != nil {
		t.Fatal(err)
	}
	p.client.backoff = 0
	return p
}

// orderJSON is an order as PayPal answers it: with status, for $2,337.30
// of reference ref-1, and a capture with capStatus once one has been made.
func orderJSON(status, capStatus string) string {
	captures := ""
	if capStatus != "" {
		captures = fmt.Sprintf(`,"payments":{"captures":[{"id":%q,"status":%q,"custom_id":"ref-1",`+
			`"amount":{"currency_code":"USD","value":"2337.30"}}]}`, captureID, capStatus)
	}
	payer := ""
	if status == "APPROVED" || status == "COMPLETED" {
		payer = fmt.Sprintf(`"payment_source":{"paypal":{"email_address":%q,"account_id":"QYR5Z8XDVJNXQ"}},`, payerMail)
	}
	return fmt.Sprintf(`{"id":%q,"status":%q,%s"purchase_units":[{"reference_id":"default","custom_id":"ref-1",`+
		`"amount":{"currency_code":"USD","value":"2337.30"}%s}],"links":[`+
		`{"href":"https://api-m.paypal.com/v2/checkout/orders/%s","rel":"self","method":"GET"},`+
		`{"href":%q,"rel":"payer-action","method":"GET"}]}`, orderID, status, payer, captures, orderID, approve)
}

// request is a payment of $2,337.30 with PayPal, to come back from.
func request() provider.Request {
	return provider.Request{
		Reference: "ref-1", Amount: 233730, Currency: "usd", Description: "Invoice INV-2026-0406",
		Method: provider.MethodPayPal, ReturnURL: returnTo, CancelURL: cancelTo, Business: "Fjord Works",
	}
}

func TestNew(t *testing.T) {
	for _, tt := range []struct {
		name string
		opts Options
	}{
		{"no client ID", Options{Secret: secret, WebhookID: webhookID}},
		{"no secret", Options{ClientID: clientID, WebhookID: webhookID}},
		{"no webhook", Options{ClientID: clientID, Secret: secret}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := New(tt.opts, logger()); err == nil {
				t.Fatal("New took keys without all three")
			}
		})
	}
	p, err := New(Options{ClientID: clientID, Secret: secret, WebhookID: webhookID}, logger())
	if err != nil || p.Name() != Name || p.PublishableKey() != "" || p.DashboardURL(provider.LinkPayment, orderID) != "" {
		t.Fatalf("New = %+v, %v", p, err)
	}
}

// An order is made for the customer to approve on PayPal's page: of the
// amount in PayPal's decimals, its custom ID and request ID the reference,
// with the addresses to come back to and the business's name.
func TestPay(t *testing.T) {
	tests := []struct {
		name     string
		change   func(*provider.Request)
		value    string
		currency string
		brand    bool
	}{
		{"dollars", func(*provider.Request) {}, "2337.30", "USD", true},
		{"yen, which have no cents", func(r *provider.Request) { r.Currency, r.Amount = "JPY", 233730 }, "233730", "JPY", true},
		{"no business named", func(r *provider.Request) { r.Business = " " }, "2337.30", "USD", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			f.on(http.MethodPost, ordersPath, answer(http.StatusOK, orderJSON("PAYER_ACTION_REQUIRED", "")))
			req := request()
			tt.change(&req)
			got, err := testProvider(t, f).Pay(t.Context(), req)
			if err != nil {
				t.Fatal(err)
			}
			if got.ID != orderID || got.Status != provider.RequiresAction || got.ApproveURL != approve ||
				got.Reference != "ref-1" {
				t.Errorf("Pay = %+v", got)
			}
			r, body := f.last(http.MethodPost, ordersPath)
			var sent struct {
				Intent        string `json:"intent"`
				PurchaseUnits []struct {
					CustomID    string `json:"custom_id"`
					Description string `json:"description"`
					Amount      money  `json:"amount"`
				} `json:"purchase_units"`
				PaymentSource struct {
					PayPal struct {
						ExperienceContext map[string]string `json:"experience_context"`
					} `json:"paypal"`
				} `json:"payment_source"`
			}
			if err := json.Unmarshal([]byte(body), &sent); err != nil {
				t.Fatal(err)
			}
			unit, ctx := sent.PurchaseUnits[0], sent.PaymentSource.PayPal.ExperienceContext
			if r.Header.Get("PayPal-Request-Id") != "ref-1" || sent.Intent != "CAPTURE" || unit.CustomID != "ref-1" ||
				unit.Description != "Invoice INV-2026-0406" || unit.Amount.Value != tt.value ||
				unit.Amount.CurrencyCode != tt.currency || ctx["return_url"] != returnTo || ctx["cancel_url"] != cancelTo ||
				ctx["user_action"] != "PAY_NOW" || ctx["shipping_preference"] != "NO_SHIPPING" ||
				(ctx["brand_name"] == "Fjord Works") != tt.brand {
				t.Errorf("asked with key %q for %s", r.Header.Get("PayPal-Request-Id"), body)
			}
		})
	}
}

// What PayPal is never asked: a payment by card, one with nobody there from
// no account saved, and one of an account given on PayPal's page without the
// addresses to come back to.
func TestPayRefuses(t *testing.T) {
	tests := []struct {
		name   string
		change func(*provider.Request)
		want   error
	}{
		{"a card", func(r *provider.Request) { r.Method = provider.MethodCard }, errors.ErrUnsupported},
		{"nobody there, from no account saved", func(r *provider.Request) { r.OffSession = true }, nil},
		{"nowhere to come back to", func(r *provider.Request) { r.ReturnURL = "" }, nil},
		{"nowhere to cancel to", func(r *provider.Request) { r.CancelURL = "" }, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			req := request()
			tt.change(&req)
			_, err := testProvider(t, f).Pay(t.Context(), req)
			if err == nil || (tt.want != nil && !errors.Is(err, tt.want)) || f.count(http.MethodPost, ordersPath) != 0 {
				t.Fatalf("Pay = %v, with %d orders made", err, f.count(http.MethodPost, ordersPath))
			}
		})
	}
	f := newFake(t)
	f.on(http.MethodPost, ordersPath, answer(http.StatusServiceUnavailable, refusal("INTERNAL_SERVICE_ERROR", "no")))
	_, err := testProvider(t, f).Pay(t.Context(), request())
	wantErr(t, err, provider.ErrUnavailable)
	if f.count(http.MethodPost, ordersPath) != 2 {
		t.Errorf("an order with its key was sent %d times, want again once", f.count(http.MethodPost, ordersPath))
	}
}

// An order read back stands as its capture does once it has one, and waits
// for the customer until then, unless it was voided; the account that
// approved it is named, and the capture is the charge.
func TestPayment(t *testing.T) {
	tests := []struct {
		name    string
		order   string
		status  provider.Status
		code    string
		charge  string
		payer   string
		approve string
	}{
		{"made", orderJSON("PAYER_ACTION_REQUIRED", ""), provider.RequiresAction, "", "", "", approve},
		{"approved", orderJSON("APPROVED", ""), provider.RequiresAction, "", "", payerMail, approve},
		{"voided", orderJSON("VOIDED", ""), provider.Canceled, "", "", "", ""},
		{"captured", orderJSON("COMPLETED", "COMPLETED"), provider.Succeeded, "", captureID, payerMail, ""},
		{"refunded since", orderJSON("COMPLETED", "PARTIALLY_REFUNDED"), provider.Succeeded, "", captureID, payerMail, ""},
		{"pending", orderJSON("COMPLETED", "PENDING"), provider.Processing, "", captureID, payerMail, ""},
		{"declined", orderJSON("COMPLETED", "DECLINED"), provider.Failed, "declined", captureID, payerMail, ""},
		{"the payer named the old way", strings.Replace(orderJSON("APPROVED", ""), `"payment_source":{"paypal":`+
			`{"email_address":"office@harborpine.example","account_id":"QYR5Z8XDVJNXQ"}}`,
			`"payer":{"email_address":"old@harborpine.example"}`, 1),
			provider.RequiresAction, "", "", "old@harborpine.example", approve},
		{"no page to approve on", strings.Replace(orderJSON("PAYER_ACTION_REQUIRED", ""), `"rel":"payer-action"`,
			`"rel":"edit"`, 1), provider.RequiresAction, "", "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			f.on(http.MethodGet, ordersPath+"/"+orderID, answer(http.StatusOK, tt.order))
			got, err := testProvider(t, f).Payment(t.Context(), orderID)
			if err != nil {
				t.Fatal(err)
			}
			want := provider.Result{
				ID: orderID, Status: tt.status, Amount: 233730, Currency: "USD", Reference: "ref-1",
				ApproveURL: tt.approve, PayerEmail: tt.payer, ChargeID: tt.charge, FailureCode: tt.code,
			}
			if got != want {
				t.Errorf("Payment =\n%+v, want\n%+v", got, want)
			}
		})
	}
}

// An order BillCycle cannot read as a payment is an error, never a guess.
func TestPaymentUnread(t *testing.T) {
	tests := []struct {
		name  string
		order string
	}{
		{"a capture in no known state", orderJSON("COMPLETED", "WHATEVER")},
		{"an order in no known state", orderJSON("SOMETHING", "")},
		{"nothing to pay", `{"id":"5O190127TN364715T","status":"CREATED","purchase_units":[]}`},
		{"no amount", `{"id":"5O190127TN364715T","status":"CREATED","purchase_units":[{"amount":{}}]}`},
		{"a capture of no amount", strings.Replace(orderJSON("COMPLETED", "COMPLETED"),
			`"captures":[{"id":"7KX40912TB3385519","status":"COMPLETED","custom_id":"ref-1",`+
				`"amount":{"currency_code":"USD","value":"2337.30"}`,
			`"captures":[{"id":"7KX40912TB3385519","status":"COMPLETED","amount":{"currency_code":"USD","value":"x"}`, 1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			f.on(http.MethodGet, ordersPath+"/"+orderID, answer(http.StatusOK, tt.order))
			if got, err := testProvider(t, f).Payment(t.Context(), orderID); err == nil {
				t.Fatalf("Payment = %+v", got)
			}
		})
	}
	f := newFake(t)
	f.on(http.MethodGet, ordersPath+"/"+orderID, answer(http.StatusNotFound, refusal("RESOURCE_NOT_FOUND", "no")))
	p := testProvider(t, f)
	_, err := p.Payment(t.Context(), orderID)
	wantErr(t, err, provider.ErrNotFound)
	_, err = p.Payment(t.Context(), "../v1/identity")
	wantErr(t, err, provider.ErrNotFound)
}

// An approved order is captured once the customer is back, with a request ID
// of its own; PayPal refusing the payer's funding is a payment that failed,
// an order captured already is read back, and one not approved yet waits.
func TestComplete(t *testing.T) {
	tests := []struct {
		name     string
		read     route
		capture  route
		captures int
		status   provider.Status
		code     string
	}{
		{"approved", answer(http.StatusOK, orderJSON("APPROVED", "")),
			answer(http.StatusCreated, orderJSON("COMPLETED", "COMPLETED")), 1, provider.Succeeded, ""},
		{"pending at PayPal", answer(http.StatusOK, orderJSON("APPROVED", "")),
			answer(http.StatusCreated, orderJSON("COMPLETED", "PENDING")), 1, provider.Processing, ""},
		{"the funding refused",
			answer(http.StatusOK, orderJSON("APPROVED", "")),
			answer(http.StatusUnprocessableEntity, refusal("UNPROCESSABLE_ENTITY", "no", "INSTRUMENT_DECLINED")),
			1, provider.Failed, codeInstrumentDeclined},
		{"captured already",
			inTurn(answer(http.StatusOK, orderJSON("APPROVED", "")), answer(http.StatusOK, orderJSON("COMPLETED", "COMPLETED"))),
			answer(http.StatusUnprocessableEntity, refusal("UNPROCESSABLE_ENTITY", "no", "ORDER_ALREADY_CAPTURED")),
			1, provider.Succeeded, ""},
		{"not approved after all", answer(http.StatusOK, orderJSON("APPROVED", "")),
			answer(http.StatusUnprocessableEntity, refusal("UNPROCESSABLE_ENTITY", "no", "ORDER_NOT_APPROVED")),
			1, provider.RequiresAction, ""},
		{"the payer must act", answer(http.StatusOK, orderJSON("APPROVED", "")),
			answer(http.StatusUnprocessableEntity, refusal("UNPROCESSABLE_ENTITY", "no", "PAYER_ACTION_REQUIRED")),
			1, provider.RequiresAction, ""},
		{"not approved yet", answer(http.StatusOK, orderJSON("PAYER_ACTION_REQUIRED", "")), nil, 0,
			provider.RequiresAction, ""},
		{"captured before", answer(http.StatusOK, orderJSON("COMPLETED", "COMPLETED")), nil, 0, provider.Succeeded, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			f.on(http.MethodGet, ordersPath+"/"+orderID, tt.read)
			if tt.capture != nil {
				f.on(http.MethodPost, ordersPath+"/"+orderID+"/capture", tt.capture)
			}
			got, err := testProvider(t, f).Complete(t.Context(), orderID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != tt.status || got.FailureCode != tt.code || got.ID != orderID ||
				f.count(http.MethodPost, ordersPath+"/"+orderID+"/capture") != tt.captures {
				t.Errorf("Complete = %+v, after %d captures", got, f.count(http.MethodPost, ordersPath+"/"+orderID+"/capture"))
			}
			if r, _ := f.last(http.MethodPost, ordersPath+"/"+orderID+"/capture"); r != nil &&
				r.Header.Get("PayPal-Request-Id") != orderID+":capture" {
				t.Errorf("captured with key %q", r.Header.Get("PayPal-Request-Id"))
			}
		})
	}
}

// What else goes wrong completing an order is an error.
func TestCompleteFails(t *testing.T) {
	f := newFake(t)
	f.on(http.MethodGet, ordersPath+"/"+orderID, answer(http.StatusOK, orderJSON("APPROVED", "")))
	f.on(http.MethodPost, ordersPath+"/"+orderID+"/capture",
		answer(http.StatusUnprocessableEntity, refusal("UNPROCESSABLE_ENTITY", "no", "AMOUNT_MISMATCH")))
	p := testProvider(t, f)
	if got, err := p.Complete(t.Context(), orderID); err == nil || errors.Is(err, provider.ErrUnavailable) {
		t.Fatalf("Complete = %+v, %v", got, err)
	}
	_, err := p.Complete(t.Context(), "not an order")
	wantErr(t, err, provider.ErrNotFound)
	if err := p.CancelPayment(t.Context(), orderID); err != nil {
		t.Fatal(err)
	}
}

// What PayPal is not asked for through BillCycle is refused plainly.
func TestUnsupported(t *testing.T) {
	p, err := New(Options{ClientID: clientID, Secret: secret, WebhookID: webhookID}, logger())
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	for name, call := range map[string]func() error{
		"SaveCustomer": func() error { _, err := p.SaveCustomer(ctx, provider.Customer{}); return err },
		"Card":         func() error { _, err := p.Card(ctx, "x"); return err },
	} {
		t.Run(name, func(t *testing.T) {
			wantErr(t, call(), errors.ErrUnsupported)
		})
	}
}

// withFee is order, whose capture has been made, with PayPal saying it kept
// fee of it, written as PayPal writes an amount.
func withFee(order, fee string) string {
	return strings.Replace(order, fmt.Sprintf(`"id":%q,`, captureID), fmt.Sprintf(`"id":%q,`, captureID)+
		`"seller_receivable_breakdown":{"gross_amount":{"currency_code":"USD","value":"2337.30"},"paypal_fee":`+fee+
		`,"net_amount":{"currency_code":"USD","value":"2255.73"}},`, 1)
}

// What PayPal kept of a capture is read from its breakdown, in the currency
// PayPal kept it in, in that currency's minor units; a capture PayPal has
// not worked its fee out for yet, and one whose fee is no amount, say
// nothing of it, and are read all the same.
func TestWhatPayPalKept(t *testing.T) {
	tests := []struct {
		name     string
		order    string
		fee      *int64
		currency string
	}{
		{"in the payment's currency", withFee(orderJSON("COMPLETED", "COMPLETED"),
			`{"currency_code":"USD","value":"81.57"}`), kept(8157), "USD"},
		{"in another currency", withFee(orderJSON("COMPLETED", "COMPLETED"),
			`{"currency_code":"eur","value":"75.2"}`), kept(7520), "EUR"},
		{"in a currency without cents", withFee(orderJSON("COMPLETED", "COMPLETED"),
			`{"currency_code":"JPY","value":"1200"}`), kept(1200), "JPY"},
		{"nothing kept", withFee(orderJSON("COMPLETED", "COMPLETED"), `{"currency_code":"USD","value":"0.00"}`),
			kept(0), "USD"},
		{"of a capture held back", withFee(orderJSON("COMPLETED", "PENDING"),
			`{"currency_code":"USD","value":"81.57"}`), kept(8157), "USD"},
		{"not worked out yet", orderJSON("COMPLETED", "COMPLETED"), nil, ""},
		{"written as no amount", withFee(orderJSON("COMPLETED", "COMPLETED"),
			`{"currency_code":"USD","value":"lots"}`), nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			f.on(http.MethodGet, ordersPath+"/"+orderID, answer(http.StatusOK, tt.order))
			got, err := testProvider(t, f).Payment(t.Context(), orderID)
			if err != nil {
				t.Fatal(err)
			}
			if got.ChargeID != captureID || got.Amount != 233730 || !sameFee(got.ProviderFee, tt.fee) ||
				got.ProviderFeeCurrency != tt.currency {
				t.Errorf("Payment = %+v, kept %v %q; want %v %q", got, got.ProviderFee, got.ProviderFeeCurrency, tt.fee,
					tt.currency)
			}
		})
	}
	// The capture made as the customer comes back says it with the rest.
	f := newFake(t)
	f.on(http.MethodGet, ordersPath+"/"+orderID, answer(http.StatusOK, orderJSON("APPROVED", "")))
	f.on(http.MethodPost, ordersPath+"/"+orderID+"/capture", answer(http.StatusCreated,
		withFee(orderJSON("COMPLETED", "COMPLETED"), `{"currency_code":"USD","value":"81.57"}`)))
	got, err := testProvider(t, f).Complete(t.Context(), orderID)
	if err != nil || got.Status != provider.Succeeded || !sameFee(got.ProviderFee, kept(8157)) ||
		got.ProviderFeeCurrency != "USD" {
		t.Errorf("Complete = %+v, kept %v, %v", got, got.ProviderFee, err)
	}
}

// kept is a fee as a result says it.
func kept(n int64) *int64 { return &n }

// sameFee reports whether two fees, as results say them, are the same: both
// none, or both the same amount.
func sameFee(a, b *int64) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

// Amounts are read in their currency's minor units, whatever zeros PayPal
// writes beyond its places, and anything else is no amount.
func TestMinor(t *testing.T) {
	tests := []struct {
		value, currency string
		want            int64
		ok              bool
	}{
		{"2337.30", "usd", 233730, true},
		{"2337.3", "USD", 233730, true},
		{"2337", "USD", 233700, true},
		{"233730", "JPY", 233730, true},
		{"233730.00", "JPY", 233730, true},
		{"0.01", "EUR", 1, true},
		{"2337.301", "USD", 0, false},
		{"12.5", "JPY", 0, false},
		{"-5.00", "USD", 0, false},
		{".50", "USD", 0, false},
		{"1e3", "USD", 0, false},
		{"5.00", "", 0, false},
		{"99999999999999999999", "USD", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.value+" "+tt.currency, func(t *testing.T) {
			got, currency, err := minor(money{CurrencyCode: tt.currency, Value: tt.value})
			if (err == nil) != tt.ok || got != tt.want || (tt.ok && currency != strings.ToUpper(tt.currency)) {
				t.Errorf("minor = %d %s, %v", got, currency, err)
			}
		})
	}
}
