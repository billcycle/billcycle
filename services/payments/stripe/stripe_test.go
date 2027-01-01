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
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/services/payments/stripe"
)

// now is when the fixtures' events happened.
var now = time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

const (
	webhookSecret  = "whsec_test_secret"
	publishableKey = "pk_test_example"
)

// call is one request the fake took.
type call struct {
	method, path string
	form         url.Values
	header       http.Header
}

// fake is Stripe's API as far as the tests need it: each route answers what
// the test says, and every request is kept to be looked at.
type fake struct {
	t      *testing.T
	mu     sync.Mutex
	routes map[string]func(form url.Values) (int, any)
	calls  []call
}

func (f *fake) on(method, path string, h func(form url.Values) (int, any)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.routes[method+" "+path] = h
}

// answer is a route that always answers body.
func answer(body any) func(url.Values) (int, any) {
	return func(url.Values) (int, any) { return http.StatusOK, body }
}

// stripeError is a route that fails as Stripe does. extra goes into the
// error object as well: a param, a decline code, the payment it made.
func stripeError(status int, typ, code, message string, extra map[string]any) func(url.Values) (int, any) {
	return func(url.Values) (int, any) {
		e := map[string]any{"type": typ, "code": code, "message": message}
		for k, v := range extra {
			e[k] = v
		}
		return status, map[string]any{"error": e}
	}
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		f.t.Errorf("parse a request: %v", err)
	}
	f.mu.Lock()
	f.calls = append(f.calls, call{method: r.Method, path: r.URL.Path, form: r.Form, header: r.Header.Clone()})
	h := f.routes[r.Method+" "+r.URL.Path]
	f.mu.Unlock()
	status, body := http.StatusNotFound, any(map[string]any{"error": map[string]any{
		"type": "invalid_request_error", "code": "resource_missing", "message": "Unrecognized request URL " + r.URL.Path,
	}})
	if h != nil {
		status, body = h(r.Form)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Request-Id", "req_test")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		f.t.Errorf("encode an answer: %v", err)
	}
}

// called returns the requests made to method and path.
func (f *fake) called(method, path string) []call {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []call
	for _, c := range f.calls {
		if c.method == method && c.path == path {
			out = append(out, c)
		}
	}
	return out
}

// requests is how many requests the fake took.
func (f *fake) requests() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

// last is the last request to method and path, failing the test if none.
func (f *fake) last(method, path string) call {
	f.t.Helper()
	calls := f.called(method, path)
	if len(calls) == 0 {
		f.t.Fatalf("no %s %s", method, path)
	}
	return calls[len(calls)-1]
}

func logger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func newProvider(t *testing.T, key string) (*stripe.Provider, *fake) {
	t.Helper()
	f := &fake{t: t, routes: map[string]func(url.Values) (int, any){}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	if key == "" {
		key = "sk_test_example"
	}
	pk := publishableKey
	if strings.Contains(key, "_live_") {
		pk = "pk_live_example"
	}
	p, err := stripe.New(stripe.Options{
		SecretKey:      key,
		WebhookSecret:  webhookSecret,
		PublishableKey: pk,
		URL:            srv.URL,
		HTTPClient:     srv.Client(),
	}, logger())
	if err != nil {
		t.Fatal(err)
	}
	return p, f
}

// list is a page of a list answer.
func list(items ...any) map[string]any {
	if items == nil {
		items = []any{}
	}
	return map[string]any{"object": "list", "data": items, "has_more": false, "url": "/v1/list"}
}

// wantForm checks what a request sent: each of want, and none of absent.
func wantForm(t *testing.T, form url.Values, want map[string]string, absent []string) {
	t.Helper()
	for k, v := range want {
		if got := form.Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	for _, k := range absent {
		if form.Has(k) {
			t.Errorf("%s was sent (%q)", k, form.Get(k))
		}
	}
}

func wantErr(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
}

func TestNew(t *testing.T) {
	tests := []struct {
		name string
		opts stripe.Options
		ok   bool
	}{
		{"complete", stripe.Options{SecretKey: "sk_test_x", WebhookSecret: "whsec_x", PublishableKey: "pk_test_x"}, true},
		// Autopay, refunds and payment events need no card field.
		{"no publishable key", stripe.Options{SecretKey: "sk_test_x", WebhookSecret: "whsec_x"}, true},
		{"a live pair", stripe.Options{SecretKey: "rk_live_x", WebhookSecret: "whsec_x", PublishableKey: "pk_live_x"}, true},
		{"no secret key", stripe.Options{WebhookSecret: "whsec_x", PublishableKey: "pk_test_x"}, false},
		{"no webhook secret", stripe.Options{SecretKey: "sk_test_x", PublishableKey: "pk_test_x"}, false},
		{"a secret key for a publishable one", stripe.Options{SecretKey: "sk_test_x", WebhookSecret: "whsec_x", PublishableKey: "sk_test_y"}, false},
		{"a sandbox card field for a live key", stripe.Options{SecretKey: "sk_live_x", WebhookSecret: "whsec_x", PublishableKey: "pk_test_x"}, false},
		{"a live card field for a sandbox key", stripe.Options{SecretKey: "sk_test_x", WebhookSecret: "whsec_x", PublishableKey: "pk_live_x"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := stripe.New(tt.opts, logger())
			if (err == nil) != tt.ok {
				t.Fatalf("New = %v, want ok %v", err, tt.ok)
			}
			if err != nil {
				if msg := err.Error(); strings.Contains(msg, "_x") || strings.Contains(msg, "_y") {
					t.Fatalf("the error repeats a key: %s", msg)
				}
				return
			}
			if p.Name() != "stripe" || p.PublishableKey() != tt.opts.PublishableKey {
				t.Fatalf("Name, PublishableKey = %q, %q", p.Name(), p.PublishableKey())
			}
		})
	}
}

func TestDashboardURL(t *testing.T) {
	sandbox, _ := newProvider(t, "")
	live, _ := newProvider(t, "rk_live_example")
	tests := []struct {
		name string
		p    *stripe.Provider
		kind string
		id   string
		want string
	}{
		{"a sandbox payment", sandbox, provider.LinkPayment, "pi_1", "https://dashboard.stripe.com/test/payments/pi_1"},
		{"a live payment", live, provider.LinkPayment, "pi_1", "https://dashboard.stripe.com/payments/pi_1"},
		{"a live customer", live, provider.LinkCustomer, "cus_1", "https://dashboard.stripe.com/customers/cus_1"},
		{"a sandbox customer", sandbox, provider.LinkCustomer, "cus_1", "https://dashboard.stripe.com/test/customers/cus_1"},
		{"a sandbox event", sandbox, provider.LinkEvent, "evt_1", "https://dashboard.stripe.com/test/events/evt_1"},
		{"a live event", live, provider.LinkEvent, "evt_1", "https://dashboard.stripe.com/events/evt_1"},
		{"another kind", live, "subscription", "sub_1", ""},
		{"not an ID", live, provider.LinkCustomer, "cus_1/../../balance", ""},
		{"no ID", live, provider.LinkPayment, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.p.DashboardURL(tt.kind, tt.id); got != tt.want {
				t.Fatalf("DashboardURL = %q, want %q", got, tt.want)
			}
		})
	}
}

// What Stripe answers is put into the sentinels BillCycle acts on, and nothing
// it quotes of a key, a client secret or an address reaches the error.
func TestErrorsMeanWhatBillCycleActsOn(t *testing.T) {
	const quoted = "Something about sk_live_abc123, pi_123_secret_456 and jo@example.com"
	tests := []struct {
		name    string
		status  int
		typ     string
		code    string
		want    error
		notWant []error
	}{
		{"missing", http.StatusNotFound, "invalid_request_error", "resource_missing", provider.ErrNotFound, nil},
		{"rate limited", http.StatusTooManyRequests, "invalid_request_error", "rate_limit", provider.ErrUnavailable, nil},
		{"Stripe failing", http.StatusInternalServerError, "api_error", "", provider.ErrUnavailable, nil},
		{"the same write in flight", http.StatusConflict, "idempotency_error", "", provider.ErrUnavailable, nil},
		{"a bad request", http.StatusBadRequest, "invalid_request_error", "parameter_invalid_empty", nil,
			[]error{provider.ErrNotFound, provider.ErrUnavailable, provider.ErrCardDetails, provider.ErrNothingToRefund}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, f := newProvider(t, "")
			f.on(http.MethodGet, "/v1/payment_intents/pi_1", stripeError(tt.status, tt.typ, tt.code, quoted, nil))
			_, err := p.Payment(context.Background(), "pi_1")
			if err == nil {
				t.Fatal("no error")
			}
			if tt.want != nil {
				wantErr(t, err, tt.want)
			}
			for _, not := range tt.notWant {
				if errors.Is(err, not) {
					t.Fatalf("error = %v, which is %v", err, not)
				}
			}
			for _, secret := range []string{"sk_live_abc123", "pi_123_secret_456", "jo@example.com"} {
				if strings.Contains(err.Error(), secret) {
					t.Fatalf("the error repeats %q: %s", secret, err)
				}
			}
		})
	}

	t.Run("no answer", func(t *testing.T) {
		p, err := stripe.New(stripe.Options{
			SecretKey: "sk_test_x", WebhookSecret: "whsec_x",
			URL: "http://127.0.0.1:1", HTTPClient: &http.Client{Timeout: time.Second},
		}, logger())
		if err != nil {
			t.Fatal(err)
		}
		_, err = p.Payment(context.Background(), "pi_1")
		wantErr(t, err, provider.ErrUnavailable)
	})

	t.Run("not an ID", func(t *testing.T) {
		p, f := newProvider(t, "")
		_, err := p.Payment(context.Background(), "pi_1?expand[]=customer")
		wantErr(t, err, provider.ErrNotFound)
		if f.requests() != 0 {
			t.Fatalf("%d requests for an ID that is not one", f.requests())
		}
	})
}

// With no answer from Stripe at all, every call says the provider is
// unavailable, which is what makes BillCycle try it again later.
func TestStripeUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	p, err := stripe.New(stripe.Options{
		SecretKey: "sk_test_example", WebhookSecret: webhookSecret, PublishableKey: publishableKey, URL: srv.URL,
	}, logger())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	calls := map[string]func() error{
		"paying": func() error {
			_, err := p.Pay(ctx, provider.Request{Reference: "pay_1", Amount: 1499, Currency: "usd", ConfirmationToken: "ctoken_1"})
			return err
		},
		"saving a card": func() error {
			_, err := p.SaveMethod(ctx, provider.SetupRequest{Reference: "set_1", Customer: "cus_1", ConfirmationToken: "ctoken_1"})
			return err
		},
		"removing a card": func() error { return p.RemoveMethod(ctx, "pm_1") },
		"refunding": func() error {
			_, err := p.Refund(ctx, provider.RefundRequest{Reference: "ref_1", PaymentID: "pi_1"})
			return err
		},
		"cancelling": func() error { return p.CancelPayment(ctx, "pi_1") },
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) { wantErr(t, call(), provider.ErrUnavailable) })
	}
}
