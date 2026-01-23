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
	"time"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

type setupBody struct {
	Required  bool       `json:"required"`
	Closed    bool       `json:"closed"`
	OpenUntil *time.Time `json:"open_until"`
	Database  *struct {
		Engine string `json:"engine"`
		Name   string `json:"name"`
		Host   string `json:"host"`
	} `json:"database"`
}

// samSetUp is the first Admin as the setup page sends them.
var samSetUp = map[string]string{
	"name": "Sam Ortiz", "username": "SOrtiz", "email": "sam@harborpine.example", "password": samPassword,
}

func (a *api) setup() setupBody {
	a.t.Helper()
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/setup"})
	expect(a.t, rec, http.StatusOK, "")
	return decode[setupBody](a.t, rec)
}

// Setup on a new install: the page asks how it stands and makes the first
// Admin, who signs in with the password they chose. Then it is gone.
func TestSetup(t *testing.T) {
	// The environment names a database on a server of its own; the engine is
	// whichever the tests run on, as it says of itself.
	a := newAPIFor(t, config.Config{
		App:      config.AppConfig{PublicURL: "http://localhost:8080"},
		Database: config.DatabaseConfig{Driver: config.DriverPostgres, Host: "db.harborpine.lan", Name: "billcycle"},
	})
	engine, err := db.Describe(t.Context(), a.db)
	if err != nil {
		t.Fatal(err)
	}
	s := a.setup()
	if !s.Required || s.Closed || s.OpenUntil == nil || time.Until(*s.OpenUntil) < 29*time.Minute || s.Database == nil {
		t.Fatalf("on a new install: %+v", s)
	}
	host := "db.harborpine.lan"
	if engine.Name == db.SQLite {
		host = ""
	}
	if d := *s.Database; d.Engine != engine.Name || d.Name != "billcycle" || d.Host != host {
		t.Fatalf("the database: %+v", d)
	}

	// The password is checked as it is typed, and every answer when it is
	// sent: a refusal names what to change.
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/setup/checks",
		body: map[string]string{"password": "qwertyuiop12"}})
	expect(t, rec, http.StatusOK, "")
	if !decode[map[string]bool](t, rec)["is_common"] {
		t.Fatalf("a common password: %s", rec.Body)
	}
	// What is not an object of the fields asked for is refused as a whole.
	for _, path := range []string{"/api/v1/admin/setup/checks", "/api/v1/admin/setup"} {
		expect(t, a.do(request{method: http.MethodPost, path: path, body: samPassword}), http.StatusUnprocessableEntity, "validation_failed")
	}
	short := map[string]string{"name": "Sam Ortiz", "username": "sortiz", "email": "sam@harborpine.example", "password": "harbor-26"}
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/setup", body: short})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if got := decode[errorBody](t, rec); got.Details["field"] != "password" || got.Details["rule"] != "length" {
		t.Fatalf("a short password: %+v", got)
	}

	// The first Admin. Nobody is signed in by it: they sign in as anybody
	// does, with the password just chosen, and may do everything.
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/setup", body: samSetUp})
	expect(t, rec, http.StatusCreated, "")
	if got := decode[map[string]string](t, rec); got["username"] != "sortiz" {
		t.Fatalf("made %s", rec.Body)
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatalf("setup set a cookie: %v", rec.Result().Cookies())
	}
	sam := a.signIn("sortiz", samPassword, computerUA)
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[session](t, rec); got.Staff.Role != models.RoleAdmin || got.Staff.MustChoosePassword {
		t.Fatalf("signed in as %s", rec.Body)
	}

	// Setup is gone: it says so and no more, and the routes that made the
	// Admin are not there, to anybody.
	if s := a.setup(); s.Required || s.Closed || s.OpenUntil != nil || s.Database != nil {
		t.Fatalf("once set up: %+v", s)
	}
	lee := map[string]string{"name": "Lee Chen", "username": "lchen", "email": "lee@harborpine.example", "password": leePassword}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/setup", body: lee}), http.StatusNotFound, "not_found")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/setup", body: lee, cookie: sam}),
		http.StatusNotFound, "not_found")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/setup/checks",
		body: map[string]string{"password": leePassword}}), http.StatusNotFound, "not_found")
}

// Once the window has closed, the page says so and names no database, and
// nobody is made.
func TestSetupClosed(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.staff.SetSetupOpenUntil(time.Now().Add(-time.Second))
	if s := a.setup(); !s.Required || !s.Closed || s.OpenUntil == nil || s.Database != nil {
		t.Fatalf("once closed: %+v", s)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/setup", body: samSetUp}),
		http.StatusForbidden, "setup_closed")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/setup/checks",
		body: map[string]string{"password": samPassword}}), http.StatusForbidden, "setup_closed")
	var n int64
	if err := a.db.Model(&models.Staff{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("%d accounts, %v", n, err)
	}
}

// The first Admin is made whole or not at all: a database that fails partway
// answers 500, and leaves BillCycle with no account, setup still to do, and
// nothing holding it for a setup that will never finish. A database that
// cannot say whether there is an account refuses the routes that would make
// one, rather than guess.
func TestSetupWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	accounts := testsupport.Fault{Op: testsupport.Query, Table: "staff"}
	tests := []struct {
		name  string
		req   request
		fault testsupport.Fault
	}{
		{"how setup stands", request{method: http.MethodGet, path: "/api/v1/admin/setup"}, accounts},
		{"the first Admin", request{method: http.MethodPost, path: "/api/v1/admin/setup", body: samSetUp}, trail},
		{"the first Admin, when nobody can tell whether there is one",
			request{method: http.MethodPost, path: "/api/v1/admin/setup", body: samSetUp}, accounts},
		{"checking a password, when nobody can tell whether there is an account",
			request{method: http.MethodPost, path: "/api/v1/admin/setup/checks", body: map[string]string{"password": samPassword}}, accounts},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			failed(t, a.do(tt.req))
		})
	}

	if s := a.setup(); !s.Required || s.Closed {
		t.Fatalf("after the failures: %+v", s)
	}
	// The row a setup holds while it makes the first Admin goes with it.
	if n := a.rows(&models.Setting{}, "name = ?", "setup.in_progress"); n != 0 {
		t.Fatalf("%d claims on setup left by a setup that failed", n)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/setup", body: samSetUp}), http.StatusCreated, "")
}
