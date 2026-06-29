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
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/payments/connect"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/payments/paypal"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/services/settings"
)

// The keys of an app's live and sandbox modes, which the fake below knows,
// each in its own.
var (
	liveApp    = settings.PayPal{ClientID: "AXq7ExampleLiveClient", Secret: "EKm4ExampleLiveSecret"}
	sandboxApp = settings.PayPal{ClientID: "ASb1ExampleSandboxClient", Secret: "EKs2ExampleSandboxSecret"}
)

// fakePayPal answers what a try asks, as PayPal would for an app whose live
// keys are liveApp's and sandbox keys sandboxApp's, under /live and
// /sandbox: a token, which lets the business save accounts; the account,
// named; and the app's webhooks, one of which sends every event to this
// server. A path in fail is answered with its status instead.
func fakePayPal(t *testing.T, fail map[string]int) connect.Options {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mode, path, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if status, ok := fail["/"+path]; ok {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"name":"NOT_AUTHORIZED","message":"no","debug_id":"f00d"}`)
			return
		}
		app := map[string]settings.PayPal{"live": liveApp, "sandbox": sandboxApp}[mode]
		if path == "v1/oauth2/token" {
			if id, secret, ok := r.BasicAuth(); !ok || id != app.ClientID || secret != app.Secret {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = io.WriteString(w, `{"error":"invalid_client","error_description":"Client Authentication failed"}`)
				return
			}
			_, _ = io.WriteString(w, `{"scope":"https://uri.paypal.com/services/payments/payment `+
				`https://uri.paypal.com/services/vault/payment-tokens/readwrite","access_token":"A21AAExampleToken`+
				mode+`","token_type":"Bearer","expires_in":32400}`)
			return
		}
		if r.Header.Get("Authorization") != "Bearer A21AAExampleToken"+mode {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch path {
		case "v1/identity/oauth2/userinfo":
			_, _ = io.WriteString(w, `{"name":"Fjord Works LLC","emails":[{"value":"billing@fjordworks.example","primary":true}]}`)
		case "v1/notifications/webhooks":
			_, _ = io.WriteString(w, `{"webhooks":[{"id":"WH-6RJ12345AB678901C-0K3","url":"`+publicURL+
				`/api/v1/webhooks/paypal","event_types":[{"name":"*"}]}]}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return connect.Options{PayPal: paypal.Options{
		URL: srv.URL + "/live", SandboxURL: srv.URL + "/sandbox", HTTPClient: srv.Client(),
	}}
}

// PayPal's payment events are sent to the server's public address, and they
// are the events the adapter goes by.
func TestWherePayPalSendsEvents(t *testing.T) {
	s := connect.New(provider.NewSwitch(connect.Stripe, nil), nil, publicURL, connect.Options{}, logger())
	if got := s.PayPalWebhookURL(); got != publicURL+"/api/v1/webhooks/paypal" {
		t.Fatalf("PayPalWebhookURL = %q", got)
	}
	if got := s.PayPalEvents(); len(got) != 6 || strings.Join(got, ",") != strings.Join(paypal.EventTypes(), ",") {
		t.Fatalf("PayPalEvents = %q", got)
	}
}

// An app's keys are tried with PayPal, which says which mode they are for
// and whose they are; what is wrong is said as the client's to put right,
// against the secret, and PayPal out of reach as a moment's trouble.
func TestTryingPayPalsKeys(t *testing.T) {
	works := []struct {
		name string
		keys settings.PayPal
		live bool
	}{
		{"live keys", liveApp, true},
		{"sandbox keys", sandboxApp, false},
	}
	for _, tt := range works {
		t.Run(tt.name, func(t *testing.T) {
			s := connect.New(provider.NewSwitch(connect.Stripe, nil), nil, publicURL, fakePayPal(t, nil), logger())
			got, err := s.TryPayPal(t.Context(), tt.keys)
			if err != nil {
				t.Fatal(err)
			}
			want := paypal.Account{Name: "Fjord Works LLC", Email: "billing@fjordworks.example", Live: tt.live, Vault: true}
			if got.Account != want || got.WebhookID != "WH-6RJ12345AB678901C-0K3" || len(got.Problems) != 0 {
				t.Fatalf("TryPayPal = %+v", got)
			}
		})
	}
	tests := []struct {
		name   string
		keys   settings.PayPal
		fail   map[string]int
		status int
		says   string
	}{
		{"keys from two apps", settings.PayPal{ClientID: liveApp.ClientID, Secret: sandboxApp.Secret}, nil,
			http.StatusUnprocessableEntity, "PayPal refused the keys"},
		{"an app that may not list its webhooks", liveApp, map[string]int{"/v1/notifications/webhooks": http.StatusForbidden},
			http.StatusUnprocessableEntity, "PayPal would not let the app do what BillCycle needs"},
		{"PayPal down", liveApp, map[string]int{"/v1/oauth2/token": http.StatusServiceUnavailable},
			http.StatusServiceUnavailable, "PayPal could not be reached"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := connect.New(provider.NewSwitch(connect.Stripe, nil), nil, publicURL, fakePayPal(t, tt.fail), logger())
			_, err := s.TryPayPal(t.Context(), tt.keys)
			if !isStatus(err, tt.status) || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("TryPayPal = %v, want a %d saying %q", err, tt.status, tt.says)
			}
			if ae, _ := apierr.As(err); tt.status == http.StatusUnprocessableEntity && ae.Details["setting"] != "paypal_secret" {
				t.Fatalf("details = %v", ae.Details)
			}
		})
	}
	t.Run("PayPal out of reach", func(t *testing.T) {
		opts := fakePayPal(t, nil)
		opts.PayPal.URL = "http://127.0.0.1:1"
		s := connect.New(provider.NewSwitch(connect.Stripe, nil), nil, publicURL, opts, logger())
		if _, err := s.TryPayPal(t.Context(), liveApp); !isStatus(err, http.StatusServiceUnavailable) {
			t.Fatalf("TryPayPal = %v", err)
		}
	})
}

// PayPal's keys saved put PayPal in force beside Stripe, and removing any of
// them takes it away; a server whose PayPal is the stand-in keeps it, and one
// without PayPal has nothing to put in force. Its events come to an address
// of its own.
func TestApplyingPayPalKeys(t *testing.T) {
	saved := liveApp
	saved.WebhookID = "6RJ48233NP3374032"
	t.Run("on a server with PayPal", func(t *testing.T) {
		cards, pal := provider.NewSwitch(connect.Stripe, nil), provider.NewSwitch(paypal.Name, nil)
		s := connect.New(cards, pal, publicURL, connect.Options{}, logger())
		for _, st := range []struct {
			name  string
			keys  settings.PayPal
			ready bool
		}{
			{"keys saved", saved, true},
			{"the webhook removed", liveApp, false},
			{"keys saved again", saved, true},
			{"none", settings.PayPal{}, false},
		} {
			s.ApplyPayPal(settings.Values{PayPal: st.keys})
			if pal.Ready() != st.ready || s.PayPalReady() != st.ready || cards.Ready() || s.Ready() {
				t.Fatalf("%s: ready = %v, the cards' %v", st.name, pal.Ready(), cards.Ready())
			}
		}
		if got := s.PayPalHook().WebhookURL(); got != publicURL+"/api/v1/webhooks/paypal" {
			t.Errorf("PayPal's hook is at %q", got)
		}
	})
	t.Run("on a server with the stand-in", func(t *testing.T) {
		pal := provider.NewSwitch(devpaypal.Name, devpaypal.New(devpaypal.Options{}, logger()))
		connect.New(provider.NewSwitch("dev", nil), pal, publicURL, connect.Options{}, logger()).
			ApplyPayPal(settings.Values{})
		if !pal.Ready() {
			t.Fatal("the stand-in was taken away")
		}
	})
	t.Run("on a server without PayPal", func(t *testing.T) {
		s := connect.New(provider.NewSwitch(connect.Stripe, nil), nil, publicURL, connect.Options{}, logger())
		s.ApplyPayPal(settings.Values{PayPal: saved})
		if s.PayPalReady() {
			t.Fatal("a server without PayPal takes payments through it")
		}
	})
}
