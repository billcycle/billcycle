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
	"github.com/billcycle/billcycle/services/portal"
)

// A role's guard mounted without RequireCustomer in front of it, by a mistake
// in the route groups, refuses everybody rather than letting them through.
// What each role is allowed is the API's own test
// (api/v1/portal_roles_test.go).
func TestTheRolesGuardFailsClosed(t *testing.T) {
	r := gin.New()
	r.GET("/", middlewares.RequireCan(portal.SeeInvoices), func(c *gin.Context) { c.Status(http.StatusTeapot) })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}
