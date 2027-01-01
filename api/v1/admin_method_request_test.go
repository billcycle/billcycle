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

// askingPath is where staff ask Kestrel Law's account owner for a payment
// method.
const askingPath = keptPath + "/requests"

// Staff ask Kestrel Law's account owner for a payment method from the
// customer's Payment methods tab: the email goes to the account owner's
// address, which the answer names, asking for the ways they can add in the
// portal, and Activity says Sam asked. A customer nobody has is not found,
// and an archived one, who cannot sign in to the portal, is not asked.
func TestAskingForAMethodThroughTheAPI(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	rec := a.do(request{method: http.MethodGet, path: keptPath, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	// Whether Kestrel Law may save a PayPal account now, as staff are told.
	kept := decode[struct {
		PayPal bool `json:"paypal"`
	}](t, rec)

	rec = a.do(request{method: http.MethodPost, path: askingPath, cookie: sam})
	expect(t, rec, http.StatusCreated, "")
	if got := strings.TrimSpace(rec.Body.String()); got != `{"sent_to":"billing@kestrel.example"}` {
		t.Fatalf("asked: %s", got)
	}
	var email models.Email
	if err := a.db.Where("template = ?", "method_request").Take(&email).Error; err != nil {
		t.Fatal(err)
	}
	if email.ToAddress != "billing@kestrel.example" || email.ToName != "Maya Brooks" ||
		email.Subject != "Please add a payment method" || email.Kept["card"] != true || email.Kept["bank"] != true ||
		email.Kept["paypal"] != kept.PayPal || email.Kept["by"] != "Sam Ortiz" ||
		email.Kept["methods"] != "http://localhost:8080/payment-methods" {
		t.Errorf("queued %+v", email)
	}
	if trail := actions(a.activity(sam, "?area=payments")); !slices.Contains(trail,
		"payments.method_asked by Sam Ortiz") {
		t.Errorf("the trail has %q", trail)
	}

	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments/methods/nobody/requests",
		cookie: sam}), http.StatusNotFound, "not_found")
	if err := a.db.Model(&models.Customer{}).Where("slug = ?", "kestrel-law").Update("archived_at", email.CreatedAt).
		Error; err != nil {
		t.Fatal(err)
	}
	expect(t, a.do(request{method: http.MethodPost, path: askingPath, cookie: sam}), http.StatusConflict, "conflict")
	if n := a.rows(&models.Email{}, "template = ?", "method_request"); n != 1 {
		t.Errorf("%d emails asked for a method", n)
	}
}

// Only Admins and Billing, who may turn autopay on and ask for a new card,
// ask for a payment method; nobody signed in does not.
func TestWhoAsksForAMethod(t *testing.T) {
	a := standIn(t)
	billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	a.member("pjones", "Pat Jones", models.RoleBilling, patPassword)

	tests := []struct {
		name   string
		cookie *http.Cookie
		status int
	}{
		{"a Viewer", a.signIn("kpark", kimPassword, computerUA), http.StatusForbidden},
		{"Staff", a.signIn("lchen", leePassword, computerUA), http.StatusForbidden},
		{"nobody", nil, http.StatusUnauthorized},
		{"Billing", a.signIn("pjones", patPassword, computerUA), http.StatusCreated},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodPost, path: askingPath, cookie: tt.cookie}), tt.status, "")
		})
	}
}
