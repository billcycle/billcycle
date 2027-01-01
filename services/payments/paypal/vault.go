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
	"strings"

	"github.com/billcycle/billcycle/services/payments/provider"
)

// PayPal keeps a customer's account in its vault, for the business to charge
// later without the customer signing in to PayPal again. Saving one takes
// two steps: a setup token, which asks the payer to agree on PayPal's page,
// and, once they are back having agreed, a payment token made of it, which
// is the account saved. BillCycle keeps the payment token's ID, and pays
// with it as a card saved at Stripe is paid with.
const (
	setupTokensPath   = "/v3/vault/setup-tokens"   //nolint:gosec // where setup tokens are made, not one
	paymentTokensPath = "/v3/vault/payment-tokens" //nolint:gosec // where payment tokens are made, not one
)

// setupToken is a setup token as PayPal answers it, as much of it as
// BillCycle reads.
type setupToken struct {
	ID string `json:"id"`
	// Status is where the payer's agreement stands. Verify: CREATED and
	// PAYER_ACTION_REQUIRED before the payer agrees, APPROVED once they
	// have, and VAULTED once a payment token was made of it.
	Status string `json:"status"`
	// Customer is PayPal's customer the account is saved to. Verify: that
	// PayPal names it here, once it has made one.
	Customer struct {
		ID string `json:"id"`
	} `json:"customer"`
	Links []link `json:"links"`
}

// paymentToken is an account saved, as PayPal answers it.
type paymentToken struct {
	ID       string `json:"id"`
	Customer struct {
		ID string `json:"id"`
	} `json:"customer"`
	// The account's address. Verify: payment_source.paypal.email_address.
	PaymentSource struct {
		PayPal struct {
			EmailAddress string `json:"email_address"`
		} `json:"paypal"`
	} `json:"payment_source"`
}

// SaveMethod asks PayPal for a setup token, for the customer to agree on
// PayPal's page that the business may charge their account: it answers
// RequiresAction, with that page as the ApproveURL, and nothing is saved
// until the customer is back and the token is made into an account saved
// (CompleteSetup). The account is the business's to charge with nobody
// there, as autopay does, and one account is saved once for the business
// however often it is agreed to. The reference is the request's
// PayPal-Request-Id, so that the request sent again is the same token.
//
// PayPal's page sends the customer back to the request's return address
// once they agree, and to its cancel address when they give up there; a
// saving without both is refused before PayPal is asked.
func (p *Provider) SaveMethod(ctx context.Context, req provider.SetupRequest) (provider.Setup, error) {
	switch {
	case req.Method != provider.MethodPayPal:
		return provider.Setup{}, unsupported("save a " + req.Method)
	case req.Reference == "":
		return provider.Setup{}, errors.New("paypal: a saving needs a reference")
	case req.ReturnURL == "" || req.CancelURL == "":
		return provider.Setup{}, errors.New("paypal: a saving needs the addresses PayPal's page sends the customer back to")
	}
	experience := map[string]any{
		"shipping_preference": "NO_SHIPPING", "return_url": req.ReturnURL, "cancel_url": req.CancelURL,
	}
	if name := strings.TrimSpace(req.Business); name != "" {
		experience["brand_name"] = truncate(name, maxText)
	}
	// Verify: usage_type MERCHANT for an account the business charges with
	// nobody there, customer_type CONSUMER, and that
	// permit_multiple_payment_tokens false saves an account once for the
	// business, however often its payer agrees.
	body := map[string]any{"payment_source": map[string]any{"paypal": map[string]any{
		"usage_type": "MERCHANT", "customer_type": "CONSUMER", "permit_multiple_payment_tokens": false,
		"experience_context": experience,
	}}}
	var st setupToken
	if err := p.client.do(ctx, call{
		op: "make the setup token", method: http.MethodPost, path: setupTokensPath, body: body,
		key: "setup:" + req.Reference,
	}, &st); err != nil {
		return provider.Setup{}, err
	}
	return setupOf(st)
}

// Setup reads a setup token back, as it stands at PayPal.
func (p *Provider) Setup(ctx context.Context, id string) (provider.Setup, error) {
	st, err := p.setupToken(ctx, id)
	if err != nil {
		return provider.Setup{}, err
	}
	return setupOf(st)
}

// CompleteSetup saves the account the customer agreed to, once they are back
// from PayPal's page: a payment token is made of the setup token, with a
// PayPal-Request-Id of its own, so that the customer coming back twice saves
// it once, and the account saved is answered, with PayPal's customer and the
// account's address. A setup token the payer has yet to agree to answers as
// it stands, waiting. PayPal refusing to save the account is a saving that
// failed, not an error.
func (p *Provider) CompleteSetup(ctx context.Context, id string) (provider.Setup, error) {
	st, err := p.setupToken(ctx, id)
	if err != nil {
		return provider.Setup{}, err
	}
	out, err := setupOf(st)
	if err != nil || out.Status == provider.RequiresAction {
		return out, err
	}
	var pt paymentToken
	err = p.client.do(ctx, call{
		op: "save the account", method: http.MethodPost, path: paymentTokensPath, key: "token:" + id,
		body: map[string]any{"payment_source": map[string]any{"token": map[string]string{
			"id": id, "type": "SETUP_TOKEN",
		}}},
	}, &pt)
	var refused *apiError
	switch {
	case errors.As(err, &refused) && refused.status == http.StatusUnprocessableEntity:
		out.Status, out.FailureCode = provider.Failed, strings.ToLower(refused.first())
		return out, nil
	case err != nil:
		return provider.Setup{}, err
	case pt.ID == "":
		return provider.Setup{}, fmt.Errorf("paypal: setup token %s was saved as nothing", id)
	}
	out.Status, out.PaymentMethod, out.PayerEmail = provider.Succeeded, pt.ID, pt.PaymentSource.PayPal.EmailAddress
	if pt.Customer.ID != "" {
		out.Customer = pt.Customer.ID
	}
	return out, nil
}

// RemoveMethod deletes an account saved, so that it is never charged again.
// One PayPal no longer has is provider.ErrNotFound, which the caller takes as
// removed.
func (p *Provider) RemoveMethod(ctx context.Context, paymentMethodID string) error {
	if err := checkID("payment token", paymentMethodID); err != nil {
		return err
	}
	return p.client.do(ctx, call{
		op: "remove the account", method: http.MethodDelete, path: paymentTokensPath + "/" + paymentMethodID,
	}, nil)
}

// setupToken reads the setup token with id.
func (p *Provider) setupToken(ctx context.Context, id string) (setupToken, error) {
	var st setupToken
	if err := checkID("setup token", id); err != nil {
		return st, err
	}
	err := p.client.do(ctx, call{op: "read the setup token", method: http.MethodGet, path: setupTokensPath + "/" + id}, &st)
	return st, err
}

// setupOf is a setup token as a saving in BillCycle's words: one waiting for
// the payer to agree is RequiresAction, with PayPal's page; one agreed to is
// Processing, as it is saved only once BillCycle makes it into an account
// (CompleteSetup); and one made into one is Succeeded.
func setupOf(st setupToken) (provider.Setup, error) {
	out := provider.Setup{ID: st.ID, Customer: st.Customer.ID}
	switch st.Status {
	case "CREATED", "PAYER_ACTION_REQUIRED":
		out.Status, out.ApproveURL = provider.RequiresAction, approveLink(st.Links)
	case "APPROVED":
		out.Status = provider.Processing
	case "VAULTED":
		out.Status = provider.Succeeded
	default:
		return out, fmt.Errorf("paypal: setup token %s is %q", st.ID, st.Status)
	}
	return out, nil
}
