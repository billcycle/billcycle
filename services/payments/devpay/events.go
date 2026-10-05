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

package devpay

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/billcycle/billcycle/services/payments/provider"
)

// event is an event as it travels: Stripe's type names, and only the IDs of
// the objects it is about, which is all BillCycle reads from one. The objects
// themselves are read back from the provider, as they are from Stripe.
type event struct {
	ID            string `json:"id"`
	Type          string `json:"type"`
	Created       int64  `json:"created"`
	Payment       string `json:"payment_intent,omitempty"`
	Setup         string `json:"setup_intent,omitempty"`
	PaymentMethod string `json:"payment_method,omitempty"`
	Charge        string `json:"charge,omitempty"`
	Customer      string `json:"customer,omitempty"`
}

// delivery is an event waiting to be sent to BillCycle.
type delivery struct {
	// ctx is the context of the call that made the event, without its
	// cancellation: an event half sent because a browser went away would
	// leave BillCycle behind the provider, which Stripe never does. Its values
	// (the request's ID) go on into the intake's logs.
	ctx  context.Context
	typ  string
	body []byte
	// done is closed once the event has been delivered, or refused.
	done chan struct{}
}

// logged is an event as it was made, for Events.
type logged struct {
	at   time.Time
	typ  string
	body []byte
}

// queueEvent makes an event of type typ and queues it for BillCycle, with p.mu
// held: an event is queued in the same hold that made the change it tells
// of, so events go out in the order the changes were made.
//
// They are delivered by a goroutine of their own, never by the call that
// made them. BillCycle may ask for a payment while it holds a transaction, and
// the intake stores the event in a transaction of its own; on SQLite, where
// one writer waits for another, delivering in the call would have that call
// wait on the very transaction waiting for it.
func (p *Provider) queueEvent(ctx context.Context, typ string, now time.Time, e event) {
	e.ID, e.Type, e.Created = newID(prefixEvent), typ, now.Unix()
	// An event is strings and a number, which always encode.
	body, _ := json.Marshal(e)
	// Kept before it is sent, so one BillCycle never takes can still be found
	// by the catch-up, as Stripe's would.
	p.made = append(p.made, logged{at: now, typ: typ, body: body})
	if p.deliver == nil {
		return
	}
	d := delivery{ctx: context.WithoutCancel(ctx), typ: typ, body: body, done: make(chan struct{})}
	p.queue = append(p.queue, d)
	p.lastDone = d.done
	if !p.delivering {
		p.delivering = true
		go p.deliverQueued()
	}
}

// deliverQueued sends the queued events to BillCycle, signed, oldest first,
// until none are left. There is one at a time, so they arrive in order.
func (p *Provider) deliverQueued() {
	for {
		p.mu.Lock()
		if len(p.queue) == 0 {
			p.delivering = false
			p.mu.Unlock()
			return
		}
		d := p.queue[0]
		p.queue = p.queue[1:]
		deliver := p.deliver
		p.mu.Unlock()

		header := http.Header{}
		header.Set(SignatureHeader, hex.EncodeToString(p.sign(d.body)))
		if err := deliver(d.ctx, header, d.body); err != nil {
			// Not sent again: the catch-up finds it in Events, as it finds
			// a webhook Stripe gave up on.
			p.log.Error("BillCycle refused a development event", "type", d.typ, "error", err)
		}
		close(d.done)
	}
}

// Flush waits until every event made so far has been delivered to BillCycle,
// or refused by it, or ctx ends. Tests call it before they look at what an
// event did; Authenticate and Simulate call it before they return.
func (p *Provider) Flush(ctx context.Context) error {
	p.mu.Lock()
	done := p.lastDone
	p.mu.Unlock()
	if done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (p *Provider) sign(body []byte) []byte {
	mac := hmac.New(sha256.New, p.secret)
	mac.Write(body)
	return mac.Sum(nil)
}

// VerifyWebhook checks an event's signature.
func (p *Provider) VerifyWebhook(_ context.Context, header http.Header, body []byte) error {
	got, err := hex.DecodeString(header.Get(SignatureHeader))
	if err != nil || !hmac.Equal(got, p.sign(body)) {
		return errors.New("the development signature does not match")
	}
	return nil
}

// ParseEvent reads an event.
func (p *Provider) ParseEvent(body []byte) (provider.Event, error) {
	var e event
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&e); err != nil {
		return provider.Event{}, fmt.Errorf("read a development event: %w", err)
	}
	if e.ID == "" || e.Type == "" {
		return provider.Event{}, errors.New("read a development event: it names no event")
	}
	return provider.Event{
		ID:              e.ID,
		Type:            e.Type,
		Kind:            kindOf(e.Type),
		OccurredAt:      time.Unix(e.Created, 0).UTC(),
		PaymentID:       e.Payment,
		PaymentMethodID: e.PaymentMethod,
		ChargeID:        e.Charge,
		CustomerID:      e.Customer,
	}, nil
}

// kindOf is what BillCycle makes of one of Stripe's event types, or "" for one
// it stores and ignores, such as a card setup's: the page that saved the card
// says so itself.
func kindOf(typ string) provider.EventKind {
	switch typ {
	case "payment_intent.succeeded", "payment_intent.payment_failed", "payment_intent.canceled",
		"payment_intent.requires_action", "payment_intent.processing":
		return provider.EventPayment
	case "payment_method.automatically_updated", "payment_method.updated":
		return provider.EventCardChanged
	case "charge.refunded":
		return provider.EventRefunded
	case "charge.dispute.created":
		return provider.EventDisputed
	case "charge.dispute.closed", "charge.dispute.funds_reinstated":
		return provider.EventDisputeClosed
	case "payment_method.detached":
		return provider.EventMethodRemoved
	}
	return ""
}

// Events lists the events BillCycle acts on that were made from since until
// until, whether or not BillCycle took them, for the catch-up.
func (p *Provider) Events(_ context.Context, since, until time.Time) ([][]byte, error) {
	if err := p.reachable(); err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	var out [][]byte
	for _, l := range p.made {
		if kindOf(l.typ) != "" && !l.at.Before(since) && l.at.Before(until) {
			out = append(out, l.body)
		}
	}
	return out, nil
}
