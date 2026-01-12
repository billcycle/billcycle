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
)

type sessionItem struct {
	ID        uint64 `json:"id"`
	IPAddress string `json:"ip_address"`
	Device    string `json:"device"`
	Current   bool   `json:"current"`
}

func TestTheProfile(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	a.signIn("lchen", leePassword, phoneUA)
	lee := a.signIn("lchen", leePassword, computerUA)

	rec := a.do(request{method: http.MethodPatch, path: "/api/v1/admin/profile", cookie: lee,
		body: map[string]string{"name": "Lee Chen-Park", "email": "lee@harborpine.example"}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[map[string]any](t, rec); got["name"] != "Lee Chen-Park" || got["username"] != "lchen" {
		t.Fatalf("profile %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPatch, path: "/api/v1/admin/profile", cookie: lee,
		body: map[string]string{"name": "Lee Chen-Park", "email": "not an address"}})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/profile/sessions", cookie: lee})
	expect(t, rec, http.StatusOK, "")
	list := decode[struct {
		Items []sessionItem `json:"items"`
	}](t, rec).Items
	if len(list) != 2 || !list[0].Current || list[0].Device != "computer" || list[1].Current || list[1].Device != "phone" ||
		list[0].IPAddress != "192.0.2.1" {
		t.Fatalf("sessions %+v", list)
	}

	rec = a.do(request{method: http.MethodPut, path: "/api/v1/admin/profile/password", cookie: lee,
		body: map[string]string{"current_password": "wrong-but-long-enough", "new_password": "copper-harbor-62-elm"}})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if got := decode[errorBody](t, rec); got.Details["field"] != "current_password" {
		t.Fatalf("a wrong current password: %+v", got)
	}
	rec = a.do(request{method: http.MethodPut, path: "/api/v1/admin/profile/password", cookie: lee,
		body: map[string]string{"current_password": leePassword, "new_password": "copper-harbor-62-elm"}})
	expect(t, rec, http.StatusOK, "")
	ended := decode[struct {
		SignedOut []sessionItem `json:"signed_out"`
	}](t, rec).SignedOut
	if len(ended) != 1 || ended[0].Device != "phone" {
		t.Fatalf("signed out of %+v", ended)
	}
	a.signIn("lchen", "copper-harbor-62-elm", phoneUA)
}

func TestEndingSessions(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	phone := a.signIn("lchen", leePassword, phoneUA)
	a.signIn("lchen", leePassword, phoneUA)
	lee := a.signIn("lchen", leePassword, computerUA)
	list := func() []sessionItem {
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/profile/sessions", cookie: lee})
		return decode[struct {
			Items []sessionItem `json:"items"`
		}](t, rec).Items
	}
	sessions := list()
	here, other := sessions[0], sessions[1]

	path := fmt.Sprintf("/api/v1/admin/profile/sessions/%d", other.ID)
	expect(t, a.do(request{method: http.MethodDelete, path: path, cookie: lee}), http.StatusNoContent, "")
	expect(t, a.do(request{method: http.MethodDelete, path: path, cookie: lee}), http.StatusNotFound, "not_found")
	expect(t, a.do(request{method: http.MethodDelete, path: fmt.Sprintf("/api/v1/admin/profile/sessions/%d", here.ID), cookie: lee}),
		http.StatusUnprocessableEntity, "validation_failed")
	expect(t, a.do(request{method: http.MethodDelete, path: "/api/v1/admin/profile/sessions/abc", cookie: lee}),
		http.StatusBadRequest, "bad_request")

	rec := a.do(request{method: http.MethodDelete, path: "/api/v1/admin/profile/sessions", cookie: lee})
	expect(t, rec, http.StatusOK, "")
	if n := decode[map[string]int](t, rec)["signed_out"]; n != 1 {
		t.Fatalf("signed out of %d", n)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: phone}), http.StatusUnauthorized, "unauthorized")
	if n := len(list()); n != 1 {
		t.Fatalf("%d sessions left", n)
	}
}
