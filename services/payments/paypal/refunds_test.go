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
	"reflect"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/payments/provider"
)

// The refunds the tests make, as PayPal names them.
const (
	refundID  = "1JU08902781691411"
	refundID2 = "8VW64185DK2306829"
)

// refundJSON is a refund of the test's capture as PayPal answers it: id,
// with status, of value in dollars ("" for none written), made at created.
func refundJSON(id, status, value, created string) string {
	amount := ""
	if value != "" {
		amount = fmt.Sprintf(`"amount":{"currency_code":"USD","value":%q},`, value)
	}
	return fmt.Sprintf(`{"id":%q,%s"status":%q,"create_time":%q,"update_time":%q,"links":[`+
		`{"href":"https://api-m.paypal.com/v2/payments/refunds/%s","rel":"self","method":"GET"},`+
		`{"href":"https://api-m.paypal.com/v2/payments/captures/%s","rel":"up","method":"GET"}]}`,
		id, amount, status, created, created, id, captureID)
}

// The links a capture read on its own leads by: itself, and up to its order.
const (
	selfLink = `{"href":"https://api-m.paypal.com/v2/payments/captures/` + captureID + `","rel":"self","method":"GET"}`
	upLink   = `{"href":"https://api-m.paypal.com/v2/checkout/orders/` + orderID + `","rel":"up","method":"GET"}`
)

// capturedJSON is the test's capture as PayPal answers it read: with status
// and the reason for it ("" for none), of order by its supplementary data
// ("" for none), and with links.
func capturedJSON(status, reason, order string, links ...string) string {
	details, data := "", ""
	if reason != "" {
		details = fmt.Sprintf(`"status_details":{"reason":%q},`, reason)
	}
	if order != "" {
		data = fmt.Sprintf(`"supplementary_data":{"related_ids":{"order_id":%q}},`, order)
	}
	return fmt.Sprintf(`{"id":%q,"status":%q,%s"amount":{"currency_code":"USD","value":"2337.30"},`+
		`"final_capture":true,%s"links":[%s]}`, captureID, status, details, data, strings.Join(links, ","))
}

// refundedOrder is the test's order, captured, with refunds listed as PayPal
// lists them on it.
func refundedOrder(refunds ...string) string {
	return fmt.Sprintf(`{"id":%q,"status":"COMPLETED","purchase_units":[{"reference_id":"default","custom_id":"ref-1",`+
		`"amount":{"currency_code":"USD","value":"2337.30"},"payments":{"captures":[{"id":%q,`+
		`"status":"PARTIALLY_REFUNDED","amount":{"currency_code":"USD","value":"2337.30"}}],"refunds":[%s]}}]}`,
		orderID, captureID, strings.Join(refunds, ","))
}

// A refund is asked of the capture that took the payment's money: of all
// that is left with nothing written, or of an amount in the payment's
// currency, under the reference as its request ID, so that it is made once
// however often it is asked for. What PayPal answers is the refund made, or
// to be finished, or why there was none.
func TestRefund(t *testing.T) {
	const at = "2026-12-05T10:12:44Z"
	path := capturesPath + "/" + captureID + "/refund"
	whole := provider.RefundRequest{Reference: "PAY-0042:1", PaymentID: orderID, ChargeID: captureID}
	part := whole
	part.Amount, part.Currency = 50000, "usd"
	tests := []struct {
		name   string
		req    provider.RefundRequest
		answer route
		sent   string
		want   provider.Refund
		is     error
		fails  bool
	}{
		{"all that is left", whole, answer(http.StatusCreated, refundJSON(refundID, "COMPLETED", "2337.30", at)),
			`{}`, provider.Refund{ID: refundID, Amount: 233730, Currency: "USD"}, nil, false},
		{"part, in the payment's currency", part, answer(http.StatusCreated, refundJSON(refundID, "COMPLETED", "500.00", at)),
			`{"amount":{"currency_code":"USD","value":"500.00"}}`,
			provider.Refund{ID: refundID, Amount: 50000, Currency: "USD"}, nil, false},
		{"to be finished", part, answer(http.StatusCreated, refundJSON(refundID, "PENDING", "500.00", at)),
			`{"amount":{"currency_code":"USD","value":"500.00"}}`,
			provider.Refund{ID: refundID, Amount: 50000, Currency: "USD", Pending: true}, nil, false},
		{"answered without its amount", part, answer(http.StatusCreated, refundJSON(refundID, "COMPLETED", "", at)),
			`{"amount":{"currency_code":"USD","value":"500.00"}}`,
			provider.Refund{ID: refundID, Amount: 50000, Currency: "USD"}, nil, false},
		{"all, answered without its amount", whole, answer(http.StatusCreated, refundJSON(refundID, "COMPLETED", "", at)),
			`{}`, provider.Refund{}, errNoAmount, true},
		{"failed at once", part, answer(http.StatusCreated, refundJSON(refundID, "FAILED", "500.00", at)),
			`{"amount":{"currency_code":"USD","value":"500.00"}}`, provider.Refund{}, nil, true},
		{"an amount PayPal writes wrong", part, answer(http.StatusCreated, refundJSON(refundID, "COMPLETED", "500.001", at)),
			`{"amount":{"currency_code":"USD","value":"500.00"}}`, provider.Refund{}, nil, true},
		{"refunded in full already", whole, answer(http.StatusUnprocessableEntity,
			refusal("UNPROCESSABLE_ENTITY", "The requested action could not be performed.", "CAPTURE_FULLY_REFUNDED")),
			`{}`, provider.Refund{}, provider.ErrNothingToRefund, true},
		{"more than is left", part, answer(http.StatusUnprocessableEntity,
			refusal("UNPROCESSABLE_ENTITY", "The requested action could not be performed.", "REFUND_AMOUNT_EXCEEDED")),
			`{"amount":{"currency_code":"USD","value":"500.00"}}`, provider.Refund{}, provider.ErrNothingToRefund, true},
		{"refused for another reason", part, answer(http.StatusUnprocessableEntity,
			refusal("UNPROCESSABLE_ENTITY", "The requested action could not be performed.", "REFUND_TIME_LIMIT_EXCEEDED")),
			`{"amount":{"currency_code":"USD","value":"500.00"}}`, provider.Refund{}, nil, true},
		{"PayPal down", part, answer(http.StatusServiceUnavailable, refusal("SERVICE_UNAVAILABLE", "no")),
			`{"amount":{"currency_code":"USD","value":"500.00"}}`, provider.Refund{}, provider.ErrUnavailable, true},
		{"no such capture", part, answer(http.StatusNotFound, refusal("RESOURCE_NOT_FOUND", "no", "INVALID_RESOURCE_ID")),
			`{"amount":{"currency_code":"USD","value":"500.00"}}`, provider.Refund{}, provider.ErrNotFound, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			f.on(http.MethodPost, path, tt.answer)
			got, err := testProvider(t, f).Refund(t.Context(), tt.req)
			switch {
			case tt.fails && err == nil, !tt.fails && err != nil:
				t.Fatalf("Refund = %+v, %v", got, err)
			case tt.is != nil && !errors.Is(err, tt.is):
				t.Fatalf("Refund's error = %v, want %v", err, tt.is)
			case tt.is == nil && errors.Is(err, provider.ErrNothingToRefund):
				t.Fatalf("Refund's error = %v, which is no refusal for nothing left", err)
			case got != tt.want:
				t.Fatalf("Refund = %+v, want %+v", got, tt.want)
			}
			r, body := f.last(http.MethodPost, path)
			if body != tt.sent || r.Header.Get("PayPal-Request-Id") != "refund:PAY-0042:1" {
				t.Errorf("sent %s with %v", body, r.Header)
			}
		})
	}
}

// A refund PayPal read and won't make says why, for staff: in plain words
// for the reasons BillCycle knows, and otherwise in PayPal's own, from the
// issue's description or else its message. A request PayPal can't read is
// this server's mistake, and no such refusal.
func TestRefundRefused(t *testing.T) {
	const unprocessable = "The requested action could not be performed, semantically incorrect, or failed " +
		"business validation."
	path := capturesPath + "/" + captureID + "/refund"
	req := provider.RefundRequest{Reference: "PAY-0042:1", PaymentID: orderID, ChargeID: captureID, Amount: 50000,
		Currency: "USD"}
	tests := []struct {
		name   string
		status int
		body   string
		why    string
	}{
		{"older than PayPal gives back", http.StatusUnprocessableEntity,
			refusal("UNPROCESSABLE_ENTITY", unprocessable, "REFUND_NOT_ALLOWED_AFTER_180_DAYS"),
			"PayPal refunds payments for 180 days after they are made, and this one is older."},
		{"a case open about it", http.StatusUnprocessableEntity,
			refusal("UNPROCESSABLE_ENTITY", unprocessable, "TRANSACTION_DISPUTED"),
			"The payer has a case open about it at PayPal, and until it is closed PayPal won't refund part of it."},
		{"a reason PayPal describes", http.StatusUnprocessableEntity,
			`{"name":"UNPROCESSABLE_ENTITY","message":"x","details":[{"issue":"REFUND_TIME_LIMIT_EXCEEDED",` +
				`"description":"You are over the time limit to perform a refund on this capture."}]}`,
			"You are over the time limit to perform a refund on this capture."},
		{"a reason only in PayPal's message", http.StatusUnprocessableEntity,
			refusal("UNPROCESSABLE_ENTITY", unprocessable), unprocessable},
		{"no reason at all", http.StatusUnprocessableEntity, `{}`, "PayPal didn't say why."},
		{"a request PayPal can't read", http.StatusBadRequest,
			refusal("INVALID_REQUEST", "Request is not well-formed.", "INVALID_STRING_LENGTH"), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			f.on(http.MethodPost, path, answer(tt.status, tt.body))
			_, err := testProvider(t, f).Refund(t.Context(), req)
			var refused *provider.RefusedError
			switch {
			case err == nil:
				t.Fatal("Refund made a refund PayPal refused")
			case errors.As(err, &refused) != (tt.why != ""):
				t.Fatalf("Refund's error = %v, want a refusal saying %q", err, tt.why)
			case refused != nil && string(refused.Why) != tt.why:
				t.Errorf("the refusal says %q, want %q", refused.Why, tt.why)
			case errors.Is(err, provider.ErrNothingToRefund), errors.Is(err, provider.ErrUnavailable):
				t.Errorf("Refund's error = %v, which is another kind", err)
			}
		})
	}
}

// A refund that could never be made is not asked for.
func TestRefundUnasked(t *testing.T) {
	ok := provider.RefundRequest{Reference: "PAY-0042:1", ChargeID: captureID, Amount: 50000, Currency: "USD"}
	tests := []struct {
		name string
		edit func(*provider.RefundRequest)
	}{
		{"no reference", func(r *provider.RefundRequest) { r.Reference = "" }},
		{"less than nothing", func(r *provider.RefundRequest) { r.Amount = -1 }},
		{"an amount of no currency", func(r *provider.RefundRequest) { r.Currency = "" }},
		{"no capture", func(r *provider.RefundRequest) { r.ChargeID = "" }},
		{"a capture that is no ID", func(r *provider.RefundRequest) { r.ChargeID = "../orders/" + orderID }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			req := ok
			tt.edit(&req)
			if got, err := testProvider(t, f).Refund(t.Context(), req); err == nil || len(f.asked) != 0 {
				t.Fatalf("Refund = %+v, %v, after %d requests", got, err, len(f.asked))
			}
		})
	}
}

// A capture is read back with the order it took the money of, by which
// BillCycle knows the payment, and the refunds of it that order lists, the
// oldest first: those that failed gave nothing back, and those of another
// capture are not its own. One PayPal holds back for a complaint or a
// chargeback, or took back for one, is disputed.
func TestCharge(t *testing.T) {
	capturePath, orderPath := capturesPath+"/"+captureID, ordersPath+"/"+orderID
	first := refundJSON(refundID, "COMPLETED", "500.00", "2026-12-05T10:12:44Z")
	second := refundJSON(refundID2, "PENDING", "100.00", "2026-12-06T08:00:00-07:00")
	failed := refundJSON("4PB53722XJ1748330", "FAILED", "50.00", "2026-12-05T11:00:00Z")
	elsewhere := strings.Replace(refundJSON("2DM45678XL9902841", "COMPLETED", "70.00", "2026-12-05T12:00:00Z"),
		captureID, "3C679366HH908993F", 1)
	unlinked := `{"id":"6RT09314AA5512908","status":"COMPLETED","amount":{"currency_code":"USD","value":"1.00"},` +
		`"create_time":"2026-12-07T09:00:00Z"}`
	refunds := []provider.Refund{
		{ID: refundID, Amount: 50000, Currency: "USD"},
		{ID: refundID2, Amount: 10000, Currency: "USD", Pending: true},
	}
	charge := provider.Charge{
		ID: captureID, PaymentID: orderID, Amount: 233730, Currency: "USD", Refunds: []provider.Refund{},
	}
	tests := []struct {
		name    string
		capture route
		order   route
		want    provider.Charge
		is      error
		fails   bool
	}{
		{"refunded twice", answer(http.StatusOK, capturedJSON("PARTIALLY_REFUNDED", "", orderID, selfLink, upLink)),
			answer(http.StatusOK, refundedOrder(second, failed, elsewhere, first)),
			func() provider.Charge { c := charge; c.Refunds, c.AmountRefunded = refunds, 60000; return c }(), nil, false},
		{"a refund that names no capture", answer(http.StatusOK, capturedJSON("PARTIALLY_REFUNDED", "", orderID)),
			answer(http.StatusOK, refundedOrder(unlinked)),
			func() provider.Charge {
				c := charge
				c.Refunds, c.AmountRefunded = []provider.Refund{{ID: "6RT09314AA5512908", Amount: 100, Currency: "USD"}}, 100
				return c
			}(), nil, false},
		{"its order by its link", answer(http.StatusOK, capturedJSON("COMPLETED", "", "", selfLink, upLink)),
			answer(http.StatusOK, refundedOrder()), charge, nil, false},
		{"held back for a complaint", answer(http.StatusOK, capturedJSON("PENDING", "BUYER_COMPLAINT", orderID)),
			answer(http.StatusOK, refundedOrder()),
			func() provider.Charge { c := charge; c.Disputed = true; return c }(), nil, false},
		{"held back for a chargeback", answer(http.StatusOK, capturedJSON("COMPLETED", "CHARGEBACK", orderID)),
			answer(http.StatusOK, refundedOrder()),
			func() provider.Charge { c := charge; c.Disputed = true; return c }(), nil, false},
		{"taken back", answer(http.StatusOK, capturedJSON("REVERSED", "", orderID)),
			answer(http.StatusOK, refundedOrder()),
			func() provider.Charge { c := charge; c.Disputed = true; return c }(), nil, false},
		{"of no order", answer(http.StatusOK, capturedJSON("COMPLETED", "", "", selfLink)), nil,
			func() provider.Charge { c := charge; c.PaymentID = ""; return c }(), nil, false},
		{"no such capture", answer(http.StatusNotFound, refusal("RESOURCE_NOT_FOUND", "no", "INVALID_RESOURCE_ID")), nil,
			provider.Charge{}, provider.ErrNotFound, true},
		{"its order unread", answer(http.StatusOK, capturedJSON("COMPLETED", "", orderID)),
			answer(http.StatusServiceUnavailable, refusal("SERVICE_UNAVAILABLE", "no")),
			provider.Charge{}, provider.ErrUnavailable, true},
		{"an amount PayPal writes wrong",
			answer(http.StatusOK, strings.Replace(capturedJSON("COMPLETED", "", orderID), "2337.30", "2337.305", 1)), nil,
			provider.Charge{}, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			f.on(http.MethodGet, capturePath, tt.capture)
			if tt.order != nil {
				// Never disputed: its disputes are read with its order.
				f.on(http.MethodGet, disputesPath, answer(http.StatusOK, `{"items":[]}`))
				f.on(http.MethodGet, orderPath, tt.order)
			}
			got, err := testProvider(t, f).Charge(t.Context(), captureID)
			switch {
			case tt.fails && err == nil, !tt.fails && err != nil:
				t.Fatalf("Charge = %+v, %v", got, err)
			case tt.is != nil && !errors.Is(err, tt.is):
				t.Fatalf("Charge's error = %v, want %v", err, tt.is)
			case !reflect.DeepEqual(got, tt.want):
				t.Fatalf("Charge =\n%+v, want\n%+v", got, tt.want)
			}
		})
	}

	f := newFake(t)
	if got, err := testProvider(t, f).Charge(t.Context(), "7KX40912/../x"); err == nil || len(f.asked) != 0 {
		t.Errorf("Charge of no ID = %+v, %v, after %d requests", got, err, len(f.asked))
	}
}

// An object's "up" link names what it belongs to, when it leads under the
// path given to an ID PayPal could be asked for.
func TestUpID(t *testing.T) {
	tests := []struct {
		name  string
		links string
		want  string
	}{
		{"a refund's capture", `[{"href":"https://api-m.paypal.com/v2/payments/refunds/R","rel":"self"},` +
			`{"href":"https://api-m.paypal.com/v2/payments/captures/` + captureID + `","rel":"up"}]`, captureID},
		{"no link up", `[{"href":"https://api-m.paypal.com/v2/payments/captures/` + captureID + `","rel":"self"}]`, ""},
		{"up to another kind", `[{"href":"https://api-m.paypal.com/v2/checkout/orders/` + orderID + `","rel":"up"}]`, ""},
		{"up to no ID", `[{"href":"https://api-m.paypal.com/v2/payments/captures/a/b","rel":"up"}]`, ""},
		{"no address", `[{"href":"https://api-m.paypal.com/%zz","rel":"up"},` +
			`{"href":"https://api-m.paypal.com/v2/payments/captures/` + captureID + `","rel":"up"}]`, captureID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var r refund
			if err := json.Unmarshal([]byte(`{"links":`+tt.links+`}`), &r); err != nil {
				t.Fatal(err)
			}
			if got := upID(r.Links, capturesPath); got != tt.want {
				t.Errorf("upID = %q, want %q", got, tt.want)
			}
		})
	}
}

// A payment's page in PayPal's own site is its capture's, live or in the
// sandbox as the keys are; nothing else has one.
func TestDashboardURL(t *testing.T) {
	live := testProvider(t, newFake(t))
	sandbox, err := New(Options{ClientID: clientID, Secret: secret, WebhookID: webhookID}, logger())
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		p        *Provider
		kind, id string
		want     string
	}{
		{"live", live, provider.LinkCharge, captureID, "https://www.paypal.com/activity/payment/" + captureID},
		{"in the sandbox", sandbox, provider.LinkCharge, captureID,
			"https://www.sandbox.paypal.com/activity/payment/" + captureID},
		{"an order", live, provider.LinkPayment, orderID, ""},
		{"a customer", live, provider.LinkCustomer, "QYR5Z8XDVJNXQ", ""},
		{"an event", live, provider.LinkEvent, "WH-1", ""},
		{"no ID", live, provider.LinkCharge, "", ""},
		{"no ID at all", live, provider.LinkCharge, "x/../y", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.p.DashboardURL(tt.kind, tt.id); got != tt.want {
				t.Errorf("DashboardURL = %q, want %q", got, tt.want)
			}
		})
	}
}
