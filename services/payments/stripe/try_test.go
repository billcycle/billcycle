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

package stripe_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/services/payments/stripe"
)

// account is a fixture account: Fjord Works LLC, as its business profile and
// its dashboard name it.
func account(fields map[string]any) map[string]any {
	a := map[string]any{
		"id": "acct_1P7Qx2", "object": "account",
		"business_profile": map[string]any{"name": "Fjord Works LLC"},
		"settings":         map[string]any{"dashboard": map[string]any{"display_name": "Fjord Works"}},
	}
	for k, v := range fields {
		a[k] = v
	}
	return a
}

// The account is named as the business is, or else as the dashboard has it.
// A restricted key that may not read it still says whether it is live; a key
// Stripe refuses is said to be, and Stripe failing is said too.
func TestAccount(t *testing.T) {
	tests := []struct {
		name   string
		key    string
		answer func(url.Values) (int, any)
		want   stripe.Account
		err    error
	}{
		{"named by its business", "", answer(account(nil)),
			stripe.Account{ID: "acct_1P7Qx2", Name: "Fjord Works LLC"}, nil},
		{"named by its dashboard", "sk_live_example", answer(account(map[string]any{"business_profile": nil})),
			stripe.Account{ID: "acct_1P7Qx2", Name: "Fjord Works", Live: true}, nil},
		{"named nowhere", "", answer(account(map[string]any{"business_profile": map[string]any{"name": ""}, "settings": nil})),
			stripe.Account{ID: "acct_1P7Qx2"}, nil},
		{"not for a restricted key", "rk_live_example", stripeError(http.StatusForbidden, "invalid_request_error", "",
			"The provided key does not have the required permissions", nil), stripe.Account{Live: true}, nil},
		{"a key refused", "", stripeError(http.StatusUnauthorized, "invalid_request_error", "",
			"Invalid API Key provided: sk_test_****mple", nil), stripe.Account{}, stripe.ErrKeyRefused},
		{"Stripe failing", "", stripeError(http.StatusInternalServerError, "api_error", "", "down", nil),
			stripe.Account{}, provider.ErrUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, f := newProvider(t, tt.key)
			f.on(http.MethodGet, "/v1/account", tt.answer)
			got, err := p.Account(t.Context())
			if tt.err != nil {
				wantErr(t, err, tt.err)
				if strings.Contains(err.Error(), "sk_test_") {
					t.Fatalf("the error repeats the key: %v", err)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("Account = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

// fakeStripe is a fake of Stripe's API and the options that reach it, for
// Try, which makes its own provider.
func fakeStripe(t *testing.T) (*fake, stripe.Options) {
	t.Helper()
	f := &fake{t: t, routes: map[string]func(url.Values) (int, any){}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, stripe.Options{SecretKey: "sk_test_example", PublishableKey: publishableKey, URL: srv.URL, HTTPClient: srv.Client()}
}

// Keys are tried before they are saved, with no signing secret yet: the
// account they belong to, and what stands in the way of Stripe's events.
// Keys that cannot be right are refused before anything is sent, and the
// first call that fails says why.
func TestTry(t *testing.T) {
	t.Run("keys that work", func(t *testing.T) {
		f, opts := fakeStripe(t)
		f.on(http.MethodGet, "/v1/account", answer(account(nil)))
		f.on(http.MethodGet, "/v1/webhook_endpoints", answer(list(endpoint(hookURL, "disabled", stripe.EventTypes()...))))
		got, err := stripe.Try(t.Context(), opts, hookURL, logger())
		if err != nil {
			t.Fatal(err)
		}
		if got.Account != (stripe.Account{ID: "acct_1P7Qx2", Name: "Fjord Works LLC"}) || len(got.Problems) != 1 ||
			!strings.Contains(got.Problems[0], "turned off") {
			t.Fatalf("Try = %+v", got)
		}
	})
	t.Run("keys for different modes", func(t *testing.T) {
		f, opts := fakeStripe(t)
		opts.PublishableKey = "pk_live_example"
		if _, err := stripe.Try(t.Context(), opts, hookURL, logger()); err == nil || f.requests() != 0 {
			t.Fatalf("Try = %v after %d requests", err, f.requests())
		}
	})
	t.Run("no secret key", func(t *testing.T) {
		f, opts := fakeStripe(t)
		opts.SecretKey = ""
		if _, err := stripe.Try(t.Context(), opts, hookURL, logger()); err == nil || f.requests() != 0 {
			t.Fatalf("Try = %v after %d requests", err, f.requests())
		}
	})
	t.Run("a key refused", func(t *testing.T) {
		f, opts := fakeStripe(t)
		f.on(http.MethodGet, "/v1/account", stripeError(http.StatusUnauthorized, "invalid_request_error", "", "Invalid API Key", nil))
		_, err := stripe.Try(t.Context(), opts, hookURL, logger())
		wantErr(t, err, stripe.ErrKeyRefused)
	})
	t.Run("the endpoints unreadable", func(t *testing.T) {
		f, opts := fakeStripe(t)
		f.on(http.MethodGet, "/v1/account", answer(account(nil)))
		f.on(http.MethodGet, "/v1/webhook_endpoints", stripeError(http.StatusInternalServerError, "api_error", "", "down", nil))
		_, err := stripe.Try(t.Context(), opts, hookURL, logger())
		wantErr(t, err, provider.ErrUnavailable)
	})
}
