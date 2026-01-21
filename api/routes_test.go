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

package api_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/billcycle/billcycle/api"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/services/staff"
	"github.com/billcycle/billcycle/testsupport"
)

func newRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	d := api.Deps{
		Config: config.Load(),
		Log:    log,
	}
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	d.DB = gdb
	d.Staff = staff.New(gdb, staff.Options{}, log)

	r := gin.New()
	api.RegisterAPI(r, d)
	api.RegisterFallback(r, d)
	return r
}

// TestRouteTable asserts the complete set of routes. A new endpoint needs a
// line here, which is the point: adding a route is a decision someone should
// see in review, including which tier it was registered on.
func TestRouteTable(t *testing.T) {
	want := []string{
		"DELETE /api/v1/admin/profile/sessions",
		"DELETE /api/v1/admin/profile/sessions/:id",
		"DELETE /api/v1/admin/sessions/current",
		"DELETE /api/v1/admin/team/:id/lock",
		"GET /api/v1/admin/business",
		"GET /api/v1/admin/emails",
		"GET /api/v1/admin/emails/:id",
		"GET /api/v1/admin/home",
		"GET /api/v1/admin/profile/sessions",
		"GET /api/v1/admin/roles",
		"GET /api/v1/admin/server",
		"GET /api/v1/admin/session",
		"GET /api/v1/admin/settings",
		"GET /api/v1/admin/setup",
		"GET /api/v1/admin/team",
		"GET /api/v1/business",
		"GET /health",
		"PATCH /api/v1/admin/profile",
		"PATCH /api/v1/admin/settings/general",
		"PATCH /api/v1/admin/settings/mail",
		"PATCH /api/v1/admin/settings/server",
		"PATCH /api/v1/admin/team/:id",
		"POST /api/v1/admin/first-password/checks",
		"POST /api/v1/admin/password-resets",
		"POST /api/v1/admin/password-resets/checks",
		"POST /api/v1/admin/password-resets/confirmations",
		"POST /api/v1/admin/sessions",
		"POST /api/v1/admin/sessions/current/confirmations",
		"POST /api/v1/admin/settings/mail/tests",
		"POST /api/v1/admin/setup",
		"POST /api/v1/admin/setup/checks",
		"POST /api/v1/admin/team",
		"POST /api/v1/admin/team/:id/password-resets",
		"POST /api/v1/admin/team/:id/temporary-password",
		"PUT /api/v1/admin/first-password",
		"PUT /api/v1/admin/profile/password",
	}

	var got []string
	for _, r := range newRouter(t).Routes() {
		// UI routes depend on whether the SPA was built; they are covered by
		// the ui package's own tests.
		if r.Path == "/favicon.ico" || r.Path == "/robots.txt" {
			continue
		}
		got = append(got, r.Method+" "+r.Path)
	}
	sort.Strings(got)

	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("route table changed:\n got: %v\nwant: %v", got, want)
	}
}

func TestHealth(t *testing.T) {
	rec := do(newRouter(t), http.MethodGet, "/health", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Fatalf("health = %d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("/health must never be cached")
	}
}

// Each way the database can be missing is reported as degraded with a 503, so a load
// balancer stops sending customers to a server that cannot answer them, and says
// which way, because a database never configured and one gone away are different
// mornings.
func TestHealthReportsADegradedDatabase(t *testing.T) {
	closed := testsupport.OpenDB(t)
	pool, err := closed.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Close(); err != nil {
		t.Fatal(err)
	}

	for name, tc := range map[string]struct {
		db   *gorm.DB
		want string
	}{
		"none":   {nil, `"database":"not configured"`},
		"closed": {closed, `"database":"unreachable"`},
	} {
		t.Run(name, func(t *testing.T) {
			r := gin.New()
			api.RegisterAPI(r, api.Deps{Config: config.Load(), Log: testsupport.Logger(), DB: tc.db})

			rec := do(r, http.MethodGet, "/health", "")
			if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"status":"degraded"`) ||
				!strings.Contains(rec.Body.String(), tc.want) {
				t.Fatalf("health = %d %s, want 503, degraded and %s", rec.Code, rec.Body, tc.want)
			}
		})
	}
}

func TestUnknownAPIPathIsAJSON404(t *testing.T) {
	rec := do(newRouter(t), http.MethodGet, "/api/v1/nope", "")
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"code":"not_found"`) {
		t.Fatalf("unknown API path must 404 as JSON, got %d %s", rec.Code, rec.Body)
	}
}

func do(r http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}
