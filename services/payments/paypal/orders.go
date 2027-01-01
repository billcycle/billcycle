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
	"strconv"
	"strings"

	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/utils"
)

// ordersPath is where an order is made, and read and captured by its ID. An
// order is a payment asked for: the customer approves it on PayPal's page,
// and the money moves only when BillCycle captures it.
const ordersPath = "/v2/checkout/orders"

// maxText is the most PayPal takes of an order's description, its custom ID
// and the name its page shows. Verify: 127 for each.
const maxText = 127

// codeInstrumentDeclined is the failure of a payment whose funding PayPal
// refused as it was captured: the payer's balance, card or bank, as PayPal's
// INSTRUMENT_DECLINED says. Paying with PayPal again lets them choose
// another.
const codeInstrumentDeclined = "instrument_declined"

// money is an amount as PayPal writes it.
type money struct {
	CurrencyCode string `json:"currency_code"`
	Value        string `json:"value"`
}

// link is one of the links PayPal answers an object with.
type link struct {
	Href string `json:"href"`
	Rel  string `json:"rel"`
}

// capture is PayPal taking an order's money.
type capture struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	Amount   money  `json:"amount"`
	CustomID string `json:"custom_id"`
	// What of the money PayPal kept as its own fee, once it has worked it
	// out (keptOf). Verify: seller_receivable_breakdown's paypal_fee, in the
	// payment's currency, and whether a payment PayPal converts into the
	// account's own currency says its fee in that one instead, as
	// paypal_fee_in_receivable_currency.
	Breakdown struct {
		PayPalFee *money `json:"paypal_fee"`
	} `json:"seller_receivable_breakdown"`
}

// order is an order as PayPal answers it, as much of it as BillCycle reads.
type order struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	// The account that approved it. Verify: payment_source.paypal's
	// email_address, which the older payer object repeats.
	PaymentSource struct {
		PayPal struct {
			EmailAddress string `json:"email_address"`
		} `json:"paypal"`
	} `json:"payment_source"`
	Payer struct {
		EmailAddress string `json:"email_address"`
	} `json:"payer"`
	PurchaseUnits []struct {
		CustomID string `json:"custom_id"`
		Amount   money  `json:"amount"`
		// What the order took, and what of that was given back since,
		// which PayPal lists on the order rather than on the capture.
		Payments struct {
			Captures []capture `json:"captures"`
			Refunds  []refund  `json:"refunds"`
		} `json:"payments"`
	} `json:"purchase_units"`
	Links []link `json:"links"`
}

// Pay asks PayPal for an order of the request's amount. Paid with a PayPal
// account the customer gives on PayPal's page, it answers RequiresAction,
// with that page as the ApproveURL, and nothing moves until the customer is
// back and the order is captured (Complete). Paid with an account saved in
// PayPal's vault (PaymentMethod), PayPal takes the money as the order is
// made, or BillCycle captures it at once, and the customer never leaves the
// page they paid on, unless PayPal wants them to approve it there all the
// same. The reference is the order's custom ID, by which an event about it
// finds the try, and its PayPal-Request-Id, so that the request sent again is
// the same order.
//
// PayPal's page sends the customer back to the request's return address
// once they approve, and to its cancel address when they give up there; an
// order of an account given on PayPal's page without both is refused before
// PayPal is asked.
//
// A payment with nobody there, as autopay and staff's Charge make, is made
// from an account saved, as one the business starts. One PayPal would still
// have its payer approve on its page fails at once, with
// CodeAuthenticationRequired, as a card's bank wanting it approved does:
// nobody is coming to the page, and the customer pays the invoice
// themselves. The order left behind lapses at PayPal unapproved.
func (p *Provider) Pay(ctx context.Context, req provider.Request) (provider.Result, error) {
	switch {
	case req.Method != provider.MethodPayPal:
		return provider.Result{}, unsupported("pay by " + req.Method)
	case req.PaymentMethod != "":
		if err := checkID("payment token", req.PaymentMethod); err != nil {
			return provider.Result{}, err
		}
	case req.OffSession:
		return provider.Result{}, errors.New("paypal: a payment with nobody there is made from an account saved")
	case req.ReturnURL == "" || req.CancelURL == "":
		return provider.Result{}, errors.New("paypal: an order needs the addresses PayPal's page sends the customer back to")
	}
	experience := map[string]any{"user_action": "PAY_NOW", "shipping_preference": "NO_SHIPPING"}
	if req.ReturnURL != "" && req.CancelURL != "" {
		// Verify: experience_context under payment_source.paypal, and each
		// of these in it, for an order paid from a saved account too, which
		// PayPal may yet send to its page.
		experience["return_url"], experience["cancel_url"] = req.ReturnURL, req.CancelURL
	}
	if name := strings.TrimSpace(req.Business); name != "" {
		experience["brand_name"] = truncate(name, maxText)
	}
	source := map[string]any{"experience_context": experience}
	if req.PaymentMethod != "" {
		// Verify: vault_id under payment_source.paypal pays from the account
		// saved, and an order of intent CAPTURE made with it completes as it
		// is made.
		source["vault_id"] = req.PaymentMethod
	}
	if req.OffSession {
		// The business starts this payment, from an account the payer agreed
		// to before. Verify: stored_credential under payment_source.paypal,
		// these values, and whether PayPal wants a usage_pattern beside
		// them.
		source["stored_credential"] = map[string]string{"payment_initiator": "MERCHANT", "usage": "SUBSEQUENT"}
	}
	body := map[string]any{
		"intent": "CAPTURE",
		"purchase_units": []map[string]any{{
			// custom_id rather than invoice_id, which PayPal shows the payer
			// and refuses once the account has used it, from whatever system
			// shares the account. Verify: custom_id's limit.
			"custom_id":   truncate(req.Reference, maxText),
			"description": truncate(req.Description, maxText),
			"amount":      money{CurrencyCode: strings.ToUpper(req.Currency), Value: Amount(req.Amount, req.Currency)},
		}},
		"payment_source": map[string]any{"paypal": source},
	}
	var o order
	err := p.client.do(ctx, call{
		op: "create the order", method: http.MethodPost, path: ordersPath, body: body, key: req.Reference,
	}, &o)
	var refused *apiError
	var res provider.Result
	switch {
	case req.PaymentMethod != "" && errors.As(err, &refused) && refused.has("INSTRUMENT_DECLINED"):
		// PayPal refused the saved account's funding as the order was made,
		// which made no order: a payment that failed, as at a capture.
		return refusedOrder(req, codeInstrumentDeclined), nil
	case req.OffSession && errors.As(err, &refused) && refused.has("PAYER_ACTION_REQUIRED"):
		// Verify: whether PayPal refuses an order needing its payer so, or
		// only makes it waiting for them, as below.
		return refusedOrder(req, provider.CodeAuthenticationRequired), nil
	case err != nil:
		return provider.Result{}, err
	case req.PaymentMethod != "" && o.Status == "APPROVED":
		// Approved by the account saved, and not yet captured.
		res, err = p.capture(ctx, o)
	default:
		res, err = resultOf(o)
	}
	if err == nil && req.OffSession && res.Status == provider.RequiresAction {
		res.Status, res.FailureCode, res.ApproveURL = provider.Failed, provider.CodeAuthenticationRequired, ""
	}
	return res, err
}

// refusedOrder is a payment from an account saved that PayPal refused as
// the order was made, for code, which made no order.
func refusedOrder(req provider.Request, code string) provider.Result {
	return provider.Result{
		Status: provider.Failed, FailureCode: code, Reference: req.Reference, Amount: req.Amount,
		Currency: strings.ToUpper(req.Currency),
	}
}

// Payment reads an order back, as it stands at PayPal.
func (p *Provider) Payment(ctx context.Context, id string) (provider.Result, error) {
	o, err := p.order(ctx, id)
	if err != nil {
		return provider.Result{}, err
	}
	return resultOf(o)
}

// Complete takes the money of an order the customer approved, once they are
// back from PayPal's page or the sweep finds them gone, and answers the
// order as it then stands. An order not approved yet answers as it stands,
// waiting.
func (p *Provider) Complete(ctx context.Context, id string) (provider.Result, error) {
	o, err := p.order(ctx, id)
	if err != nil || o.Status != "APPROVED" {
		if err != nil {
			return provider.Result{}, err
		}
		return resultOf(o)
	}
	return p.capture(ctx, o)
}

// capture takes the money of o, an approved order, and answers the order as
// it then stands. The capture carries a PayPal-Request-Id of its own, so
// that the customer's return and the sweep, capturing at once, take the
// money once. PayPal refusing the funding the payer chose is a payment that
// failed, not an error; an order captured already is read back, and one
// PayPal says still wants its payer waits for them.
func (p *Provider) capture(ctx context.Context, o order) (provider.Result, error) {
	var captured order
	err := p.client.do(ctx, call{
		op: "capture the order", method: http.MethodPost, path: ordersPath + "/" + o.ID + "/capture",
		body: map[string]any{}, key: o.ID + ":capture",
	}, &captured)
	var refused *apiError
	switch {
	case errors.As(err, &refused) && refused.has("INSTRUMENT_DECLINED"):
		res, rerr := resultOf(o)
		res.Status, res.FailureCode, res.ApproveURL = provider.Failed, codeInstrumentDeclined, ""
		return res, rerr
	case errors.As(err, &refused) && refused.has("ORDER_ALREADY_CAPTURED"):
		return p.Payment(ctx, o.ID)
	case errors.As(err, &refused) && (refused.has("ORDER_NOT_APPROVED") || refused.has("PAYER_ACTION_REQUIRED")):
		res, rerr := resultOf(o)
		res.Status = provider.RequiresAction
		return res, rerr
	case err != nil:
		return provider.Result{}, err
	}
	return resultOf(captured)
}

// CancelPayment does nothing: an order nobody approved lapses at PayPal on
// its own, and one approved moves no money until BillCycle captures it.
func (p *Provider) CancelPayment(context.Context, string) error { return nil }

// order reads the order with id.
func (p *Provider) order(ctx context.Context, id string) (order, error) {
	var o order
	if err := checkID("order", id); err != nil {
		return o, err
	}
	err := p.client.do(ctx, call{op: "read the order", method: http.MethodGet, path: ordersPath + "/" + id}, &o)
	return o, err
}

// resultOf is an order as a payment in BillCycle's words. Once captured it
// stands as its capture does: COMPLETED went through, PENDING is PayPal
// still finishing it, and DECLINED or FAILED failed. Before, an order waits
// for the customer, unless it was voided.
func resultOf(o order) (provider.Result, error) {
	out := provider.Result{ID: o.ID, PayerEmail: o.PaymentSource.PayPal.EmailAddress}
	if out.PayerEmail == "" {
		out.PayerEmail = o.Payer.EmailAddress
	}
	if len(o.PurchaseUnits) == 0 {
		return out, fmt.Errorf("paypal: order %s has nothing to pay", o.ID)
	}
	unit := o.PurchaseUnits[0]
	var err error
	if out.Amount, out.Currency, err = minor(unit.Amount); err != nil {
		return out, err
	}
	out.Reference = unit.CustomID
	if caps := unit.Payments.Captures; len(caps) > 0 {
		c := caps[len(caps)-1]
		out.ChargeID = c.ID
		out.ProviderFee, out.ProviderFeeCurrency = keptOf(c)
		if c.Amount.Value != "" {
			if out.Amount, out.Currency, err = minor(c.Amount); err != nil {
				return out, err
			}
		}
		switch c.Status {
		// A capture refunded since went through all the same: its refunds
		// are events of their own.
		case "COMPLETED", "PARTIALLY_REFUNDED", "REFUNDED":
			out.Status = provider.Succeeded
		case "PENDING":
			out.Status = provider.Processing
		case "DECLINED", "FAILED":
			out.Status, out.FailureCode = provider.Failed, strings.ToLower(c.Status)
		default:
			return out, fmt.Errorf("paypal: order %s's capture is %q", o.ID, c.Status)
		}
		return out, nil
	}
	switch o.Status {
	case "CREATED", "SAVED", "PAYER_ACTION_REQUIRED", "APPROVED":
		out.Status = provider.RequiresAction
		out.ApproveURL = approveLink(o.Links)
	case "VOIDED":
		out.Status = provider.Canceled
	default:
		return out, fmt.Errorf("paypal: order %s is %q, with no capture", o.ID, o.Status)
	}
	return out, nil
}

// keptOf is what PayPal kept of capture c as its fee, and the currency it
// kept it in. A capture PayPal has not worked its fee out for says nothing,
// and so does one whose fee is written as no amount: the payment went
// through all the same, and lands without its fee rather than not at all.
func keptOf(c capture) (*int64, string) {
	if c.Breakdown.PayPalFee == nil {
		return nil, ""
	}
	fee, currency, err := minor(*c.Breakdown.PayPalFee)
	if err != nil {
		return nil, ""
	}
	return &fee, currency
}

// approveLink is PayPal's page the customer approves an order on, or agrees
// on to their account being saved. Verify: "payer-action" for an order made
// with payment_source.paypal, and "approve" for one made without and for a
// setup token.
func approveLink(links []link) string {
	for _, rel := range []string{"payer-action", "approve"} {
		for _, l := range links {
			if l.Rel == rel && strings.HasPrefix(l.Href, "https://") {
				return l.Href
			}
		}
	}
	return ""
}

// minor is an amount PayPal wrote, in its currency's minor units, as
// BillCycle keeps amounts: "260.00" dollars is 26000 cents, and "260" yen is
// 260. Places beyond the currency's that are nothing but zeros are taken;
// any other figure is no amount.
func minor(m money) (int64, string, error) {
	currency := strings.ToUpper(m.CurrencyCode)
	places := utils.CurrencyPlaces(currency)
	whole, frac, _ := strings.Cut(m.Value, ".")
	for len(frac) > places && strings.HasSuffix(frac, "0") {
		frac = frac[:len(frac)-1]
	}
	digits := whole + frac + strings.Repeat("0", max(places-len(frac), 0))
	if whole == "" || len(frac) > places || strings.Trim(digits, "0123456789") != "" || currency == "" {
		return 0, "", fmt.Errorf("paypal: %q %s is no amount", m.Value, currency)
	}
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return 0, "", fmt.Errorf("paypal: %q %s is no amount: %w", m.Value, currency, err)
	}
	return n, currency, nil
}
