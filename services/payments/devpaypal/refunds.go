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
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/payments/provider"
)

// given is a refund of a capture, as the stand-in keeps it.
type given struct {
	id     string
	amount int64
	at     time.Time
}

// refunded is how much of o's capture was given back.
func (o *order) refunded() int64 {
	var n int64
	for _, g := range o.given {
		n += g.amount
	}
	return n
}

// errMoreThanLeft is a refund of more than is left of a capture, which PayPal
// refuses as it does one of a capture refunded in full.
var errMoreThanLeft = fmt.Errorf("devpaypal: more than is left: %w", provider.ErrNothingToRefund)

// Refund gives back an amount of a capture (ChargeID), or all that is left
// of it when the amount is 0, and tells BillCycle with PayPal's event, as
// PayPal does. The same reference is the same refund, as PayPal's request IDs
// make it. A capture it does not remember, as it remembers none from before
// the server started, is recorded from the request, as of the amount asked
// for; all that is left of one it does not remember is not known. A capture
// the payer disputed, or with less left than asked for, has nothing to give
// back, as at PayPal.
func (p *Provider) Refund(ctx context.Context, req provider.RefundRequest) (provider.Refund, error) {
	switch {
	case req.Reference == "":
		return provider.Refund{}, errors.New("devpaypal: a refund needs a reference")
	case req.Amount < 0:
		return provider.Refund{}, fmt.Errorf("devpaypal: a refund of %d", req.Amount)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if r, ok := p.refunds[req.Reference]; ok {
		return r, nil
	}
	o := p.captured(req.ChargeID)
	if o == nil {
		if req.Amount == 0 || req.ChargeID == "" {
			return provider.Refund{}, fmt.Errorf("devpaypal: capture %q: %w", req.ChargeID, provider.ErrNotFound)
		}
		o = p.remember(Paid{Order: req.PaymentID, Capture: req.ChargeID, Currency: req.Currency, Left: req.Amount})
	}
	r, err := p.giveBack(ctx, o, req.Amount)
	if err != nil {
		return provider.Refund{}, err
	}
	p.refunds[req.Reference] = r
	return r, nil
}

// giveBack gives back amount of o's capture, or all that is left when it is
// 0, and tells BillCycle. The caller holds the lock.
func (p *Provider) giveBack(ctx context.Context, o *order, amount int64) (provider.Refund, error) {
	left := o.amount - o.refunded()
	switch {
	case o.capture != "COMPLETED":
		return provider.Refund{}, fmt.Errorf("devpaypal: order %s has taken no money: %w", o.id,
			provider.ErrNothingToRefund)
	case o.disputed:
		// PayPal holds the money while it decides, and gives none of it
		// back meanwhile.
		return provider.Refund{}, fmt.Errorf("devpaypal: capture %s is disputed: %w", o.captureID,
			provider.ErrNothingToRefund)
	case left <= 0:
		return provider.Refund{}, fmt.Errorf("devpaypal: capture %s: %w", o.captureID, provider.ErrNothingToRefund)
	case amount == 0:
		amount = left
	case amount > left:
		return provider.Refund{}, fmt.Errorf("%w: %d asked back of a capture with %d left", errMoreThanLeft, amount, left)
	}
	g := given{id: newID("REFDEV"), amount: amount, at: p.now().UTC()}
	o.given = append(o.given, g)
	p.queueRefund(ctx, o, g)
	return provider.Refund{ID: g.id, Amount: amount, Currency: o.currency}, nil
}

// Charge reads a capture back, with the order it took the money of and its
// refunds, the oldest first, as PayPal's adapter reads one with its order's.
func (p *Provider) Charge(_ context.Context, id string) (provider.Charge, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	o := p.captured(id)
	if o == nil {
		return provider.Charge{}, fmt.Errorf("devpaypal: capture %q: %w", id, provider.ErrNotFound)
	}
	out := provider.Charge{
		ID: o.captureID, PaymentID: o.id, Amount: o.amount, Currency: o.currency, Refunds: []provider.Refund{},
		Disputed: o.disputed,
	}
	for _, g := range o.given {
		out.Refunds = append(out.Refunds, provider.Refund{ID: g.id, Amount: g.amount, Currency: o.currency})
		out.AmountRefunded += g.amount
	}
	return out, nil
}

// captured is the order whose capture is id, or nil. The caller holds the
// lock. There are few enough orders in development to look through.
func (p *Provider) captured(id string) *order {
	if id == "" {
		return nil
	}
	for _, o := range p.orders {
		if o.captureID == id {
			return o
		}
	}
	return nil
}

// Paid is a payment PayPal took, as BillCycle stored it: the order it was
// asked for by, the capture that took its money, its currency, and what is
// left of it. The stand-in forgets its orders when the server stops, so it is
// told these, to record one again that it has forgotten since.
type Paid struct {
	Order, Capture string
	Currency       string
	Left           int64
}

// remember records paid again as an order captured, of what is left of it.
// The caller holds the lock.
func (p *Provider) remember(paid Paid) *order {
	o := &order{
		id: paid.Order, amount: paid.Left, currency: strings.ToUpper(paid.Currency), status: "COMPLETED",
		payer: DefaultPayer, captureID: paid.Capture, capture: "COMPLETED",
	}
	if o.id == "" {
		o.id = newID("PPDEV")
	}
	p.orders[o.id] = o
	return o
}

// paidAs finds the order a simulation is about, by its capture or by its
// order, or records it again from what BillCycle stored; nil when there is
// too little to. The caller holds the lock.
func (p *Provider) paidAs(paid Paid) *order {
	if o := p.captured(paid.Capture); o != nil {
		return o
	}
	if o, ok := p.orders[paid.Order]; ok {
		return o
	}
	if paid.Capture == "" || paid.Left <= 0 {
		return nil
	}
	return p.remember(paid)
}

// RefundAtPayPal gives back amount of a payment, or all that is left of it
// when amount is 0, as the business would in PayPal's own pages, and tells
// BillCycle with the event PayPal would send. It waits for that event to be
// delivered, so that once it returns BillCycle has it stored; it is never
// called inside a transaction, where that wait could be for the transaction
// itself.
func (p *Provider) RefundAtPayPal(ctx context.Context, paid Paid, amount int64) error {
	if amount < 0 {
		return apierr.Validation("amount must not be below zero.")
	}
	p.mu.Lock()
	o := p.paidAs(paid)
	if o == nil {
		p.mu.Unlock()
		return apierr.NotFound("PayPal's stand-in doesn't remember that payment. Say what is left of it.")
	}
	_, err := p.giveBack(ctx, o, amount)
	p.mu.Unlock()
	switch {
	case errors.Is(err, errMoreThanLeft):
		return apierr.Validation("That's more than is left of the payment.").Wrap(err)
	case err != nil:
		return apierr.Conflict("Nothing is left of that payment to refund.").Wrap(err)
	}
	return p.Flush(ctx)
}

// Dispute has the payer dispute a payment with PayPal, as they would in
// PayPal's own pages, and tells BillCycle with the event PayPal would send,
// waiting for its delivery as RefundAtPayPal does.
func (p *Provider) Dispute(ctx context.Context, paid Paid) error {
	p.mu.Lock()
	o := p.paidAs(paid)
	switch {
	case o == nil:
		p.mu.Unlock()
		return apierr.NotFound("PayPal's stand-in doesn't remember that payment. Say what is left of it.")
	case o.capture != "COMPLETED":
		p.mu.Unlock()
		return apierr.Conflict("PayPal has taken none of that payment's money to dispute.")
	case o.disputed:
		p.mu.Unlock()
		return apierr.Conflict("That payment is disputed already.")
	}
	o.disputed = true
	p.queueDispute(ctx, o)
	p.mu.Unlock()
	return p.Flush(ctx)
}
