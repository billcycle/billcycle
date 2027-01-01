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
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/billcycle/billcycle/services/payments/provider"
)

// disputesPath is where PayPal lists the disputes of the business's
// payments, and reads one by its ID. PayPal lets an app read them once
// Disputes is among the app's features in its developer dashboard.
//
// Verify: that an app's own token may list and read the business's
// disputes once Disputes is turned on for the app, and is refused, 401 or
// 403, while it is not.
const disputesPath = "/v1/customer/disputes"

// disputesPage is the most disputes of a capture PayPal is asked to list at
// once: far more than a capture ever has, and as many as PayPal lists.
const disputesPage = 50

// dispute is a dispute as PayPal answers it read on its own, as much of it
// as BillCycle reads.
type dispute struct {
	ID string `json:"dispute_id"`
	// Status is PayPal's word for where the dispute stands: OPEN,
	// WAITING_FOR_BUYER_RESPONSE, WAITING_FOR_SELLER_RESPONSE,
	// UNDER_REVIEW, RESOLVED or OTHER.
	Status string `json:"status"`
	// Amount is what the payer disputed.
	Amount  money `json:"dispute_amount"`
	Outcome struct {
		// Code is how a resolved dispute ended (DisputeStatus).
		Code string `json:"outcome_code"`
		// Reason is why, in PayPal's words: SELLER_ISSUED_REFUND for one
		// the business settled with a refund of its own.
		Reason string `json:"outcome_reason"`
		// Refunded is what the business, or PayPal, gave the payer back.
		Refunded money `json:"amount_refunded"`
	} `json:"dispute_outcome"`
	// Transactions are the payments disputed.
	Transactions []disputedTransaction `json:"disputed_transactions"`
	// RefundDetails lists the refunds made of the capture for the dispute:
	// what PayPal took back for one the business lost. Verify: that the
	// capture's reversal for a dispute lost is listed here, by the ID of
	// the refund its order lists for it.
	RefundDetails struct {
		Transactions []struct {
			ID string `json:"id"`
		} `json:"transactions"`
	} `json:"refund_details"`
	// FundMovements are the money the dispute moved, whose, which way and
	// why, PayPal's fees for the dispute among them (fee); MoneyMovements
	// are the same as PayPal listed them before, which its reference keeps
	// as deprecated, and a dispute may carry instead.
	FundMovements  []fundMovement `json:"fund_movements"`
	MoneyMovements []fundMovement `json:"money_movements"`
}

// fundMovement is money a dispute moved, as PayPal lists it: whose it was,
// SELLER or BUYER (Party, which money_movements named AffectedParty), DEBIT
// for money taken from them or CREDIT for money given them, how much, and
// why.
type fundMovement struct {
	Party         string `json:"party"`
	AffectedParty string `json:"affected_party"`
	Type          string `json:"type"`
	Reason        string `json:"reason"`
	Amount        money  `json:"amount"`
}

// feeReasons are PayPal's reasons for money a dispute moved that are its
// fees for the dispute: its dispute fee, for one made through the payer's
// PayPal account or its guest checkout, and its chargeback fee, for one the
// payer's card issuer made; DISPUTE_SETTLEMENT_FEE is the dispute's fee as
// money_movements named it. REVERSED_TRANSACTION_FEE, which PayPal's
// reference calls the fee amount given back to the seller as part of the
// dispute's resolution, is taken for the payment's own processing fee
// given back, which is no fee for the dispute, and is left out. Verify:
// each reason, and the sign of a fee given back, against a sandbox
// dispute and chargeback that end each way.
var feeReasons = map[string]bool{"DISPUTE_FEE": true, "CHARGEBACK_FEE": true, "DISPUTE_SETTLEMENT_FEE": true}

// fee is what PayPal kept for d, from the money it moved of the business's
// (the SELLER's): its fees for the dispute (feeReasons), each taken (DEBIT)
// less each given back (CREDIT), in the currency they are in; and how many
// movements of the business's money there were, which PayPal only ever
// adds to. A dispute that moved none of the business's money has no fee:
// nil. One whose fees were in more than one currency, or that BillCycle
// cannot read, says no fee, with how many movements there were.
func (d *dispute) fee() (*int64, string, int) {
	movements := d.FundMovements
	if len(movements) == 0 {
		movements = d.MoneyMovements
	}
	var (
		fee      int64
		currency string
		moves    int
		known    = true
	)
	for _, m := range movements {
		if m.Party != "SELLER" && (m.Party != "" || m.AffectedParty != "SELLER") {
			continue
		}
		moves++
		if !feeReasons[m.Reason] {
			continue
		}
		amount, in, err := minor(m.Amount)
		switch {
		case err != nil, currency != "" && in != currency:
			known = false
			continue
		case m.Type == "CREDIT":
			amount = -amount
		case m.Type != "DEBIT":
			known = false
			continue
		}
		fee, currency = fee+amount, in
	}
	if moves == 0 || !known {
		return nil, "", moves
	}
	return &fee, currency, moves
}

// disputedTransaction is a payment a dispute is about, by the capture that
// took its money.
type disputedTransaction struct {
	SellerTransactionID string `json:"seller_transaction_id"`
}

// DisputeStatus is where a dispute PayPal answered stands, in BillCycle's
// words, from PayPal's status for it and, once PayPal has resolved it, the
// outcome's code and the reason PayPal gives. Until it is resolved it is
// open, whoever PayPal waits for. Resolved for the business, by PayPal or
// by the bank of the payer's card, it is won, as is one the payer called
// off, and one PayPal settled out of its own pocket under its protection:
// the business keeps the money each way. Resolved for the payer, it is
// lost, PayPal having given them back money it took from the business;
// unless the business settled it with a refund of its own, which that
// refund's own event records, so that it ends undecided, closed, as a
// dispute closed without a decision for a later one of the same capture
// does. An outcome PayPal adds later is taken for an open dispute: the
// payment stays disputed for staff to look at in PayPal, rather than
// ending as BillCycle cannot tell.
//
// Verify: each code and reason, against a sandbox dispute that ends so;
// that ACCEPTED and DENIED, which PayPal's reference retires in favour of
// RESOLVED_BUYER_FAVOUR and RESOLVED_SELLER_FAVOUR, no longer come; and how
// a dispute the business accepts, offering a refund, is resolved.
func DisputeStatus(status, outcome, reason string) provider.DisputeStatus {
	if status != "RESOLVED" {
		return provider.DisputeOpen
	}
	switch outcome {
	case "RESOLVED_SELLER_FAVOUR", "DENIED", "CANCELED_BY_BUYER", "RESOLVED_WITH_PAYOUT":
		return provider.DisputeWon
	case "RESOLVED_BUYER_FAVOUR", "ACCEPTED":
		if reason == "SELLER_ISSUED_REFUND" {
			return provider.DisputeClosed
		}
		return provider.DisputeLost
	case "NONE":
		return provider.DisputeClosed
	}
	return provider.DisputeOpen
}

// disputesOf is every dispute of capture id, as PayPal has each now, the
// oldest first, so that the latest is the last; none when the capture was
// never disputed. PayPal lists a capture's disputes by the capture, the
// latest first, and says how one ended, and what money it moved, only when
// it is read on its own, so each is read again: a capture has one dispute,
// or a few at most. One that does not name the capture among its
// transactions is not taken for its dispute. Verify: the list's filter,
// and that its items name their disputes by dispute_id, with create_time.
//
// An app PayPal refuses the list to, as it does one without Disputes among
// its features, reads the capture without its disputes, as before disputes'
// ends were read: a refund of it is still read, and a dispute still marks
// the payment disputed, while a dispute's end, unread, fails until
// Disputes is turned on and the event replayed. The log says so each time.
func (p *Provider) disputesOf(ctx context.Context, id string) ([]*dispute, error) {
	var list struct {
		Items []struct {
			ID         string `json:"dispute_id"`
			CreateTime string `json:"create_time"`
		} `json:"items"`
	}
	path := disputesPath + "?" + url.Values{
		"disputed_transaction_id": {id}, "page_size": {strconv.Itoa(disputesPage)},
	}.Encode()
	err := p.client.do(ctx, call{op: "list the capture's disputes", method: http.MethodGet, path: path}, &list)
	var refused *apiError
	switch {
	case errors.As(err, &refused) &&
		(refused.status == http.StatusUnauthorized || refused.status == http.StatusForbidden):
		p.client.log.Warn("PayPal refused to list a capture's disputes, so how they end is not known: "+
			"turn on Disputes among the app's features in PayPal's developer dashboard", "capture", id, "error", err)
		return nil, nil
	case err != nil:
		return nil, err
	}
	type listed struct {
		id string
		at time.Time
	}
	var found []listed
	for _, item := range list.Items {
		created, _ := time.Parse(time.RFC3339, item.CreateTime)
		if objectID.MatchString(item.ID) {
			found = append(found, listed{item.ID, created})
		}
	}
	// The latest first, as PayPal lists them, turned round: of two made at
	// once, the one listed first stays the later.
	slices.Reverse(found)
	slices.SortStableFunc(found, func(a, b listed) int { return a.at.Compare(b.at) })
	out := make([]*dispute, 0, len(found))
	for _, f := range found {
		var d dispute
		if err := p.client.do(ctx, call{
			op: "read the dispute", method: http.MethodGet, path: disputesPath + "/" + f.id,
		}, &d); err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(d.Transactions, func(tx disputedTransaction) bool {
			return tx.SellerTransactionID == id
		}) {
			return nil, fmt.Errorf("paypal: PayPal read dispute %s as one of another payment than capture %s", f.id,
				id)
		}
		out = append(out, &d)
	}
	return out, nil
}

// disputeOf is d in BillCycle's words, with what PayPal kept for it (fee).
// A dispute lost is for what PayPal gave the payer back, which can be less
// than they disputed; any other is for what they disputed, which BillCycle
// reads only for the log.
func disputeOf(d *dispute) (provider.Dispute, error) {
	out := provider.Dispute{ID: d.ID, Status: DisputeStatus(d.Status, d.Outcome.Code, d.Outcome.Reason)}
	out.Fee, out.FeeCurrency, out.Moves = d.fee()
	amount := d.Amount
	switch {
	case out.Status == provider.DisputeLost && d.Outcome.Refunded.Value != "":
		amount = d.Outcome.Refunded
	case out.Status != provider.DisputeLost && amount.Value == "":
		return out, nil
	}
	var err error
	if out.Amount, out.Currency, err = minor(amount); err != nil {
		return provider.Dispute{}, fmt.Errorf("read dispute %s: %w", d.ID, err)
	}
	return out, nil
}

// refunds are the refunds PayPal lists of the capture for d, by their IDs:
// for a dispute lost, the money PayPal took back, which BillCycle records
// as the dispute's loss, and so never as a refund of its own as well.
func (d *dispute) refunds() map[string]bool {
	out := map[string]bool{}
	for _, tx := range d.RefundDetails.Transactions {
		out[tx.ID] = true
	}
	return out
}
