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
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments/devpay"
)

// codesBody is what turning a customer's autopay on with a support code
// takes, as staff see it beside their autopay.
type codesBody struct {
	staffAutopayBody
	Codes bool `json:"codes"`
	Code  *struct {
		SentTo string    `json:"sent_to"`
		SentAt time.Time `json:"sent_at"`
		Until  time.Time `json:"until"`
		Tries  int       `json:"tries"`
	} `json:"code"`
	ByCode *struct {
		SendTo   string     `json:"send_to"`
		Method   methodBody `json:"method"`
		ChargeOn string     `json:"charge_on"`
		Fixed    bool       `json:"fixed"`
		Next     *struct {
			Subscription uint64 `json:"subscription"`
			On           string `json:"on"`
			Total        int64  `json:"total"`
			Fee          int64  `json:"fee"`
			Amount       int64  `json:"amount"`
		} `json:"next"`
	} `json:"by_code"`
}

// codePath is where staff send Kestrel Law's account owner a support code.
const codePath = staffAutopayPath + "/code"

// kestrelSavesACard has Kestrel Law's contact save the card that pays in
// the portal, without turning autopay on.
func (a *api) kestrelSavesACard(t *testing.T) methodBody {
	t.Helper()
	rec := a.do(request{method: http.MethodPost, path: methodsPath, cookie: a.kestrelSignedIn(), body: map[string]any{
		"method": models.MethodCard, "token": devpay.Token(cardPays, 12, 2030),
	}})
	expect(t, rec, http.StatusCreated, "")
	return decode[methodBody](t, rec)
}

// supportCode is the code in the last support code emailed, opened as the
// mail worker opens it: the outbox keeps it sealed, and no longer once sent.
func (a *api) supportCode(t *testing.T) string {
	t.Helper()
	var e models.Email
	if err := a.db.Where("template = ?", "support_code").Order("id DESC").Take(&e).Error; err != nil {
		t.Fatal(err)
	}
	if _, kept := e.Kept["code"]; kept {
		t.Error("the code is kept for the email to be shown again")
	}
	raw, err := a.keys.OpenParams(e.ParamsSealed)
	if err != nil {
		t.Fatal(err)
	}
	var params map[string]any
	if err := json.Unmarshal(raw, &params); err != nil {
		t.Fatal(err)
	}
	code, _ := params["code"].(string)
	return code
}

// Staff see what a support code would turn Kestrel Law's autopay on with:
// the card saved in the portal, the day, and the first charge with the card
// fee. They send the code, which goes to the account owner's address and
// waits, for 30 minutes; a wrong one read back is refused with the tries
// left, and the right one turns autopay on under an agreement given with a
// code, emails the customer, and is logged. With autopay on, no code is
// sent or taken.
func TestSupportCodesThroughTheAPI(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
		body: map[string]any{"card_fee": true, "card_fee_percent": 3}}), http.StatusOK, "")
	visa := a.kestrelSavesACard(t)
	start := firstOfMonths(2)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam,
		body: careBody("kestrel-law", start)})
	expect(t, rec, http.StatusCreated, "")
	made := decode[subscriptionBody](t, rec)
	var kestrel models.Customer
	if err := a.db.Where("slug = ?", "kestrel-law").Take(&kestrel).Error; err != nil {
		t.Fatal(err)
	}

	rec = a.do(request{method: http.MethodGet, path: staffAutopayPath, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	off := decode[codesBody](t, rec)
	o := off.ByCode
	if !off.Codes || off.Code != nil || o == nil || o.SendTo != kestrel.Email || o.Method.ID != visa.ID ||
		o.ChargeOn != models.ChargeOnIssued || o.Fixed || o.Next == nil || o.Next.Subscription != made.ID ||
		o.Next.On != start || o.Next.Fee == 0 || o.Next.Amount != o.Next.Total+o.Next.Fee {
		t.Fatalf("before a code: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodPost, path: codePath, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	sent := decode[codesBody](t, rec)
	if c := sent.Code; c == nil || c.SentTo != kestrel.Email || !c.Until.Equal(c.SentAt.Add(30*time.Minute)) ||
		c.Tries != 0 || sent.Status != models.AutopayOff {
		t.Fatalf("sent: %s", rec.Body)
	}
	code := a.supportCode(t)

	wrong := "000000"
	if code == "000 000" {
		wrong = "111111"
	}
	rec = a.do(request{method: http.MethodPut, path: staffAutopayPath, cookie: sam, body: map[string]any{"code": wrong}})
	expect(t, rec, http.StatusUnprocessableEntity, "support_code_wrong")
	if got := decode[errorBody](t, rec); got.Details["field"] != "code" || got.Details["tries_left"] != float64(4) {
		t.Errorf("a wrong code: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPut, path: staffAutopayPath, cookie: sam, raw: []byte("{")}),
		http.StatusUnprocessableEntity, "validation_failed")

	rec = a.do(request{method: http.MethodPut, path: staffAutopayPath, cookie: sam, body: map[string]any{"code": code}})
	expect(t, rec, http.StatusOK, "")
	on := decode[codesBody](t, rec)
	if on.Status != models.AutopayOn || on.Method == nil || on.Method.ID != visa.ID || on.Agreement == nil ||
		on.Agreement.How != models.AgreedByCode || on.Agreement.AgreedBy != "Sam Ortiz" || on.Code != nil ||
		on.ByCode != nil || on.Next == nil || !on.Subscriptions[0].Charges {
		t.Fatalf("turned on: %s", rec.Body)
	}
	if templates, _ := a.emailsTo(kestrel.Email); !slices.Equal(templates[len(templates)-2:],
		[]string{"support_code", "autopay_on"}) {
		t.Errorf("Kestrel was emailed %q", templates)
	}
	trail := actions(a.activity(sam, "?area=payments"))
	for _, want := range []string{"payments.code_sent by Sam Ortiz", "payments.autopay_on by Sam Ortiz"} {
		if !slices.Contains(trail, want) {
			t.Errorf("the trail has %q, not %q", trail, want)
		}
	}

	// Settings › Autopay & retries says who last turned autopay on with a
	// code, for whom, and when.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	last := decode[struct {
		LastCode *struct {
			By       string `json:"by"`
			Customer struct {
				Slug string `json:"slug"`
				Name string `json:"name"`
			} `json:"customer"`
			At time.Time `json:"at"`
		} `json:"last_code"`
	}](t, rec).LastCode
	if last == nil || last.By != "Sam Ortiz" || last.Customer.Slug != "kestrel-law" || last.Customer.Name != "Kestrel Law" ||
		last.At.IsZero() {
		t.Errorf("Settings say the last code was %+v", last)
	}

	expect(t, a.do(request{method: http.MethodPost, path: codePath, cookie: sam}), http.StatusConflict, "autopay_on")
	expect(t, a.do(request{method: http.MethodPut, path: staffAutopayPath, cookie: sam,
		body: map[string]any{"code": code}}), http.StatusConflict, "autopay_on")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments/autopay/nobody/code", cookie: sam}),
		http.StatusNotFound, "not_found")
	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/admin/payments/autopay/nobody", cookie: sam,
		body: map[string]any{"code": code}}), http.StatusNotFound, "not_found")
}

// Settings › Autopay & retries decides whether staff turn autopay on with a
// support code: off, staff are told so, and no code is sent.
func TestSupportCodesTurnedOff(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	a.kestrelSavesACard(t)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/autopay", cookie: sam,
		body: map[string]any{"support_code": false}}), http.StatusOK, "")
	rec := a.do(request{method: http.MethodGet, path: staffAutopayPath, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[codesBody](t, rec); got.Codes || got.ByCode == nil {
		t.Errorf("with codes off: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPost, path: codePath, cookie: sam}), http.StatusConflict,
		"support_codes_off")
}

// Only Admins and Billing, who may turn autopay on, send a support code or
// take one; nobody signed in does neither.
func TestWhoTurnsAutopayOnWithACode(t *testing.T) {
	a := standIn(t)
	billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	a.member("pjones", "Pat Jones", models.RoleBilling, patPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	lee := a.signIn("lchen", leePassword, computerUA)
	pat := a.signIn("pjones", patPassword, computerUA)
	a.kestrelSavesACard(t)

	tests := []struct {
		name   string
		cookie *http.Cookie
		method string
		path   string
		status int
	}{
		{"a Viewer sends one", kim, http.MethodPost, codePath, http.StatusForbidden},
		{"Staff send one", lee, http.MethodPost, codePath, http.StatusForbidden},
		{"a Viewer takes one", kim, http.MethodPut, staffAutopayPath, http.StatusForbidden},
		{"Staff take one", lee, http.MethodPut, staffAutopayPath, http.StatusForbidden},
		{"nobody sends one", nil, http.MethodPost, codePath, http.StatusUnauthorized},
		{"nobody takes one", nil, http.MethodPut, staffAutopayPath, http.StatusUnauthorized},
		{"Billing send one", pat, http.MethodPost, codePath, http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, a.do(request{method: tt.method, path: tt.path, cookie: tt.cookie,
				body: map[string]any{"code": "481 207"}}), tt.status, "")
		})
	}
}
