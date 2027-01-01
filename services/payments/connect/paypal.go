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

package connect

import (
	"context"
	"errors"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/payments/paypal"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/services/settings"
)

// paypalWebhookPath is where PayPal sends its payment events, under the
// server's public address.
const paypalWebhookPath = "/api/v1/webhooks/paypal"

// PayPalWebhookURL is the address PayPal must send its payment events to,
// which Settings › Payments shows for adding to the app's webhooks in
// PayPal.
func (s *Service) PayPalWebhookURL() string { return s.publicURL + paypalWebhookPath }

// PayPalEvents are the payment events PayPal must send there.
func (s *Service) PayPalEvents() []string { return paypal.EventTypes() }

// paypalOptions are keys as the adapter takes them.
func (s *Service) paypalOptions(keys settings.PayPal) paypal.Options {
	o := s.opts.PayPal
	o.ClientID, o.Secret, o.WebhookID, o.Live = keys.ClientID, keys.Secret, keys.WebhookID, keys.Live
	return o
}

// PayPalHook is where PayPal sends its payment events, as Payment events
// shows it beside Stripe's (WebhookURL).
func (s *Service) PayPalHook() interface{ WebhookURL() string } { return paypalHook{s} }

// paypalHook is PayPal's webhook, by the address it is at.
type paypalHook struct{ s *Service }

func (h paypalHook) WebhookURL() string { return h.s.PayPalWebhookURL() }

// PayPalReady reports whether payments are taken through PayPal now: with
// its keys saved, or through the stand-in a development server uses. A
// server without PayPal takes none.
func (s *Service) PayPalReady() bool { return s.paypal != nil && s.paypal.Ready() }

// ApplyPayPal puts PayPal in force with the keys v holds, once all three
// are saved, or takes it away when any is removed, as Apply does Stripe's.
// A server whose PayPal is the development stand-in keeps it, whatever the
// settings say.
func (s *Service) ApplyPayPal(v settings.Values) {
	if s.paypal == nil || s.paypal.Name() != paypal.Name {
		return
	}
	// The adapter takes the keys only once all three are saved, which is
	// what PayPal being connected is (settings.PayPal.Connected).
	p, err := paypal.New(s.paypalOptions(v.PayPal), s.log)
	if err != nil {
		s.paypal.Set(nil)
		return
	}
	s.paypal.Set(p)
	s.log.Info("payments online through PayPal", "account", v.PayPal.AccountName, "live", v.PayPal.Live)
}

// TryPayPal asks PayPal whose app the keys are, whether they are live, and
// whether the app sends this server its payment events, without saving or
// using them. What is wrong with the keys is the client's to put right, and
// said so under the secret, which is the key PayPal refuses.
func (s *Service) TryPayPal(ctx context.Context, keys settings.PayPal) (paypal.Connection, error) {
	conn, err := paypal.Try(ctx, s.paypalOptions(keys), s.PayPalWebhookURL(), s.log)
	switch {
	case err == nil:
		return conn, nil
	case errors.Is(err, paypal.ErrKeyRefused):
		return paypal.Connection{}, apierr.Validation(
			"PayPal refused the keys, live and sandbox. Check that both are the same app’s, copied whole, and that " +
				"the secret hasn’t been replaced since.").
			WithDetails(map[string]any{"setting": "paypal_secret"})
	case errors.Is(err, provider.ErrUnavailable):
		s.log.Warn("PayPal could not be reached to try its keys", "error", err)
		return paypal.Connection{}, apierr.Unavailable("PayPal could not be reached. Try again in a moment.")
	}
	// Any other answer is PayPal refusing what the app's token asked, which
	// is the app's doing: one that may not list its webhooks, say. What
	// PayPal said, redacted, goes to the log.
	s.log.Warn("PayPal refused what its keys were tried with", "error", err)
	return paypal.Connection{}, apierr.Validation(
		"PayPal would not let the app do what BillCycle needs. Check the app in PayPal’s developer dashboard: " +
			"it must be able to accept payments and to have webhooks.").
		WithDetails(map[string]any{"setting": "paypal_secret"})
}
