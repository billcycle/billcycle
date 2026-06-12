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

package settings

import (
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
)

// PayPal's client ID and secret are as its developer dashboard shows them,
// and saved together; what PayPal said of them goes with them. Keys pasted
// with a space around them are trimmed of it, and the account's address is
// kept in lower case. Anything else is refused, naming the setting.
func TestPayPalsKeys(t *testing.T) {
	keys := func(p *PayPal) {
		p.ClientID, p.Secret = "AXq7Example-Client_ID0Vd3P", "EKm4Example-Secret_0m4Tz"
	}
	tests := []struct {
		name    string
		change  func(*PayPal)
		setting string // "" when it passes
		says    string
	}{
		{"none, as first start leaves them", func(*PayPal) {}, "", ""},
		{"the keys alone, before PayPal has answered", keys, "", ""},
		{"the keys and what PayPal said of them", func(p *PayPal) {
			keys(p)
			p.Live, p.Vault, p.WebhookID = true, true, "WH-6RJ12345AB678901C-0K3"
			p.AccountName, p.AccountEmail = "Fjord Works LLC", "Billing@FjordWorks.example"
		}, "", ""},
		{"pasted with spaces", func(p *PayPal) { keys(p); p.Secret = " EKm4Example-Secret_0m4Tz\n" }, "", ""},
		{"a client ID with a space inside", func(p *PayPal) { keys(p); p.ClientID = "AXq7 Example" },
			"paypal_client_id", "PayPal's client ID is letters and digits, as PayPal's developer dashboard shows it for the app."},
		{"a client ID far too long", func(p *PayPal) { keys(p); p.ClientID = strings.Repeat("A", maxLine+1) },
			"paypal_client_id", "PayPal's client ID is letters and digits, as PayPal's developer dashboard shows it for the app."},
		{"a secret with a quote in it", func(p *PayPal) { keys(p); p.Secret = `EKm4"Example` },
			"paypal_secret", "PayPal's secret is letters and digits, as PayPal's developer dashboard shows it for the app."},
		{"a secret far too long", func(p *PayPal) { keys(p); p.Secret = strings.Repeat("E", maxSecret+1) },
			"paypal_secret", "PayPal's secret is letters and digits, as PayPal's developer dashboard shows it for the app."},
		{"a webhook ID that is not one", func(p *PayPal) { keys(p); p.WebhookID = "-WH 6RJ" },
			"paypal_webhook_id", "The ID PayPal gave the webhook is letters and digits, as PayPal names it."},
		{"a webhook ID far too long", func(p *PayPal) { keys(p); p.WebhookID = strings.Repeat("W", maxLine+1) },
			"paypal_webhook_id", "The ID PayPal gave the webhook is letters and digits, as PayPal names it."},
		{"an account name of two lines", func(p *PayPal) { keys(p); p.AccountName = "Fjord\r\nWorks" },
			"paypal_account_name", "The PayPal account's name is one line, of at most 200 characters."},
		{"an account name far too long", func(p *PayPal) { keys(p); p.AccountName = strings.Repeat("R", maxLine+1) },
			"paypal_account_name", "The PayPal account's name is one line, of at most 200 characters."},
		{"an account email that is not one", func(p *PayPal) { keys(p); p.AccountEmail = "Fjord Works" },
			"paypal_account_email", "The PayPal account's email must be an email address."},
		{"an account email with a name", func(p *PayPal) { keys(p); p.AccountEmail = "Fjord <billing@fjordworks.example>" },
			"paypal_account_email", "The PayPal account's email must be an email address."},
		{"the secret alone", func(p *PayPal) { p.Secret = "EKm4Example" },
			"paypal_client_id", "PayPal's client ID goes with the secret."},
		{"the client ID alone", func(p *PayPal) { p.ClientID = "AXq7Example" },
			"paypal_secret", "PayPal's secret goes with the client ID."},
		{"a webhook without keys", func(p *PayPal) { p.WebhookID = "WH-6RJ" },
			"paypal_client_id", "PayPal's client ID goes with what PayPal said of it."},
		{"live without keys", func(p *PayPal) { p.Live = true },
			"paypal_client_id", "PayPal's client ID goes with what PayPal said of it."},
		{"saving accounts without keys", func(p *PayPal) { p.Vault = true },
			"paypal_client_id", "PayPal's client ID goes with what PayPal said of it."},
		{"an account without keys", func(p *PayPal) { p.AccountName = "Fjord Works LLC" },
			"paypal_client_id", "PayPal's client ID goes with what PayPal said of it."},
		{"an account's email without keys", func(p *PayPal) { p.AccountEmail = "billing@fjordworks.example" },
			"paypal_client_id", "PayPal's client ID goes with what PayPal said of it."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := defaults()
			tt.change(&v.PayPal)
			v = tidy(v)
			err := check(SectionPayPal, v)
			if tt.setting == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				p := v.PayPal
				if p.Secret != strings.TrimSpace(p.Secret) || p.AccountEmail != strings.ToLower(p.AccountEmail) {
					t.Fatalf("kept %+v", p)
				}
				return
			}
			e, ok := apierr.As(err)
			if !ok || e.Code != apierr.CodeValidation || e.Details["setting"] != tt.setting || e.Message != tt.says {
				t.Fatalf("check = %v, want %s refused saying %q", err, tt.setting, tt.says)
			}
		})
	}
}

// PayPal is connected once it has its keys and the webhook its events come
// from: without the webhook, a payment taken would never be heard of again.
func TestPayPalIsConnected(t *testing.T) {
	tests := []struct {
		name string
		p    PayPal
		want bool
	}{
		{"nothing", PayPal{}, false},
		{"the keys", PayPal{ClientID: "c", Secret: "s"}, false},
		{"the webhook without the secret", PayPal{ClientID: "c", WebhookID: "w"}, false},
		{"the keys and the webhook", PayPal{ClientID: "c", Secret: "s", WebhookID: "w"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.p.Connected(); got != tt.want {
				t.Fatalf("Connected = %v, want %v", got, tt.want)
			}
		})
	}
}
