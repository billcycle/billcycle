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
	"github.com/billcycle/billcycle/services/payments/devpay"
)

// The Pay page is told which saved method autopay charges, to say so beside
// it, and of no other; with autopay off, of none.
func TestThePayPageSaysWhatAutopayCharges(t *testing.T) {
	a := standIn(t)
	billing(t, a)
	kestrel := a.kestrelSignedIn()
	save := func(body map[string]any) methodBody {
		t.Helper()
		rec := a.do(request{method: http.MethodPost, path: methodsPath, cookie: kestrel, body: body})
		expect(t, rec, http.StatusCreated, "")
		return decode[methodBody](t, rec)
	}
	visa := save(map[string]any{"method": models.MethodCard, "token": devpay.Token(cardPays, 12, 2030)})
	acct := save(map[string]any{"method": models.MethodBankAccount, "token": devpay.BankToken("110000000", "000123456789")})
	charging := func() map[uint64]bool {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/pay", cookie: kestrel})
		expect(t, rec, http.StatusOK, "")
		out := map[uint64]bool{}
		for _, m := range decode[struct {
			Saved []struct {
				ID      uint64 `json:"id"`
				Autopay bool   `json:"autopay"`
			} `json:"saved"`
		}](t, rec).Saved {
			out[m.ID] = m.Autopay
		}
		return out
	}

	if got := charging(); len(got) != 2 || got[visa.ID] || got[acct.ID] {
		t.Fatalf("with autopay off, the Pay page says %v", got)
	}
	if err := a.db.Model(&models.Customer{}).Where("slug = ?", "kestrel-law").
		UpdateColumns(map[string]any{"autopay": models.AutopayOn, "autopay_method_id": visa.ID}).Error; err != nil {
		t.Fatal(err)
	}
	if got := charging(); len(got) != 2 || !got[visa.ID] || got[acct.ID] {
		t.Fatalf("with autopay charging the card, the Pay page says %v", got)
	}
}
