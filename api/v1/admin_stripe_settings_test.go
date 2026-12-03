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

package v1_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments/connect"
	"github.com/billcycle/billcycle/services/payments/stripe"
)

const stripeURL = "https://billing.example.com"

// fakeStripe is Stripe for the keys below: it says whose account they are,
// that its webhook endpoint sends everything to this server, and that Apple
// Pay and Google Pay are on at its address. Any other secret key is refused.
// It counts what it is asked, and runs the hook, once one is stored, as it is
// asked. The address itself answers nothing.
func fakeStripe(t *testing.T) (connect.Options, *atomic.Int32, *atomic.Pointer[func()]) {
	t.Helper()
	var asked atomic.Int32
	var hook atomic.Pointer[func()]
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if fn := hook.Load(); fn != nil {
			(*fn)()
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer sk_test_51Example" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":{"type":"invalid_request_error","message":"Invalid API Key"}}`)
			return
		}
		switch r.URL.Path {
		case "/v1/account":
			_, _ = io.WriteString(w, `{"id":"acct_1P7Qx2","object":"account","business_profile":{"name":"Fjord Works LLC"}}`)
		case "/v1/webhook_endpoints":
			_, _ = io.WriteString(w, `{"object":"list","has_more":false,"data":[{"id":"we_1","object":"webhook_endpoint",`+
				`"url":"`+stripeURL+`/api/v1/webhooks/stripe","status":"enabled","enabled_events":["*"]}]}`)
		case "/v1/payment_method_domains":
			_, _ = io.WriteString(w, `{"object":"list","has_more":false,"data":[{"id":"pmd_1","object":"payment_method_domain",`+
				`"domain_name":"billing.example.com","enabled":true,"apple_pay":{"status":"active"},"google_pay":{"status":"active"}}]}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	t.Cleanup(srv.Close)
	return connect.Options{
		Stripe: stripe.Options{URL: srv.URL, HTTPClient: srv.Client()}, Site: &http.Client{Transport: unreachable{}},
	}, &asked, &hook
}

// unreachable is a network with nothing on it.
type unreachable struct{}

func (unreachable) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("no route to host")
}

type walletsBody struct {
	Domain  string `json:"domain"`
	Problem string `json:"problem"`
}

type stripeCheckBody struct {
	Account struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Live bool   `json:"live"`
	} `json:"account"`
	Problems []string     `json:"problems"`
	Wallets  *walletsBody `json:"wallets"`
}

// An Admin connects Stripe: the keys are checked with Stripe, then saved with
// the account Stripe says they belong to, which is never typed. Changing them
// asks for the password typed lately, before Stripe is asked anything; keys
// Stripe refuses are not saved. Billing may not see to the keys.
func TestConnectingStripe(t *testing.T) {
	opts, asked, hook := fakeStripe(t)
	a := newAPIWith(t, config.Config{App: config.AppConfig{PublicURL: stripeURL, MailSender: config.MailSMTP}}, opts)
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("pnguyen", "Pat Nguyen", models.RoleBilling, patPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	pat := a.signIn("pnguyen", patPassword, computerUA)
	path, checks := "/api/v1/admin/settings/stripe", "/api/v1/admin/settings/stripe/checks"
	keys := map[string]any{"stripe_publishable_key": "pk_test_51Example", "stripe_secret_key": "sk_test_51Example"}

	// The page shows where Stripe sends its events, and which, and that
	// none has come yet.
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings", cookie: pat})
	expect(t, rec, http.StatusOK, "")
	view := decode[struct {
		settingsBody
		Stripe struct {
			WebhookURL  string     `json:"webhook_url"`
			Events      []string   `json:"events"`
			LastEventAt *time.Time `json:"last_event_at"`
		} `json:"stripe"`
	}](t, rec)
	if view.Stripe.WebhookURL != stripeURL+"/api/v1/webhooks/stripe" || len(view.Stripe.Events) != len(stripe.EventTypes()) ||
		view.Stripe.LastEventAt != nil {
		t.Fatalf("stripe: %+v", view.Stripe)
	}
	if key := view.setting(t, "stripe", "stripe_secret_key"); !key.Secret || key.Set || !key.Recent {
		t.Fatalf("stripe_secret_key: %+v", key)
	}

	// Check with Stripe, before anything is saved.
	rec = a.do(request{method: http.MethodPost, path: checks, cookie: sam, body: keys})
	expect(t, rec, http.StatusOK, "")
	if got := decode[stripeCheckBody](t, rec); got.Account.ID != "acct_1P7Qx2" || got.Account.Name != "Fjord Works LLC" ||
		got.Account.Live || got.Problems == nil || len(got.Problems) != 0 || got.Wallets != nil {
		t.Fatalf("checked: %s", rec.Body)
	}
	refusals := []struct {
		name string
		body map[string]any
	}{
		{"nothing typed, and nothing saved", map[string]any{}},
		{"no secret key", map[string]any{"stripe_publishable_key": "pk_test_51Example"}},
		{"a key Stripe refuses", map[string]any{"stripe_publishable_key": "pk_test_51Example", "stripe_secret_key": "sk_test_51Other"}},
		{"a key that is no key", map[string]any{"stripe_publishable_key": "pk_test_51Example", "stripe_secret_key": "pk_test_51Example"}},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			rec := a.do(request{method: http.MethodPost, path: checks, cookie: sam, body: tt.body})
			expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
			if decode[errorBody](t, rec).Details["setting"] != "stripe_secret_key" {
				t.Fatalf("refused %s", rec.Body)
			}
		})
	}
	expect(t, a.do(request{method: http.MethodPost, path: checks, cookie: pat, body: keys}), http.StatusForbidden, "forbidden")
	expect(t, a.do(request{method: http.MethodPost, path: checks, cookie: sam, body: []string{}}),
		http.StatusUnprocessableEntity, "validation_failed")

	// An event from Stripe, then one from the development stand-in, which
	// is not Stripe's: the save answers when Stripe's came.
	came := time.Date(2026, 12, 7, 14, 2, 0, 0, time.UTC)
	for i, name := range []string{"stripe", "dev"} {
		at := came.Add(time.Duration(i) * time.Hour)
		if err := a.db.Create(&models.PaymentEvent{
			Provider: name, EventID: "evt_" + name, EventType: "payment_intent.succeeded", Kind: "payment",
			OccurredAt: at, ReceivedAt: at, Payload: "{}", Status: models.EventProcessed, CreatedAt: at, UpdatedAt: at,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}

	// Saved with all three, and the account Stripe named, which a typed
	// account does not change.
	keys["stripe_webhook_secret"] = "whsec_Example"
	keys["stripe_account"] = "acct_Typed"
	rec = a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: keys})
	expect(t, rec, http.StatusOK, "")
	saved := decode[struct {
		Changed  []string `json:"changed"`
		Settings struct {
			settingsBody
			Stripe struct {
				LastEventAt *time.Time `json:"last_event_at"`
			} `json:"stripe"`
		} `json:"settings"`
	}](t, rec)
	if last := saved.Settings.Stripe.LastEventAt; last == nil || !last.Equal(came) {
		t.Fatalf("the last event came at %v", last)
	}
	if got := strings.Join(saved.Changed, ","); got !=
		"stripe_publishable_key,stripe_secret_key,stripe_webhook_secret,stripe_account,stripe_account_name" {
		t.Fatalf("changed %s", got)
	}
	if account := saved.Settings.setting(t, "stripe", "stripe_account"); account.Value != "acct_1P7Qx2" ||
		account.Changed == nil || account.Changed.By != "Sam Ortiz" {
		t.Fatalf("stripe_account: %+v", account)
	}
	if strings.Contains(rec.Body.String(), "sk_test_51Example") || strings.Contains(rec.Body.String(), "whsec_Example") {
		t.Fatal("a secret was sent back")
	}
	if v := a.settings.Current().Stripe; !v.Connected() || v.AccountName != "Fjord Works LLC" {
		t.Fatalf("the server goes by %+v", v)
	}

	// The same keys again change nothing, and ask Stripe nothing; Check
	// connection tries those saved.
	before := asked.Load()
	rec = a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: keys})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Changed []string `json:"changed"`
	}](t, rec); got.Changed == nil || len(got.Changed) != 0 || asked.Load() != before {
		t.Fatalf("saved again: %s, after %d more requests", rec.Body, asked.Load()-before)
	}
	wallets := func(want *walletsBody) {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings", cookie: pat})
		expect(t, rec, http.StatusOK, "")
		if got := decode[struct {
			Stripe struct {
				Wallets *walletsBody `json:"wallets"`
			} `json:"stripe"`
		}](t, rec).Stripe.Wallets; !reflect.DeepEqual(got, want) {
			t.Fatalf("the page says %+v of Apple Pay and Google Pay, want %+v", got, want)
		}
	}
	wallets(nil)
	rec = a.do(request{method: http.MethodPost, path: checks, cookie: sam, body: map[string]any{}})
	expect(t, rec, http.StatusOK, "")
	on := &walletsBody{Domain: "billing.example.com"}
	if got := decode[stripeCheckBody](t, rec).Wallets; !reflect.DeepEqual(got, on) {
		t.Fatalf("Check connection says %+v of Apple Pay and Google Pay", got)
	}
	wallets(on)

	// What cannot be right is refused before Stripe is asked.
	formats := []struct {
		name    string
		body    map[string]any
		setting string
	}{
		{"a publishable key that is not one", map[string]any{"stripe_publishable_key": "sk_test_51Example"}, "stripe_publishable_key"},
		{"keys for two modes", map[string]any{"stripe_publishable_key": "pk_live_51Example"}, "stripe_secret_key"},
		{"a signing secret that is not one", map[string]any{"stripe_webhook_secret": "secret"}, "stripe_webhook_secret"},
		{"the secret without the keys", map[string]any{"stripe_secret_key": "", "stripe_publishable_key": ""},
			"stripe_secret_key"},
	}
	for _, tt := range formats {
		t.Run(tt.name, func(t *testing.T) {
			before := asked.Load()
			rec := a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: tt.body})
			expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
			if decode[errorBody](t, rec).Details["setting"] != tt.setting || asked.Load() != before {
				t.Fatalf("refused %s, after %d requests", rec.Body, asked.Load()-before)
			}
		})
	}

	// Fifteen minutes on, a new key waits for the password, and Stripe is not
	// asked until it is typed; one Stripe refuses is not saved.
	if err := a.db.Model(&models.StaffSession{}).Where("1 = 1").
		Update("recent_auth_at", time.Now().Add(-16*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	before = asked.Load()
	refused := request{method: http.MethodPatch, path: path, cookie: sam, body: map[string]any{"stripe_secret_key": "sk_test_51Other"}}
	expect(t, a.do(refused), http.StatusForbidden, "recent_sign_in_required")
	if asked.Load() != before {
		t.Fatal("Stripe was asked before the password was")
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/sessions/current/confirmations", cookie: sam,
		body: map[string]string{"password": samPassword}}), http.StatusCreated, "")
	expect(t, a.do(refused), http.StatusUnprocessableEntity, "validation_failed")
	if a.settings.Current().Stripe.SecretKey != "sk_test_51Example" {
		t.Fatal("a key Stripe refused was saved")
	}

	// Without the signing secret the keys stay, and Stripe is not in force
	// until one is saved again.
	expect(t, a.do(request{method: http.MethodPatch, path: path, cookie: sam,
		body: map[string]any{"stripe_webhook_secret": ""}}), http.StatusOK, "")
	if v := a.settings.Current().Stripe; v.Connected() || v.SecretKey == "" || v.Account != "acct_1P7Qx2" {
		t.Fatalf("the server goes by %+v", v)
	}

	// Disconnected: the keys and the account go.
	rec = a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: map[string]any{
		"stripe_publishable_key": "", "stripe_secret_key": "",
	}})
	expect(t, rec, http.StatusOK, "")
	if v := a.settings.Current().Stripe; v.Connected() || v.Account != "" || v.AccountName != "" || v.PublishableKey != "" {
		t.Fatalf("the server goes by %+v", v)
	}
	expect(t, a.do(request{method: http.MethodPatch, path: path, cookie: pat, body: keys}), http.StatusForbidden, "forbidden")
	expect(t, a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: []string{}}),
		http.StatusUnprocessableEntity, "validation_failed")

	// Keys Stripe took and the database then lost are not saved, and the
	// answer says nothing of why.
	sqlDB, err := a.db.DB()
	if err != nil {
		t.Fatal(err)
	}
	lose := func() { _ = sqlDB.Close() }
	hook.Store(&lose)
	expect(t, a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: keys}),
		http.StatusInternalServerError, "internal_error")
}
