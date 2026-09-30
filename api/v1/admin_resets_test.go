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
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// resetLink is the link in the reset email queued last for staffID, opened
// as the worker would open it, and the email.
func (a *api) resetLink(staffID uint64) (string, models.Email) {
	a.t.Helper()
	var e models.Email
	if err := a.db.Where("staff_id = ? AND template = ?", staffID, "password_reset").Order("id DESC").First(&e).Error; err != nil {
		a.t.Fatal(err)
	}
	raw, err := a.keys.OpenParams(e.ParamsSealed)
	if err != nil {
		a.t.Fatal(err)
	}
	var params map[string]any
	if err := json.Unmarshal(raw, &params); err != nil {
		a.t.Fatal(err)
	}
	link, _ := params["link"].(string)
	return link, e
}

func TestForgettingAPassword(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	lee := a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	old := a.signIn("lchen", leePassword, phoneUA)

	// The same answer for an account and for a username nobody has.
	for _, username := range []string{"LChen", "nobody"} {
		rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/password-resets", body: map[string]string{"username": username}})
		expect(t, rec, http.StatusOK, "")
		if got := strings.TrimSpace(rec.Body.String()); got != `{"minutes":15}` {
			t.Fatalf("for %s: %s", username, got)
		}
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/password-resets",
		body: map[string]string{"username": " "}}), http.StatusUnprocessableEntity, "validation_failed")

	// One email, to Lee, that is not sent once its link has run out; the
	// link opens admin's reset page, with the token after the "#".
	var queued int64
	if err := a.db.Model(&models.Email{}).Count(&queued).Error; err != nil || queued != 1 {
		t.Fatalf("%d emails queued (%v)", queued, err)
	}
	link, email := a.resetLink(lee.ID)
	page, token, _ := strings.Cut(link, "#")
	// The link was made a moment before the email was queued.
	if page != "http://localhost:8080/admin/reset" || len(token) != 43 || email.ToAddress != "lchen@harborpine.example" ||
		email.Subject != "Choose a new password for BillCycle" || email.ExpiresAt == nil ||
		email.ExpiresAt.Sub(email.CreatedAt) > 15*time.Minute || email.ExpiresAt.Sub(email.CreatedAt) < 15*time.Minute-time.Second {
		t.Fatalf("queued %s for %+v", link, email)
	}

	// The page it opens says whose password it chooses.
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/password-resets/checks",
		body: map[string]string{"token": token, "password": "qwertyuiop12"}})
	expect(t, rec, http.StatusOK, "")
	check := decode[struct {
		Name           string    `json:"name"`
		Username       string    `json:"username"`
		Role           string    `json:"role"`
		ExpiresAt      time.Time `json:"expires_at"`
		PasswordLength int       `json:"password_length"`
		RefuseCommon   bool      `json:"refuse_common"`
		IsCommon       bool      `json:"is_common"`
	}](t, rec)
	if check.Name != "Lee Chen" || check.Username != "lchen" || check.Role != models.RoleBilling ||
		!check.ExpiresAt.Equal(*email.ExpiresAt) || check.PasswordLength != 12 || !check.RefuseCommon || !check.IsCommon {
		t.Fatalf("checked: %s", rec.Body)
	}

	confirm := request{method: http.MethodPost, path: "/api/v1/admin/password-resets/confirmations",
		body: map[string]string{"token": token, "password": "copper-meadow-81-kite"}}
	rec = a.do(confirm)
	expect(t, rec, http.StatusOK, "")
	if got := strings.TrimSpace(rec.Body.String()); got != `{"username":"lchen"}` {
		t.Fatalf("reset: %s", got)
	}
	// Signed out where they were, and in with the password just chosen.
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: old}), http.StatusUnauthorized, "")
	a.signIn("lchen", "copper-meadow-81-kite", computerUA)

	// It works once.
	expect(t, a.do(confirm), http.StatusGone, "reset_link_expired")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/password-resets/checks",
		body: map[string]string{"token": "made-up"}}), http.StatusGone, "reset_link_expired")
}

func TestSendingAResetLinkFromTeam(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	admin := a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	lee := a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	path := fmt.Sprintf("/api/v1/admin/team/%d/password-resets", lee.ID)

	rec := a.do(request{method: http.MethodPost, path: path, cookie: sam})
	expect(t, rec, http.StatusCreated, "")
	sent := decode[struct {
		Member struct {
			ID uint64 `json:"id"`
		} `json:"member"`
		SentTo  string `json:"sent_to"`
		Minutes int    `json:"minutes"`
	}](t, rec)
	if sent.Member.ID != lee.ID || sent.SentTo != "lchen@harborpine.example" || sent.Minutes != 15 {
		t.Fatalf("sent: %s", rec.Body)
	}
	if link, _ := a.resetLink(lee.ID); !strings.HasPrefix(link, "http://localhost:8080/admin/reset#") {
		t.Fatalf("link %s", link)
	}

	// Only those who may reset passwords, and not their own.
	expect(t, a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/team/%d/password-resets", admin.ID),
		cookie: sam}), http.StatusForbidden, "forbidden")
	expect(t, a.do(request{method: http.MethodPost, path: path, cookie: a.signIn("lchen", leePassword, computerUA)}),
		http.StatusForbidden, "forbidden")
}

// A reset link is made with its email or not at all, and spent whole or not
// at all: a database that fails partway answers 500, leaves no link without
// the email that carries it, and leaves a link it could not spend working.
func TestResetsWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	lee := a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	ask := request{method: http.MethodPost, path: "/api/v1/admin/password-resets", body: map[string]string{"username": "lchen"}}

	t.Run("asking for a link", func(t *testing.T) {
		testsupport.Fail(t, a.db, trail)
		failed(t, a.do(ask))
	})
	if links, emails := a.rows(&models.PasswordReset{}), a.rows(&models.Email{}); links != 0 || emails != 0 {
		t.Fatalf("%d reset links and %d emails left by a request that failed", links, emails)
	}

	expect(t, a.do(ask), http.StatusOK, "")
	link, _ := a.resetLink(lee.ID)
	_, token, _ := strings.Cut(link, "#")
	check := request{method: http.MethodPost, path: "/api/v1/admin/password-resets/checks", body: map[string]string{"token": token}}
	use := request{method: http.MethodPost, path: "/api/v1/admin/password-resets/confirmations",
		body: map[string]string{"token": token, "password": "copper-meadow-81-kite"}}
	t.Run("reading the link", func(t *testing.T) {
		testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "password_resets"})
		failed(t, a.do(check))
	})
	t.Run("spending the link", func(t *testing.T) {
		testsupport.Fail(t, a.db, trail)
		failed(t, a.do(use))
	})

	// The password it would have replaced still signs in, and the link still
	// works, once.
	a.signIn("lchen", leePassword, computerUA)
	expect(t, a.do(check), http.StatusOK, "")
	expect(t, a.do(use), http.StatusOK, "")
	a.signIn("lchen", "copper-meadow-81-kite", computerUA)
}
