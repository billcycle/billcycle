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
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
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
	// What is not an object of the fields asked for is refused as a whole,
	// for the profile and for the password alike.
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/profile", cookie: lee, body: "Lee Chen"}),
		http.StatusUnprocessableEntity, "validation_failed")
	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/admin/profile/password", cookie: lee, body: leePassword}),
		http.StatusUnprocessableEntity, "validation_failed")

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

// A session left open changes nothing about where password resets go: another
// email address needs the password typed in the last fifteen minutes, as the
// team, the keys and the rest behind it do, and until then a reset is sent
// where it was. A new name alone is saved without it.
func TestAnotherEmailAddressAsksForThePasswordAgain(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	admin := a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	if err := a.db.Model(&models.StaffSession{}).Where("1 = 1").
		Update("recent_auth_at", time.Now().Add(-16*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	entries := a.rows(&models.Activity{})
	kept := func() models.Staff {
		t.Helper()
		var m models.Staff
		if err := a.db.First(&m, admin.ID).Error; err != nil {
			t.Fatal(err)
		}
		return m
	}
	change := request{method: http.MethodPatch, path: "/api/v1/admin/profile", cookie: sam,
		body: map[string]string{"name": "Samantha Ortiz", "email": "samantha@harborpine.example"}}

	expect(t, a.do(change), http.StatusForbidden, "recent_sign_in_required")
	if m := kept(); m.Name != "Sam Ortiz" || m.Email != admin.Email || a.rows(&models.Activity{}) != entries {
		t.Fatalf("refused, and yet %s <%s>, with %d entries on the trail", m.Name, m.Email, a.rows(&models.Activity{}))
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/password-resets",
		body: map[string]string{"username": "sortiz"}}), http.StatusOK, "")
	if _, e := a.resetLink(admin.ID); e.ToAddress != admin.Email {
		t.Fatalf("the reset went to %s, want %s", e.ToAddress, admin.Email)
	}
	emails := a.rows(&models.Email{})

	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/profile", cookie: sam,
		body: map[string]string{"name": "Sam Ortiz-Bell", "email": admin.Email}}), http.StatusOK, "")
	if m := kept(); m.Name != "Sam Ortiz-Bell" {
		t.Fatalf("named %q", m.Name)
	}

	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/sessions/current/confirmations", cookie: sam,
		body: map[string]string{"password": samPassword}}), http.StatusCreated, "")
	expect(t, a.do(change), http.StatusOK, "")
	if m := kept(); m.Name != "Samantha Ortiz" || m.Email != "samantha@harborpine.example" {
		t.Fatalf("kept %s <%s>", m.Name, m.Email)
	}
	if n := a.rows(&models.Email{}); n != emails {
		t.Fatalf("%d emails, want the %d there were: nobody is written to about it", n, emails)
	}
}

// Somebody sees admin's times in the business's zone until they choose
// another, whatever their role: the session says which, wherever they are
// signed in, and a change that says nothing of it leaves it. What the server
// does not know is refused under its name, and the business's own zone, which
// everybody else sees times in, stays what it is.
func TestTheTimeZoneSomebodySeesTimesIn(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("lchen", "Lee Chen", models.RoleViewer, leePassword)
	elsewhere := a.signIn("lchen", leePassword, phoneUA)
	lee := a.signIn("lchen", leePassword, computerUA)
	type zoned struct {
		TimeZone *string `json:"time_zone"`
	}
	said := func(rec *httptest.ResponseRecorder, z *string) string {
		t.Helper()
		expect(t, rec, http.StatusOK, "")
		if z == nil {
			t.Fatalf("no time zone in %s", rec.Body)
		}
		return *z
	}
	session := func(cookie *http.Cookie) string {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: cookie})
		return said(rec, decode[struct {
			Staff zoned `json:"staff"`
		}](t, rec).Staff.TimeZone)
	}
	if got := session(lee); got != "" {
		t.Fatalf("a new account sees times in %q, want the business's", got)
	}

	const name, email = "Lee Chen", "lchen@harborpine.example"
	tests := []struct {
		name string
		body map[string]any
		want string
	}{
		{"another", map[string]any{"name": name, "email": email, "time_zone": "America/Chicago"}, "America/Chicago"},
		{"left out", map[string]any{"name": name, "email": email}, "America/Chicago"},
		{"null, which says nothing either", map[string]any{"name": name, "email": email, "time_zone": nil}, "America/Chicago"},
		{"the business's", map[string]any{"name": name, "email": email, "time_zone": ""}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := a.do(request{method: http.MethodPatch, path: "/api/v1/admin/profile", cookie: lee, body: tt.body})
			if got := said(rec, decode[zoned](t, rec).TimeZone); got != tt.want {
				t.Fatalf("the profile says %q, want %q", got, tt.want)
			}
			if here, there := session(lee), session(elsewhere); here != tt.want || there != tt.want {
				t.Fatalf("the sessions say %q and %q, want %q", here, there, tt.want)
			}
			rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/business", cookie: lee})
			if got := said(rec, decode[zoned](t, rec).TimeZone); got != "UTC" {
				t.Fatalf("the business's is %q", got)
			}
		})
	}

	rec := a.do(request{method: http.MethodPatch, path: "/api/v1/admin/profile", cookie: lee,
		body: map[string]string{"name": name, "email": email, "time_zone": "Central"}})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if got := decode[errorBody](t, rec); got.Details["field"] != "time_zone" ||
		got.Error != "The time zone must be one by its name, such as America/New_York." {
		t.Fatalf("a zone nobody keeps: %+v", got)
	}
}

// The language somebody chose to read admin in is with who is signed in, at
// every place they are, and in what the profile answers; left out, it stays;
// and one BillCycle does not write in is refused under its name.
func TestTheLanguageSomebodyReadsAdminIn(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("lchen", "Lee Chen", models.RoleViewer, leePassword)
	lee := a.signIn("lchen", leePassword, computerUA)
	type worded struct {
		Language *string `json:"language"`
	}
	is := func(l *string, want string) bool { return l != nil && *l == want }
	const name, email = "Lee Chen", "lchen@harborpine.example"
	for _, tt := range []struct {
		name string
		body map[string]any
		want string
	}{
		{"none chosen yet", map[string]any{"name": name, "email": email}, ""},
		{"Japanese", map[string]any{"name": name, "email": email, "language": "ja"}, "ja"},
		{"left out", map[string]any{"name": name, "email": email}, "ja"},
		{"their browser's", map[string]any{"name": name, "email": email, "language": ""}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := a.do(request{method: http.MethodPatch, path: "/api/v1/admin/profile", cookie: lee, body: tt.body})
			expect(t, rec, http.StatusOK, "")
			if !is(decode[worded](t, rec).Language, tt.want) {
				t.Fatalf("the profile says %s, want %q", rec.Body, tt.want)
			}
			rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: lee})
			expect(t, rec, http.StatusOK, "")
			if !is(decode[struct {
				Staff worded `json:"staff"`
			}](t, rec).Staff.Language, tt.want) {
				t.Fatalf("the session says %s, want %q", rec.Body, tt.want)
			}
		})
	}

	rec := a.do(request{method: http.MethodPatch, path: "/api/v1/admin/profile", cookie: lee,
		body: map[string]string{"name": name, "email": email, "language": "sv"}})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if got := decode[errorBody](t, rec); got.Details["field"] != "language" ||
		got.Error != `"sv" is not a language BillCycle writes in.` {
		t.Fatalf("a language it does not write in: %+v", got)
	}
}

// The emails to staff somebody gets are each on until they turn them off,
// and the answer says how both then stand.
func TestTheEmailsToYou(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	lee := a.signIn("lchen", leePassword, computerUA)
	path := "/api/v1/admin/profile/notices"

	rec := a.do(request{method: http.MethodGet, path: path, cookie: lee})
	expect(t, rec, http.StatusOK, "")
	if got := rec.Body.String(); got != `{"quotes":true,"autopay":true}` {
		t.Fatalf("a new account gets %s", got)
	}
	rec = a.do(request{method: http.MethodPut, path: path, cookie: lee, body: map[string]bool{"autopay": true}})
	expect(t, rec, http.StatusOK, "")
	if got := rec.Body.String(); got != `{"quotes":false,"autopay":true}` {
		t.Fatalf("turned %s", got)
	}
	rec = a.do(request{method: http.MethodGet, path: path, cookie: lee})
	if got := rec.Body.String(); got != `{"quotes":false,"autopay":true}` {
		t.Fatalf("kept %s", got)
	}
	expect(t, a.do(request{method: http.MethodPut, path: path, cookie: lee, body: "on"}),
		http.StatusUnprocessableEntity, "validation_failed")
	expect(t, a.do(request{method: http.MethodGet, path: path}), http.StatusUnauthorized, "")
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

// Each change to the profile is made whole or not at all: a database that
// fails partway answers 500, and leaves the name, the password and every
// session as they were.
func TestTheProfileWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	phone := a.signIn("lchen", leePassword, phoneUA)
	lee := a.signIn("lchen", leePassword, computerUA)
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/profile/sessions", cookie: lee})
	expect(t, rec, http.StatusOK, "")
	sessions := decode[struct {
		Items []sessionItem `json:"items"`
	}](t, rec).Items
	if len(sessions) != 2 || sessions[1].Current {
		t.Fatalf("sessions %+v", sessions)
	}
	entries := a.rows(&models.Activity{})

	tests := []struct {
		name  string
		req   request
		fault testsupport.Fault
	}{
		{"changing the name", request{method: http.MethodPatch, path: "/api/v1/admin/profile",
			body: map[string]string{"name": "Lee Chen-Park", "email": "lee@harborpine.example"}}, trail},
		{"changing the password", request{method: http.MethodPut, path: "/api/v1/admin/profile/password",
			body: map[string]string{"current_password": leePassword, "new_password": "copper-harbor-62-elm"}}, trail},
		{"turning the emails to them off", request{method: http.MethodPut, path: "/api/v1/admin/profile/notices",
			body: map[string]bool{}}, testsupport.Fault{Op: testsupport.Update, Table: "staff"}},
		// The session check's own read of the sessions comes first, and is
		// let through.
		{"listing the sessions", request{method: http.MethodGet, path: "/api/v1/admin/profile/sessions"},
			testsupport.Fault{Op: testsupport.Query, Table: "staff_sessions", After: 1}},
		{"signing out everywhere else", request{method: http.MethodDelete, path: "/api/v1/admin/profile/sessions"}, trail},
		{"signing out of another", request{method: http.MethodDelete,
			path: fmt.Sprintf("/api/v1/admin/profile/sessions/%d", sessions[1].ID)},
			testsupport.Fault{Op: testsupport.Delete, Table: "staff_sessions"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			tt.req.cookie = lee
			failed(t, a.do(tt.req))
		})
	}

	var got models.Staff
	if err := a.db.Where("username = ?", "lchen").First(&got).Error; err != nil || got.Name != "Lee Chen" {
		t.Fatalf("named %q (%v)", got.Name, err)
	}
	// Still signed in on the phone, which the password change and signing
	// out everywhere else each ended before failing, and with the password
	// they had.
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: phone}), http.StatusOK, "")
	if n := a.rows(&models.Activity{}); n != entries {
		t.Fatalf("%d entries on the trail, want the %d there were", n, entries)
	}
	a.signIn("lchen", leePassword, computerUA)
}

// The sessions say what each was signed in on, as far as its browser says,
// so that somebody can tell their tablet from their phone from their
// computer in the list. An iPad says Mobile too, and is a tablet; an Android
// tablet is an Android that does not say Mobile; a browser that says nothing
// recognisable is a computer.
func TestSessionsSayWhatTheyWereSignedInOn(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	for _, userAgent := range []string{
		"Mozilla/5.0 (iPad; CPU OS 18_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.2 Mobile/15E148 Safari/604.1",
		"Mozilla/5.0 (Linux; Android 15; SM-X920) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
		"Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36",
		phoneUA,
		"",
	} {
		a.signIn("lchen", leePassword, userAgent)
	}
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/profile/sessions",
		cookie: a.signIn("lchen", leePassword, computerUA)})
	expect(t, rec, http.StatusOK, "")
	var devices []string
	for _, s := range decode[struct {
		Items []sessionItem `json:"items"`
	}](t, rec).Items {
		devices = append(devices, s.Device)
	}
	slices.Sort(devices)
	if want := []string{"computer", "computer", "phone", "phone", "tablet", "tablet"}; !slices.Equal(devices, want) {
		t.Fatalf("devices %v, want %v", devices, want)
	}
}
