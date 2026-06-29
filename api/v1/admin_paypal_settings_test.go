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
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments/connect"
	"github.com/billcycle/billcycle/services/payments/paypal"
)

// The address the server is reached at, and the live keys of the app the fake
// PayPal below knows.
const (
	paypalSite     = "https://billing.example.com"
	paypalClientID = "AXq7ExampleClientIDOfTheFjordWorksApp0Vd3P"
	paypalSecret   = "EKm4ExampleSecretOfTheFjordWorksApp0m4Tz"
)

// paypalFake is PayPal for the app above, as fakePayPal serves it. It counts
// what it is asked, and runs the hook, once one is stored, as it is asked;
// the app has its webhook at this server while hooked holds.
type paypalFake struct {
	asked  atomic.Int32
	hooked atomic.Bool
	hook   atomic.Pointer[func()]
}

// fakePayPal is PayPal for the app's live keys: a token that lets the
// business save accounts, the account, named, and the app's webhook, which
// sends every event to this server. Any other keys are refused, live and
// sandbox.
func fakePayPal(t *testing.T) (connect.Options, *paypalFake) {
	t.Helper()
	f := &paypalFake{}
	f.hooked.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.asked.Add(1)
		if fn := f.hook.Load(); fn != nil {
			(*fn)()
		}
		w.Header().Set("Content-Type", "application/json")
		mode, path, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if path == "v1/oauth2/token" {
			if id, secret, _ := r.BasicAuth(); mode != "live" || id != paypalClientID || secret != paypalSecret {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = io.WriteString(w, `{"error":"invalid_client","error_description":"Client Authentication failed"}`)
				return
			}
			_, _ = io.WriteString(w, `{"scope":"https://uri.paypal.com/services/vault/payment-tokens/readwrite",`+
				`"access_token":"A21AAExampleAccessTokenForTheFjordWorksRESTApp0001","token_type":"Bearer","expires_in":32400}`)
			return
		}
		switch path {
		case "v1/identity/oauth2/userinfo":
			_, _ = io.WriteString(w, `{"name":"Fjord Works LLC","emails":[{"value":"billing@fjordworks.example","primary":true}]}`)
		case "v1/notifications/webhooks":
			hooks := `[]`
			if f.hooked.Load() {
				hooks = `[{"id":"WH-6RJ12345AB678901C-0K3","url":"` + paypalSite + `/api/v1/webhooks/paypal",` +
					`"event_types":[{"name":"*"}]}]`
			}
			_, _ = io.WriteString(w, `{"webhooks":`+hooks+`}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	t.Cleanup(srv.Close)
	return connect.Options{PayPal: paypal.Options{
		URL: srv.URL + "/live", SandboxURL: srv.URL + "/sandbox", HTTPClient: srv.Client(),
	}}, f
}

type paypalCheckBody struct {
	Account struct {
		Name  string `json:"name"`
		Email string `json:"email"`
		Live  bool   `json:"live"`
		Vault bool   `json:"vault"`
	} `json:"account"`
	WebhookID string   `json:"webhook_id"`
	Problems  []string `json:"problems"`
}

type paypalInfo struct {
	WebhookURL  string     `json:"webhook_url"`
	Events      []string   `json:"events"`
	LastEventAt *time.Time `json:"last_event_at"`
	Payments    *int64     `json:"payments"`
	Ready       bool       `json:"ready"`
	Saving      bool       `json:"saving"`
	Autopay     *int64     `json:"autopay"`
}

// An Admin connects PayPal: the app's keys are checked with PayPal, then
// saved with what PayPal says of them, which is never typed: the mode, the
// webhook at this server, the account and whether it may save accounts.
// Saving again asks PayPal again, and takes in what changed there. Changing a
// key asks for the password typed lately, before PayPal is asked anything;
// keys PayPal refuses are not saved. Billing may not see to the keys.
func TestConnectingPayPal(t *testing.T) {
	opts, fake := fakePayPal(t)
	a := newAPIWith(t, config.Config{App: config.AppConfig{PublicURL: paypalSite, MailSender: config.MailSMTP}}, opts)
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("pnguyen", "Pat Nguyen", models.RoleBilling, patPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	pat := a.signIn("pnguyen", patPassword, computerUA)
	path, checks := "/api/v1/admin/settings/paypal", "/api/v1/admin/settings/paypal/checks"
	keys := map[string]any{"paypal_client_id": paypalClientID, "paypal_secret": paypalSecret}

	// The page shows where PayPal sends its events, and which, that none
	// has come yet, and that no payment came through PayPal this year; and
	// that, unconnected, PayPal takes no payments, no customer can save a
	// PayPal account, and autopay charges none.
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings", cookie: pat})
	expect(t, rec, http.StatusOK, "")
	view := decode[struct {
		settingsBody
		PayPal paypalInfo `json:"paypal"`
	}](t, rec)
	if p := view.PayPal; p.WebhookURL != paypalSite+"/api/v1/webhooks/paypal" || len(p.Events) != 6 ||
		p.LastEventAt != nil || p.Payments == nil || *p.Payments != 0 || p.Ready || p.Saving ||
		p.Autopay == nil || *p.Autopay != 0 || view.Online {
		t.Fatalf("paypal: %+v, online %v", p, view.Online)
	}
	if secret := view.setting(t, "paypal", "paypal_secret"); !secret.Secret || secret.Set || !secret.Recent {
		t.Fatalf("paypal_secret: %+v", secret)
	}
	if id := view.setting(t, "paypal", "paypal_client_id"); id.Secret || !id.Recent || id.Value != "" {
		t.Fatalf("paypal_client_id: %+v", id)
	}

	// Check with PayPal, before anything is saved.
	rec = a.do(request{method: http.MethodPost, path: checks, cookie: sam, body: keys})
	expect(t, rec, http.StatusOK, "")
	if got := decode[paypalCheckBody](t, rec); got.Account.Name != "Fjord Works LLC" ||
		got.Account.Email != "billing@fjordworks.example" || !got.Account.Live || !got.Account.Vault ||
		got.WebhookID != "WH-6RJ12345AB678901C-0K3" || got.Problems == nil || len(got.Problems) != 0 {
		t.Fatalf("checked: %s", rec.Body)
	}
	if strings.Contains(rec.Body.String(), paypalSecret) {
		t.Fatal("the secret was sent back")
	}
	refusals := []struct {
		name, setting string
		body          map[string]any
	}{
		{"nothing typed, and nothing saved", "paypal_secret", map[string]any{}},
		{"no secret", "paypal_secret", map[string]any{"paypal_client_id": paypalClientID}},
		{"no client ID", "paypal_client_id", map[string]any{"paypal_secret": paypalSecret}},
		{"keys PayPal refuses", "paypal_secret", map[string]any{"paypal_client_id": paypalClientID, "paypal_secret": "EKm4Other"}},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			rec := a.do(request{method: http.MethodPost, path: checks, cookie: sam, body: tt.body})
			expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
			if decode[errorBody](t, rec).Details["setting"] != tt.setting {
				t.Fatalf("refused %s", rec.Body)
			}
		})
	}
	expect(t, a.do(request{method: http.MethodPost, path: checks, cookie: pat, body: keys}), http.StatusForbidden, "forbidden")
	expect(t, a.do(request{method: http.MethodPost, path: checks, cookie: sam, body: []string{}}),
		http.StatusUnprocessableEntity, "validation_failed")

	// An event from PayPal, then one from Stripe, which is not PayPal's,
	// and a payment that came through PayPal: the save answers when
	// PayPal's event came, and the payment.
	came := time.Date(2026, 12, 7, 14, 2, 0, 0, time.UTC)
	for i, name := range []string{"paypal", "stripe"} {
		at := came.Add(time.Duration(i) * time.Hour)
		if err := a.db.Create(&models.PaymentEvent{
			Provider: name, EventID: "evt_" + name, EventType: "PAYMENT.CAPTURE.COMPLETED", Kind: "payment",
			OccurredAt: at, ReceivedAt: at, Payload: "{}", Status: models.EventProcessed, CreatedAt: at, UpdatedAt: at,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	customer := models.Customer{Name: "Harbor & Pine", Slug: "harbor-pine", Currency: "USD", CreatedAt: came, UpdatedAt: came}
	if err := a.db.Create(&customer).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.db.Create(&models.Payment{
		Number: "PAY-2026-0001", CustomerID: customer.ID, Status: models.PaymentSucceeded, Method: "paypal",
		Amount: 26000, Currency: "USD", ReceivedOn: time.Now().UTC().Format(time.DateOnly), Provider: "paypal",
		CreatedAt: came, UpdatedAt: came,
	}).Error; err != nil {
		t.Fatal(err)
	}

	// Saved, with what PayPal said, which a typed answer does not change.
	keys["paypal_webhook_id"], keys["paypal_live"], keys["paypal_account_name"] = "WH-Typed", false, "Typed"
	rec = a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: keys})
	expect(t, rec, http.StatusOK, "")
	type savedBody struct {
		Changed  []string `json:"changed"`
		Settings struct {
			settingsBody
			PayPal paypalInfo `json:"paypal"`
		} `json:"settings"`
	}
	saved := decode[savedBody](t, rec)
	if p := saved.Settings.PayPal; p.LastEventAt == nil || !p.LastEventAt.Equal(came) || p.Payments == nil ||
		*p.Payments != 1 || p.Autopay == nil || *p.Autopay != 0 {
		t.Fatalf("paypal after the save: %+v", p)
	}
	if got := strings.Join(saved.Changed, ","); got != "paypal_client_id,paypal_secret,paypal_live,paypal_webhook_id,"+
		"paypal_account_name,paypal_account_email,paypal_vault" {
		t.Fatalf("changed %s", got)
	}
	if hook := saved.Settings.setting(t, "paypal", "paypal_webhook_id"); hook.Value != "WH-6RJ12345AB678901C-0K3" ||
		hook.Changed == nil || hook.Changed.By != "Sam Ortiz" {
		t.Fatalf("paypal_webhook_id: %+v", hook)
	}
	if strings.Contains(rec.Body.String(), paypalSecret) {
		t.Fatal("the secret was sent back")
	}
	if v := a.settings.Current().PayPal; !v.Connected() || !v.Live || !v.Vault || v.AccountName != "Fjord Works LLC" ||
		v.AccountEmail != "billing@fjordworks.example" {
		t.Fatalf("the server goes by %+v", v)
	}

	// Saved again as they are, the keys are tried again: nothing changed in
	// PayPal changes nothing here, and a webhook taken off the app since is
	// taken off here, which needs no password, as no key changes.
	before := fake.asked.Load()
	rec = a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: map[string]any{}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[savedBody](t, rec); got.Changed == nil || len(got.Changed) != 0 || fake.asked.Load() == before {
		t.Fatalf("saved again: %s, after %d more requests", rec.Body, fake.asked.Load()-before)
	}
	if err := a.db.Model(&models.StaffSession{}).Where("1 = 1").
		Update("recent_auth_at", time.Now().Add(-16*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	fake.hooked.Store(false)
	rec = a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: map[string]any{"paypal_secret": nil}})
	expect(t, rec, http.StatusOK, "")
	if got := strings.Join(decode[savedBody](t, rec).Changed, ","); got != "paypal_webhook_id" || a.settings.Current().PayPal.Connected() {
		t.Fatalf("changed %s, and the server goes by %+v", got, a.settings.Current().PayPal)
	}
	fake.hooked.Store(true)
	rec = a.do(request{method: http.MethodPost, path: checks, cookie: sam, body: map[string]any{}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[paypalCheckBody](t, rec); got.WebhookID == "" {
		t.Fatalf("Check connection with the keys saved: %s", rec.Body)
	}

	// What cannot be right is refused before PayPal is asked.
	formats := []struct {
		name, setting string
		body          map[string]any
	}{
		{"a client ID that is not one", "paypal_client_id", map[string]any{"paypal_client_id": "AXq7 Example"}},
		{"a secret that is not one", "paypal_secret", map[string]any{"paypal_secret": "EKm4/Example"}},
		{"the secret without the client ID", "paypal_client_id", map[string]any{"paypal_client_id": ""}},
	}
	for _, tt := range formats {
		t.Run(tt.name, func(t *testing.T) {
			before := fake.asked.Load()
			rec := a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: tt.body})
			expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
			if decode[errorBody](t, rec).Details["setting"] != tt.setting || fake.asked.Load() != before {
				t.Fatalf("refused %s, after %d requests", rec.Body, fake.asked.Load()-before)
			}
		})
	}

	// A new secret waits for the password, and PayPal is not asked until it
	// is typed; one PayPal refuses is not saved.
	before = fake.asked.Load()
	refused := request{method: http.MethodPatch, path: path, cookie: sam, body: map[string]any{"paypal_secret": "EKm4Other"}}
	expect(t, a.do(refused), http.StatusForbidden, "recent_sign_in_required")
	if fake.asked.Load() != before {
		t.Fatal("PayPal was asked before the password was")
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/sessions/current/confirmations", cookie: sam,
		body: map[string]string{"password": samPassword}}), http.StatusCreated, "")
	expect(t, a.do(refused), http.StatusUnprocessableEntity, "validation_failed")
	if a.settings.Current().PayPal.Secret != paypalSecret {
		t.Fatal("a secret PayPal refused was saved")
	}

	// Disconnected: the keys go, and what PayPal said of them, without
	// asking PayPal anything.
	before = fake.asked.Load()
	rec = a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: map[string]any{
		"paypal_client_id": "", "paypal_secret": "",
	}})
	expect(t, rec, http.StatusOK, "")
	if v := a.settings.Current().PayPal; v.ClientID != "" || v.Secret != "" || v.WebhookID != "" || v.Live || v.Vault ||
		v.AccountName != "" || v.AccountEmail != "" || fake.asked.Load() != before {
		t.Fatalf("the server goes by %+v", v)
	}
	expect(t, a.do(request{method: http.MethodPatch, path: path, cookie: pat, body: keys}), http.StatusForbidden, "forbidden")
	expect(t, a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: []string{}}),
		http.StatusUnprocessableEntity, "validation_failed")

	// Keys PayPal took and the database then lost are not saved, and the
	// answer says nothing of why.
	sqlDB, err := a.db.DB()
	if err != nil {
		t.Fatal(err)
	}
	lose := func() { _ = sqlDB.Close() }
	fake.hook.Store(&lose)
	expect(t, a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: keys}),
		http.StatusInternalServerError, "internal_error")
}
