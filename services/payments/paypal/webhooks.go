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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/billcycle/billcycle/services/payments/provider"
)

// verifyPath is where PayPal checks an event's signature for the app.
const verifyPath = "/v1/notifications/verify-webhook-signature"

// eventsPath is PayPal's list of the events it sent the app's webhooks.
const eventsPath = "/v1/notifications/webhooks-events"

// eventsPage is the most events PayPal lists on a page, as it refuses to be
// asked for more, and maxEventPages the most pages read in one catch-up: a
// month's events, the most one ever asks for, are fewer, and a list that
// runs on is not followed for ever. Verify: how far back the list reaches.
const (
	eventsPage    = 100
	maxEventPages = 150
)

// signatureHeaders are the headers PayPal signs an event with, by the
// verify request's name for each. Verify: the five, as named.
var signatureHeaders = []struct{ field, header string }{
	{"auth_algo", "PAYPAL-AUTH-ALGO"},
	{"cert_url", "PAYPAL-CERT-URL"},
	{"transmission_id", "PAYPAL-TRANSMISSION-ID"},
	{"transmission_sig", "PAYPAL-TRANSMISSION-SIG"},
	{"transmission_time", "PAYPAL-TRANSMISSION-TIME"},
}

// VerifyWebhook has PayPal check that an event came from PayPal, for the
// app's webhook: its signature headers, the webhook's ID and the event go to
// PayPal's verify request, which answers SUCCESS for an event it signed. An
// event without the headers, or that is not JSON, is refused before PayPal
// is asked. PayPal out of reach is provider.ErrUnavailable, so the event is
// answered with a status that has PayPal send it again later.
func (p *Provider) VerifyWebhook(ctx context.Context, header http.Header, body []byte) error {
	if !json.Valid(body) {
		return errors.New("paypal: the event is not JSON")
	}
	fields := map[string]string{"webhook_id": p.webhookID}
	for _, h := range signatureHeaders {
		v := header.Get(h.header)
		if v == "" {
			return fmt.Errorf("paypal: the event came without %s", h.header)
		}
		fields[h.field] = v
	}
	// Strings alone, which always encode.
	head, _ := json.Marshal(fields)
	// The event goes as it came, byte for byte, beside the fields: PayPal
	// checks the signature against what it sent, which the event encoded
	// again would not be. Verify: webhook_event taken as the raw body.
	payload := append(head[:len(head)-1:len(head)-1], `,"webhook_event":`...)
	payload = append(append(payload, body...), '}')
	var answer struct {
		VerificationStatus string `json:"verification_status"`
	}
	if err := p.client.do(ctx, call{
		op: "check an event's signature", method: http.MethodPost, path: verifyPath, raw: payload,
	}, &answer); err != nil {
		return err
	}
	if answer.VerificationStatus != "SUCCESS" {
		return fmt.Errorf("paypal: the event's signature is not PayPal's (%q)", answer.VerificationStatus)
	}
	return nil
}

// ParseEvent reads an event PayPal sent, or listed (ReadEvent).
func (p *Provider) ParseEvent(body []byte) (provider.Event, error) { return ReadEvent(body) }

// ReadEvent reads an event in PayPal's shape, as PayPal sends it and the
// development stand-in does. A capture completed or denied is a payment that
// changed, which names the order it took the money of, as BillCycle asked
// for the payment by it, and the capture. A refund names the capture it gave
// back from, by its "up" link, and a dispute the capture it disputes, which
// BillCycle reads back with its order and its latest dispute (Charge): a
// dispute opened or changed is one to bring the payment to where its
// dispute stands, and one resolved is its end, whichever of them comes
// first. An account saved, or taken off the business's vault, names its
// payment token, and PayPal's customer. Anything else is stored and
// ignored.
func ReadEvent(body []byte) (provider.Event, error) {
	var ev struct {
		ID         string    `json:"id"`
		EventType  string    `json:"event_type"`
		CreateTime time.Time `json:"create_time"`
		Resource   struct {
			ID string `json:"id"`
			// Verify: a capture's order, in
			// supplementary_data.related_ids.order_id, and a refund's too,
			// where PayPal gives it.
			SupplementaryData struct {
				RelatedIDs struct {
					OrderID string `json:"order_id"`
				} `json:"related_ids"`
			} `json:"supplementary_data"`
			// A refund's links, whose "up" leads to its capture.
			Links []link `json:"links"`
			// A dispute's transactions, each by the capture that took the
			// money. Verify: disputed_transactions[].seller_transaction_id.
			DisputedTransactions []struct {
				SellerTransactionID string `json:"seller_transaction_id"`
			} `json:"disputed_transactions"`
			// A payment token's customer at PayPal, the token itself being
			// the resource's ID. Verify: both, in the vault's events.
			Customer struct {
				ID string `json:"id"`
			} `json:"customer"`
		} `json:"resource"`
	}
	if err := json.Unmarshal(body, &ev); err != nil {
		return provider.Event{}, fmt.Errorf("paypal: read the event: %w", err)
	}
	if ev.ID == "" || ev.EventType == "" {
		return provider.Event{}, errors.New("paypal: the event has no ID or no type")
	}
	out := provider.Event{ID: ev.ID, Type: ev.EventType, OccurredAt: ev.CreateTime}
	switch ev.EventType {
	case EventCaptureCompleted, EventCaptureDenied:
		if order := ev.Resource.SupplementaryData.RelatedIDs.OrderID; order != "" {
			out.Kind, out.PaymentID, out.ChargeID = provider.EventPayment, order, ev.Resource.ID
		}
	case EventCaptureRefunded:
		if capture := upID(ev.Resource.Links, capturesPath); capture != "" {
			out.Kind, out.ChargeID = provider.EventRefunded, capture
			out.PaymentID = ev.Resource.SupplementaryData.RelatedIDs.OrderID
		}
	case EventDisputeCreated, EventDisputeUpdated, EventDisputeResolved:
		// The first transaction that names a capture PayPal could be asked
		// for: a dispute BillCycle could not read back is stored and
		// ignored, rather than tried in vain.
		for _, tx := range ev.Resource.DisputedTransactions {
			if objectID.MatchString(tx.SellerTransactionID) {
				out.Kind, out.ChargeID = provider.EventDisputed, tx.SellerTransactionID
				break
			}
		}
		if out.Kind != "" && ev.EventType == EventDisputeResolved {
			out.Kind = provider.EventDisputeClosed
		}
	case EventTokenCreated, EventTokenDeleted:
		if objectID.MatchString(ev.Resource.ID) {
			out.Kind, out.PaymentMethodID = provider.EventMethodSaved, ev.Resource.ID
			if ev.EventType == EventTokenDeleted {
				out.Kind = provider.EventMethodRemoved
			}
			out.CustomerID = ev.Resource.Customer.ID
		}
	}
	return out, nil
}

// Events lists the events of the kinds BillCycle acts on that PayPal sent
// from since until until, each as PayPal wrote it: a listed event is the
// event delivered, so it is stored and worked exactly as one would be. The
// list is read page by page, following PayPal's own link to the next, which
// is taken only as a page of the same list.
func (p *Provider) Events(ctx context.Context, since, until time.Time) ([][]byte, error) {
	if !since.Before(until) {
		return nil, nil
	}
	path := eventsPath + "?" + url.Values{
		"page_size":  {strconv.Itoa(eventsPage)},
		"start_time": {since.UTC().Format(time.RFC3339)},
		"end_time":   {until.UTC().Format(time.RFC3339)},
	}.Encode()
	used := EventTypes()
	var out [][]byte
	for range maxEventPages {
		var page struct {
			Events []json.RawMessage `json:"events"`
			Links  []link            `json:"links"`
		}
		if err := p.client.do(ctx, call{op: "list PayPal's events", method: http.MethodGet, path: path}, &page); err != nil {
			return nil, err
		}
		for _, raw := range page.Events {
			var head struct {
				EventType string `json:"event_type"`
			}
			if json.Unmarshal(raw, &head) == nil && slices.Contains(used, head.EventType) {
				out = append(out, raw)
			}
		}
		if path = nextPage(page.Links); path == "" {
			return out, nil
		}
	}
	return nil, fmt.Errorf("paypal: PayPal listed more than %d pages of events", maxEventPages)
}

// nextPage is the path and query of the list's next page, from PayPal's
// link to it, or "" at the last page. Only the query is taken, under the
// list's own path, so that the link can lead nowhere else.
func nextPage(links []link) string {
	for _, l := range links {
		if l.Rel != "next" {
			continue
		}
		if u, err := url.Parse(l.Href); err == nil && u.Path == eventsPath && u.RawQuery != "" {
			return eventsPath + "?" + u.RawQuery
		}
	}
	return ""
}
