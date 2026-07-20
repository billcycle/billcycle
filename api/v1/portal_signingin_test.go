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

// signingInBody is how the contact signs in, as Signing in reads it.
type signingInBody struct {
	Email      string        `json:"email"`
	Password   bool          `json:"password"`
	PasswordAt *string       `json:"password_at"`
	Sessions   []sessionBody `json:"sessions"`
}

// sessionBody is a device the contact is signed in on.
type sessionBody struct {
	ID         uint64 `json:"id"`
	CreatedAt  string `json:"created_at"`
	LastSeenAt string `json:"last_seen_at"`
	IPAddress  string `json:"ip_address"`
	Browser    string `json:"browser"`
	System     string `json:"system"`
	Device     string `json:"device"`
	Current    bool   `json:"current"`
}

// harborPineOnAPhone signs Harbor & Pine Dental's contact in again, from a
// phone, as the cookie it set.
func (a *api) harborPineOnAPhone() *http.Cookie {
	a.t.Helper()
	var hp models.Customer
	if err := a.db.Where("slug = ?", "harbor-pine-dental").First(&hp).Error; err != nil {
		a.t.Fatal(err)
	}
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/sessions", header: map[string]string{"User-Agent": phoneUA},
		body: map[string]string{"token": a.askForLink(hp.ID, "billing@harborpine.example")}})
	expect(a.t, rec, http.StatusCreated, "")
	return portalCookie(rec)
}

// A signed-in contact reads how they sign in and where, adds a password and
// signs in with it, signs a phone out, then everywhere else, and takes the
// password away, each change answered with the page as it then stands and
// each but the phone's on the trail as theirs.
func TestThePortalsSigningIn(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	cookie := a.harborPineSignedIn(sam)
	phone := a.harborPineOnAPhone()
	call := func(method, path string, body any) signingInBody {
		t.Helper()
		rec := a.do(request{method: method, path: path, cookie: cookie, body: body})
		expect(t, rec, http.StatusOK, "")
		return decode[signingInBody](t, rec)
	}

	got := call(http.MethodGet, "/api/v1/portal/signing-in", nil)
	if got.Email != "billing@harborpine.example" || got.Password || got.PasswordAt != nil || len(got.Sessions) != 2 {
		t.Fatalf("Signing in: %+v", got)
	}
	onPhone, here := got.Sessions[0], got.Sessions[1]
	if onPhone.Current || onPhone.Browser != "Safari" || onPhone.System != "iphone" || onPhone.Device != "phone" ||
		!here.Current || here.Browser != "Safari" || here.System != "mac" || here.Device != "computer" ||
		here.IPAddress == "" || here.CreatedAt == "" || here.LastSeenAt == "" {
		t.Fatalf("the devices: %+v", got.Sessions)
	}

	for plain, common := range map[string]bool{"qwertyuiop12": true, "harbor-pine-front-desk": false} {
		rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/signing-in/password/checks", cookie: cookie,
			body: map[string]string{"password": plain}})
		expect(t, rec, http.StatusOK, "")
		if c := decode[struct {
			IsCommon bool `json:"is_common"`
		}](t, rec); c.IsCommon != common {
			t.Fatalf("checking %q: %s", plain, rec.Body)
		}
	}

	// Staff see on the customer's page whether the contact has a password.
	passwordShown := func() bool {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/harbor-pine-dental", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[customerBody](t, rec).Portal.Contact.Password
	}
	if passwordShown() {
		t.Fatal("staff are shown a password before there is one")
	}
	got = call(http.MethodPut, "/api/v1/portal/signing-in/password", map[string]string{"password": "harbor-pine-front-desk"})
	if !got.Password || got.PasswordAt == nil || len(got.Sessions) != 2 || !passwordShown() {
		t.Fatalf("with a password: %+v", got)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/sessions",
		body: map[string]string{"email": "billing@harborpine.example", "password": "harbor-pine-front-desk"}}), http.StatusCreated, "")

	got = call(http.MethodDelete, fmt.Sprintf("/api/v1/portal/signing-in/sessions/%d", onPhone.ID), nil)
	if len(got.Sessions) != 2 {
		t.Fatalf("after the phone: %+v", got.Sessions)
	}
	for _, s := range got.Sessions {
		if s.ID == onPhone.ID {
			t.Fatalf("the phone is still listed: %+v", got.Sessions)
		}
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/signing-in", cookie: phone}), http.StatusUnauthorized, "unauthorized")

	got = call(http.MethodDelete, "/api/v1/portal/signing-in/sessions", nil)
	if len(got.Sessions) != 1 || got.Sessions[0].ID != here.ID {
		t.Fatalf("after everywhere else: %+v", got.Sessions)
	}
	got = call(http.MethodDelete, "/api/v1/portal/signing-in/password", nil)
	if got.Password || got.PasswordAt != nil || passwordShown() {
		t.Fatalf("without the password: %+v", got)
	}

	var trail []models.Activity
	if err := a.db.Where("actor_kind = ?", models.ActorCustomer).Order("id").Find(&trail).Error; err != nil {
		t.Fatal(err)
	}
	want := []string{"portal.password_set", "portal.signed_out_elsewhere", "portal.password_removed"}
	if len(trail) != len(want) {
		t.Fatalf("trail %+v", trail)
	}
	for i, e := range trail {
		if e.Action != want[i] || e.ActorName != "Dana Whitfield" {
			t.Fatalf("entry %d: %+v, want %s by Dana Whitfield", i, e, want[i])
		}
	}
	if trail[1].Details != `{"sessions":1}` {
		t.Fatalf("signed out of %s", trail[1].Details)
	}
}

// Signing in is the signed-in contact's alone. A password that breaks a
// rule, a body that is none, the device in use, and a device that is not
// theirs are refused.
func TestThePortalsSigningInRefused(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	cookie := a.harborPineSignedIn(sam)
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/signing-in", cookie: cookie})
	expect(t, rec, http.StatusOK, "")
	here := decode[signingInBody](t, rec).Sessions[0].ID
	tests := []struct {
		name   string
		cookie *http.Cookie
		req    request
		status int
		code   string
	}{
		{"nobody reads it", nil, request{method: http.MethodGet, path: "/api/v1/portal/signing-in"}, http.StatusUnauthorized, "unauthorized"},
		{"staff read it", sam, request{method: http.MethodGet, path: "/api/v1/portal/signing-in"}, http.StatusUnauthorized, "unauthorized"},
		{"nobody chooses a password", nil, request{method: http.MethodPut, path: "/api/v1/portal/signing-in/password",
			body: map[string]string{"password": "harbor-pine-front-desk"}}, http.StatusUnauthorized, "unauthorized"},
		{"nobody checks one", nil, request{method: http.MethodPost, path: "/api/v1/portal/signing-in/password/checks",
			body: map[string]string{"password": "harbor-pine-front-desk"}}, http.StatusUnauthorized, "unauthorized"},
		{"a common password", cookie, request{method: http.MethodPut, path: "/api/v1/portal/signing-in/password",
			body: map[string]string{"password": "qwertyuiop12"}}, http.StatusUnprocessableEntity, "validation_failed"},
		{"their email address", cookie, request{method: http.MethodPut, path: "/api/v1/portal/signing-in/password",
			body: map[string]string{"password": "Billing@HarborPine.example"}}, http.StatusUnprocessableEntity, "validation_failed"},
		{"a password that is no object", cookie, request{method: http.MethodPut, path: "/api/v1/portal/signing-in/password",
			body: "[]"}, http.StatusUnprocessableEntity, "validation_failed"},
		{"a check that is no object", cookie, request{method: http.MethodPost, path: "/api/v1/portal/signing-in/password/checks",
			body: "[]"}, http.StatusUnprocessableEntity, "validation_failed"},
		{"the device in use", cookie, request{method: http.MethodDelete,
			path: fmt.Sprintf("/api/v1/portal/signing-in/sessions/%d", here)}, http.StatusUnprocessableEntity, "validation_failed"},
		{"a device that never was", cookie, request{method: http.MethodDelete,
			path: fmt.Sprintf("/api/v1/portal/signing-in/sessions/%d", here+100)}, http.StatusNotFound, "not_found"},
		{"a device that is no number", cookie, request{method: http.MethodDelete,
			path: "/api/v1/portal/signing-in/sessions/phone"}, http.StatusBadRequest, "bad_request"},
		{"nobody signs out everywhere", nil, request{method: http.MethodDelete, path: "/api/v1/portal/signing-in/sessions"},
			http.StatusUnauthorized, "unauthorized"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.req.cookie = tc.cookie
			expect(t, a.do(tc.req), tc.status, tc.code)
		})
	}
}

// Signing in, when the database fails, answers 500, and says nothing of why.
func TestThePortalsSigningInWhenTheDatabaseFails(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		req   request
	}{
		// The session's own read comes first, and is let through.
		{"reading it", testsupport.Fault{Op: testsupport.Query, Table: "portal_sessions", After: 1},
			request{method: http.MethodGet, path: "/api/v1/portal/signing-in"}},
		{"taking the password away", testsupport.Fault{Op: testsupport.Update, Table: "people"},
			request{method: http.MethodDelete, path: "/api/v1/portal/signing-in/password"}},
		{"signing out everywhere else", testsupport.Fault{Op: testsupport.Delete, Table: "portal_sessions"},
			request{method: http.MethodDelete, path: "/api/v1/portal/signing-in/sessions"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPI(t, "http://localhost:8080")
			cookie := a.harborPineSignedIn(billing(t, a))
			testsupport.Fail(t, a.db, tc.fault)
			tc.req.cookie = cookie
			failed(t, a.do(tc.req))
		})
	}
}
