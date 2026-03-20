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

// Stripe's keys are as its dashboard shows them, both for the same mode, and
// saved together; the signing secret goes with them, and may come after.
// Keys pasted with a space around them are trimmed of it. The account is
// Stripe's ID and one line of name. Anything else is refused, naming the key.
func TestStripesKeys(t *testing.T) {
	keys := func(s *Stripe) {
		s.PublishableKey, s.SecretKey, s.WebhookSecret = "pk_test_51Example", "sk_test_51Example", "whsec_Ex+am/ple="
	}
	tests := []struct {
		name    string
		change  func(*Stripe)
		setting string // "" when it passes
		says    string
	}{
		{"none, as first start leaves them", func(*Stripe) {}, "", ""},
		{"all three", keys, "", ""},
		{"live keys, a restricted one among them", func(s *Stripe) {
			s.PublishableKey, s.SecretKey = "pk_live_51Example", "rk_live_51Example"
		}, "", ""},
		{"the keys before the signing secret", func(s *Stripe) { keys(s); s.WebhookSecret = "" }, "", ""},
		{"pasted with spaces", func(s *Stripe) { keys(s); s.SecretKey = " sk_test_51Example\n" }, "", ""},
		{"the account Stripe named", func(s *Stripe) { keys(s); s.Account, s.AccountName = "acct_1P7Qx2", "Fjord Works LLC" }, "", ""},
		{"a publishable key that is a secret one", func(s *Stripe) { keys(s); s.PublishableKey = "sk_test_51Example" },
			"stripe_publishable_key", "Stripe's publishable key starts pk_live_ or pk_test_, as Stripe's dashboard shows it."},
		{"a secret key that is a publishable one", func(s *Stripe) { keys(s); s.SecretKey = "pk_test_51Example" },
			"stripe_secret_key", "Stripe's secret key starts sk_ or rk_, then live_ or test_, as Stripe's dashboard shows it."},
		{"a secret key far too long", func(s *Stripe) { keys(s); s.SecretKey = "sk_test_" + strings.Repeat("a", maxSecret) },
			"stripe_secret_key", "Stripe's secret key starts sk_ or rk_, then live_ or test_, as Stripe's dashboard shows it."},
		{"a signing secret that is not one", func(s *Stripe) { keys(s); s.WebhookSecret = "we_1" },
			"stripe_webhook_secret", "Stripe's signing secret starts whsec_, as Stripe shows it for the endpoint."},
		{"an account that is not one", func(s *Stripe) { keys(s); s.Account = "Fjord Works" },
			"stripe_account", "The Stripe account starts acct_, as Stripe names it."},
		{"an account name of two lines", func(s *Stripe) { keys(s); s.AccountName = "Fjord\nWorks" },
			"stripe_account_name", "The Stripe account's name is one line, of at most 200 characters."},
		{"the publishable key alone", func(s *Stripe) { s.PublishableKey = "pk_test_51Example" },
			"stripe_secret_key", "Stripe's secret key goes with the publishable key."},
		{"the signing secret alone", func(s *Stripe) { s.WebhookSecret = "whsec_Example" },
			"stripe_secret_key", "Stripe's secret key goes with the signing secret, and the publishable key."},
		{"the secret key alone", func(s *Stripe) { s.SecretKey = "sk_test_51Example" }, "stripe_publishable_key",
			"Stripe's publishable key goes with the secret key: customers' browsers need it to take a card."},
		{"a live key with a test one", func(s *Stripe) { keys(s); s.SecretKey = "sk_live_51Example" }, "stripe_secret_key",
			"Stripe's secret key must be for the same mode as the publishable key: both live, or both test."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := defaults()
			tt.change(&v.Stripe)
			v = tidy(v)
			err := check(SectionStripe, v)
			if tt.setting == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				if v.Stripe.SecretKey != strings.TrimSpace(v.Stripe.SecretKey) {
					t.Fatalf("kept %q", v.Stripe.SecretKey)
				}
				return
			}
			e, ok := apierr.As(err)
			if !ok || e.Code != apierr.CodeValidation || e.Details["setting"] != tt.setting || e.Message != tt.says {
				t.Fatalf("check = %v, want %s refused saying %q", err, tt.setting, tt.says)
			}
		})
	}
	if (Stripe{SecretKey: "sk_test_51Example"}).Connected() || !(Stripe{SecretKey: "s", WebhookSecret: "w"}).Connected() {
		t.Fatal("Connected is the secret key and the signing secret")
	}
}
