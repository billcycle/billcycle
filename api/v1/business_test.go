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

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
)

type businessBody struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Phone   string `json:"phone"`
	Version string `json:"version"`
	Site    string `json:"site"`
}

// The foot of every page asks for the business's name and how to reach it,
// and the version running, with no credential: the site's pages ask the
// site's API and admin's pages admin's, and both say the same. Before setup
// names the business there is only the version to show, and the address
// customers sign in at.
func TestBusiness(t *testing.T) {
	a := newAPIFor(t, config.Config{App: config.AppConfig{
		PublicURL: "http://localhost:8080", MailSender: config.MailLog, Version: "0.1.0",
	}})
	facts := func(path string) businessBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: path})
		expect(t, rec, http.StatusOK, "")
		return decode[businessBody](t, rec)
	}

	for _, path := range []string{"/api/v1/business", "/api/v1/admin/business"} {
		if got, want := facts(path), (businessBody{Version: "0.1.0", Site: "localhost:8080"}); got != want {
			t.Fatalf("GET %s before setup = %+v, want %+v", path, got, want)
		}
	}

	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/general", cookie: sam,
		body: map[string]any{
			"business_name": "Larkspur Studio", "billing_email": "accounts@larkspur.example",
			"phone": "(802) 555-0188", "time_zone": "America/New_York",
		}}), http.StatusOK, "")
	want := businessBody{
		Name: "Larkspur Studio", Email: "accounts@larkspur.example", Phone: "(802) 555-0188", Version: "0.1.0",
		Site: "localhost:8080",
	}
	for _, path := range []string{"/api/v1/business", "/api/v1/admin/business"} {
		if got := facts(path); got != want {
			t.Fatalf("GET %s once named = %+v, want %+v", path, got, want)
		}
	}
}
