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

package middlewares_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/services/staff"
	"github.com/billcycle/billcycle/testsupport"
)

// A guard mounted without RequireStaff in front of it, by a mistake in the
// route groups, refuses everybody rather than letting them through. The
// signed-in cases are the API's own tests (api/v1/admin_session_test.go).
func TestStaffGuardsFailClosed(t *testing.T) {
	svc := staff.New(testsupport.EmptyDB(t), staff.Options{}, testsupport.Logger())
	guards := []struct {
		name  string
		guard gin.HandlerFunc
	}{
		{"RequireChosenPassword", middlewares.RequireChosenPassword()},
		{"RequireTypedCode", middlewares.RequireTypedCode()},
		{"RequireTwoStep", middlewares.RequireTwoStep()},
		{"RequirePermission", middlewares.RequirePermission(staff.SeeSettings)},
		{"RequireRecent", middlewares.RequireRecent(svc)},
	}
	for _, tt := range guards {
		t.Run(tt.name, func(t *testing.T) {
			r := gin.New()
			r.GET("/", tt.guard, func(c *gin.Context) { c.Status(http.StatusTeapot) })
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", w.Code)
			}
		})
	}
}

// The setup routes refuse whenever whether an account exists cannot be told,
// here a database without its tables, rather than letting the request make
// an Admin. The rest is the API's own tests (api/v1/admin_setup_test.go).
func TestRequireSetupIncompleteFailsClosed(t *testing.T) {
	svc := staff.New(testsupport.EmptyDB(t), staff.Options{}, testsupport.Logger())
	r := gin.New()
	r.GET("/", middlewares.RequireSetupIncomplete(svc), func(c *gin.Context) { c.Status(http.StatusTeapot) })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.Code)
	}
}

func TestCookieNames(t *testing.T) {
	tests := []struct {
		secure bool
		want   string
	}{
		{false, "billcycle_admin"},
		{true, "__Host-billcycle_admin"},
	}
	for _, tt := range tests {
		if got := (middlewares.Cookies{Secure: tt.secure}).Name("billcycle_admin"); got != tt.want {
			t.Errorf("Name with Secure %v = %q, want %q", tt.secure, got, tt.want)
		}
	}
}

// Read where no portal session was found, by a route group that lets the
// request through without one, there is nobody: RefuseViewing, mounted so
// by mistake, lets the request on to the guard that asks for a session.
func TestNoCustomerOnTheRequest(t *testing.T) {
	r := gin.New()
	r.GET("/", middlewares.RefuseViewing(), func(c *gin.Context) {
		if p, ok := middlewares.Customer(c); ok || p != nil {
			t.Errorf("Customer = %v, %v on a request without one", p, ok)
		}
		c.Status(http.StatusTeapot)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	if w.Code != http.StatusTeapot {
		t.Fatalf("status = %d, want the handler's", w.Code)
	}
}
