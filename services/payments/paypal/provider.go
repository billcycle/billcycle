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
	"log/slog"

	"github.com/billcycle/billcycle/services/payments/provider"
)

// Provider is PayPal, through one REST app's keys: customers pay from their
// PayPal accounts on PayPal's own page, and BillCycle takes the money once
// they are back.
type Provider struct {
	client *client
	// webhookID is the app's webhook at BillCycle's address, which PayPal is
	// asked to check each event's signature against.
	webhookID string
}

var _ provider.Provider = (*Provider)(nil)

// New returns PayPal with the app's keys and the webhook's ID, live or
// sandbox as opts say. It makes no request: the first payment buys the
// token. Keys without a webhook are refused, as every payment's outcome is
// confirmed by an event whose signature only the webhook's ID can check.
func New(opts Options, log *slog.Logger) (*Provider, error) {
	if opts.ClientID == "" || opts.Secret == "" || opts.WebhookID == "" {
		return nil, errors.New("paypal: the client ID, the secret and the webhook's ID are needed")
	}
	return &Provider{client: newClient(opts, opts.Live, log), webhookID: opts.WebhookID}, nil
}

// Name is the provider as stored and routed.
func (p *Provider) Name() string { return Name }

// PublishableKey is "": the portal loads nothing of PayPal's, as the
// customer approves a payment on PayPal's own page.
func (p *Provider) PublishableKey() string { return "" }

// unsupported is what PayPal answers to what BillCycle does not do through
// it: saving accounts. The service never routes that here, and a caller that
// does is told plainly rather than answered with nothing.
func unsupported(what string) error {
	return fmt.Errorf("paypal: %s: %w", what, errors.ErrUnsupported)
}

// SaveCustomer is unsupported: PayPal has no customer of BillCycle's until an
// account is saved for it.
func (p *Provider) SaveCustomer(context.Context, provider.Customer) (string, error) {
	return "", unsupported("save a customer")
}

// SaveMethod is unsupported.
func (p *Provider) SaveMethod(context.Context, provider.SetupRequest) (provider.Setup, error) {
	return provider.Setup{}, unsupported("save an account")
}

// Setup is unsupported.
func (p *Provider) Setup(context.Context, string) (provider.Setup, error) {
	return provider.Setup{}, unsupported("read an account being saved")
}

// CompleteSetup is unsupported.
func (p *Provider) CompleteSetup(context.Context, string) (provider.Setup, error) {
	return provider.Setup{}, unsupported("finish saving an account")
}

// Card is unsupported: a PayPal account is no card.
func (p *Provider) Card(context.Context, string) (provider.Card, error) {
	return provider.Card{}, unsupported("read a saved card")
}

// RemoveMethod is unsupported.
func (p *Provider) RemoveMethod(context.Context, string) error {
	return unsupported("remove a saved account")
}

// The pages of a payment in PayPal's own site, by its capture, live and in
// the sandbox: where the business sees what PayPal took, and answers a
// dispute of it. Verify: both addresses, and that a dispute of the capture
// is answered from its page.
const (
	liveActivity    = "https://www.paypal.com/activity/payment/"
	sandboxActivity = "https://www.sandbox.paypal.com/activity/payment/"
)

// DashboardURL is a capture's page in PayPal's own site (provider.LinkCharge),
// where a dispute of it is answered, live or in the sandbox as the keys are.
// Every other kind is "": PayPal's pages go by the capture, not by the order
// a payment is asked for under, and an event or a customer has no page of its
// own there.
func (p *Provider) DashboardURL(kind, id string) string {
	if kind != provider.LinkCharge || !objectID.MatchString(id) {
		return ""
	}
	if p.client.live {
		return liveActivity + id
	}
	return sandboxActivity + id
}
