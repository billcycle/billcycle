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

// Package stripe is the payment provider in production. Stripe keeps the
// customers' cards and moves the money; BillCycle issues the invoices and
// runs autopay itself (services/invoices and services/payments), and asks
// Stripe for amounts.
//
// Stripe's objects in use are few: a Customer per BillCycle customer, which the
// cards are saved to; a PaymentIntent per payment, confirmed at once on the
// server; a SetupIntent per card saved without paying; Refunds; and the
// events about those. A card number never reaches BillCycle: the browser types
// it into Stripe's own card field, which answers with a ConfirmationToken, and
// the server confirms the payment or the setup with that.
//
// Everything Stripe-shaped stays in here. The rest of BillCycle sees
// provider.Provider and its sentinel errors, never Stripe's types or codes.
package stripe

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	sdk "github.com/stripe/stripe-go/v87"

	"github.com/billcycle/billcycle/services/payments/provider"
)

// Name is the provider as stored and routed (/api/v1/webhooks/stripe).
const Name = "stripe"

// The metadata this adapter writes on the objects it makes, which is how an
// object at Stripe leads back to BillCycle's: a webhook about a payment finds
// the payment by it, and whoever looks in Stripe's dashboard sees whose it is.
const (
	metaCustomer = "billcycle_customer"
	metaPayment  = "billcycle_payment"
	metaRefund   = "billcycle_refund"
)

// The origins Stripe.js, the card field in BillCycle's pages, needs a page's
// Content-Security-Policy to allow, as Stripe lists them: its script, the
// frames it draws the card field and a bank's approval in, and its API.
var (
	ScriptSources  = []string{"https://js.stripe.com", "https://*.js.stripe.com"}
	FrameSources   = []string{"https://js.stripe.com", "https://*.js.stripe.com", "https://hooks.stripe.com"}
	ConnectSources = []string{"https://api.stripe.com"}
)

// cardOnly is what a card is asked for as, and saved as: cards, which can be
// charged again with nobody there, as every autopay charge is. A payment's
// allowed types must cover what its confirmation token carries, so a payment
// asks for the one its request names: a card, or a US bank account
// (bankOnly), each from a field of its own in BillCycle's pages.
var cardOnly = []string{"card"}

// bankOnly is what a US bank account is asked for as.
var bankOnly = []string{"us_bank_account"}

// requestTimeout bounds one call to Stripe. A customer is waiting on most of
// them; Stripe answers in well under a second, and one that has not answered
// in this long is better reported as unavailable than waited on.
const requestTimeout = 20 * time.Second

// Options configures the provider. The keys come from the payment settings.
type Options struct {
	SecretKey     string
	WebhookSecret string
	// PublishableKey is what the browser opens Stripe's card field with. It
	// is not secret: every page with a card field carries it.
	PublishableKey string

	// Retries is how many times a request that failed on the network, or
	// that Stripe asks to have retried, is sent again. Every write carries an
	// idempotency key made from BillCycle's own ID for it, so a retried write
	// is never applied twice, even one sent again after a restart.
	Retries int
	// URL replaces Stripe's API address, and HTTPClient the client requests
	// go through: for tests, which never reach the network.
	URL        string
	HTTPClient *http.Client
}

// The adapter is a provider.Provider.
var _ provider.Provider = (*Provider)(nil)

// Provider is the Stripe adapter.
type Provider struct {
	client *sdk.Client
	opts   Options
	log    *slog.Logger
	// live is whether the key moves real money; the sandbox's dashboard
	// pages live under /test.
	live bool
}

// New returns the provider. It makes no request: Stripe being unreachable
// when the server starts must not stop it, as it has a great deal to do that
// is not taking payments.
//
// The publishable key may be missing. Without it nobody can type a card into
// BillCycle's pages, but autopay charges the cards already saved, refunds
// are given and payment events are taken, none of which needs the browser; refusing
// to start over it would stop those too. One that is set must be a
// publishable key for the same mode as the secret key, since a card the
// sandbox's card field takes cannot be charged with a live key, and the
// first anybody would hear of the mismatch is a customer whose payment
// failed.
func New(opts Options, log *slog.Logger) (*Provider, error) {
	if opts.SecretKey == "" || opts.WebhookSecret == "" {
		return nil, errors.New("stripe: the secret key and the webhook signing secret are needed")
	}
	return build(opts, log)
}

// build is the provider for opts, which needs a signing secret only to take
// events: Try reads Stripe with the keys alone.
func build(opts Options, log *slog.Logger) (*Provider, error) {
	if opts.SecretKey == "" {
		return nil, errors.New("stripe: the secret key is needed")
	}
	live := isLive(opts.SecretKey)
	if pk := opts.PublishableKey; pk != "" {
		switch {
		case !strings.HasPrefix(pk, "pk_"):
			return nil, errors.New("stripe: the publishable key must be a publishable key (pk_…)")
		case strings.HasPrefix(pk, "pk_live_") != live:
			return nil, errors.New("stripe: the publishable key and the secret key are for different modes; " +
				"use the live pair or the sandbox pair")
		}
	}
	hc := opts.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: requestTimeout}
	}
	backend := &sdk.BackendConfig{
		HTTPClient: hc,
		// Stripe's library logs requests on its own; this adapter logs what
		// it did, and nothing that a request carried.
		LeveledLogger:     &sdk.LeveledLogger{Level: sdk.LevelNull},
		MaxNetworkRetries: sdk.Int64(int64(max(opts.Retries, 0))),
		EnableTelemetry:   sdk.Bool(false),
	}
	if opts.URL != "" {
		backend.URL = sdk.String(opts.URL)
	}
	return &Provider{
		client: sdk.NewClient(opts.SecretKey, sdk.WithBackends(sdk.NewBackendsWithConfig(backend))),
		opts:   opts,
		log:    log.With("component", "stripe"),
		live:   live,
	}, nil
}

// isLive reports whether a secret or restricted key moves real money.
func isLive(key string) bool {
	return strings.HasPrefix(key, "sk_live_") || strings.HasPrefix(key, "rk_live_")
}

// Name implements provider.Provider.
func (p *Provider) Name() string { return Name }

// PublishableKey implements provider.Provider.
func (p *Provider) PublishableKey() string { return p.opts.PublishableKey }

// DashboardURL is the page for a payment, a customer or an event in Stripe's
// dashboard. A test-mode key's objects are under /test. A sandbox opens in
// whichever account the dashboard has selected, which is the one the staging
// keys belong to for whoever works on staging.
func (p *Provider) DashboardURL(kind, id string) string {
	var path string
	switch kind {
	case provider.LinkPayment:
		path = "payments/"
	case provider.LinkCustomer:
		path = "customers/"
	case provider.LinkEvent:
		path = "events/"
	default:
		return ""
	}
	if !objectID.MatchString(id) {
		return ""
	}
	base := "https://dashboard.stripe.com/"
	if !p.live {
		base += "test/"
	}
	return base + path + url.PathEscape(id)
}

// objectID is the shape of a Stripe object's ID. IDs are checked before they
// go into a request's path: they come from events, the database and the
// browser, and one that is not an ID must not become a different request.
var objectID = regexp.MustCompile(`^[A-Za-z0-9_]{1,255}$`)
