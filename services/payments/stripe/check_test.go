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
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/payments/stripe"
)

const hookURL = "https://billing.example.test/api/v1/webhooks/stripe"

func endpoint(url, status string, events ...string) map[string]any {
	return map[string]any{"id": "we_1", "object": "webhook_endpoint", "url": url, "status": status, "enabled_events": events}
}

func TestCheck(t *testing.T) {
	all := stripe.EventTypes()
	tests := []struct {
		name      string
		endpoints []any
		want      []string
	}{
		{"every event", []any{endpoint(hookURL, "enabled", all...)}, nil},
		{"all events", []any{endpoint(hookURL, "enabled", "*")}, nil},
		{"another server's endpoint only", []any{endpoint("https://other.example/hook", "enabled", "*")},
			[]string{"No webhook endpoint in Stripe sends events to " + hookURL}},
		{"turned off", []any{endpoint(hookURL, "disabled", all...)}, []string{"turned off"}},
		{"the old engine's events", []any{endpoint(hookURL, "enabled", "checkout.session.completed", "charge.refunded")},
			[]string{"doesn’t send charge.dispute.closed, charge.dispute.created, charge.dispute.funds_reinstated, " +
				"charge.updated, payment_intent.canceled"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, f := newProvider(t, "")
			f.on(http.MethodGet, "/v1/webhook_endpoints", answer(list(tt.endpoints...)))
			problems, err := p.Check(t.Context(), hookURL)
			if err != nil {
				t.Fatal(err)
			}
			if len(problems) != len(tt.want) {
				t.Fatalf("problems = %q, want %d", problems, len(tt.want))
			}
			for i, w := range tt.want {
				if !strings.Contains(problems[i], w) {
					t.Errorf("problem %d = %q, want it to contain %q", i, problems[i], w)
				}
			}
		})
	}
}

func TestCheckRestrictedKey(t *testing.T) {
	p, f := newProvider(t, "rk_test_example")
	f.on(http.MethodGet, "/v1/webhook_endpoints", stripeError(http.StatusForbidden, "invalid_request_error", "",
		"The provided key does not have the required permissions", nil))
	f.on(http.MethodGet, "/v1/events", answer(list()))
	problems, err := p.Check(t.Context(), hookURL)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "wasn’t checked") {
		t.Fatalf("problems = %q", problems)
	}
	if len(f.called(http.MethodGet, "/v1/events")) != 1 {
		t.Error("the key was not tried on the events")
	}
}

// A key refused the events as well works for nothing the catch-up needs,
// which is an error, not a problem to list.
func TestCheckRestrictedKeyWithoutEvents(t *testing.T) {
	p, f := newProvider(t, "rk_test_example")
	forbidden := stripeError(http.StatusForbidden, "invalid_request_error", "",
		"The provided key does not have the required permissions", nil)
	f.on(http.MethodGet, "/v1/webhook_endpoints", forbidden)
	f.on(http.MethodGet, "/v1/events", forbidden)
	if problems, err := p.Check(t.Context(), hookURL); err == nil {
		t.Fatalf("Check = %q, want an error", problems)
	}
}

func TestCheckRefusedKey(t *testing.T) {
	p, f := newProvider(t, "")
	f.on(http.MethodGet, "/v1/webhook_endpoints", stripeError(http.StatusUnauthorized, "invalid_request_error", "",
		"Invalid API Key provided: sk_test_****mple", nil))
	if _, err := p.Check(t.Context(), hookURL); err == nil || strings.Contains(err.Error(), "sk_test_") {
		t.Fatalf("Check = %v, want an error that does not repeat the key", err)
	}
}
