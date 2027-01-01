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
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/password"
	"github.com/billcycle/billcycle/services/settings"
)

// Staff sign-in is an Admin's, as it guards every account, and each of its
// settings asks for the password typed lately. Billing reads it, and may not
// change it.
func TestChangingStaffSignIn(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	path := "/api/v1/admin/settings/signin"
	type savedBody struct {
		Changed  []string     `json:"changed"`
		Settings settingsBody `json:"settings"`
	}

	// Signed in a moment ago, the password counts as typed lately.
	rec := a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: map[string]any{
		"password_length": 16, "lock_tries": 3, "session_lasts": "8h",
	}})
	expect(t, rec, http.StatusOK, "")
	saved := decode[savedBody](t, rec)
	if strings.Join(saved.Changed, ",") != "password_length,lock_tries,session_lasts" {
		t.Fatalf("changed: %s", rec.Body)
	}
	if length := saved.Settings.setting(t, "signin", "password_length"); length.Value != float64(16) ||
		length.Default != float64(12) || !length.Recent || length.Changed == nil || length.Changed.By != "Sam Ortiz" {
		t.Fatalf("password_length: %+v", length)
	}
	if got := a.settings.Current().SignIn; got.PasswordLength != 16 || got.LockTries != 3 || got.SessionLasts != 8*time.Hour {
		t.Fatalf("the server goes by %+v", got)
	}

	// A number out of its bounds, or a length not offered, is refused,
	// naming it.
	for _, tt := range []struct {
		body    map[string]any
		setting string
	}{
		{map[string]any{"lock_minutes": 0}, "lock_minutes"},
		{map[string]any{"password_length": 8}, "password_length"},
		{map[string]any{"idle_after": "2h"}, "idle_after"},
	} {
		rec := a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: tt.body})
		expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
		if got := decode[errorBody](t, rec).Details["setting"]; got != tt.setting {
			t.Fatalf("%v named %v, want %s", tt.body, got, tt.setting)
		}
	}

	// Fifteen minutes on, nothing here changes until the password is typed
	// again.
	if err := a.db.Model(&models.StaffSession{}).Where("1 = 1").
		Update("recent_auth_at", time.Now().Add(-16*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	later := request{method: http.MethodPatch, path: path, cookie: sam, body: map[string]any{"refuse_common": false}}
	expect(t, a.do(later), http.StatusForbidden, "recent_sign_in_required")
	if !a.settings.Current().SignIn.RefuseCommon {
		t.Fatal("common passwords are allowed without the password typed again")
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/sessions/current/confirmations", cookie: sam,
		body: map[string]string{"password": samPassword}}), http.StatusCreated, "")
	expect(t, a.do(later), http.StatusOK, "")

	// The Activity page has each change, with what it was.
	var entry models.Activity
	if err := a.db.Where("action = ?", settings.ActionChanged).Order("id DESC").First(&entry).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(entry.Details, `"section":"signin"`) || !strings.Contains(entry.Details, `"setting":"refuse_common"`) {
		t.Fatalf("the last change recorded: %s", entry.Details)
	}

	// Billing sees how staff sign in, and may not change it.
	lee := a.signIn("lchen", leePassword, computerUA)
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings", cookie: lee})
	expect(t, rec, http.StatusOK, "")
	if common := decode[settingsBody](t, rec).setting(t, "signin", "refuse_common"); common.Value != false || !common.Recent {
		t.Fatalf("refuse_common: %+v", common)
	}
	expect(t, a.do(request{method: http.MethodPatch, path: path, cookie: lee, body: map[string]any{"lock_tries": 10}}),
		http.StatusForbidden, "forbidden")
}

// A password is chosen to the rules as they are saved, which the session and
// a reset link's page say: a longer least length refuses a shorter one, and
// with common passwords allowed, one is neither ticked off nor refused.
func TestStaffPasswordsFollowStaffSignIn(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	lee := a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/signin", cookie: sam,
		body: map[string]any{"password_length": 22, "refuse_common": false}}), http.StatusOK, "")

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if rules := decode[session](t, rec).Rules; rules["password_length"] != float64(22) || rules["refuse_common"] != false {
		t.Fatalf("rules %v", rules)
	}

	// Lee's password, chosen before, signs in still; a new one is held to
	// the rules saved.
	old := a.signIn("lchen", leePassword, phoneUA)
	change := func(next string) request {
		return request{method: http.MethodPut, path: "/api/v1/admin/profile/password", cookie: old,
			body: map[string]string{"current_password": leePassword, "new_password": next}}
	}
	rec = a.do(change("quiet-harbor-maple-88"))
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if got := decode[errorBody](t, rec); got.Error != "A password needs at least 22 characters." || got.Details["rule"] != "length" {
		t.Fatalf("a short password: %s", rec.Body)
	}

	// A reset link's page says the rules, and ticks off no common password.
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/password-resets",
		body: map[string]string{"username": "lchen"}}), http.StatusOK, "")
	link, _ := a.resetLink(lee.ID)
	_, token, _ := strings.Cut(link, "#")
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/password-resets/checks",
		body: map[string]string{"token": token, "password": "12345678912345678912345678"}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[map[string]any](t, rec); got["password_length"] != float64(22) || got["refuse_common"] != false ||
		got["is_common"] != false {
		t.Fatalf("checked: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/password-resets/confirmations",
		body: map[string]string{"token": token, "password": "12345678912345678912345678"}}), http.StatusOK, "")
	a.signIn("lchen", "12345678912345678912345678", phoneUA)
}

// Wrong passwords lock an account as Staff sign-in says, and each answer says
// the lock, for the sign-in page.
func TestTheLockFollowsStaffSignIn(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/signin", cookie: sam,
		body: map[string]any{"lock_tries": 3, "lock_minutes": 60}}), http.StatusOK, "")

	wrong := request{method: http.MethodPost, path: "/api/v1/admin/sessions",
		body: map[string]string{"username": "lchen", "password": "wrong-but-long-enough"}}
	for range 2 {
		rec := a.do(wrong)
		expect(t, rec, http.StatusUnauthorized, "invalid_credentials")
		if got := decode[errorBody](t, rec).Details; got["tries"] != float64(3) || got["minutes"] != float64(60) {
			t.Fatalf("a wrong password: %s", rec.Body)
		}
	}
	rec := a.do(wrong)
	expect(t, rec, http.StatusLocked, "account_locked")
	if got := decode[errorBody](t, rec); got.Details["tries"] != float64(3) ||
		got.Error != "This account is locked for now: 3 wrong passwords were typed in a row." {
		t.Fatalf("the third: %s", rec.Body)
	}
	var lee models.Staff
	if err := a.db.Where("username = ?", "lchen").First(&lee).Error; err != nil {
		t.Fatal(err)
	}
	if lee.LockedUntil == nil || time.Until(*lee.LockedUntil) < 59*time.Minute {
		t.Fatalf("locked until %v", lee.LockedUntil)
	}
}

// How long a session lasts is Staff sign-in's: a session begun after a change
// has a cookie as long, the session's answer says both lengths, and a shorter
// time unused ends a session already open at its next request. A reset link
// works as long as the settings say when it is sent, which the answers say.
func TestSessionsFollowStaffSignIn(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	lee := a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	open := a.signIn("lchen", leePassword, computerUA)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/signin", cookie: sam, body: map[string]any{
		"idle_after": "30m", "session_lasts": "8h", "reset_link_lasts": "1h",
	}}), http.StatusOK, "")

	phone := a.signIn("lchen", leePassword, phoneUA)
	if phone.MaxAge != 8*60*60 {
		t.Fatalf("a session begun now has a cookie of %d seconds", phone.MaxAge)
	}
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: phone})
	expect(t, rec, http.StatusOK, "")
	if rules := decode[session](t, rec).Rules; rules["idle_minutes"] != float64(30) || rules["session_minutes"] != float64(8*60) {
		t.Fatalf("rules %v", rules)
	}

	// Unused for 31 minutes, the session begun before the change ends.
	if err := a.db.Model(&models.StaffSession{}).Where("staff_id = ? AND user_agent = ?", lee.ID, computerUA).
		Update("last_seen_at", time.Now().Add(-31*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: open}),
		http.StatusUnauthorized, "unauthorized")

	// Both ways of sending a reset link say the hour.
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/password-resets",
		body: map[string]string{"username": "lchen"}})
	expect(t, rec, http.StatusOK, "")
	if got := strings.TrimSpace(rec.Body.String()); got != `{"minutes":60}` {
		t.Fatalf("asked for: %s", got)
	}
	rec = a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/team/%d/password-resets", lee.ID),
		cookie: sam})
	expect(t, rec, http.StatusCreated, "")
	if got := decode[map[string]any](t, rec)["minutes"]; got != float64(60) {
		t.Fatalf("sent from Team: %s", rec.Body)
	}
	if _, email := a.resetLink(lee.ID); email.ExpiresAt == nil || time.Until(*email.ExpiresAt) < 59*time.Minute {
		t.Fatalf("the email goes at %v", email.ExpiresAt)
	}
}

// Staff sign-in is staff's alone: with it asking for longer passwords,
// allowing common ones and locking sooner and for longer, a customer still
// chooses a password to the portal's own rules, and is locked after the
// portal's own count, for its own time.
func TestCustomersKeepTheirOwnSignIn(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	cookie := a.harborPineSignedIn(sam)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/signin", cookie: sam, body: map[string]any{
		"password_length": 20, "refuse_common": false, "lock_tries": 3, "lock_minutes": 60,
	}}), http.StatusOK, "")

	choose := func(plain string) request {
		return request{method: http.MethodPut, path: "/api/v1/portal/signing-in/password", cookie: cookie,
			body: map[string]string{"password": plain}}
	}
	expect(t, a.do(choose("qwertyuiop12")), http.StatusUnprocessableEntity, "validation_failed")
	expect(t, a.do(choose("harbor-pine-14")), http.StatusOK, "")

	wrong := request{method: http.MethodPost, path: "/api/v1/portal/sessions",
		body: map[string]string{"email": "billing@harborpine.example", "password": "harbor-pine-back-door"}}
	for range password.FailuresToLock - 1 {
		expect(t, a.do(wrong), http.StatusUnauthorized, "invalid_credentials")
	}
	expect(t, a.do(wrong), http.StatusLocked, "account_locked")
	var dana models.Person
	if err := a.db.Where("email_key = ?", "billing@harborpine.example").First(&dana).Error; err != nil {
		t.Fatal(err)
	}
	if dana.LockedUntil == nil || time.Until(*dana.LockedUntil) > password.LockFor {
		t.Fatalf("locked until %v", dana.LockedUntil)
	}
}
