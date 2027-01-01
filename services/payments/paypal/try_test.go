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

package paypal

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/payments/provider"
)

// webhook is one of the app's webhooks as PayPal lists it.
func webhook(id, url string, events ...string) string {
	types := make([]string, 0, len(events))
	for _, e := range events {
		types = append(types, fmt.Sprintf(`{"name":%q,"description":"","status":"ENABLED"}`, e))
	}
	return fmt.Sprintf(`{"id":%q,"url":%q,"event_types":[%s],"links":[]}`, id, url, strings.Join(types, ","))
}

// webhooks is the app's webhooks as PayPal lists them.
func webhooks(hooks ...string) route {
	return answer(http.StatusOK, `{"webhooks":[`+strings.Join(hooks, ",")+`]}`)
}

// The business's account, as PayPal names it.
const named = `{"user_id":"https://www.paypal.com/webapps/auth/identity/user/mWq6","name":"Fjord  Works\nLLC",` +
	`"emails":[{"value":"Ops <ops@fjord.example>","primary":false},{"value":"payments@fjord.example","primary":false},` +
	`{"value":"billing@fjord.example","primary":true,"confirmed":true}]}`

// A connection is tried with PayPal's live API, then its sandbox: the keys
// are for whichever sells them a token, and the token says whether PayPal
// lets the business save accounts. The account is named as far as PayPal
// names it, and the app's webhook at this server's address is found, with
// what stands in the way of its events.
func TestTry(t *testing.T) {
	refused := answer(http.StatusUnauthorized, `{"error":"invalid_client","error_description":"Client Authentication failed"}`)
	all := EventTypes()
	tests := []struct {
		name                 string
		live, sandbox, hooks route
		account              route
		want                 Connection
		err                  error // nil when it is tried
	}{
		{
			name: "live keys, with saving", live: tokens("openid " + vaultScope + " https://uri.paypal.com/payments/payouts"),
			account: answer(http.StatusOK, named),
			hooks: webhooks(webhook("1JE4291016473214C", "https://elsewhere.example/hook", "*"),
				webhook("6RJ49157VA7820315", hookURL, all...)),
			want: Connection{
				Account:   Account{Name: "Fjord Works LLC", Email: "billing@fjord.example", Live: true, Vault: true},
				WebhookID: "6RJ49157VA7820315",
			},
		},
		{
			name: "sandbox keys, without saving", live: refused, sandbox: tokens("openid"),
			account: answer(http.StatusUnauthorized, refusal("AUTHENTICATION_FAILURE", "Authentication failed")),
			hooks:   webhooks(webhook("8PT597110X687430LKGECATA", hookURL, "*")),
			want:    Connection{WebhookID: "8PT597110X687430LKGECATA"},
		},
		{
			name: "no webhook here", live: tokens(vaultScope), account: answer(http.StatusOK, `{}`),
			hooks: webhooks(webhook("1JE4291016473214C", "https://elsewhere.example/hook", "*"),
				webhook("not an id", hookURL, "*")),
			want: Connection{Account: Account{Live: true, Vault: true}, Problems: []string{
				"No webhook of the app sends events to " + hookURL + ". Add one in PayPal’s developer dashboard, with these " +
					"events: PAYMENT.CAPTURE.COMPLETED, PAYMENT.CAPTURE.DENIED, PAYMENT.CAPTURE.REFUNDED, " +
					"CUSTOMER.DISPUTE.CREATED, CUSTOMER.DISPUTE.UPDATED, CUSTOMER.DISPUTE.RESOLVED, " +
					"VAULT.PAYMENT-TOKEN.CREATED, VAULT.PAYMENT-TOKEN.DELETED.",
			}},
		},
		{
			name: "a webhook short of events", live: tokens(""), account: answer(http.StatusNotFound, `{}`),
			hooks: webhooks(webhook("6RJ49157VA7820315", hookURL, all[0], all[1], all[2], all[3], "CHECKOUT.ORDER.APPROVED")),
			want: Connection{Account: Account{Live: true}, WebhookID: "6RJ49157VA7820315", Problems: []string{
				"The app’s webhook for this server doesn’t send CUSTOMER.DISPUTE.UPDATED, CUSTOMER.DISPUTE.RESOLVED, " +
					"VAULT.PAYMENT-TOKEN.CREATED, VAULT.PAYMENT-TOKEN.DELETED.",
			}},
		},
		{
			// A webhook added with the events BillCycle asked for before it
			// read how disputes end.
			name: "a webhook without disputes' ends", live: tokens(""), account: answer(http.StatusNotFound, `{}`),
			hooks: webhooks(webhook("6RJ49157VA7820315", hookURL, all[0], all[1], all[2], all[3], all[6], all[7])),
			want: Connection{Account: Account{Live: true}, WebhookID: "6RJ49157VA7820315", Problems: []string{
				"The app’s webhook for this server doesn’t send CUSTOMER.DISPUTE.UPDATED, CUSTOMER.DISPUTE.RESOLVED.",
			}},
		},
		{name: "keys neither takes", live: refused, sandbox: refused, err: ErrKeyRefused},
		{name: "the live API failing", live: answer(http.StatusServiceUnavailable, refusal("SERVICE_UNAVAILABLE", "down")),
			err: provider.ErrUnavailable},
		{name: "the webhooks failing", live: tokens(""), account: answer(http.StatusOK, named),
			hooks: answer(http.StatusInternalServerError, refusal("INTERNAL_SERVICE_ERROR", "down")), err: provider.ErrUnavailable},
		{name: "the webhooks refused", live: tokens(""), account: answer(http.StatusOK, named),
			hooks: answer(http.StatusForbidden, refusal("NOT_AUTHORIZED", "Authorization failed")), err: errRefused},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			opts := f.options()
			opts.URL = f.srv.URL + "/live"
			prefix := "/live"
			f.on(http.MethodPost, prefix+tokenPath, tt.live)
			if tt.sandbox != nil {
				prefix = ""
				f.on(http.MethodPost, tokenPath, tt.sandbox)
			}
			if tt.account != nil {
				f.on(http.MethodGet, prefix+"/v1/identity/oauth2/userinfo", tt.account)
			}
			if tt.hooks != nil {
				f.on(http.MethodGet, prefix+webhooksPath, tt.hooks)
			}
			got, err := Try(t.Context(), opts, hookURL, logger())
			switch {
			case errors.Is(tt.err, errRefused):
				if err == nil || errors.Is(err, provider.ErrUnavailable) || errors.Is(err, ErrKeyRefused) {
					t.Fatalf("error %v", err)
				}
				return
			case tt.err != nil:
				wantErr(t, err, tt.err)
				return
			case err != nil:
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Try = %+v, want %+v", got, tt.want)
			}
			// A refused account is asked once, with the token bought.
			if n := f.count(http.MethodPost, prefix+tokenPath); n != 1 {
				t.Fatalf("bought %d tokens", n)
			}
		})
	}

	t.Run("no keys", func(t *testing.T) {
		f := newFake(t)
		opts := f.options()
		opts.Secret = ""
		if _, err := Try(t.Context(), opts, hookURL, logger()); err == nil || len(f.asked) != 0 {
			t.Fatalf("Try = %v after %d requests", err, len(f.asked))
		}
	})
}

// Keys are taken to PayPal's own addresses unless a test says otherwise.
func TestWherePayPalIs(t *testing.T) {
	if (Options{}).base(true) != LiveURL || (Options{}).base(false) != SandboxURL ||
		(Options{URL: "http://live"}).base(false) != SandboxURL || (Options{SandboxURL: "http://box"}).base(false) != "http://box" {
		t.Fatal("PayPal's addresses")
	}
	if got := missingEvents([]string{EventCaptureCompleted, "*"}); got != nil {
		t.Fatalf("missing %q from all", got)
	}
}
