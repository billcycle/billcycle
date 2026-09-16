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

package stripe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"time"

	sdk "github.com/stripe/stripe-go/v87"
	"github.com/stripe/stripe-go/v87/webhook"

	"github.com/billcycle/billcycle/services/payments/provider"
)

// SignatureHeader carries Stripe's signature of a webhook.
const SignatureHeader = "Stripe-Signature"

// The events the webhook endpoint at Stripe is to send, and what each means
// to BillCycle. Anything else is stored and ignored.
//
// Every state a payment can reach is here, though most payments are
// answered while the request that made them waits: the events are what
// finishes one whose browser went away during the bank's approval, and what
// tells of one that changed later. A card's network updating it (a new
// expiry date, or a new number for a card that was replaced) is how the card
// on file stays right without the customer typing it again. Refunds and
// chargebacks can be made in Stripe's dashboard, by nobody in BillCycle, and
// a chargeback is decided weeks after it came, which charge.dispute.closed
// says. Money a dispute took can come back after it closed, which
// charge.dispute.funds_reinstated says: a dispute lost and then won late, or
// withdrawn late, or the part refunded before, which Stripe usually gives
// back once a dispute for the whole charge is lost. Like every dispute's
// event, it is applied by reading where the charge's dispute stands now. A
// card payment's fee is known only once Stripe attaches the charge's
// balance transaction, a few seconds after the charge and so after the
// payment has been answered, which charge.updated says.
var eventKinds = map[string]provider.EventKind{
	"payment_intent.succeeded":             provider.EventPayment,
	"payment_intent.payment_failed":        provider.EventPayment,
	"payment_intent.canceled":              provider.EventPayment,
	"payment_intent.requires_action":       provider.EventPayment,
	"payment_intent.processing":            provider.EventPayment,
	"payment_method.automatically_updated": provider.EventCardChanged,
	"payment_method.updated":               provider.EventCardChanged,
	"charge.refunded":                      provider.EventRefunded,
	"charge.updated":                       provider.EventChargeChanged,
	"charge.dispute.created":               provider.EventDisputed,
	"charge.dispute.closed":                provider.EventDisputeClosed,
	"charge.dispute.funds_reinstated":      provider.EventDisputeClosed,
	"payment_method.detached":              provider.EventMethodRemoved,
}

// EventTypes is the events the webhook endpoint at Stripe must send, sorted:
// what an operator enables on the endpoint, and what the catch-up lists.
func EventTypes() []string {
	out := make([]string, 0, len(eventKinds))
	for t := range eventKinds {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// VerifyWebhook checks Stripe's signature on the raw body, and that it was
// made in the last five minutes, which is what stops a recorded delivery
// being sent again later.
func (p *Provider) VerifyWebhook(_ context.Context, header http.Header, body []byte) error {
	sig := header.Get(SignatureHeader)
	if sig == "" {
		return errors.New("no " + SignatureHeader + " header")
	}
	if err := webhook.ValidatePayload(body, sig, p.opts.WebhookSecret); err != nil {
		return fmt.Errorf("stripe signature: %w", err)
	}
	return nil
}

// ref is a reference to another object: its ID, or the object itself when
// it was expanded. Either reads as the ID.
type ref string

func (r *ref) UnmarshalJSON(b []byte) error {
	// A string is the ID, and null none; anything else is the object.
	var id string
	if json.Unmarshal(b, &id) == nil {
		*r = ref(id)
		return nil
	}
	var obj struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(b, &obj); err != nil {
		return err
	}
	*r = ref(obj.ID)
	return nil
}

// object is what this adapter reads of an event's object, whichever kind it
// is: the IDs that say what to read back from the API.
type object struct {
	ID            string `json:"id"`
	Object        string `json:"object"`
	Customer      ref    `json:"customer"`
	Charge        ref    `json:"charge"`
	PaymentIntent ref    `json:"payment_intent"`
}

// ParseEvent reads the event's type and the IDs it names. It does not go
// through Stripe's own event type, which checks the event's API version
// against the library's: the IDs read here are the same in every version,
// and refusing an event over its version would lose it.
func (p *Provider) ParseEvent(body []byte) (provider.Event, error) {
	var e struct {
		ID      string `json:"id"`
		Object  string `json:"object"`
		Type    string `json:"type"`
		Created int64  `json:"created"`
		Data    struct {
			Object json.RawMessage `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &e); err != nil {
		return provider.Event{}, fmt.Errorf("read a Stripe event: %w", err)
	}
	if e.Object != "event" || e.ID == "" || e.Type == "" {
		return provider.Event{}, errors.New("not a Stripe event")
	}
	out := provider.Event{ID: e.ID, Type: e.Type, Kind: eventKinds[e.Type], OccurredAt: time.Unix(e.Created, 0).UTC()}
	if out.Kind == "" {
		return out, nil
	}
	var obj object
	if err := json.Unmarshal(e.Data.Object, &obj); err != nil {
		return provider.Event{}, fmt.Errorf("read the object of Stripe event %s: %w", e.ID, err)
	}
	out.CustomerID = string(obj.Customer)
	switch out.Kind {
	case provider.EventPayment:
		out.PaymentID = obj.ID
	case provider.EventCardChanged, provider.EventMethodRemoved:
		out.PaymentMethodID = obj.ID
	case provider.EventRefunded, provider.EventChargeChanged:
		out.ChargeID, out.PaymentID = obj.ID, string(obj.PaymentIntent)
	case provider.EventDisputed, provider.EventDisputeClosed:
		// A dispute names its charge and payment, not the customer: BillCycle
		// finds the customer from the payment.
		out.ChargeID, out.PaymentID = string(obj.Charge), string(obj.PaymentIntent)
	}
	return out, nil
}

// Events lists the events of the kinds BillCycle acts on from since until
// until, each as the event Stripe sent: a listed event has every field a
// delivered one has, so it is stored and worked exactly as one would be.
// Stripe keeps thirty days of events, far more than the catch-up looks back.
func (p *Provider) Events(ctx context.Context, since, until time.Time) ([][]byte, error) {
	if !since.Before(until) {
		return nil, nil
	}
	params := &sdk.EventListParams{
		CreatedRange: &sdk.RangeQueryParams{GreaterThanOrEqual: since.Unix(), LesserThan: until.Unix()},
		Types:        sdk.StringSlice(EventTypes()),
	}
	params.Limit = sdk.Int64(100)
	var out [][]byte
	for ev, err := range p.client.V1Events.List(ctx, params).All(ctx) {
		if err != nil {
			return nil, wrap("list Stripe's events", err)
		}
		// An event read from Stripe's JSON encodes again.
		body, _ := json.Marshal(ev)
		out = append(out, body)
	}
	return out, nil
}
