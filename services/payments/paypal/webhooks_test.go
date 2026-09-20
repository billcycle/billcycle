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
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/services/payments/provider"
)

// captureEvent is PayPal's event of type typ about the test's capture of
// the order, as delivered: laid out as PayPal lays it out, and with what
// encoding it again would escape.
func captureEvent(id, typ string) string {
	return fmt.Sprintf(`{"id":%q,"create_time":"2026-12-03T15:14:07.000Z","resource_type":"capture",`+
		`"event_type":%q,"summary":"Payment completed for $ 2337.30 <USD>",`+"\n  "+
		`"resource":{"id":%q,"status":"COMPLETED","custom_id":"ref-1",`+
		`"supplementary_data":{"related_ids":{"order_id":%q}}}}`, id, typ, captureID, orderID)
}

// refundEvent is PayPal's event of a refund of the test's capture, as
// delivered: its resource the refund, which leads up to the capture, and
// names order when it is not "".
func refundEvent(id, order string) string {
	data := ""
	if order != "" {
		data = fmt.Sprintf(`"supplementary_data":{"related_ids":{"order_id":%q}},`, order)
	}
	return fmt.Sprintf(`{"id":%q,"create_time":"2026-12-03T15:14:07.000Z","resource_type":"refund",`+
		`"event_type":%q,"summary":"A $ 500.00 USD capture payment was refunded",`+
		`"resource":{"id":"1JU08902781691411","status":"COMPLETED","amount":{"currency_code":"USD","value":"500.00"},%s`+
		`"links":[{"href":"https://api-m.paypal.com/v2/payments/refunds/1JU08902781691411","rel":"self","method":"GET"},`+
		`{"href":"https://api-m.paypal.com/v2/payments/captures/%s","rel":"up","method":"GET"}]}}`,
		id, EventCaptureRefunded, data, captureID)
}

// tokenEvent is PayPal's event of type typ about the test's payment token,
// as delivered: its resource the token, of PayPal's customer.
func tokenEvent(id, typ string) string {
	return fmt.Sprintf(`{"id":%q,"create_time":"2026-12-03T15:14:07.000Z","resource_type":"payment_token",`+
		`"event_type":%q,"summary":"A payment token has been created.",`+
		`"resource":{"id":%q,"customer":{"id":%q},"payment_source":{"paypal":{"email_address":%q}}}}`,
		id, typ, tokenID, customerID, payerMail)
}

// disputeEvent is PayPal's event of a dispute of the transactions given, by
// their seller_transaction_id, as delivered.
func disputeEvent(id string, transactions ...string) string {
	list := make([]string, len(transactions))
	for i, tx := range transactions {
		list[i] = fmt.Sprintf(`{"seller_transaction_id":%q,"seller_protection_eligible":true}`, tx)
	}
	return fmt.Sprintf(`{"id":%q,"create_time":"2026-12-03T15:14:07.000Z","resource_type":"dispute",`+
		`"event_type":%q,"summary":"A new dispute opened with Case # PP-D-27803",`+
		`"resource":{"dispute_id":"PP-D-27803","reason":"MERCHANDISE_OR_SERVICE_NOT_RECEIVED",`+
		`"status":"WAITING_FOR_SELLER_RESPONSE","dispute_amount":{"currency_code":"USD","value":"2337.30"},`+
		`"disputed_transactions":[%s]}}`, id, EventDisputeCreated, strings.Join(list, ","))
}

// signedBy is the headers PayPal signs an event with.
func signedBy() http.Header {
	h := http.Header{}
	h.Set("Paypal-Auth-Algo", "SHA256withRSA")
	h.Set("Paypal-Cert-Url", "https://api-m.paypal.com/v1/notifications/certs/CERT-360caa42-fca2a594-1d93a270")
	h.Set("Paypal-Transmission-Id", "69cd13f0-d67a-11e5-baa3-778b53f4ae55")
	h.Set("Paypal-Transmission-Sig", "lmI95Jx3Y9nhR5SJWlHVIWpg4AgFk7n9bCHSRxbrd8A9zrhdu2rMyFrmz+Zjh3s3boXB07VXCXUZy")
	h.Set("Paypal-Transmission-Time", "2026-12-03T15:14:09Z")
	return h
}

// An event PayPal signed is checked with PayPal, sent as it came beside the
// signature's headers and the webhook's ID; one PayPal does not vouch for,
// or that is not even an event, is refused.
func TestVerifyWebhook(t *testing.T) {
	body := captureEvent("WH-2WR32451HC0233532-67976317FL4543714", EventCaptureCompleted)
	tests := []struct {
		name    string
		header  func() http.Header
		body    string
		answer  route
		ok      bool
		asked   int
		offline bool
	}{
		{"signed", signedBy, body, answer(http.StatusOK, `{"verification_status":"SUCCESS"}`), true, 1, false},
		{"not PayPal's", signedBy, body, answer(http.StatusOK, `{"verification_status":"FAILURE"}`), false, 1, false},
		{"PayPal out of reach", signedBy, body,
			answer(http.StatusServiceUnavailable, refusal("SERVICE_UNAVAILABLE", "no")), false, 1, true},
		{"refused", signedBy, body, answer(http.StatusBadRequest, refusal("VALIDATION_ERROR", "no")), false, 1, false},
		{"no signature", func() http.Header {
			h := signedBy()
			h.Del("Paypal-Transmission-Sig")
			return h
		}, body, nil, false, 0, false},
		{"not JSON", signedBy, `{"id":`, nil, false, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			if tt.answer != nil {
				f.on(http.MethodPost, verifyPath, tt.answer)
			}
			err := testProvider(t, f).VerifyWebhook(t.Context(), tt.header(), []byte(tt.body))
			if (err == nil) != tt.ok || errors.Is(err, provider.ErrUnavailable) != tt.offline ||
				f.count(http.MethodPost, verifyPath) != tt.asked {
				t.Fatalf("VerifyWebhook = %v, after %d checks", err, f.count(http.MethodPost, verifyPath))
			}
			if tt.asked == 0 {
				return
			}
			_, sent := f.last(http.MethodPost, verifyPath)
			for _, want := range []string{
				`"webhook_event":` + tt.body + `}`, `"webhook_id":"` + webhookID + `"`, `"auth_algo":"SHA256withRSA"`,
				`"transmission_id":"69cd13f0-d67a-11e5-baa3-778b53f4ae55"`, `"transmission_time":"2026-12-03T15:14:09Z"`,
				`"cert_url":"https://api-m.paypal.com/v1/notifications/certs/CERT-360caa42-fca2a594-1d93a270"`,
				`"transmission_sig":"lmI95Jx3Y9nhR5SJWlHVIWpg4AgFk7n9bCHSRxbrd8A9zrhdu2rMyFrmz+Zjh3s3boXB07VXCXUZy"`,
			} {
				if !strings.Contains(sent, want) {
					t.Errorf("asked PayPal %s, without %s", sent, want)
				}
			}
		})
	}
}

// A capture completed or denied is a payment that changed, named by its
// order, with the capture as its charge; a dispute opened or changed is
// one to bring its capture's payment to where it stands, and one resolved
// its end; and a payment token made or deleted an account saved or
// removed, of PayPal's customer. Any other event, or one that names
// nothing BillCycle could find, is ignored.
func TestParseEvent(t *testing.T) {
	at := time.Date(2026, 12, 3, 15, 14, 7, 0, time.UTC)
	tests := []struct {
		name string
		body string
		want provider.Event
	}{
		{"completed", captureEvent("WH-1", EventCaptureCompleted), provider.Event{
			ID: "WH-1", Type: EventCaptureCompleted, Kind: provider.EventPayment, OccurredAt: at,
			PaymentID: orderID, ChargeID: captureID,
		}},
		{"denied", captureEvent("WH-2", EventCaptureDenied), provider.Event{
			ID: "WH-2", Type: EventCaptureDenied, Kind: provider.EventPayment, OccurredAt: at,
			PaymentID: orderID, ChargeID: captureID,
		}},
		{"refunded", refundEvent("WH-3", ""), provider.Event{
			ID: "WH-3", Type: EventCaptureRefunded, Kind: provider.EventRefunded, OccurredAt: at, ChargeID: captureID,
		}},
		{"refunded, of an order named", refundEvent("WH-3", orderID), provider.Event{
			ID: "WH-3", Type: EventCaptureRefunded, Kind: provider.EventRefunded, OccurredAt: at,
			PaymentID: orderID, ChargeID: captureID,
		}},
		{"a refund of no capture", strings.Replace(refundEvent("WH-3", ""), `"rel":"up"`, `"rel":"next"`, 1),
			provider.Event{ID: "WH-3", Type: EventCaptureRefunded, OccurredAt: at}},
		{"disputed", disputeEvent("WH-7", captureID), provider.Event{
			ID: "WH-7", Type: EventDisputeCreated, Kind: provider.EventDisputed, OccurredAt: at, ChargeID: captureID,
		}},
		{"disputed, its capture named second", disputeEvent("WH-7", "", "not/an/id", captureID), provider.Event{
			ID: "WH-7", Type: EventDisputeCreated, Kind: provider.EventDisputed, OccurredAt: at, ChargeID: captureID,
		}},
		{"a dispute of no capture", disputeEvent("WH-7", ""),
			provider.Event{ID: "WH-7", Type: EventDisputeCreated, OccurredAt: at}},
		{"a dispute changed", strings.Replace(disputeEvent("WH-10", captureID), EventDisputeCreated,
			EventDisputeUpdated, 1), provider.Event{
			ID: "WH-10", Type: EventDisputeUpdated, Kind: provider.EventDisputed, OccurredAt: at, ChargeID: captureID,
		}},
		{"a dispute resolved", strings.Replace(disputeEvent("WH-11", "not/an/id", captureID), EventDisputeCreated,
			EventDisputeResolved, 1), provider.Event{
			ID: "WH-11", Type: EventDisputeResolved, Kind: provider.EventDisputeClosed, OccurredAt: at,
			ChargeID: captureID,
		}},
		{"a dispute of no capture resolved", strings.Replace(disputeEvent("WH-11", "not/an/id"), EventDisputeCreated,
			EventDisputeResolved, 1), provider.Event{ID: "WH-11", Type: EventDisputeResolved, OccurredAt: at}},
		{"a capture of no order", strings.Replace(captureEvent("WH-4", EventCaptureCompleted), orderID, "", 1),
			provider.Event{ID: "WH-4", Type: EventCaptureCompleted, OccurredAt: at}},
		{"an account saved", tokenEvent("WH-8", EventTokenCreated), provider.Event{
			ID: "WH-8", Type: EventTokenCreated, Kind: provider.EventMethodSaved, OccurredAt: at,
			PaymentMethodID: tokenID, CustomerID: customerID,
		}},
		{"an account removed", tokenEvent("WH-9", EventTokenDeleted), provider.Event{
			ID: "WH-9", Type: EventTokenDeleted, Kind: provider.EventMethodRemoved, OccurredAt: at,
			PaymentMethodID: tokenID, CustomerID: customerID,
		}},
		{"a token of no ID", strings.Replace(tokenEvent("WH-9", EventTokenDeleted), `"id":"`+tokenID+`"`, `"id":""`, 1),
			provider.Event{ID: "WH-9", Type: EventTokenDeleted, OccurredAt: at}},
		{"one BillCycle has no use for", captureEvent("WH-5", "CHECKOUT.ORDER.APPROVED"), provider.Event{
			ID: "WH-5", Type: "CHECKOUT.ORDER.APPROVED", OccurredAt: at,
		}},
	}
	p := &Provider{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := p.ParseEvent([]byte(tt.body))
			if err != nil || got != tt.want {
				t.Fatalf("ParseEvent =\n%+v, %v, want\n%+v", got, err, tt.want)
			}
		})
	}
	for _, body := range []string{`{"id":`, `{"event_type":"PAYMENT.CAPTURE.COMPLETED"}`, `{"id":"WH-6"}`} {
		if got, err := p.ParseEvent([]byte(body)); err == nil {
			t.Errorf("ParseEvent(%s) = %+v", body, got)
		}
	}
}

// The events PayPal sent are listed page by page, by PayPal's own link to
// the next, which is taken as a page of the same list or not at all; those
// BillCycle has no use for are left out, and each is kept as PayPal wrote
// it.
func TestEvents(t *testing.T) {
	since := time.Date(2026, 12, 3, 14, 0, 0, 0, time.UTC)
	until := since.Add(time.Hour)
	next := func(href string) string {
		return fmt.Sprintf(`,"links":[{"href":"https://api-m.paypal.com/v1/notifications/webhooks-events","rel":"self"},`+
			`{"href":%q,"rel":"next","method":"GET"}]`, href)
	}
	page := func(links string, events ...string) route {
		return answer(http.StatusOK, `{"events":[`+strings.Join(events, ",")+`],"count":2`+links+`}`)
	}
	first, second := captureEvent("WH-1", EventCaptureCompleted), captureEvent("WH-3", EventCaptureDenied)
	unused := captureEvent("WH-2", "CHECKOUT.ORDER.APPROVED")

	f := newFake(t)
	f.on(http.MethodGet, eventsPath, inTurn(
		page(next("https://api-m.paypal.com"+eventsPath+"?page=2&page_size=300"), first, unused),
		page(next("https://elsewhere.example/v1/other?page=3"), second),
	))
	p := testProvider(t, f)
	got, err := p.Events(t.Context(), since, until)
	if err != nil || len(got) != 2 || string(got[0]) != first || string(got[1]) != second {
		t.Fatalf("Events = %q, %v", got, err)
	}
	r, _ := f.last(http.MethodGet, eventsPath)
	if f.count(http.MethodGet, eventsPath) != 2 || r.URL.Query().Get("page") != "2" {
		t.Errorf("asked %d pages, the last %s", f.count(http.MethodGet, eventsPath), r.URL)
	}
	first1 := f.asked[1].URL.Query()
	if first1.Get("start_time") != "2026-12-03T14:00:00Z" || first1.Get("end_time") != "2026-12-03T15:00:00Z" ||
		first1.Get("page_size") != "300" {
		t.Errorf("asked for %v", first1)
	}

	if got, err := p.Events(t.Context(), until, since); got != nil || err != nil {
		t.Errorf("Events of no time = %q, %v", got, err)
	}

	f = newFake(t)
	f.on(http.MethodGet, eventsPath, page(next("https://api-m.paypal.com"+eventsPath+"?page=again"), first))
	if got, err := testProvider(t, f).Events(t.Context(), since, until); err == nil ||
		f.count(http.MethodGet, eventsPath) != maxEventPages {
		t.Errorf("a list without end = %d events, %v, after %d pages", len(got), err, f.count(http.MethodGet, eventsPath))
	}

	f = newFake(t)
	f.on(http.MethodGet, eventsPath, answer(http.StatusServiceUnavailable, refusal("SERVICE_UNAVAILABLE", "no")))
	_, err = testProvider(t, f).Events(t.Context(), since, until)
	wantErr(t, err, provider.ErrUnavailable)
}
