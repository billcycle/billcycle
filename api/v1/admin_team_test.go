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
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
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
	admin := a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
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
	expect(t, a.do(request{method: http.MethodPatch, path: fmt.Sprintf("/api/v1/admin/team/%d", admin.ID), cookie: sam,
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

// Each change to the team is made whole or not at all: a database that fails
// partway through one answers 500, and leaves the team as it was, signed in
// where it was, with nothing sent and nothing on the trail.
func TestTheTeamWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	lee := a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	leeIn := a.signIn("lchen", leePassword, phoneUA)
	// Locked, so that lifting the lock has something to undo.
	if err := a.db.Model(lee).Update("locked_until", time.Now().Add(15*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	entries := a.rows(&models.Activity{})
	path := fmt.Sprintf("/api/v1/admin/team/%d", lee.ID)

	tests := []struct {
		name  string
		req   request
		fault testsupport.Fault
	}{
		// The session's own read of staff comes first, and is let through.
		{"listing the team", request{method: http.MethodGet, path: "/api/v1/admin/team"},
			testsupport.Fault{Op: testsupport.Query, Table: "staff", After: 1}},
		{"adding somebody", request{method: http.MethodPost, path: "/api/v1/admin/team", body: map[string]string{
			"name": "Pat Moss", "username": "pmoss", "email": "pat@harborpine.example", "role": models.RoleViewer,
		}}, trail},
		{"changing a role", request{method: http.MethodPatch, path: path, body: map[string]string{"role": models.RoleBilling}}, trail},
		{"turning somebody off", request{method: http.MethodPatch, path: path, body: map[string]bool{"disabled": true}}, trail},
		{"lifting a lock", request{method: http.MethodDelete, path: path + "/lock"}, trail},
		{"setting a temporary password", request{method: http.MethodPost, path: path + "/temporary-password"}, trail},
		{"sending a reset link", request{method: http.MethodPost, path: path + "/password-resets"}, trail},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			tt.req.cookie = sam
			failed(t, a.do(tt.req))
		})
	}

	var got models.Staff
	if err := a.db.First(&got, lee.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Role != models.RoleStaff || got.Disabled || got.LockedUntil == nil || got.TemporaryHash != "" ||
		got.PasswordHash != lee.PasswordHash {
		t.Fatalf("Lee after the failures: role %s, off %v, locked until %v, temporary %q", got.Role, got.Disabled,
			got.LockedUntil, got.TemporaryHash)
	}
	// Signed in where they were: turning them off and the temporary password
	// each ended their sessions before failing, and that was undone too.
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: leeIn}), http.StatusOK, "")
	if n := a.rows(&models.Staff{}); n != 2 {
		t.Fatalf("%d on the team, want the 2 there were", n)
	}
	if links, emails := a.rows(&models.PasswordReset{}), a.rows(&models.Email{}); links != 0 || emails != 0 {
		t.Fatalf("%d reset links and %d emails left by a link that failed", links, emails)
	}
	if n := a.rows(&models.Activity{}); n != entries {
		t.Fatalf("%d entries on the trail, want the %d there were", n, entries)
	}
}

// What cannot be read is refused before anything is done: an id that is not
// one, a body that is not an object of the fields asked for, and somebody
// nobody is.
func TestTheTeamRefusesWhatItCannotRead(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	lee := a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	entries := a.rows(&models.Activity{})
	path := fmt.Sprintf("/api/v1/admin/team/%d", lee.ID)

	tests := []struct {
		name   string
		req    request
		status int
		code   string
	}{
		{"a role for an id that is not one", request{method: http.MethodPatch, path: "/api/v1/admin/team/lchen",
			body: map[string]string{"role": models.RoleBilling}}, http.StatusBadRequest, "bad_request"},
		{"a lock on an id that is not one", request{method: http.MethodDelete, path: "/api/v1/admin/team/lchen/lock"},
			http.StatusBadRequest, "bad_request"},
		{"a temporary password for an id that is not one",
			request{method: http.MethodPost, path: "/api/v1/admin/team/lchen/temporary-password"}, http.StatusBadRequest, "bad_request"},
		{"a reset link for an id that is not one",
			request{method: http.MethodPost, path: "/api/v1/admin/team/0/password-resets"}, http.StatusBadRequest, "bad_request"},
		{"somebody new who is not an object", request{method: http.MethodPost, path: "/api/v1/admin/team", body: "Pat Moss"},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"a change that is not an object", request{method: http.MethodPatch, path: path, body: models.RoleBilling},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"a lock on nobody", request{method: http.MethodDelete, path: "/api/v1/admin/team/9999/lock"},
			http.StatusNotFound, "not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = sam
			expect(t, a.do(tt.req), tt.status, tt.code)
		})
	}
	var got models.Staff
	if err := a.db.First(&got, lee.ID).Error; err != nil || got.Role != models.RoleStaff {
		t.Fatalf("Lee after the refusals: %s (%v)", got.Role, err)
	}
	if n, now := a.rows(&models.Staff{}), a.rows(&models.Activity{}); n != 2 || now != entries {
		t.Fatalf("%d on the team and %d entries on the trail, want 2 and %d", n, now, entries)
	}
}
