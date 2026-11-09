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
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// An account owner pays with a customer's saved cards and turns its autopay
// on, which in admin takes Billing. So Staff give nobody a sign-in, let
// nobody do more in the portal than they do, and move no contact who is
// billed to another address, each refused under the field it is asked by,
// with nothing sent; and Billing do all three.
func TestOnlyWhoBillsGivesASignIn(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sentDraft(t, a, sam)
	a.member("lee", "Lee Chan", models.RoleBilling, leePassword)
	a.member("pat", "Pat Doyle", models.RoleStaff, patPassword)
	lee, pat := a.signIn("lee", leePassword, computerUA), a.signIn("pat", patPassword, computerUA)
	kestrel := "/api/v1/admin/customers/kestrel-law"

	const elsewhere = "pat@elsewhere.example"
	rec := a.do(request{method: http.MethodPost, path: kestrel + "/people", cookie: pat,
		body: map[string]any{"email": elsewhere, "role": models.MemberEmail, "invoices": true}})
	expect(t, rec, http.StatusCreated, "")
	copied := decode[personBody](t, rec)

	contact := map[string]any{"name": "Kestrel Law", "contact": "Maya Brooks", "email": "maya@elsewhere.example",
		"address_line1": "12 Church Street", "city": "Burlington", "region": "VT", "postcode": "05401", "country": "us"}
	tests := []struct {
		name, field string
		req         request
		status      int
	}{
		{"adding an account owner", "role", request{method: http.MethodPost, path: kestrel + "/people",
			body: jamieBody(models.MemberOwner)}, http.StatusCreated},
		{"letting somebody who gets copies sign in", "role", request{method: http.MethodPut,
			path: fmt.Sprintf("%s/people/%d", kestrel, copied.ID),
			body: map[string]any{"name": "", "role": models.MemberOwner, "invoices": true}}, http.StatusOK},
		{"moving the contact", "email", request{method: http.MethodPut, path: kestrel, body: contact}, http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			emails, entries := a.rows(&models.Email{}), a.rows(&models.Activity{})
			tt.req.cookie = pat
			rec := a.do(tt.req)
			expect(t, rec, http.StatusForbidden, "forbidden")
			if got := decode[errorBody](t, rec); got.Details["field"] != tt.field {
				t.Errorf("refused as %+v, want it under %s", got, tt.field)
			}
			if a.rows(&models.Email{}) != emails || a.rows(&models.Activity{}) != entries {
				t.Error("a refusal sent something, or is on the trail")
			}
			tt.req.cookie = lee
			expect(t, a.do(tt.req), tt.status, "")
		})
	}
}

// What needs nobody of Billing is Staff's as it was: a new customer, its
// contact invited; what each of its people gets, and taking them off; a link
// for somebody who signs in already, to their own address; and the contact's
// address until there is something for whoever has it to own, which the
// customer's page says.
func TestWhatStaffDoWithACustomersPeople(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	a.member("pat", "Pat Doyle", models.RoleStaff, patPassword)
	pat := a.signIn("pat", patPassword, computerUA)

	harbor := harborPine()
	harbor["invite"] = true
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: pat, body: harbor}),
		http.StatusCreated, "")
	if templates, _ := a.emailsTo("billing@harborpine.example"); len(templates) != 1 || templates[0] != "portal_invite" {
		t.Fatalf("the contact was emailed %v", templates)
	}
	path := "/api/v1/admin/customers/harbor-pine-dental"
	held := func() bool {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: path, cookie: pat})
		expect(t, rec, http.StatusOK, "")
		got := decode[struct {
			ContactHeld *bool `json:"contact_held"`
		}](t, rec).ContactHeld
		if got == nil {
			t.Fatalf("the page does not say whether the contact is held: %s", rec.Body)
		}
		return *got
	}
	if held() {
		t.Error("a customer just added has its contact held")
	}
	delete(harbor, "invite")
	harbor["email"], harbor["send_to"] = "dana@harborpine.example", []string{"dana@harborpine.example"}
	expect(t, a.do(request{method: http.MethodPut, path: path, cookie: pat, body: harbor}), http.StatusOK, "")

	rec := a.do(request{method: http.MethodPost, path: path + "/people", cookie: sam, body: jamieBody(models.MemberPays)})
	expect(t, rec, http.StatusCreated, "")
	jamie := fmt.Sprintf("%s/people/%d", path, decode[personBody](t, rec).ID)
	quiet := jamieBody(models.MemberPays)
	quiet["receipts"], quiet["title"] = false, "Bookkeeper"
	expect(t, a.do(request{method: http.MethodPut, path: jamie, cookie: pat, body: quiet}), http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodPost, path: jamie + "/sign-in-links", cookie: pat}), http.StatusNoContent, "")
	expect(t, a.do(request{method: http.MethodDelete, path: jamie, cookie: pat}), http.StatusNoContent, "")

	var hp models.Customer
	if err := a.db.Where("slug = ?", "harbor-pine-dental").Take(&hp).Error; err != nil {
		t.Fatal(err)
	}
	a.personSignIn(hp.ID, "dana@harborpine.example")
	if !held() {
		t.Error("the contact has signed in, and is not held")
	}
	t.Run("not read", func(t *testing.T) {
		testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"})
		if err := a.db.Model(&models.Membership{}).Where("customer_id = ?", hp.ID).Update("visited_at", nil).Error; err != nil {
			t.Fatal(err)
		}
		failed(t, a.do(request{method: http.MethodGet, path: path, cookie: pat}))
	})
}
