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
	"strings"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/payments/provider"
)

// capturesPath is where a capture is read, and refunded, by its ID. A
// capture is the money PayPal took of an order, and what PayPal gives back
// from: a refund names the capture, never the order.
const capturesPath = "/v2/payments/captures"

// refund is a refund as PayPal answers it, as much of it as BillCycle reads.
type refund struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Amount money  `json:"amount"`
	// StatusDetails says why one is PENDING. Verify: ECHECK, the reason
	// PayPal gives for a refund of a payment the payer's bank has yet to
	// clear, and any other.
	StatusDetails struct {
		Reason string `json:"reason"`
	} `json:"status_details"`
	CreateTime string `json:"create_time"`
	// Links lead, by "up", to the capture it gave back from.
	Links []link `json:"links"`
}

// captured is a capture as PayPal answers it read on its own, as much of it
// as BillCycle reads.
type captured struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Amount money  `json:"amount"`
	// StatusDetails says why a capture is held back: for a complaint or a
	// chargeback, the capture is disputed. Verify: BUYER_COMPLAINT and
	// CHARGEBACK, on a capture whose payer opened a dispute.
	StatusDetails struct {
		Reason string `json:"reason"`
	} `json:"status_details"`
	// The order it took the money of. Verify: supplementary_data's
	// related_ids.order_id, and failing that the "up" link.
	SupplementaryData struct {
		RelatedIDs struct {
			OrderID string `json:"order_id"`
		} `json:"related_ids"`
	} `json:"supplementary_data"`
	Links []link `json:"links"`
}

// Refund gives back an amount of a payment, or all that is left of it when
// the amount is 0, from the capture that took its money (ChargeID), as
// PayPal refunds a capture and never an order. An amount is sent in the
// payment's currency, which PayPal asks for beside it. The refund's
// reference is its PayPal-Request-Id, so that the refund asked for again is
// the same refund, and never a second.
//
// A refund PayPal finishes later, as it does while the payment it gives back
// has yet to clear the payer's bank, is a refund made all the same, which
// says it is pending (provider.Refund's Pending); one PayPal failed or called
// off at once gave nothing back, and is an error. A capture refunded in full
// already, or with less left than asked for, is provider.ErrNothingToRefund,
// as it can be when the business gave some of it back in PayPal's own pages.
// Any other refund PayPal read and won't make, such as one of a payment too
// old to give back, is a provider.RefusedError saying why.
func (p *Provider) Refund(ctx context.Context, req provider.RefundRequest) (provider.Refund, error) {
	switch {
	case req.Reference == "":
		return provider.Refund{}, errors.New("paypal: a refund needs a reference")
	case req.Amount < 0:
		return provider.Refund{}, fmt.Errorf("paypal: a refund of %d", req.Amount)
	case req.Amount > 0 && req.Currency == "":
		return provider.Refund{}, errors.New("paypal: a refund of an amount needs the amount's currency")
	}
	if err := checkID("capture", req.ChargeID); err != nil {
		return provider.Refund{}, err
	}
	body := map[string]any{}
	if req.Amount > 0 {
		body["amount"] = money{CurrencyCode: strings.ToUpper(req.Currency), Value: Amount(req.Amount, req.Currency)}
	}
	var r refund
	err := p.client.do(ctx, call{
		op: "refund the capture", method: http.MethodPost, path: capturesPath + "/" + req.ChargeID + "/refund",
		body: body, key: "refund:" + req.Reference,
	}, &r)
	var refused *apiError
	switch {
	case errors.As(err, &refused) && (refused.has("CAPTURE_FULLY_REFUNDED") || refused.has("REFUND_AMOUNT_EXCEEDED")):
		return provider.Refund{}, fmt.Errorf("%w: %w", provider.ErrNothingToRefund, err)
	case errors.As(err, &refused) && refused.status == http.StatusUnprocessableEntity:
		// PayPal read the refund and won't make it, for a reason of its own
		// that the business can act on, which staff are told.
		return provider.Refund{}, &provider.RefusedError{Why: refundRefusal(refused), Err: err}
	case err != nil:
		return provider.Refund{}, err
	}
	out, err := refundOf(r)
	switch {
	case errors.Is(err, errNoAmount) && req.Amount > 0:
		// PayPal answered the refund without its amount, which it writes
		// only when asked for the whole of what it made (return=
		// representation): it gave back what it was asked for.
		out.Amount, out.Currency = req.Amount, strings.ToUpper(req.Currency)
	case err != nil:
		return provider.Refund{}, err
	}
	return out, nil
}

// refundRefusal is why PayPal won't make a refund, as a sentence for staff:
// in plain words for the reasons BillCycle knows, and otherwise in PayPal's
// own, which its answer gives for each issue it names.
//
// Verify: TRANSACTION_DISPUTED is the issue PayPal's API reference gives
// for an open case; REFUND_NOT_ALLOWED_AFTER_180_DAYS is named only by its
// refund guide's negative tests.
func refundRefusal(e *apiError) apierr.Phrase {
	switch {
	case e.has("REFUND_NOT_ALLOWED_AFTER_180_DAYS"):
		return "PayPal refunds payments for 180 days after they are made, and this one is older."
	case e.has("TRANSACTION_DISPUTED"):
		return "The payer has a case open about it at PayPal, and until it is closed PayPal won't refund part of it."
	case e.detail != "":
		return apierr.Phrase(e.detail)
	case e.message != "":
		return apierr.Phrase(e.message)
	}
	return "PayPal didn't say why."
}

// errNoAmount is a refund PayPal answered without its amount.
var errNoAmount = errors.New("paypal: the refund came without its amount")

// refundOf is a refund PayPal made, in BillCycle's words: COMPLETED gave the
// money back, and PENDING will, once PayPal finishes it. FAILED and
// CANCELLED gave nothing back, and are no refund.
func refundOf(r refund) (provider.Refund, error) {
	out := provider.Refund{ID: r.ID}
	switch r.Status {
	case "COMPLETED":
	case "PENDING":
		out.Pending = true
	default:
		return provider.Refund{}, fmt.Errorf("paypal: refund %s is %q", r.ID, r.Status)
	}
	if r.Amount.Value == "" {
		return out, errNoAmount
	}
	var err error
	if out.Amount, out.Currency, err = minor(r.Amount); err != nil {
		return provider.Refund{}, err
	}
	return out, nil
}

// Charge reads a capture, as a refund or a dispute names it: the order it
// took the money of, by which BillCycle knows the payment, what it took, the
// refunds made of it, the oldest first, and its disputes as they stand now
// (disputesOf), the latest of which is how BillCycle learns how a dispute
// ended, each with what PayPal kept for it (dispute.fee).
// PayPal lists a capture's refunds on its order rather than on the capture,
// so the order is read too. Verify: that a capture's refunds are listed on
// its order alone, under purchase_units[].payments.refunds.
//
// A refund that failed or was called off gave nothing back, and is left out;
// one PayPal is finishing is a refund made. What PayPal took back for a
// dispute the business lost is left out too: BillCycle records it as the
// dispute's loss, by the dispute, and a refund's event that read it here
// would record it again. A capture PayPal holds back for a complaint or a
// chargeback, or took back for one, or that has a dispute, is disputed.
func (p *Provider) Charge(ctx context.Context, id string) (provider.Charge, error) {
	if err := checkID("capture", id); err != nil {
		return provider.Charge{}, err
	}
	var c captured
	if err := p.client.do(ctx, call{
		op: "read the capture", method: http.MethodGet, path: capturesPath + "/" + id,
	}, &c); err != nil {
		return provider.Charge{}, err
	}
	out := provider.Charge{
		ID: c.ID, PaymentID: c.SupplementaryData.RelatedIDs.OrderID, Refunds: []provider.Refund{},
		Disputed: c.Status == "REVERSED" || c.StatusDetails.Reason == "BUYER_COMPLAINT" ||
			c.StatusDetails.Reason == "CHARGEBACK",
	}
	if out.PaymentID == "" {
		out.PaymentID = upID(c.Links, ordersPath)
	}
	var err error
	if out.Amount, out.Currency, err = minor(c.Amount); err != nil {
		return provider.Charge{}, err
	}
	if out.PaymentID == "" {
		// A capture of no order BillCycle could know of: nothing of it is a
		// payment of BillCycle's, and its refunds and disputes are not read.
		return out, nil
	}
	ds, err := p.disputesOf(ctx, id)
	if err != nil {
		return provider.Charge{}, err
	}
	for _, d := range ds {
		read, err := disputeOf(d)
		if err != nil {
			return provider.Charge{}, err
		}
		out.Disputes = append(out.Disputes, read)
	}
	lost := map[string]bool{}
	if len(ds) > 0 {
		d, read := ds[len(ds)-1], out.Disputes[len(ds)-1]
		if d.Status == "RESOLVED" && read.Status == provider.DisputeOpen {
			p.client.log.Warn("PayPal resolved a dispute in a way BillCycle does not know, so its payment stays "+
				"disputed: see how it ended in PayPal", "capture", id, "dispute", d.ID, "outcome", d.Outcome.Code)
		}
		out.Dispute, out.Disputed = &read, true
		if read.Status == provider.DisputeLost {
			lost = d.refunds()
		}
	}
	o, err := p.order(ctx, out.PaymentID)
	if err != nil {
		return provider.Charge{}, err
	}
	type made struct {
		refund provider.Refund
		at     time.Time
	}
	var refunds []made
	for _, unit := range o.PurchaseUnits {
		for _, r := range unit.Payments.Refunds {
			// Of this capture alone, should the order have taken others,
			// and not what a dispute lost took back.
			if up := upID(r.Links, capturesPath); (up != "" && up != c.ID) || lost[r.ID] {
				continue
			}
			given, err := refundOf(r)
			if err != nil {
				continue
			}
			at, _ := time.Parse(time.RFC3339, r.CreateTime)
			refunds = append(refunds, made{refund: given, at: at})
		}
	}
	slices.SortStableFunc(refunds, func(a, b made) int { return a.at.Compare(b.at) })
	for _, r := range refunds {
		out.Refunds = append(out.Refunds, r.refund)
		out.AmountRefunded += r.refund.Amount
	}
	return out, nil
}

// upID is the ID that ends an object's "up" link, the object it belongs to,
// when that link leads under base: a refund's capture, under capturesPath,
// or a capture's order, under ordersPath; "" otherwise. Verify: the up
// links' paths.
func upID(links []link, base string) string {
	for _, l := range links {
		if l.Rel != "up" {
			continue
		}
		u, err := url.Parse(l.Href)
		if err != nil {
			continue
		}
		if id, ok := strings.CutPrefix(u.Path, base+"/"); ok && objectID.MatchString(id) {
			return id
		}
	}
	return ""
}
