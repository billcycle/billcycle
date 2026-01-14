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
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
)

type settingBody struct {
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	Value    any      `json:"value"`
	Default  any      `json:"default"`
	Secret   bool     `json:"secret"`
	Set      bool     `json:"set"`
	Recent   bool     `json:"recent"`
	Choices  []string `json:"choices"`
	Required bool     `json:"required"`
	Pinned   string   `json:"pinned"`
	Changed  *struct {
		At string `json:"at"`
		By string `json:"by"`
	} `json:"changed"`
}

type settingsBody struct {
	Sections []struct {
		Name     string        `json:"name"`
		Settings []settingBody `json:"settings"`
	} `json:"sections"`
}

// setting is one setting of a view, by whole name.
func (b settingsBody) setting(t *testing.T, section, name string) settingBody {
	t.Helper()
	for _, s := range b.Sections {
		for _, set := range s.Settings {
			if s.Name == section && set.Name == name {
				return set
			}
		}
	}
	t.Fatalf("no setting %s.%s", section, name)
	return settingBody{}
}

func TestReadingTheSettings(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("kim", "Kim Diaz", models.RoleViewer, kimPassword)
	a.member("pat", "Pat Lee", models.RoleStaff, patPassword)

	// Whoever may see settings sees every one.
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings", cookie: a.signIn("kim", kimPassword, computerUA)})
	expect(t, rec, http.StatusOK, "")
	view := decode[settingsBody](t, rec)
	if len(view.Sections) != 3 || view.Sections[0].Name != "general" || view.Sections[1].Name != "mail" ||
		view.Sections[2].Name != "server" {
		t.Fatalf("sections: %s", rec.Body)
	}
	name := view.setting(t, "general", "business_name")
	if name.Kind != "text" || name.Value != "" || !name.Required || name.Changed != nil || name.Choices != nil {
		t.Fatalf("business_name: %+v", name)
	}
	if zone := view.setting(t, "general", "time_zone"); zone.Value != "UTC" || zone.Default != "UTC" {
		t.Fatalf("time_zone: %+v", zone)
	}
	if c := view.setting(t, "general", "currency").Choices; len(c) == 0 || c[0] != "USD" {
		t.Fatalf("currency choices: %v", c)
	}
	// A secret is never sent, only whether there is one; the server and the
	// password are marked as asking for the password typed lately.
	if pw := view.setting(t, "mail", "smtp_password"); !pw.Secret || pw.Set || pw.Value != nil || pw.Default != nil || !pw.Recent {
		t.Fatalf("smtp_password: %+v", pw)
	}
	if host := view.setting(t, "mail", "smtp_host"); host.Secret || !host.Recent || host.Value != "" {
		t.Fatalf("smtp_host: %+v", host)
	}
	if port := view.setting(t, "mail", "smtp_port"); port.Value != float64(587) || port.Recent {
		t.Fatalf("smtp_port: %+v", port)
	}

	// Staff may not, and nobody signed in may not either.
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings", cookie: a.signIn("pat", patPassword, computerUA)}),
		http.StatusForbidden, "forbidden")
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings"}), http.StatusUnauthorized, "unauthorized")
}

func TestChangingGeneral(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleBilling, samPassword)
	a.member("kim", "Kim Diaz", models.RoleViewer, kimPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	path := "/api/v1/admin/settings/general"

	rec := a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: map[string]any{
		"business_name": " Fjord Works ", "time_zone": "America/New_York", "website": "https://fjord.example/",
		"phone": "",
	}})
	expect(t, rec, http.StatusOK, "")
	saved := decode[struct {
		Changed  []string     `json:"changed"`
		Settings settingsBody `json:"settings"`
	}](t, rec)
	if len(saved.Changed) != 3 || saved.Changed[0] != "business_name" || saved.Changed[2] != "time_zone" {
		t.Fatalf("changed: %s", rec.Body)
	}
	name := saved.Settings.setting(t, "general", "business_name")
	if name.Value != "Fjord Works" || name.Changed == nil || name.Changed.By != "Sam Ortiz" || name.Changed.At == "" {
		t.Fatalf("business_name: %+v", name)
	}
	if got := saved.Settings.setting(t, "general", "website").Value; got != "fjord.example" {
		t.Fatalf("website kept as %v", got)
	}
	if a.settings.Current().General.TimeZone != "America/New_York" {
		t.Fatal("the time zone the server goes by did not change")
	}

	// Sent again, nothing changes.
	rec = a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: map[string]any{"business_name": "Fjord Works"}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Changed []string `json:"changed"`
	}](t, rec); got.Changed == nil || len(got.Changed) != 0 {
		t.Fatalf("an unchanged save: %s", rec.Body)
	}

	tests := []struct {
		name    string
		body    any
		setting string
	}{
		{"emptying the business name", map[string]any{"business_name": ""}, "business_name"},
		{"a time zone that is not one", map[string]any{"time_zone": "Mars/Olympus"}, "time_zone"},
		{"a setting that is not one", map[string]any{"colour": "blue"}, "colour"},
		{"a number for text", map[string]any{"phone": 5}, "phone"},
		{"one currency to choose from", map[string]any{"customers_choose_currency": true}, "currencies_offered"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: tt.body})
			expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
			if got := decode[errorBody](t, rec).Details["setting"]; got != tt.setting {
				t.Fatalf("named %v, want %s", got, tt.setting)
			}
		})
	}
	// What is not an object of settings is refused as a whole.
	expect(t, a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: []string{"business_name"}}),
		http.StatusUnprocessableEntity, "validation_failed")

	// A Viewer may read them, not change them.
	expect(t, a.do(request{method: http.MethodPatch, path: path, cookie: a.signIn("kim", kimPassword, computerUA),
		body: map[string]any{"phone": "1"}}), http.StatusForbidden, "forbidden")
}

// Sending mail is an Admin's, as it decides where every email goes, and its
// server and password ask for the password typed lately.
func TestChangingMail(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	path := "/api/v1/admin/settings/mail"
	server := map[string]any{
		"smtp_host": "mail.fjord.example", "smtp_username": "billing@fjord.example", "smtp_password": "correct horse battery",
	}

	// Signed in a moment ago, the password counts as typed lately.
	rec := a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: server})
	expect(t, rec, http.StatusOK, "")
	saved := decode[struct {
		Changed  []string     `json:"changed"`
		Cleared  []string     `json:"cleared"`
		Settings settingsBody `json:"settings"`
	}](t, rec)
	if len(saved.Changed) != 3 || saved.Cleared == nil || len(saved.Cleared) != 0 {
		t.Fatalf("saved: %s", rec.Body)
	}
	if pw := saved.Settings.setting(t, "mail", "smtp_password"); !pw.Set || pw.Value != nil || pw.Changed == nil {
		t.Fatalf("smtp_password: %+v", pw)
	}
	if strings.Contains(rec.Body.String(), "correct horse") {
		t.Fatal("the password was sent back")
	}
	if a.settings.Current().Mail.SMTPPassword != "correct horse battery" {
		t.Fatal("the password the server goes by did not change")
	}

	// Fifteen minutes on, who mail is from still changes, the server does
	// not until the password is typed again.
	if err := a.db.Model(&models.StaffSession{}).Where("1 = 1").
		Update("recent_auth_at", time.Now().Add(-16*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	expect(t, a.do(request{method: http.MethodPatch, path: path, cookie: sam,
		body: map[string]any{"from_name": "Fjord Works Billing", "smtp_password": nil}}), http.StatusOK, "")
	moved := request{method: http.MethodPatch, path: path, cookie: sam,
		body: map[string]any{"smtp_host": "smtp.example.com", "smtp_password": "a new one"}}
	expect(t, a.do(moved), http.StatusForbidden, "recent_sign_in_required")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/sessions/current/confirmations", cookie: sam,
		body: map[string]string{"password": samPassword}}), http.StatusCreated, "")
	expect(t, a.do(moved), http.StatusOK, "")

	// Moved to a relay that needs no sign-in, the password goes with the
	// server it was typed for, and the answer says so.
	rec = a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: map[string]any{
		"smtp_host": "localhost", "smtp_port": 25, "smtp_security": "none", "smtp_username": "",
	}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Cleared []string `json:"cleared"`
	}](t, rec).Cleared; len(got) != 1 || got[0] != "smtp_password" {
		t.Fatalf("cleared: %s", rec.Body)
	}

	// Billing may change the business's details, not where its mail goes.
	expect(t, a.do(request{method: http.MethodPatch, path: path, cookie: a.signIn("lchen", leePassword, computerUA),
		body: map[string]any{"from_name": "Lee"}}), http.StatusForbidden, "forbidden")
}
