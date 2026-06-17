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

package connect_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/payments/connect"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/services/payments/stripe"
	"github.com/billcycle/billcycle/services/settings"
)

const publicURL = "https://billing.example.com"

// keys are a test account's, which the fake below knows.
var keys = settings.Stripe{
	PublishableKey: "pk_test_51Example", SecretKey: "sk_test_51Example", WebhookSecret: "whsec_Example",
}

// fakeStripe answers the two reads a try makes, as Stripe would for keys:
// the account, and its webhook endpoints, which send everything to this
// server. A path in fail is answered with its status instead.
func fakeStripe(t *testing.T, fail map[string]int) connect.Options {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if status, ok := fail[r.URL.Path]; ok {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"error":{"type":"invalid_request_error","message":"no"}}`)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+keys.SecretKey {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":{"type":"invalid_request_error","message":"Invalid API Key"}}`)
			return
		}
		switch r.URL.Path {
		case "/v1/account":
			_, _ = io.WriteString(w, `{"id":"acct_1P7Qx2","object":"account","business_profile":{"name":"Fjord Works LLC"}}`)
		case "/v1/webhook_endpoints":
			_, _ = io.WriteString(w, `{"object":"list","has_more":false,"data":[{"id":"we_1","object":"webhook_endpoint",`+
				`"url":"`+publicURL+`/api/v1/webhooks/stripe","status":"enabled","enabled_events":["*"]}]}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return connect.Options{Stripe: stripe.Options{URL: srv.URL, HTTPClient: srv.Client()}}
}

func logger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// Stripe's payment events are sent to the server's public address, and
// they are the events the adapter goes by.
func TestWhereStripeSendsEvents(t *testing.T) {
	s := connect.New(provider.NewSwitch(connect.Stripe, nil), nil, publicURL, connect.Options{}, logger())
	if got := s.WebhookURL(); got != publicURL+"/api/v1/webhooks/stripe" {
		t.Fatalf("WebhookURL = %q", got)
	}
	if got := s.Events(); len(got) == 0 || strings.Join(got, ",") != strings.Join(stripe.EventTypes(), ",") {
		t.Fatalf("Events = %q", got)
	}
}

// Keys are tried with Stripe, which says whose they are; what is wrong is
// said as the client's to put right, against the secret key, and Stripe out
// of reach as a moment's trouble.
func TestTryingKeys(t *testing.T) {
	t.Run("keys that work", func(t *testing.T) {
		s := connect.New(provider.NewSwitch(connect.Stripe, nil), nil, publicURL, fakeStripe(t, nil), logger())
		got, err := s.Try(t.Context(), keys)
		if err != nil {
			t.Fatal(err)
		}
		if got.Account != (stripe.Account{ID: "acct_1P7Qx2", Name: "Fjord Works LLC"}) || len(got.Problems) != 0 {
			t.Fatalf("Try = %+v", got)
		}
	})
	tests := []struct {
		name   string
		keys   settings.Stripe
		fail   map[string]int
		status int
	}{
		{"a secret key Stripe refuses", settings.Stripe{PublishableKey: keys.PublishableKey, SecretKey: "sk_test_51Other"},
			nil, http.StatusUnprocessableEntity},
		{"a key restricted too far", keys, map[string]int{"/v1/webhook_endpoints": http.StatusBadRequest},
			http.StatusUnprocessableEntity},
		{"Stripe down", keys, map[string]int{"/v1/account": http.StatusServiceUnavailable}, http.StatusServiceUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := connect.New(provider.NewSwitch(connect.Stripe, nil), nil, publicURL, fakeStripe(t, tt.fail), logger())
			_, err := s.Try(t.Context(), tt.keys)
			ae, ok := apierr.As(err)
			if !ok || ae.Status != tt.status {
				t.Fatalf("Try = %v, want a %d", err, tt.status)
			}
			if tt.status == http.StatusUnprocessableEntity && ae.Details["setting"] != "stripe_secret_key" {
				t.Fatalf("details = %v", ae.Details)
			}
		})
	}
	t.Run("Stripe out of reach", func(t *testing.T) {
		opts := fakeStripe(t, nil)
		opts.Stripe.URL = "http://127.0.0.1:1"
		s := connect.New(provider.NewSwitch(connect.Stripe, nil), nil, publicURL, opts, logger())
		if _, err := s.Try(t.Context(), keys); !isStatus(err, http.StatusServiceUnavailable) {
			t.Fatalf("Try = %v", err)
		}
	})
}

func isStatus(err error, status int) bool {
	ae, ok := apierr.As(err)
	return ok && ae.Status == status
}

// The keys saved put Stripe in force, and removing any of them takes it
// away; a server that takes payments some other way is left as it is.
func TestApplyingKeys(t *testing.T) {
	t.Run("on a Stripe server", func(t *testing.T) {
		online := provider.NewSwitch(connect.Stripe, nil)
		s := connect.New(online, nil, publicURL, connect.Options{}, logger())
		steps := []struct {
			name  string
			keys  settings.Stripe
			ready bool
		}{
			{"keys saved", keys, true},
			{"the signing secret removed", settings.Stripe{PublishableKey: keys.PublishableKey, SecretKey: keys.SecretKey}, false},
			{"keys saved again", keys, true},
			{"keys that cannot be used", settings.Stripe{SecretKey: "sk_live_51Example", PublishableKey: "pk_test_51Example",
				WebhookSecret: keys.WebhookSecret}, false},
			{"none", settings.Stripe{}, false},
		}
		for _, st := range steps {
			s.Apply(settings.Values{Stripe: st.keys})
			if online.Ready() != st.ready {
				t.Fatalf("%s: ready = %v", st.name, online.Ready())
			}
		}
		s.Apply(settings.Values{Stripe: keys})
		if got := online.PublishableKey(); got != keys.PublishableKey {
			t.Fatalf("PublishableKey = %q", got)
		}
	})
	t.Run("on a server with the stand-in", func(t *testing.T) {
		online := provider.NewSwitch("dev", nil)
		online.Set(devpay.New(devpay.Options{}, logger()))
		s := connect.New(online, nil, publicURL, connect.Options{}, logger())
		s.Apply(settings.Values{})
		if !online.Ready() {
			t.Fatal("the stand-in was taken away")
		}
		if _, err := online.Pay(context.Background(), provider.Request{}); errors.Is(err, provider.ErrUnavailable) {
			t.Fatalf("Pay = %v", err)
		}
	})
}
