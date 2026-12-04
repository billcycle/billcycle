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
	"net/url"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/payments/provider"
)

const (
	domains = "/v1/payment_method_domains"
	site    = "billing.example.com"
)

// domain is the site's address as Stripe has it registered, each wallet on
// or, with a reason, off.
func domain(enabled bool, apple, google string) map[string]any {
	wallet := func(why string) map[string]any {
		if why == "" {
			return map[string]any{"status": "active"}
		}
		return map[string]any{"status": "inactive", "status_details": map[string]any{"error_message": why}}
	}
	return map[string]any{
		"id": "pmd_1", "object": "payment_method_domain", "domain_name": site, "enabled": enabled,
		"apple_pay": wallet(apple), "google_pay": wallet(google),
	}
}

// The site's address is registered once, and checked again while a wallet is
// off there; what is still in the way is said, and a key that may not see to
// it is told what it needs.
func TestWallets(t *testing.T) {
	on := domain(true, "", "")
	other := domain(true, "", "")
	other["domain_name"] = "shop.example.com"
	bare := domain(true, "", "")
	bare["apple_pay"], bare["google_pay"] = nil, map[string]any{"status": "inactive"}
	forbidden := stripeError(http.StatusForbidden, "invalid_request_error", "",
		"The provided key does not have the required permissions", nil)
	tests := []struct {
		name                         string
		listed, created, checked     any
		says                         []string
		wantCreated, wantCheckedOver int
	}{
		{name: "registered, and both on", listed: list(on)},
		{name: "not registered", listed: list(), created: on, wantCreated: 1},
		{name: "another address registered", listed: list(other), created: on, wantCreated: 1},
		{name: "off, and on once checked again", listed: list(domain(true, "Not verified.", "")), checked: on, wantCheckedOver: 1},
		{name: "new, and still off", listed: list(), created: domain(true, "Not verified.", ""),
			checked: domain(true, "Not verified.", ""), wantCreated: 1, wantCheckedOver: 1,
			says: []string{"Stripe hasn’t turned on Apple Pay for " + site + ". It says: “Not verified.”"}},
		{name: "both off, without a reason", listed: list(bare), checked: bare, wantCheckedOver: 1,
			says: []string{"Stripe hasn’t turned on Apple Pay for " + site + ". Stripe hasn’t turned on Google Pay for " + site + "."}},
		{name: "a reason that quotes an address", listed: list(domain(true, "", "Write to help@example.com")),
			checked: domain(true, "", "Write to help@example.com"), wantCheckedOver: 1,
			says: []string{"Google Pay", "“Write to [address]”"}},
		{name: "turned off in Stripe", listed: list(domain(false, "Off.", "Off.")),
			says: []string{site + " is turned off in Stripe"}},
		{name: "a key that may not see to it", listed: forbidden, says: []string{"This key may not", "Payment Method Domains, Write", site}},
		{name: "a key that may only read it", listed: list(), created: forbidden, wantCreated: 1, says: []string{"This key may not"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, f := newProvider(t, "")
			for path, body := range map[string]any{
				http.MethodGet + " " + domains: tt.listed, http.MethodPost + " " + domains: tt.created,
				http.MethodPost + " " + domains + "/pmd_1/validate": tt.checked,
			} {
				method, path, _ := strings.Cut(path, " ")
				if fails, ok := body.(func(url.Values) (int, any)); ok {
					f.on(method, path, fails)
				} else if body != nil {
					f.on(method, path, answer(body))
				}
			}
			got, err := p.Wallets(t.Context(), site)
			if err != nil {
				t.Fatal(err)
			}
			if (got == "") != (len(tt.says) == 0) {
				t.Fatalf("Wallets = %q", got)
			}
			for _, w := range tt.says {
				if !strings.Contains(got, w) {
					t.Errorf("Wallets = %q, want it to contain %q", got, w)
				}
			}
			wantForm(t, f.last(http.MethodGet, domains).form, map[string]string{"domain_name": site}, nil)
			made := f.called(http.MethodPost, domains)
			if len(made) != tt.wantCreated || len(f.called(http.MethodPost, domains+"/pmd_1/validate")) != tt.wantCheckedOver {
				t.Fatalf("registered %d times, checked again %d", len(made), len(f.called(http.MethodPost, domains+"/pmd_1/validate")))
			}
			for _, c := range made {
				wantForm(t, c.form, map[string]string{"domain_name": site}, nil)
				if got := c.header.Get("Idempotency-Key"); got != "domain:"+site {
					t.Errorf("Idempotency-Key = %q", got)
				}
			}
		})
	}
	t.Run("Stripe down", func(t *testing.T) {
		p, f := newProvider(t, "")
		f.on(http.MethodGet, domains, stripeError(http.StatusBadGateway, "api_error", "", "Bad gateway", nil))
		_, err := p.Wallets(t.Context(), site)
		wantErr(t, err, provider.ErrUnavailable)
	})
}
