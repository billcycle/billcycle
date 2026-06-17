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

package devpaypal

import (
	"context"
	"crypto/hmac"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/billcycle/billcycle/services/payments/paypal"
	"github.com/billcycle/billcycle/services/payments/provider"
)

// made is an event made, when, and as sent.
type made struct {
	at   time.Time
	typ  string
	body []byte
}

// delivery is an event waiting to be handed to BillCycle, and done closes
// once it has been.
type delivery struct {
	ctx  context.Context
	typ  string
	body []byte
	done chan struct{}
}

// Attach hands the stand-in's events to deliver, as PayPal posts them to the
// webhook: one at a time, in the order they were made, after the request
// that made them has answered.
func (p *Provider) Attach(deliver func(ctx context.Context, header http.Header, body []byte) error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.deliver = deliver
}

// queueEvent makes the event typ of o's capture, in PayPal's shape, and
// queues it for delivery. The caller holds the lock.
func (p *Provider) queueEvent(ctx context.Context, typ string, o *order) {
	now := p.now().UTC()
	amount := map[string]string{"currency_code": o.currency, "value": paypal.Amount(o.amount, o.currency)}
	body, _ := json.Marshal(map[string]any{
		"id": newID("WH-DEV-"), "create_time": now.Format(time.RFC3339), "resource_type": "capture",
		"event_type": typ, "summary": "A development PayPal capture",
		"resource": map[string]any{
			"id": o.captureID, "status": o.capture, "custom_id": o.reference, "amount": amount,
			"supplementary_data": map[string]any{"related_ids": map[string]string{"order_id": o.id}},
		},
	})
	p.made = append(p.made, made{at: now, typ: typ, body: body})
	if p.deliver == nil {
		return
	}
	d := delivery{ctx: context.WithoutCancel(ctx), typ: typ, body: body, done: make(chan struct{})}
	p.queue, p.lastDone = append(p.queue, d), d.done
	if !p.delivering {
		p.delivering = true
		go p.deliverQueued()
	}
}

// deliverQueued hands the queued events over, in turn, until none wait.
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
			p.log.Error("BillCycle refused a development PayPal event", "type", d.typ, "error", err)
		}
		close(d.done)
	}
}

// Flush waits until every event made so far has been handed over, or ctx
// ends.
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

// VerifyWebhook checks the event's signature against the stand-in's key.
func (p *Provider) VerifyWebhook(_ context.Context, header http.Header, body []byte) error {
	got, err := hex.DecodeString(header.Get(SignatureHeader))
	if err != nil || !hmac.Equal(got, p.sign(body)) {
		return errors.New("the development PayPal signature does not match")
	}
	return nil
}

// ParseEvent reads an event as PayPal's adapter reads PayPal's.
func (p *Provider) ParseEvent(body []byte) (provider.Event, error) { return paypal.ReadEvent(body) }

// Events lists the events made from since until until, of the kinds PayPal's
// webhook sends BillCycle, as PayPal's list of webhook events does.
func (p *Provider) Events(_ context.Context, since, until time.Time) ([][]byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out [][]byte
	for _, m := range p.made {
		if slices.Contains(paypal.EventTypes(), m.typ) && !m.at.Before(since) && m.at.Before(until) {
			out = append(out, m.body)
		}
	}
	return out, nil
}
