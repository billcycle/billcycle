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
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
)

// Billing changes how customers pay, which the server goes by at once: the
// card fee, part payments and the ways a payment is recorded by hand. What
// cannot be saved is refused, naming the setting and saying why; a Viewer
// may read these settings and not change them.
func TestChangingPaymentSettings(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("pnguyen", "Pat Nguyen", models.RoleBilling, patPassword)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	pat := a.signIn("pnguyen", patPassword, computerUA)
	kim := a.signIn("kpark", kimPassword, computerUA)
	path := "/api/v1/admin/settings/payments"

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings", cookie: kim})
	expect(t, rec, http.StatusOK, "")
	view := decode[settingsBody](t, rec)
	if fee := view.setting(t, "payments", "card_fee_percent"); fee.Kind != "number" || fee.Value != float64(3) {
		t.Fatalf("card_fee_percent: %+v", fee)
	}
	if hand := view.setting(t, "payments", "hand_methods"); hand.Kind != "text" || hand.Value != "check,transfer,other" {
		t.Fatalf("hand_methods: %+v", hand)
	}

	rec = a.do(request{method: http.MethodPatch, path: path, cookie: pat, body: map[string]any{
		"card_fee": true, "card_fee_percent": 2.9, "card_fee_fixed": 30, "part_payments": true,
		"part_payment_least": 5000, "hand_methods": "cash,check",
	}})
	expect(t, rec, http.StatusOK, "")
	saved := decode[struct {
		Changed  []string     `json:"changed"`
		Settings settingsBody `json:"settings"`
	}](t, rec)
	if got := strings.Join(saved.Changed, ","); got !=
		"card_fee,card_fee_percent,card_fee_fixed,part_payments,part_payment_least,hand_methods" {
		t.Fatalf("changed %s", got)
	}
	if hand := saved.Settings.setting(t, "payments", "hand_methods"); hand.Value != "check,cash" || hand.Changed == nil ||
		hand.Changed.By != "Pat Nguyen" {
		t.Fatalf("hand_methods: %+v", hand)
	}
	if v := a.settings.Current().Payments; !v.CardFee || v.CardFeePercent != 2.9 || v.CardFeeFixed != 30 ||
		!v.PartPayments || v.PartPaymentLeast != 5000 || !slices.Equal(v.Hand(), []string{"check", "cash"}) {
		t.Fatalf("the server goes by %+v", v)
	}

	// Record a payment offers the methods ticked, and no others.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/choices", cookie: pat})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Methods []string `json:"methods"`
	}](t, rec); !slices.Equal(got.Methods, []string{"check", "cash"}) {
		t.Fatalf("choices: %s", rec.Body)
	}

	tests := []struct {
		name    string
		body    map[string]any
		setting string
		says    string
	}{
		{"a fee of three places", map[string]any{"card_fee_percent": 2.955}, "card_fee_percent",
			"The card fee's percent must be from 0 to 10, to two decimal places at most."},
		{"no method", map[string]any{"hand_methods": ""}, "hand_methods",
			"The methods recorded by hand must keep one at least, for a payment that came some other way."},
		{"a percent that is not a number", map[string]any{"card_fee_percent": "three"}, "card_fee_percent", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := a.do(request{method: http.MethodPatch, path: path, cookie: pat, body: tt.body})
			expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
			refused := decode[errorBody](t, rec)
			if refused.Details["setting"] != tt.setting || (tt.says != "" && refused.Error != tt.says) {
				t.Fatalf("refused %s", rec.Body)
			}
		})
	}

	// A Viewer may not change them.
	expect(t, a.do(request{method: http.MethodPatch, path: path, cookie: kim, body: map[string]any{"card_fee": false}}),
		http.StatusForbidden, "forbidden")
}
