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

// Package connect connects the payment providers from Settings › Payments:
// it tries Stripe's keys and PayPal's with them before they are saved, and
// puts each provider in force with the keys that are saved, or takes it away
// when they are removed. While Stripe is in force it also sees that Stripe
// offers Apple Pay and Google Pay at this server's address (Run).
//
// The keys are settings rather than environment, so that whoever runs the
// business connects a provider from admin, with the keys checked as they are
// typed, and every server picks a change up as it does any setting's.
package connect

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/payments/paypal"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/services/payments/stripe"
	"github.com/billcycle/billcycle/services/settings"
)

// Stripe is the name a server that takes payments through Stripe goes by
// (BILLING_PROVIDER), which is the only one the keys are put in force on.
const Stripe = "stripe"

// webhookPath is where Stripe sends its payment events, under the server's
// public address.
const webhookPath = "/api/v1/webhooks/stripe"

// Options are for tests: each provider's hold the addresses and the client
// its requests go through, which a test points at a server of its own.
type Options struct {
	Stripe stripe.Options
	PayPal paypal.Options
	// Site is the client this server's own public address is asked through.
	Site *http.Client
}

// Service tries the providers' keys and puts them in force.
type Service struct {
	online *provider.Switch
	// paypal is PayPal's switch, beside the cards'; nil on a server that
	// has none.
	paypal    *provider.Switch
	publicURL string
	opts      Options
	log       *slog.Logger

	// domain is where Stripe offers Apple Pay and Google Pay ("" where it
	// cannot), and site asks this server's own address for its headers. nudge
	// wakes Run when Stripe's keys have changed.
	domain string
	site   *http.Client
	nudge  chan struct{}

	mu sync.Mutex
	// stripe is Stripe with the keys in force, nil without, and wallets what
	// was last found with them (Wallets).
	stripe  *stripe.Provider
	wallets *Wallets
}

// New returns the service, which puts Stripe into online and PayPal into
// paypal. publicURL is the address people reach the server at, which the
// providers' payment events are sent to.
func New(online, paypal *provider.Switch, publicURL string, opts Options, log *slog.Logger) *Service {
	site := opts.Site
	if site == nil {
		// The page itself is wanted, not one it sends browsers on to.
		site = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	return &Service{
		online: online, paypal: paypal, publicURL: publicURL, opts: opts, log: log.With("component", "connect"),
		domain: walletsDomain(publicURL), site: site, nudge: make(chan struct{}, 1),
	}
}

// WebhookURL is the address Stripe must send its payment events to, which
// Settings › Payments shows for pasting into Stripe.
func (s *Service) WebhookURL() string { return s.publicURL + webhookPath }

// Events are the payment events Stripe must send there.
func (s *Service) Events() []string { return stripe.EventTypes() }

// Ready reports whether payments are taken online now: through Stripe with
// its keys saved, or through the stand-in a development server uses.
// Without it nothing is charged, autopay's charges among them.
func (s *Service) Ready() bool { return s.online.Ready() }

// options are keys as the adapter takes them.
func (s *Service) options(keys settings.Stripe) stripe.Options {
	o := s.opts.Stripe
	o.SecretKey, o.PublishableKey, o.WebhookSecret = keys.SecretKey, keys.PublishableKey, keys.WebhookSecret
	return o
}

// Try asks Stripe whose the keys are and whether it sends this server its
// payment events, without saving or using them. What is wrong with the keys
// is the client's to put right, and said so: Stripe refusing the secret key,
// or a restricted key that may not do what BillCycle does.
func (s *Service) Try(ctx context.Context, keys settings.Stripe) (stripe.Connection, error) {
	conn, err := stripe.Try(ctx, s.options(keys), s.WebhookURL(), s.log)
	switch {
	case err == nil:
		return conn, nil
	case errors.Is(err, stripe.ErrKeyRefused):
		return stripe.Connection{}, apierr.Validation(
			"Stripe refused the secret key. Check that it was copied whole, and that it hasn't been rolled since.").
			WithDetails(map[string]any{"setting": "stripe_secret_key"})
	case errors.Is(err, provider.ErrUnavailable):
		s.log.Warn("Stripe could not be reached to try its keys", "error", err)
		return stripe.Connection{}, apierr.Unavailable("Stripe could not be reached. Try again in a moment.")
	}
	// Any other answer is Stripe refusing what the key asked, which is the
	// key's doing: one restricted too far, or one from another account. What
	// Stripe said, redacted, goes to the log.
	s.log.Warn("Stripe refused what its keys were tried with", "error", err)
	return stripe.Connection{}, apierr.Validation(
		"Stripe would not let the secret key do what BillCycle needs. A restricted key needs PaymentIntents, " +
			"SetupIntents, PaymentMethods, Customers, Charges and Payment Method Domains, each Write, and Events, " +
			"Disputes, Balance and Webhook Endpoints, each Read.").
		WithDetails(map[string]any{"setting": "stripe_secret_key"})
}

// Apply puts Stripe in force with the keys saved, on a server that takes
// payments through Stripe, or takes it away while they are not all there.
// It is called at start and on every change to them, on every server.
func (s *Service) Apply(v settings.Values) {
	if s.online.Name() != Stripe {
		return
	}
	if !v.Stripe.Connected() {
		s.use(nil)
		return
	}
	p, err := stripe.New(s.options(v.Stripe), s.log)
	if err != nil {
		// The keys were checked when they were saved, so this is keys saved
		// in some other way: payments stay unavailable rather than going
		// through keys that are wrong.
		s.log.Error("Stripe's saved keys cannot be used: payments online are unavailable", "error", err)
		s.use(nil)
		return
	}
	s.use(p)
	s.log.Info("payments online through Stripe", "account", v.Stripe.Account)
}

// use has p take the payments, or nobody when it is nil. What was found of
// the wallets was the last keys' account's, so Run asks with these.
func (s *Service) use(p *stripe.Provider) {
	if p == nil {
		s.online.Set(nil)
	} else {
		s.online.Set(p)
	}
	s.mu.Lock()
	s.stripe, s.wallets = p, nil
	s.mu.Unlock()
	select {
	case s.nudge <- struct{}{}:
	default:
	}
}
