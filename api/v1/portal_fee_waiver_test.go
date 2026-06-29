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
	"testing"

	"github.com/billcycle/billcycle/models"
)

// waiverBody is what a page that offers a way to pay is told of the card fee,
// and whether the customer's fees are waived.
type waiverBody struct {
	FeesOff bool `json:"fees_off"`
	CardFee struct {
		Percent float64 `json:"percent"`
	} `json:"card_fee"`
}

// Wherever the portal offers a way to pay, Pay, Payment methods and autopay,
// it says whether the customer's processing fees are waived, for the page to
// say nothing of fees to them, and offers them none; and the page after
// paying says it of the payment they made, which had no fee. A customer who
// pays the fees is told nothing of the kind.
func TestThePortalSaysWhenACustomersFeesAreWaived(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	sent := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
		body: map[string]any{"card_fee": true, "card_fee_percent": 3}}), http.StatusOK, "")
	offers := []struct {
		name string
		path string
	}{
		{"Pay", "/api/v1/portal/pay"},
		{"Payment methods", methodsPath},
		{"autopay", autopayPath},
	}
	offered := func(path string) waiverBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: path, cookie: kestrel})
		expect(t, rec, http.StatusOK, "")
		return decode[waiverBody](t, rec)
	}

	for _, tt := range offers {
		t.Run(tt.name+" with the fees", func(t *testing.T) {
			if got := offered(tt.path); got.FeesOff || got.CardFee.Percent != 3 {
				t.Errorf("offered %+v", got)
			}
		})
	}
	if err := a.db.Model(&models.Customer{}).Where("slug = ?", "kestrel-law").Update("fees_off", true).Error; err != nil {
		t.Fatal(err)
	}
	for _, tt := range offers {
		t.Run(tt.name+" waived", func(t *testing.T) {
			if got := offered(tt.path); !got.FeesOff || got.CardFee.Percent != 0 {
				t.Errorf("offered %+v", got)
			}
		})
	}

	rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel,
		body: paying(sent.Number, cardPays)})
	expect(t, rec, http.StatusCreated, "")
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/payments/" + decode[triedBody](t, rec).Number,
		cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		paidBody
		FeesOff bool `json:"fees_off"`
	}](t, rec); !got.FeesOff || got.Fee != 0 || got.FeePercent != 0 || got.Amount != sent.Balance {
		t.Errorf("the page after paying: %s", rec.Body)
	}
}
