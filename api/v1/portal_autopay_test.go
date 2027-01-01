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
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/testsupport"
)

// autopayBody is a customer's autopay as the portal shows it.
type autopayBody struct {
	Status    string      `json:"status"`
	Method    *methodBody `json:"method"`
	ChargeOn  string      `json:"charge_on"`
	Fixed     bool        `json:"fixed"`
	Agreement *struct {
		Words    string    `json:"words"`
		Method   string    `json:"method"`
		ChargeOn string    `json:"charge_on"`
		AgreedBy string    `json:"agreed_by"`
		How      string    `json:"how"`
		AgreedAt time.Time `json:"agreed_at"`
	} `json:"agreement"`
	Methods        []methodBody                 `json:"methods"`
	Ready          bool                         `json:"ready"`
	Provider       string                       `json:"provider"`
	PublishableKey string                       `json:"publishable_key"`
	Currency       string                       `json:"currency"`
	Kinds          []string                     `json:"kinds"`
	CardFee        struct{ Percent float64 }    `json:"card_fee"`
	PayPalFee      struct{ Percent float64 }    `json:"paypal_fee"`
	Words          map[string]map[string]string `json:"words"`
	EmailBefore    int                          `json:"email_before"`
	Retries        []int                        `json:"retries"`
	EmailFailed    bool                         `json:"email_failed"`
	GaveUp         string                       `json:"gave_up"`
	LeftOut        string                       `json:"left_out"`
}

// autopayPath is where a customer's autopay is.
const autopayPath = "/api/v1/portal/autopay"

// A signed-in customer saves a card for autopay, as Turn on autopay does, in
// the words the portal showed; changes the day it charges; is refused words
// that are not the business's and the removal of the card autopay charges;
// and turns autopay off, which leaves the card saved.
func TestAutopayInThePortal(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
		body: map[string]any{"card_fee": true, "card_fee_percent": 3, "paypal_fee": true, "paypal_fee_percent": 3.5}}),
		http.StatusOK, "")
	autopay := func() autopayBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: autopayPath, cookie: kestrel})
		expect(t, rec, http.StatusOK, "")
		return decode[autopayBody](t, rec)
	}

	before := autopay()
	either := before.Words["either"][models.ChargeOnIssued]
	if before.Status != models.AutopayOff || before.Method != nil || before.Agreement != nil || before.Fixed ||
		before.ChargeOn != models.ChargeOnIssued || len(before.Methods) != 0 || !before.Ready ||
		before.Provider != devpay.Name || before.Currency != "USD" ||
		!slices.Equal(before.Kinds, []string{models.MethodCard, models.MethodPayPal, models.MethodBankAccount}) ||
		before.CardFee.Percent != 3 || before.PayPalFee.Percent != 3.5 || before.EmailBefore != 0 ||
		!strings.Contains(either, "this card, bank account or PayPal account") ||
		!slices.Equal(before.Retries, []int{3, 7, 14}) || !before.EmailFailed || before.GaveUp != "" {
		t.Fatalf("before: %+v", before)
	}
	// How autopay works follows Settings › Autopay & retries.
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/autopay", cookie: sam,
		body: map[string]any{"email_before": true, "retry_days": "", "email_failed": false}}), http.StatusOK, "")
	if got := autopay(); got.EmailBefore != 3 || got.Retries == nil || len(got.Retries) != 0 || got.EmailFailed {
		t.Fatalf("emailed first and tried once: %+v", got)
	}
	rec := a.do(request{method: http.MethodPost, path: methodsPath, cookie: kestrel, body: map[string]any{
		"method": models.MethodCard, "token": devpay.Token(cardPays, 12, 2030),
		"autopay": map[string]any{"charge_on": models.ChargeOnIssued, "words": either},
	}})
	expect(t, rec, http.StatusCreated, "")
	visa := decode[methodBody](t, rec)
	on := autopay()
	if on.Status != models.AutopayOn || on.Method == nil || on.Method.ID != visa.ID || on.Agreement == nil ||
		on.Agreement.Words != either || on.Agreement.Method != "Visa ••4242" || on.Agreement.How != "portal" ||
		on.Agreement.AgreedBy == "" || on.Agreement.AgreedAt.IsZero() {
		t.Fatalf("saved for autopay: %+v", on)
	}

	id := strconv.FormatUint(visa.ID, 10)
	rec = a.do(request{method: http.MethodPut, path: autopayPath, cookie: kestrel, body: map[string]any{
		"method_id": visa.ID, "charge_on": models.ChargeOnDue, "words": on.Words[id][models.ChargeOnDue],
	}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[autopayBody](t, rec); got.ChargeOn != models.ChargeOnDue || got.Agreement.ChargeOn != models.ChargeOnDue {
		t.Fatalf("after changing the day: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPut, path: autopayPath, cookie: kestrel, body: map[string]any{
		"method_id": visa.ID, "charge_on": models.ChargeOnIssued, "words": "I agree.",
	}})
	expect(t, rec, http.StatusConflict, "words_changed")
	if got := decode[errorBody](t, rec); got.Details["words"] != on.Words[id][models.ChargeOnIssued] {
		t.Errorf("the words now are given as %v", got.Details["words"])
	}
	expect(t, a.do(request{method: http.MethodPut, path: autopayPath, cookie: kestrel, body: "nothing"}),
		http.StatusUnprocessableEntity, "validation_failed")
	expect(t, a.do(request{method: http.MethodDelete, path: methodsPath + "/" + id, cookie: kestrel}),
		http.StatusConflict, "in_use")

	rec = a.do(request{method: http.MethodDelete, path: autopayPath, cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	if got := decode[autopayBody](t, rec); got.Status != models.AutopayOff || got.Method != nil ||
		got.Agreement != nil || len(got.Methods) != 1 {
		t.Fatalf("after turning it off: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodDelete, path: methodsPath + "/" + id, cookie: kestrel}),
		http.StatusNoContent, "")
}

// Staff viewing the portal as the customer see their autopay, and change
// nothing; nobody signed in sees nothing.
func TestAutopayWhileStaffViewThePortal(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	a.kestrelSignedIn()
	view := a.view(sam, "kestrel-law")
	expect(t, a.do(request{method: http.MethodGet, path: autopayPath, cookie: view}), http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodPut, path: autopayPath, cookie: view, body: map[string]any{}}),
		http.StatusForbidden, "viewing_only")
	expect(t, a.do(request{method: http.MethodDelete, path: autopayPath, cookie: view}), http.StatusForbidden,
		"viewing_only")
	expect(t, a.do(request{method: http.MethodGet, path: autopayPath}), http.StatusUnauthorized, "")
}

// A database that fails is a failure, said as one, reading autopay and
// turning it off.
func TestAutopayWhenTheDatabaseFails(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			a := standIn(t)
			billing(t, a)
			kestrel := a.kestrelSignedIn()
			testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "autopay_agreements"})
			testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"})
			failed(t, a.do(request{method: method, path: autopayPath, cookie: kestrel}))
		})
	}
}
