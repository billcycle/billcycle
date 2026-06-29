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
	"fmt"
	"net/http"
	"slices"
	"testing"
)

// feeBody is a processing fee as the customer form reads it.
type feeBody struct {
	Percent float64 `json:"percent"`
	Fixed   int64   `json:"fixed"`
}

// The customer form offers the processing fees Settings › Payments adds, a
// card's and PayPal's, each null until it adds one, and a customer's page
// says whether it adds any; the form waives a customer's fees, keeps them
// waived when it says nothing of them, and puts them back.
func TestWaivingProcessingFeesThroughTheAPI(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	choices := func() (card, paypal *feeBody) {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/choices", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		got := decode[struct {
			CardFee   *feeBody `json:"card_fee"`
			PayPalFee *feeBody `json:"paypal_fee"`
		}](t, rec)
		return got.CardFee, got.PayPalFee
	}
	page := func() (fees bool, processing *bool) {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/kestrel-law", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		got := decode[struct {
			Fees           bool  `json:"fees"`
			ProcessingFees *bool `json:"processing_fees"`
		}](t, rec)
		return got.Fees, got.ProcessingFees
	}

	if card, paypal := choices(); card != nil || paypal != nil {
		t.Errorf("the form while no fee is added: %+v, %+v", card, paypal)
	}
	if fees, processing := page(); !fees || processing == nil || *processing {
		t.Errorf("the customer's page while no fee is added: fees %t, processing fees %v", fees, processing)
	}
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
		body: map[string]any{
			"card_fee": true, "card_fee_percent": 2.9, "card_fee_fixed": 30,
			"paypal_fee": true, "paypal_fee_percent": 3.5, "paypal_fee_fixed": 0,
		}}), http.StatusOK, "")
	if card, paypal := choices(); card == nil || *card != (feeBody{Percent: 2.9, Fixed: 30}) || paypal == nil ||
		*paypal != (feeBody{Percent: 3.5}) {
		t.Errorf("the form with both fees added: %+v, %+v", card, paypal)
	}
	if fees, processing := page(); !fees || processing == nil || !*processing {
		t.Errorf("the customer's page with fees added: fees %t, processing fees %v", fees, processing)
	}

	customer := map[string]any{
		"name": "Kestrel Law", "contact": "Maya Brooks", "email": "billing@kestrel.example",
		"address_line1": "12 Church Street", "city": "Burlington", "region": "VT", "postcode": "05401", "country": "us",
	}
	for _, tt := range []struct {
		name string
		set  any
		want bool
	}{
		{"waived", false, false},
		{"not said", nil, false},
		{"put back", true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.set == nil {
				delete(customer, "fees")
			} else {
				customer["fees"] = tt.set
			}
			rec := a.do(request{method: http.MethodPut, path: "/api/v1/admin/customers/kestrel-law", cookie: sam,
				body: customer})
			expect(t, rec, http.StatusOK, "")
			if got := decode[struct {
				Fees bool `json:"fees"`
			}](t, rec); got.Fees != tt.want {
				t.Errorf("answered %s", rec.Body)
			}
			if fees, _ := page(); fees != tt.want {
				t.Errorf("its page says fees %t, want %t", fees, tt.want)
			}
		})
	}
	// The trail names the change each time it was made, and only then.
	var changes []string
	for _, e := range a.activity(sam, "?customer=kestrel-law").Items {
		if e.Action == "customers.changed" {
			changes = append(changes, fmt.Sprint(e.Details["fields"]))
		}
	}
	if !slices.Equal(changes, []string{"[fees]", "[fees]"}) {
		t.Errorf("the trail's changes name %q, want the fees, waived and put back", changes)
	}
}
