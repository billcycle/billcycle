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

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/payments/paypal"
	"github.com/billcycle/billcycle/services/payments/provider"
)

// PayPal's words for where a dispute stands, as the stand-in's disputes
// pass through them: waiting for the business to answer once the payer has
// disputed, under review once it has, and resolved once PayPal decides.
const (
	disputeWaiting  = "WAITING_FOR_SELLER_RESPONSE"
	disputeReviewed = "UNDER_REVIEW"
	disputeResolved = "RESOLVED"
)

// How PayPal resolved a dispute: for the business, which keeps the money,
// or for the payer, who has back what they disputed.
const (
	outcomeWon  = "RESOLVED_SELLER_FAVOUR"
	outcomeLost = "RESOLVED_BUYER_FAVOUR"
)

// disputeFee is what the stand-in has PayPal keep for a dispute, in the
// capture's currency's smallest unit: taken from the business as the payer
// disputes, and kept however the dispute ends, as PayPal's business fees say
// of its dispute fee, which is 15.00 in the payment's currency at its
// standard rate.
const disputeFee = 1500

// dispute is the payer's dispute of a capture, as the stand-in keeps it:
// its ID, what was disputed, which is all that was left of the capture
// then, and PayPal's words for where it stands and, once resolved, how it
// ended.
type dispute struct {
	id, status, outcome string
	amount              int64
}

// open reports whether PayPal is still deciding d, and holding the money
// while it does; a capture never disputed has no dispute open.
func (d *dispute) open() bool { return d != nil && d.status != disputeResolved }

// lost is how much of o's capture its dispute gave the payer back, which is
// what they disputed once PayPal has resolved it for them, and otherwise
// none.
func (o *order) lost() int64 {
	if o.dispute == nil || o.dispute.outcome != outcomeLost {
		return 0
	}
	return o.dispute.amount
}

// disputeRead is o's dispute as PayPal's adapter reads it back with the
// capture: where it stands in BillCycle's words, read from PayPal's as the
// adapter reads them (paypal.DisputeStatus), what it is for, and what PayPal
// kept for it, from the business's money it moved: its fee, taken as the
// payer disputed, and, once lost, what went back to the payer, a second
// movement; nil when the payer never disputed the capture.
func (o *order) disputeRead() *provider.Dispute {
	if o.dispute == nil {
		return nil
	}
	d, fee, moves := o.dispute, int64(disputeFee), 1
	if d.outcome == outcomeLost {
		moves++
	}
	return &provider.Dispute{
		ID: d.id, Amount: d.amount, Currency: o.currency, Status: paypal.DisputeStatus(d.status, d.outcome, ""),
		Fee: &fee, FeeCurrency: o.currency, Moves: moves,
	}
}

// remembered reports whether the stand-in still has paid's order, which it
// has from no earlier run of the server. The caller holds the lock.
func (p *Provider) remembered(paid Paid) bool {
	_, ok := p.orders[paid.Order]
	return ok || p.captured(paid.Capture) != nil
}

// Dispute has the payer dispute a payment with PayPal, all that is left of
// it, as they would in PayPal's own pages, and tells BillCycle with the
// event PayPal would send, waiting for its delivery as RefundAtPayPal does.
// A capture is disputed once: PayPal keeps one dispute to a payment, open
// or decided.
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
	case o.dispute.open():
		p.mu.Unlock()
		return apierr.Conflict("That payment is disputed already.")
	case o.dispute != nil:
		p.mu.Unlock()
		return apierr.Conflict("That payment's dispute has been decided already.")
	}
	o.dispute = &dispute{id: newID("PP-D-"), status: disputeWaiting, amount: o.amount - o.refunded()}
	p.queueDispute(ctx, paypal.EventDisputeCreated, o)
	p.mu.Unlock()
	return p.Flush(ctx)
}

// DecideDispute has PayPal decide a payment's dispute, as it would once the
// business had answered it in PayPal's own pages: for the business (won),
// which keeps the money, or for the payer, who has back what they disputed.
// It tells BillCycle as PayPal does, with two events: the dispute updated,
// as PayPal takes it under review, and then resolved. Each is read back as
// the dispute stands once both were sent, as BillCycle reads them, so that
// either records the end. It waits for their delivery as RefundAtPayPal
// does.
//
// A payment the stand-in does not remember, as it forgets them when the
// server stops, is taken to be disputed, of what is left of it, as the
// caller asks for its dispute to be decided.
func (p *Provider) DecideDispute(ctx context.Context, paid Paid, won bool) error {
	p.mu.Lock()
	remembered := p.remembered(paid)
	o := p.paidAs(paid)
	switch {
	case o == nil:
		p.mu.Unlock()
		return apierr.NotFound("PayPal's stand-in doesn't remember that payment. Say what is left of it.")
	case o.dispute == nil && remembered:
		p.mu.Unlock()
		return apierr.Conflict("That payment isn't disputed.")
	case o.dispute == nil:
		o.dispute = &dispute{id: newID("PP-D-"), status: disputeWaiting, amount: o.amount - o.refunded()}
	case !o.dispute.open():
		p.mu.Unlock()
		return apierr.Conflict("That payment's dispute has been decided already.")
	}
	o.dispute.status = disputeReviewed
	p.queueDispute(ctx, paypal.EventDisputeUpdated, o)
	o.dispute.status, o.dispute.outcome = disputeResolved, outcomeLost
	if won {
		o.dispute.outcome = outcomeWon
	}
	p.queueDispute(ctx, paypal.EventDisputeResolved, o)
	p.mu.Unlock()
	return p.Flush(ctx)
}
