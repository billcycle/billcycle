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
	"github.com/billcycle/billcycle/testsupport"
)

type homeBody struct {
	BusinessName string `json:"business_name"`
	Currency     string `json:"currency"`
	TimeZone     string `json:"time_zone"`
	Setup        struct {
		Business bool   `json:"business"`
		Mail     bool   `json:"mail"`
		From     string `json:"from"`
		Tested   bool   `json:"tested"`
		Team     int    `json:"team"`
	} `json:"setup"`
}

// Home says how far setting BillCycle up has come, each step done as it is
// taken on the settings pages. Mail goes to the log here, as in development,
// so that a test goes through without a mail server.
func TestHome(t *testing.T) {
	a := newAPIFor(t, config.Config{App: config.AppConfig{PublicURL: "http://localhost:8080", MailSender: config.MailLog}})
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	home := func() homeBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/home", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[homeBody](t, rec)
	}

	// The first start: the first Admin, and nothing else. Mail has no
	// address to send from yet.
	h := home()
	if s := h.Setup; h.BusinessName != "" || h.Currency != "USD" || h.TimeZone != "UTC" ||
		s.Business || s.Mail || s.From != "" || s.Tested || s.Team != 1 {
		t.Fatalf("at the first start: %+v", h)
	}

	// The business, which mail is from until Sending mail says otherwise.
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/general", cookie: sam,
		body: map[string]any{
			"business_name": "Fjord Works", "billing_email": "billing@fjord.example", "time_zone": "America/New_York",
		}}), http.StatusOK, "")
	h = home()
	if s := h.Setup; h.BusinessName != "Fjord Works" || h.TimeZone != "America/New_York" ||
		!s.Business || !s.Mail || s.From != "billing@fjord.example" || s.Tested {
		t.Fatalf("with the business: %+v", h)
	}

	// A test that goes through.
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/settings/mail/tests", cookie: sam,
		body: map[string]any{"to": "sam@fjord.example", "settings": map[string]any{}}}), http.StatusOK, "")
	if s := home().Setup; !s.Tested {
		t.Fatalf("after a test: %+v", s)
	}

	// Somebody else to sign in, and somebody turned off, who is not counted.
	a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	gone := a.member("pmoss", "Pat Moss", models.RoleStaff, patPassword)
	if err := a.db.Model(gone).Update("disabled", true).Error; err != nil {
		t.Fatal(err)
	}
	if s := home().Setup; s.Team != 2 {
		t.Fatalf("with the team: %+v", s)
	}
}

// Home is read whole or not at all: a database that fails answers 500 rather
// than a page that says less has been done than has.
func TestHomeWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	tests := []struct {
		name  string
		fault testsupport.Fault
	}{
		{"the last test of mail", testsupport.Fault{Op: testsupport.Query, Table: "activity"}},
		// The session check's own read of staff comes first, and is let
		// through.
		{"the team", testsupport.Fault{Op: testsupport.Query, Table: "staff", After: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			failed(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/home", cookie: sam}))
		})
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/home", cookie: sam}), http.StatusOK, "")
}
