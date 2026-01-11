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

	"github.com/billcycle/billcycle/models"
)

type memberBody struct {
	ID          uint64  `json:"id"`
	Username    string  `json:"username"`
	Role        string  `json:"role"`
	Disabled    bool    `json:"disabled"`
	LockedUntil *string `json:"locked_until"`
	Temporary   *struct {
		SetBy  string  `json:"set_by"`
		UsedAt *string `json:"used_at"`
	} `json:"temporary"`
}

func TestRunningTheTeam(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	lee := a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	path := fmt.Sprintf("/api/v1/admin/team/%d", lee.ID)

	rec := a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: map[string]string{"role": models.RoleBilling}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[memberBody](t, rec); got.Role != models.RoleBilling {
		t.Fatalf("after the role: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: map[string]bool{"disabled": true}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[memberBody](t, rec); !got.Disabled {
		t.Fatalf("after turning off: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: map[string]any{"role": models.RoleViewer, "disabled": false}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[memberBody](t, rec); got.Disabled || got.Role != models.RoleViewer {
		t.Fatalf("after both: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: map[string]string{"role": "owner"}}),
		http.StatusUnprocessableEntity, "validation_failed")
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/team/9999", cookie: sam, body: map[string]bool{"disabled": true}}),
		http.StatusNotFound, "not_found")

	// Locked, then let back in.
	for range 5 {
		a.do(request{method: http.MethodPost, path: "/api/v1/admin/sessions",
			body: map[string]string{"username": "lchen", "password": "wrong-but-long-enough"}})
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/team", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	team := decode[struct {
		Items []memberBody `json:"items"`
	}](t, rec).Items
	// The Admin is listed first, and the Viewer after.
	if len(team) != 2 || team[0].Username != "sortiz" || team[1].Username != "lchen" || team[1].LockedUntil == nil {
		t.Fatalf("team %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodDelete, path: path + "/lock", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[memberBody](t, rec); got.LockedUntil != nil {
		t.Fatalf("after unlocking: %s", rec.Body)
	}
	leeIn := a.signIn("lchen", leePassword, phoneUA)

	rec = a.do(request{method: http.MethodPost, path: path + "/temporary-password", cookie: sam})
	expect(t, rec, http.StatusCreated, "")
	set := decode[struct {
		Member            memberBody `json:"member"`
		TemporaryPassword string     `json:"temporary_password"`
		SignedOut         int        `json:"signed_out"`
	}](t, rec)
	if set.TemporaryPassword == "" || set.SignedOut != 1 || set.Member.Temporary == nil || set.Member.Temporary.SetBy != "Sam Ortiz" {
		t.Fatalf("temporary password %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: leeIn}), http.StatusUnauthorized, "unauthorized")
	a.signIn("lchen", set.TemporaryPassword, phoneUA)

	// The last Admin stays one.
	expect(t, a.do(request{method: http.MethodPatch, path: fmt.Sprintf("/api/v1/admin/team/%d", lee.ID-1), cookie: sam,
		body: map[string]string{"role": models.RoleViewer}}), http.StatusForbidden, "forbidden")
}

func TestTheRoles(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/roles", cookie: kim})
	expect(t, rec, http.StatusOK, "")
	got := decode[struct {
		Roles []struct {
			Role        string   `json:"role"`
			Permissions []string `json:"permissions"`
		} `json:"roles"`
		Areas []struct {
			Area        string   `json:"area"`
			Permissions []string `json:"permissions"`
		} `json:"areas"`
	}](t, rec)
	if len(got.Roles) != 4 || got.Roles[0].Role != models.RoleAdmin || got.Roles[3].Role != models.RoleViewer ||
		!slices.Equal(got.Roles[3].Permissions, []string{"customers.read", "records.read", "settings.read"}) {
		t.Fatalf("roles %+v", got.Roles)
	}
	if len(got.Areas) != 6 || got.Areas[0].Area != "customers" || got.Areas[5].Area != "settings" {
		t.Fatalf("areas %+v", got.Areas)
	}
}
