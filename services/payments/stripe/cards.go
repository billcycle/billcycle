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
	"errors"
	"fmt"
	"net/http"

	sdk "github.com/stripe/stripe-go/v87"

	"github.com/billcycle/billcycle/services/payments/provider"
)

// SaveCard saves a card the browser gave, for later payments, with a
// SetupIntent confirmed in the same request. Saved for use with nobody there
// (usage off_session), the bank is asked to approve that now, while the
// customer is, so the autopay charges that follow need no approval of their own.
//
// The request is idempotent on BillCycle's reference for it. A card the bank
// refuses is an answer, not an error, as with Pay.
func (p *Provider) SaveCard(ctx context.Context, req provider.SetupRequest) (provider.Setup, error) {
	switch {
	case req.Reference == "":
		return provider.Setup{}, fmt.Errorf("save a card: no reference: %w", errBadRequest)
	case req.ConfirmationToken == "":
		return provider.Setup{}, fmt.Errorf("save a card %s: no confirmation token: %w", req.Reference, errBadRequest)
	case !objectID.MatchString(req.ConfirmationToken):
		return provider.Setup{}, fmt.Errorf("save a card %s: %w: the confirmation token is not one", req.Reference, provider.ErrCardDetails)
	}
	if err := checkID("customer", req.Customer); err != nil {
		return provider.Setup{}, err
	}
	params := &sdk.SetupIntentCreateParams{
		Confirm:                   sdk.Bool(true),
		ConfirmationToken:         sdk.String(req.ConfirmationToken),
		Customer:                  sdk.String(req.Customer),
		Usage:                     sdk.String(string(sdk.SetupIntentUsageOffSession)),
		AllowedPaymentMethodTypes: sdk.StringSlice(cardOnly),
	}
	if req.CustomerReference != "" {
		params.Metadata = map[string]string{metaCustomer: req.CustomerReference}
	}
	if req.ReturnURL != "" {
		params.ReturnURL = sdk.String(req.ReturnURL)
	}
	params.AddExpand("payment_method")
	params.SetIdempotencyKey("setup:" + req.Reference)
	si, err := p.client.V1SetupIntents.Create(ctx, params)
	if err != nil {
		if se, ok := cardError(err); ok {
			return declinedSetup(se), nil
		}
		if se, ok := cardDetailsUnusable(err); ok {
			return provider.Setup{}, fmt.Errorf("save a card %s: %w: %s", req.Reference, provider.ErrCardDetails, describe(se))
		}
		return provider.Setup{}, wrap("save a card "+req.Reference, err)
	}
	return setupOf(si), nil
}

// Setup reads a card being saved back, after the bank's approval.
func (p *Provider) Setup(ctx context.Context, id string) (provider.Setup, error) {
	if err := checkID("setup", id); err != nil {
		return provider.Setup{}, err
	}
	params := &sdk.SetupIntentRetrieveParams{}
	params.AddExpand("payment_method")
	si, err := p.client.V1SetupIntents.Retrieve(ctx, id, params)
	if err != nil {
		return provider.Setup{}, wrap("read card setup "+id, err)
	}
	return setupOf(si), nil
}

// Card reads a saved card, for what of it is shown. A payment method that is
// not a card, which BillCycle never saves, reads as one named by its type and
// nothing else.
func (p *Provider) Card(ctx context.Context, paymentMethodID string) (provider.Card, error) {
	if err := checkID("payment method", paymentMethodID); err != nil {
		return provider.Card{}, err
	}
	pm, err := p.client.V1PaymentMethods.Retrieve(ctx, paymentMethodID, &sdk.PaymentMethodRetrieveParams{})
	if err != nil {
		return provider.Card{}, wrap("read payment method "+paymentMethodID, err)
	}
	if c := cardOf(pm); c != nil {
		return *c, nil
	}
	return provider.Card{Brand: string(pm.Type)}, nil
}

// RemoveCard takes a saved card off its customer, so it can never be charged
// again. A card that is gone already, or was never saved to anybody, is what
// was asked for: removing is done when a card is replaced, and must not fail
// the replacing over a card that is not there.
func (p *Provider) RemoveCard(ctx context.Context, paymentMethodID string) error {
	if !objectID.MatchString(paymentMethodID) {
		// Not an ID, so it names no card at Stripe to take off anybody.
		return nil
	}
	_, err := p.client.V1PaymentMethods.Detach(ctx, paymentMethodID, &sdk.PaymentMethodDetachParams{})
	if err == nil {
		return nil
	}
	var se *sdk.Error
	switch {
	case !errors.As(err, &se):
		return wrap("remove payment method "+paymentMethodID, err)
	case se.Code == sdk.ErrorCodeResourceMissing || se.HTTPStatusCode == http.StatusNotFound:
		return nil
	case se.Type != sdk.ErrorTypeInvalidRequest:
		return wrap("remove payment method "+paymentMethodID, err)
	}
	// Stripe refuses to detach a card that is attached to nobody. Whether
	// that is why is the card's to say.
	pm, rerr := p.client.V1PaymentMethods.Retrieve(ctx, paymentMethodID, &sdk.PaymentMethodRetrieveParams{})
	switch {
	case rerr != nil:
		var re *sdk.Error
		if errors.As(rerr, &re) && re.Code == sdk.ErrorCodeResourceMissing {
			return nil
		}
		return wrap("read payment method "+paymentMethodID, rerr)
	case pm.Customer == nil || pm.Customer.ID == "":
		return nil
	}
	return wrap("remove payment method "+paymentMethodID, err)
}

// setupOf maps a SetupIntent, keeping the client secret only while it waits
// for the customer, as result does.
func setupOf(si *sdk.SetupIntent) provider.Setup {
	out := provider.Setup{ID: si.ID, CustomerReference: si.Metadata[metaCustomer]}
	if si.Customer != nil {
		out.Customer = si.Customer.ID
	}
	if si.PaymentMethod != nil {
		out.PaymentMethod = si.PaymentMethod.ID
		out.Card = cardOf(si.PaymentMethod)
	}
	switch si.Status {
	case sdk.SetupIntentStatusSucceeded:
		out.Status = provider.Succeeded
	case sdk.SetupIntentStatusRequiresAction:
		out.Status = provider.RequiresAction
		out.ClientSecret = si.ClientSecret
	case sdk.SetupIntentStatusRequiresPaymentMethod:
		out.Status = provider.Failed
		out.FailureCode, out.FailureMessage = failure(si.LastSetupError)
	case sdk.SetupIntentStatusCanceled:
		out.Status = provider.Canceled
	default:
		out.Status = provider.Processing
	}
	return out
}

// declinedSetup is a card Stripe refused to save, from the error it answered
// with, which carries the setup it made when it made one.
func declinedSetup(se *sdk.Error) provider.Setup {
	out := provider.Setup{Status: provider.Failed}
	if si := se.SetupIntent; si != nil {
		out = setupOf(si)
		out.Status, out.ClientSecret = provider.Failed, ""
	}
	out.FailureCode, out.FailureMessage = failure(se)
	return out
}
