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

// apiURL is where PayPal's sandbox API is, which the links of the
// stand-in's events lead to, as PayPal's do to its own.
const apiURL = "https://api-m.sandbox.paypal.com"

// money is amount of currency as PayPal writes it.
func money(amount int64, currency string) map[string]string {
	return map[string]string{"currency_code": currency, "value": paypal.Amount(amount, currency)}
}

// queueCapture makes the event typ of o's capture, and queues it for
// delivery. The caller holds the lock.
func (p *Provider) queueCapture(ctx context.Context, typ string, o *order) {
	capture := map[string]any{
		"id": o.captureID, "status": o.capture, "custom_id": o.reference, "amount": money(o.amount, o.currency),
		"supplementary_data": map[string]any{"related_ids": map[string]string{"order_id": o.id}},
	}
	// A completed capture says what PayPal kept of it, as the order's
	// capture does.
	if o.capture == "COMPLETED" {
		capture["seller_receivable_breakdown"] = map[string]any{"paypal_fee": money(keeps(o.amount), o.currency)}
	}
	p.queueEvent(ctx, typ, "capture", "A development PayPal capture", capture)
}

// queueRefund makes PayPal's event of refund g of o's capture, and queues it
// for delivery: the refund, which names the capture by its "up" link alone,
// as PayPal's does. The caller holds the lock.
func (p *Provider) queueRefund(ctx context.Context, o *order, g given) {
	p.queueEvent(ctx, paypal.EventCaptureRefunded, "refund", "A development PayPal refund", map[string]any{
		"id": g.id, "status": "COMPLETED", "amount": money(g.amount, o.currency),
		"create_time": g.at.Format(time.RFC3339), "update_time": g.at.Format(time.RFC3339),
		"links": []map[string]string{
			{"href": apiURL + "/v2/payments/refunds/" + g.id, "rel": "self", "method": "GET"},
			{"href": apiURL + "/v2/payments/captures/" + o.captureID, "rel": "up", "method": "GET"},
		},
	})
}

// queueDispute makes PayPal's event typ of o's dispute, as it stands, and
// queues it for delivery: the dispute, which names the capture as the
// seller's transaction, as PayPal's does, and once PayPal has resolved it,
// how, with what the payer was given back when it was for them. BillCycle
// reads none of it but the capture, and reads the dispute back (Charge).
// The caller holds the lock.
func (p *Provider) queueDispute(ctx context.Context, typ string, o *order) {
	d := o.dispute
	resource := map[string]any{
		"dispute_id": d.id, "reason": "MERCHANDISE_OR_SERVICE_NOT_RECEIVED", "status": d.status,
		"dispute_amount":        money(d.amount, o.currency),
		"disputed_transactions": []map[string]any{{"seller_transaction_id": o.captureID}},
	}
	if d.outcome != "" {
		outcome := map[string]any{"outcome_code": d.outcome}
		if lost := o.lost(); lost > 0 {
			outcome["amount_refunded"] = money(lost, o.currency)
		}
		resource["dispute_outcome"] = outcome
	}
	p.queueEvent(ctx, typ, "dispute", "A development PayPal dispute", resource)
}

// queueToken makes PayPal's event typ of the payment token id, an account
// saved or removed, of PayPal's customer when the stand-in still knows it,
// and queues it for delivery. The caller holds the lock.
func (p *Provider) queueToken(ctx context.Context, typ, id, customer string) {
	resource := map[string]any{"id": id, "payment_source": map[string]any{"paypal": map[string]any{}}}
	if customer != "" {
		resource["customer"] = map[string]string{"id": customer}
	}
	p.queueEvent(ctx, typ, "payment_token", "A development PayPal payment token", resource)
}

// queueEvent makes the event typ of resource, a kind of object, in PayPal's
// shape, and queues it for delivery. The caller holds the lock.
func (p *Provider) queueEvent(ctx context.Context, typ, kind, summary string, resource map[string]any) {
	now := p.now().UTC()
	body, _ := json.Marshal(map[string]any{
		"id": newID("WH-DEV-"), "create_time": now.Format(time.RFC3339), "resource_type": kind,
		"event_type": typ, "summary": summary, "resource": resource,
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
