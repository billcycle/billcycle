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
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// session is the body of the session endpoints.
type session struct {
	Staff struct {
		ID                 uint64     `json:"id"`
		Username           string     `json:"username"`
		Name               string     `json:"name"`
		Role               string     `json:"role"`
		Permissions        []string   `json:"permissions"`
		RecentUntil        *time.Time `json:"recent_until"`
		MustChoosePassword bool       `json:"must_choose_password"`
		TemporarySetBy     string     `json:"temporary_set_by"`
	} `json:"staff"`
	Rules map[string]any `json:"rules"`
}

func TestSignInAndOut(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleBilling, samPassword)

	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/sessions",
		body: map[string]string{"username": "SOrtiz", "password": samPassword}})
	expect(t, rec, http.StatusCreated, "")
	got := decode[session](t, rec)
	if got.Staff.Username != "sortiz" || got.Staff.Role != models.RoleBilling || got.Staff.RecentUntil == nil ||
		!slices.Contains(got.Staff.Permissions, "invoices.send") || slices.Contains(got.Staff.Permissions, "settings.team") {
		t.Fatalf("signed in as %+v", got.Staff)
	}
	cookie := sessionCookie(t, rec)
	// Out of reach of scripts, sent with nothing another site starts, for the
	// whole site, for as long as a session can last; not Secure over http,
	// which Safari would refuse on localhost.
	if cookie.Name != "billcycle_admin" || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode ||
		cookie.Path != "/" || cookie.MaxAge != 12*60*60 || cookie.Secure || len(cookie.Value) < 40 {
		t.Fatalf("cookie %+v", cookie)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("a session's answer may be kept")
	}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: cookie})
	expect(t, rec, http.StatusOK, "")
	if decode[session](t, rec).Staff.Username != "sortiz" {
		t.Fatalf("session %s", rec.Body)
	}
	// With who is signed in, how staff sign in, for the pages that say it:
	// what a new password is held to, how long a session lasts, unused and
	// at the most, how long a typed password counts, and a temporary one
	// works.
	if rules := decode[session](t, rec).Rules; rules["password_length"] != float64(12) || rules["refuse_common"] != true ||
		rules["idle_minutes"] != float64(60) || rules["session_minutes"] != float64(12*60) ||
		rules["recent_minutes"] != float64(15) || rules["temporary_minutes"] != float64(24*60) {
		t.Fatalf("rules %v", rules)
	}

	rec = a.do(request{method: http.MethodDelete, path: "/api/v1/admin/sessions/current", cookie: cookie})
	expect(t, rec, http.StatusNoContent, "")
	if cleared := sessionCookie(t, rec); cleared.MaxAge >= 0 || cleared.Value != "" {
		t.Fatalf("cookie after signing out %+v", cleared)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: cookie}), http.StatusUnauthorized, "unauthorized")
	// Signing out again, or signed out already, still answers that it is done.
	expect(t, a.do(request{method: http.MethodDelete, path: "/api/v1/admin/sessions/current", cookie: cookie}), http.StatusNoContent, "")
}

// Behind https the cookie is Secure, and named so that no other page, a
// sibling subdomain or one over http, can set it.
func TestSecureCookies(t *testing.T) {
	a := newAPI(t, "https://billing.example.com")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	cookie := a.signIn("sortiz", samPassword, computerUA)
	if cookie.Name != "__Host-billcycle_admin" || !cookie.Secure {
		t.Fatalf("cookie %+v", cookie)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: cookie}), http.StatusOK, "")
	// The name without the prefix is somebody else's cookie, and opens nothing.
	plain := &http.Cookie{Name: "billcycle_admin", Value: cookie.Value}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: plain}), http.StatusUnauthorized, "unauthorized")
}

func TestSignInRefusals(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	signIn := func(username, plain string, header map[string]string) errorBody {
		rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/sessions",
			body: map[string]string{"username": username, "password": plain}, header: header})
		if rec.Code == http.StatusCreated {
			t.Fatalf("signed in as %s", username)
		}
		return decode[errorBody](t, rec)
	}

	if got := signIn("sortiz", "wrong-but-long-enough", nil); got.Code != "invalid_credentials" ||
		got.Error != "That username and password do not match. Check both and try again." {
		t.Fatalf("a wrong password: %+v", got)
	}
	for range 3 {
		signIn("sortiz", "wrong-but-long-enough", nil)
	}
	got := signIn("sortiz", "wrong-but-long-enough", nil)
	if until, _ := got.Details["until"].(string); got.Code != "account_locked" || until == "" {
		t.Fatalf("the fifth: %+v", got)
	}
	// Another site's page cannot sign anybody in: no signing in as the
	// attacker, either.
	if got := signIn("sortiz", samPassword, map[string]string{"Sec-Fetch-Site": "cross-site"}); got.Code != "forbidden" {
		t.Fatalf("from another site: %+v", got)
	}
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/sessions", body: "not an object"})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
}

// The whole of a temporary password's life: an Admin adds somebody, who signs
// in with it to a session that can do nothing but choose a password.
func TestATemporaryPasswordThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)

	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/team", cookie: sam,
		body: map[string]string{"name": "Lee Chen", "username": "lchen", "email": "lee@harborpine.example", "role": models.RoleBilling}})
	expect(t, rec, http.StatusCreated, "")
	added := decode[struct {
		Member struct {
			ID        uint64 `json:"id"`
			Temporary *struct {
				SetBy string `json:"set_by"`
			} `json:"temporary"`
		} `json:"member"`
		TemporaryPassword string `json:"temporary_password"`
	}](t, rec)
	if added.TemporaryPassword == "" || added.Member.Temporary == nil || added.Member.Temporary.SetBy != "Sam Ortiz" {
		t.Fatalf("added %s", rec.Body)
	}

	lee := a.signIn("lchen", added.TemporaryPassword, phoneUA)
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: lee})
	expect(t, rec, http.StatusOK, "")
	if got := decode[session](t, rec); !got.Staff.MustChoosePassword || got.Staff.TemporarySetBy != "Sam Ortiz" {
		t.Fatalf("session %s", rec.Body)
	}
	// Nothing else opens.
	for _, path := range []string{"/api/v1/admin/profile/sessions", "/api/v1/admin/team"} {
		expect(t, a.do(request{method: http.MethodGet, path: path, cookie: lee}), http.StatusForbidden, "password_change_required")
	}

	// The page ticks off the rules as the password is typed.
	checks := []struct {
		plain                 string
		isTemporary, isCommon bool
	}{
		{added.TemporaryPassword, true, false},
		{"qwertyuiop12", false, true},
		{leePassword, false, false},
	}
	for _, tt := range checks {
		rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/first-password/checks", cookie: lee,
			body: map[string]string{"password": tt.plain}})
		expect(t, rec, http.StatusOK, "")
		got := decode[map[string]bool](t, rec)
		if got["is_temporary"] != tt.isTemporary || got["is_common"] != tt.isCommon {
			t.Fatalf("checking %q: %s", tt.plain, rec.Body)
		}
	}

	rec = a.do(request{method: http.MethodPut, path: "/api/v1/admin/first-password", cookie: lee,
		body: map[string]string{"password": added.TemporaryPassword}})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if got := decode[errorBody](t, rec); got.Details["rule"] != "temporary" || got.Details["field"] != "password" {
		t.Fatalf("the temporary password chosen: %+v", got)
	}
	// A database that fails as it is chosen leaves the temporary password to
	// replace, and the session as it was.
	choose := request{method: http.MethodPut, path: "/api/v1/admin/first-password", cookie: lee,
		body: map[string]string{"password": leePassword}}
	t.Run("when the database fails", func(t *testing.T) {
		testsupport.Fail(t, a.db, trail)
		failed(t, a.do(choose))
	})
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: lee})
	if expect(t, rec, http.StatusOK, ""); !decode[session](t, rec).Staff.MustChoosePassword {
		t.Fatalf("after a choice that failed: %s", rec.Body)
	}
	rec = a.do(choose)
	expect(t, rec, http.StatusOK, "")
	if got := decode[session](t, rec); got.Staff.MustChoosePassword || got.Staff.TemporarySetBy != "" || got.Staff.RecentUntil == nil {
		t.Fatalf("after choosing: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/profile/sessions", cookie: lee}), http.StatusOK, "")

	// Once a password of their own is chosen, the temporary one is only a
	// wrong password, and there is no first password left to check or choose.
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/sessions",
		body: map[string]string{"username": "lchen", "password": added.TemporaryPassword}})
	expect(t, rec, http.StatusUnauthorized, "invalid_credentials")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/first-password/checks", cookie: lee,
		body: map[string]string{"password": "copper-meadow-81-kite"}}), http.StatusConflict, "conflict")
	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/admin/first-password", cookie: lee,
		body: map[string]string{"password": "copper-meadow-81-kite"}}), http.StatusConflict, "conflict")
}

// Each route answers only those its group lets through: nobody, a session
// with a temporary password, and each role.
func TestWhoReachesWhat(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	admin := a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	a.member("pmoss", "Pat Moss", models.RoleStaff, patPassword)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	cookies := map[string]*http.Cookie{
		"admin":   a.signIn("sortiz", samPassword, computerUA),
		"billing": a.signIn("lchen", leePassword, computerUA),
		"staff":   a.signIn("pmoss", patPassword, computerUA),
		"viewer":  a.signIn("kpark", kimPassword, computerUA),
	}
	member := fmt.Sprintf("/api/v1/admin/team/%d", admin.ID)

	type route struct{ method, path string }
	tests := []struct {
		route
		// want is each kind of caller's status; a caller left out gets 403.
		want map[string]int
	}{
		{route{http.MethodGet, "/api/v1/admin/session"}, map[string]int{"admin": 200, "billing": 200, "staff": 200, "viewer": 200}},
		{route{http.MethodGet, "/api/v1/admin/profile/sessions"}, map[string]int{"admin": 200, "billing": 200, "staff": 200, "viewer": 200}},
		{route{http.MethodGet, "/api/v1/admin/home"}, map[string]int{"admin": 200, "billing": 200, "staff": 200, "viewer": 200}},
		{route{http.MethodGet, "/api/v1/admin/team"}, map[string]int{"admin": 200, "billing": 200, "viewer": 200}},
		{route{http.MethodGet, "/api/v1/admin/roles"}, map[string]int{"admin": 200, "billing": 200, "viewer": 200}},
		{route{http.MethodPost, "/api/v1/admin/team"}, map[string]int{"admin": 422}},
		{route{http.MethodPatch, member}, map[string]int{"admin": 422}},
		{route{http.MethodDelete, member + "/lock"}, map[string]int{"admin": 200}},
		{route{http.MethodPost, member + "/temporary-password"}, map[string]int{"admin": 403}},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			expect(t, a.do(request{method: tt.method, path: tt.path, body: map[string]any{}}), http.StatusUnauthorized, "unauthorized")
			for who, cookie := range cookies {
				want, ok := tt.want[who]
				if !ok {
					want = http.StatusForbidden
				}
				rec := a.do(request{method: tt.method, path: tt.path, cookie: cookie, body: map[string]any{}})
				if rec.Code != want {
					t.Errorf("%s: %d, want %d: %s", who, rec.Code, want, rec.Body)
				}
				if !ok && want == http.StatusForbidden && !strings.Contains(rec.Body.String(), `"permission"`) {
					t.Errorf("%s: refused without naming the permission: %s", who, rec.Body)
				}
			}
		})
	}
}

// A change that needs the password typed lately asks for it again after
// fifteen minutes, and goes through once it is.
func TestThePasswordAskedForAgain(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	if err := a.db.Model(&models.StaffSession{}).Where("1 = 1").
		Update("recent_auth_at", time.Now().Add(-16*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	add := request{method: http.MethodPost, path: "/api/v1/admin/team", cookie: sam,
		body: map[string]string{"name": "Lee Chen", "username": "lchen", "email": "lee@harborpine.example", "role": models.RoleViewer}}
	expect(t, a.do(add), http.StatusForbidden, "recent_sign_in_required")

	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/sessions/current/confirmations", cookie: sam,
		body: map[string]string{"password": "wrong-but-long-enough"}})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/sessions/current/confirmations", cookie: sam,
		body: map[string]string{"password": samPassword}})
	expect(t, rec, http.StatusCreated, "")
	if until := decode[session](t, rec).Staff.RecentUntil; until == nil || time.Until(*until) < 14*time.Minute {
		t.Fatalf("recent until %v", until)
	}
	expect(t, a.do(add), http.StatusCreated, "")
}

// What a request changes is stamped with its ID and the address it came
// from, for Activity's "From" and for finding it in the log.
func TestTheTrailIsStampedWithTheRequest(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/sessions",
		body: map[string]string{"username": "sortiz", "password": samPassword}, header: map[string]string{"X-Request-ID": "req-7f3a"}})
	expect(t, rec, http.StatusCreated, "")
	var e models.Activity
	if err := a.db.Where("action = ?", "staff.signed_in").First(&e).Error; err != nil {
		t.Fatal(err)
	}
	// httptest's requests come from 192.0.2.1.
	if e.RequestID != "req-7f3a" || e.IPAddress != "192.0.2.1" {
		t.Fatalf("entry from %q with request %q", e.IPAddress, e.RequestID)
	}
}

// The session check reads the session and then its account, once each. A
// database that fails either read answers 500, not the 401 that would sign
// the page out: the session is not known to have ended. The tests that fail
// a later read of either table let the check's own through (Fault.After),
// which this holds to the one read each.
func TestTheSessionCheckWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	session := request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: a.signIn("sortiz", samPassword, computerUA)}
	for _, table := range []string{"staff_sessions", "staff"} {
		t.Run(table, func(t *testing.T) {
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: table})
				failed(t, a.do(session))
			})
			t.Run("read once", func(t *testing.T) {
				testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: table, After: 1})
				expect(t, a.do(session), http.StatusOK, "")
			})
		})
	}
}

// Signing in, signing out and typing the password again are each made whole
// or not at all: a database that fails partway answers 500, sets or clears
// no cookie, and leaves the sessions as they were.
func TestSessionsWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	// Typed a while ago, so that typing it again has something to change.
	if err := a.db.Model(&models.StaffSession{}).Where("1 = 1").
		Update("recent_auth_at", time.Now().Add(-16*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	entries := a.rows(&models.Activity{})

	tests := []struct {
		name  string
		req   request
		fault testsupport.Fault
	}{
		{"signing in", request{method: http.MethodPost, path: "/api/v1/admin/sessions",
			body: map[string]string{"username": "sortiz", "password": samPassword}}, trail},
		{"signing out", request{method: http.MethodDelete, path: "/api/v1/admin/sessions/current", cookie: sam},
			testsupport.Fault{Op: testsupport.Delete, Table: "staff_sessions"}},
		{"typing the password again", request{method: http.MethodPost, path: "/api/v1/admin/sessions/current/confirmations",
			cookie: sam, body: map[string]string{"password": samPassword}},
			testsupport.Fault{Op: testsupport.Update, Table: "staff_sessions"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			rec := a.do(tt.req)
			failed(t, rec)
			if cookies := rec.Result().Cookies(); len(cookies) != 0 {
				t.Fatalf("set %v", cookies)
			}
		})
	}

	// One session, Sam's, still open and still waiting for the password.
	if n := a.rows(&models.StaffSession{}); n != 1 {
		t.Fatalf("%d sessions, want the one there was", n)
	}
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if until := decode[session](t, rec).Staff.RecentUntil; until != nil {
		t.Fatalf("recent until %v, want the password still to be asked for", until)
	}
	if n := a.rows(&models.Activity{}); n != entries {
		t.Fatalf("%d entries on the trail, want the %d there were", n, entries)
	}
	expect(t, a.do(request{method: http.MethodDelete, path: "/api/v1/admin/sessions/current", cookie: sam}), http.StatusNoContent, "")
}

// Signing out ends the session by its cookie, so a database that cannot
// read the session as the request comes in, failing for a moment, still
// sees it ended rather than left working for whoever holds the token.
func TestSigningOutOfASessionThatCannotBeRead(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	t.Run("read failing", func(t *testing.T) {
		testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "staff_sessions"})
		rec := a.do(request{method: http.MethodDelete, path: "/api/v1/admin/sessions/current", cookie: sam})
		expect(t, rec, http.StatusNoContent, "")
		if cleared := sessionCookie(t, rec); cleared.MaxAge >= 0 {
			t.Fatalf("cookie after signing out %+v", cleared)
		}
	})
	if n := a.rows(&models.StaffSession{}); n != 0 {
		t.Fatalf("%d sessions, want the one signed out of gone", n)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: sam}), http.StatusUnauthorized, "unauthorized")
}

// A body that is not an object of the fields asked for is refused before
// anything is looked up or sent, on every route of signing in that takes one.
func TestSessionRoutesRefuseWhatTheyCannotRead(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	tests := []struct {
		name string
		req  request
	}{
		{"typing the password again", request{method: http.MethodPost, path: "/api/v1/admin/sessions/current/confirmations", cookie: sam}},
		{"checking a first password", request{method: http.MethodPost, path: "/api/v1/admin/first-password/checks", cookie: sam}},
		{"choosing a first password", request{method: http.MethodPut, path: "/api/v1/admin/first-password", cookie: sam}},
		{"asking for a reset link", request{method: http.MethodPost, path: "/api/v1/admin/password-resets"}},
		{"reading a reset link", request{method: http.MethodPost, path: "/api/v1/admin/password-resets/checks"}},
		{"using a reset link", request{method: http.MethodPost, path: "/api/v1/admin/password-resets/confirmations"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A password, as each of them takes, but on its own.
			tt.req.body = samPassword
			expect(t, a.do(tt.req), http.StatusUnprocessableEntity, "validation_failed")
		})
	}
	if n := a.rows(&models.Email{}); n != 0 {
		t.Fatalf("%d emails queued", n)
	}
}
