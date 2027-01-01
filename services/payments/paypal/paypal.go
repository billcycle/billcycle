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

// Package paypal is PayPal, the payment provider for customers who pay from
// a PayPal account. PayPal keeps the accounts and moves the money; BillCycle
// issues the invoices and asks PayPal for amounts, as it asks Stripe.
//
// It speaks PayPal's REST API with net/http and encoding/json alone. What
// BillCycle asks of PayPal is a handful of JSON requests, each made with an
// OAuth token that the app's client ID and secret buy, and a library would
// bring far more than that, and code nobody here has read, between BillCycle
// and the money.
//
// The customer's browser never talks to PayPal through BillCycle's pages: a
// payment, or an account saved, is approved on PayPal's own page, which the
// customer is sent to and comes back from. So the client ID never reaches a
// browser, and the portal loads nothing of PayPal's.
//
// Everything PayPal-shaped stays in here. The rest of BillCycle sees
// provider.Provider and its sentinel errors, never PayPal's types or codes.
// What PayPal answers is written as its documentation describes it; each
// detail to confirm against PayPal's sandbox is marked "Verify" where it is
// used, so that it is settled in one place.
package paypal

import (
	"net/http"
	"regexp"
	"time"
)

// Name is the provider as stored and routed (/api/v1/webhooks/paypal).
const Name = "paypal"

// The addresses of PayPal's REST API: the one that moves real money, and the
// sandbox, where an app's sandbox keys work and nothing is real.
const (
	LiveURL    = "https://api-m.paypal.com"
	SandboxURL = "https://api-m.sandbox.paypal.com"
)

// requestTimeout bounds one call to PayPal. A customer is waiting on most of
// them; PayPal answers in well under a second, and one that has not answered
// in this long is better reported as unavailable than waited on.
const requestTimeout = 20 * time.Second

// Options configures the provider. The keys come from the payment settings.
type Options struct {
	// ClientID and Secret are the REST app's keys, from PayPal's developer
	// dashboard. They buy the token every request is made with.
	ClientID string
	Secret   string
	// WebhookID is the ID PayPal gave the app's webhook at BillCycle's
	// address, which PayPal is asked to check each event's signature with.
	WebhookID string
	// Live is whether the keys are for PayPal's live API rather than its
	// sandbox, as trying them found (Try).
	Live bool

	// Retries is how many times a request that failed on the network, or
	// that PayPal failed to answer, is sent again. Only a read, a delete, or
	// a write that carries PayPal-Request-Id, is ever sent again: PayPal
	// applies a keyed write once, however often it arrives, and a delete
	// that arrives twice finds nothing to delete the second time.
	Retries int
	// URL and SandboxURL replace PayPal's live and sandbox addresses, and
	// HTTPClient the client requests go through: for tests, which never
	// reach the network.
	URL        string
	SandboxURL string
	HTTPClient *http.Client
}

// base is the address requests go to, for live or sandbox keys.
func (o Options) base(live bool) string {
	switch {
	case live && o.URL != "":
		return o.URL
	case live:
		return LiveURL
	case o.SandboxURL != "":
		return o.SandboxURL
	}
	return SandboxURL
}

// objectID is the shape of a PayPal ID: an order's, a capture's, a webhook's
// or a vault token's, which are letters, digits and the odd hyphen. IDs are
// checked before they go into a request's path: they come from events, the
// database and the browser, and one that is not an ID must not become a
// different request.
var objectID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)
