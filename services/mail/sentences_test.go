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

package mail

import (
	"maps"
	"strings"
	"testing"
)

// creditCases are where a credit note's credit went, and the sentence that
// says so.
var creditCases = []struct {
	name   string
	params map[string]any
	want   string
}{
	{"refunded, all of it, to a card", map[string]any{"refunded_all": true, "refunded_to": "Visa ••4242"},
		"It has been refunded to Visa ••4242."},
	{"refunded, all of it", map[string]any{"refunded_all": true}, "It has been refunded."},
	{"applied, refunded and kept", map[string]any{"refunded": "$50.00", "applied": []string{"INV-2026-0001", "INV-2026-0002"},
		"refunded_to": "Visa ••4242", "kept": "$25.00"},
		"Some of it has been applied to INV-2026-0001, INV-2026-0002, and $50.00 has been refunded to Visa ••4242; the " +
			"$25.00 left stays on your account and comes off your next invoice on its own."},
	{"refunded, some of it", map[string]any{"refunded": "$50.00"}, "$50.00 of it has been refunded."},
	{"applied and kept", map[string]any{"applied": []string{"INV-2026-0001"}, "kept": "$25.00", "next": "January 1, 2027"},
		"Some of it has been applied to INV-2026-0001, and the $25.00 left stays on your account and comes off your next " +
			"invoice on its own, on January 1, 2027."},
	{"applied, paying it", map[string]any{"applied": []string{"INV-2026-0001"}, "paid": true},
		"It has been applied to INV-2026-0001, which is now paid in full."},
	{"applied, some still owed", map[string]any{"applied": []string{"INV-2026-0001"}, "owes": "$10.00"},
		"It has been applied to INV-2026-0001, which now owes $10.00."},
	{"applied", map[string]any{"applied": []string{"INV-2026-0001"}}, "It has been applied to INV-2026-0001."},
	{"kept, until a day", map[string]any{"next": "January 1, 2027"},
		"It stays on your account and comes off your next invoice on its own, on January 1, 2027."},
	{"kept", map[string]any{}, "It stays on your account and comes off your next invoice on its own."},
}

// A credit note's email says where its credit went: back to the customer,
// to their invoices, onto their account, or some of each.
func TestWhereACreditWent(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	for _, tt := range creditCases {
		t.Run(tt.name, func(t *testing.T) {
			params := map[string]any{"customer": "Summit Peak HOA", "number": "CN-2026-0007", "amount": "$150.00"}
			maps.Copy(params, tt.params)
			got, err := r.Render(t.Context(), "en", TemplateCreditNote, params)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(got.HTML, `<p style="margin:16px 0 0 0;">`+tt.want+"</p>") {
				t.Errorf("it does not say %q:\n%s", tt.want, got.Text)
			}
		})
	}
}

// methodCases are the methods a customer can be asked to add, and the
// words that ask for them.
var methodCases = []struct {
	name   string
	params map[string]any
	want   string
}{
	{"any", map[string]any{"card": true, "bank": true, "paypal": true}, "a card, bank account or PayPal account"},
	{"a card or a bank account", map[string]any{"card": true, "bank": true}, "a card or bank account"},
	{"a card or PayPal", map[string]any{"card": true, "paypal": true}, "a card or PayPal account"},
	{"a bank account or PayPal", map[string]any{"bank": true, "paypal": true}, "a bank account or PayPal account"},
	{"a card", map[string]any{"card": true}, "a card"},
	{"a bank account", map[string]any{"bank": true}, "a bank account"},
	{"PayPal", map[string]any{"paypal": true}, "a PayPal account"},
	// Asked for while nothing can be added but through PayPal, which the
	// asking itself turned on.
	{"none yet", map[string]any{}, "a PayPal account"},
}

// The request to add a payment method names the methods the customer can
// add, as one choice among them.
func TestTheMethodsAskedFor(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	for _, tt := range methodCases {
		t.Run(tt.name, func(t *testing.T) {
			params := map[string]any{"customer": "Harbor & Pine Dental", "by": "Sam Ortiz",
				"methods": "https://billing.fjord.example/payment-methods"}
			maps.Copy(params, tt.params)
			got, err := r.Render(t.Context(), "en", TemplateMethodRequest, params)
			if err != nil {
				t.Fatal(err)
			}
			if want := "Please add " + tt.want + " to your Fjord Works billing account"; !strings.Contains(got.Text, want) {
				t.Errorf("it does not say %q:\n%s", want, got.Text)
			}
		})
	}
}
