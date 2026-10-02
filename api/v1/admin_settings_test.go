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
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/testsupport"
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
	Health      map[string]string `json:"health"`
	DebugEndsAt *time.Time        `json:"debug_ends_at"`
	Online      bool              `json:"online"`
	Expiring    []expiringBody    `json:"expiring"`
	Paying      *payingBody       `json:"paying"`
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
	var names []string
	for _, s := range view.Sections {
		names = append(names, s.Name)
	}
	if want := []string{
		"general", "branding", "invoicing", "taxes", "payments", "stripe", "paypal", "autopay", "late_fees", "portal",
		"mail", "signin", "server",
	}; !slices.Equal(names, want) {
		t.Fatalf("sections %v, want %v", names, want)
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
	// A whole number taken from a few is sent as a number, and offered as
	// text, as every choice is.
	if terms := view.setting(t, "invoicing", "payment_terms"); terms.Kind != "integer" || terms.Value != float64(30) ||
		!slices.Equal(terms.Choices, []string{"0", "7", "15", "30", "45", "60"}) {
		t.Fatalf("payment_terms: %+v", terms)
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

// How the server logs is an Admin's alone. Debug logging says when it ends,
// a while after it was chosen.
func TestChangingTheServer(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("lee", "Lee Chen", models.RoleBilling, leePassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	path := "/api/v1/admin/settings/server"
	type savedBody struct {
		Changed  []string     `json:"changed"`
		Settings settingsBody `json:"settings"`
	}

	rec := a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: map[string]any{
		"log_level": "debug", "debug_for": "24h",
	}})
	expect(t, rec, http.StatusOK, "")
	saved := decode[savedBody](t, rec)
	if strings.Join(saved.Changed, ",") != "log_level,debug_for" {
		t.Fatalf("changed: %s", rec.Body)
	}
	level := saved.Settings.setting(t, "server", "log_level")
	if level.Changed == nil || level.Changed.By != "Sam Ortiz" {
		t.Fatalf("log_level: %+v", level)
	}
	chosen, err := time.Parse(time.RFC3339Nano, level.Changed.At)
	if err != nil {
		t.Fatal(err)
	}
	if ends := saved.Settings.DebugEndsAt; ends == nil || !ends.Equal(chosen.Add(24*time.Hour)) {
		t.Fatalf("debug ends at %v, want a day after %v", ends, chosen)
	}
	if got := a.settings.Current().Server.Level(); got != slog.LevelDebug {
		t.Fatalf("the server logs at %s", got)
	}

	// Until it is changed, it has no end; nor has any other level.
	for _, body := range []map[string]any{{"debug_for": "until_changed"}, {"log_level": "warn"}} {
		rec = a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: body})
		expect(t, rec, http.StatusOK, "")
		if ends := decode[savedBody](t, rec).Settings.DebugEndsAt; ends != nil {
			t.Fatalf("after %v, debug ends at %v", body, ends)
		}
	}

	tests := []struct {
		name    string
		body    any
		setting string
	}{
		{"a level that is not one", map[string]any{"log_level": "loud"}, "log_level"},
		{"a length that is not one", map[string]any{"debug_for": "forever"}, "debug_for"},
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

	// Billing may read them, not change them.
	expect(t, a.do(request{method: http.MethodPatch, path: path, cookie: a.signIn("lee", leePassword, computerUA),
		body: map[string]any{"log_level": "debug"}}), http.StatusForbidden, "forbidden")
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

// mailTestBody is the answer to a test of Sending mail.
type mailTestBody struct {
	Sent    bool   `json:"sent"`
	Server  string `json:"server"`
	Log     bool   `json:"log"`
	Reply   string `json:"reply"`
	Problem string `json:"problem"`
	Setting string `json:"setting"`
	TookMS  *int64 `json:"took_ms"`
}

// Under MAIL_SENDER=log, as in development, a test lands in the server's
// log; nothing is saved by trying, and what cannot be tried says which
// setting to fix.
func TestTryingMail(t *testing.T) {
	a := newAPIFor(t, config.Config{App: config.AppConfig{PublicURL: "http://localhost:8080", MailSender: config.MailLog}})
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	path := "/api/v1/admin/settings/mail/tests"
	typed := map[string]any{"from_name": "Fjord Works", "from_address": "billing@fjord.example"}

	rec := a.do(request{method: http.MethodPost, path: path, cookie: sam,
		body: map[string]any{"to": "sam@fjord.example", "settings": typed}})
	expect(t, rec, http.StatusOK, "")
	got := decode[mailTestBody](t, rec)
	if !got.Sent || got.Server != "" || !got.Log || !strings.Contains(got.Reply, "MAIL_SENDER=log") ||
		got.Problem != "" || got.Setting != "" || got.TookMS == nil {
		t.Fatalf("tried: %s", rec.Body)
	}
	if a.settings.Current().Mail.FromAddress != "" {
		t.Fatal("trying saved what was typed")
	}
	var tested int64
	if err := a.db.Model(&models.Activity{}).Where("action = ?", "mail.tested").Count(&tested).Error; err != nil || tested != 1 {
		t.Fatalf("%d tests recorded (%v)", tested, err)
	}

	for _, tt := range []struct {
		name    string
		body    map[string]any
		setting string
	}{
		{"settings a save would refuse", map[string]any{"to": "sam@fjord.example",
			"settings": map[string]any{"from_address": "billing@fjord.example", "smtp_port": 0}}, "smtp_port"},
		{"no address to send to", map[string]any{"to": "sam", "settings": typed}, "to"},
		{"nothing to send from", map[string]any{"to": "sam@fjord.example"}, "from_address"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := a.do(request{method: http.MethodPost, path: path, cookie: sam, body: tt.body})
			expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
			if got := decode[errorBody](t, rec).Details["setting"]; got != tt.setting {
				t.Fatalf("setting %v, want %s: %s", got, tt.setting, rec.Body)
			}
		})
	}

	// What is not an object of an address and settings is refused as a whole.
	expect(t, a.do(request{method: http.MethodPost, path: path, cookie: sam, body: "sam@fjord.example"}),
		http.StatusUnprocessableEntity, "validation_failed")

	// Billing may not try where the business's mail goes, any more than
	// change it.
	expect(t, a.do(request{method: http.MethodPost, path: path, cookie: a.signIn("lchen", leePassword, computerUA),
		body: map[string]any{"to": "lee@fjord.example", "settings": typed}}), http.StatusForbidden, "forbidden")
}

// Through a mail server, a test that could not go is an answer, naming the
// setting it points to; and the saved password goes only to its own server.
func TestTryingAMailServer(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	path := "/api/v1/admin/settings/mail/tests"

	closed, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	nobody := closed.Addr().(*net.TCPAddr).Port
	_ = closed.Close()

	rec := a.do(request{method: http.MethodPost, path: path, cookie: sam, body: map[string]any{
		"to": "sam@fjord.example",
		"settings": map[string]any{
			"from_address": "billing@fjord.example", "smtp_host": "127.0.0.1", "smtp_port": nobody,
			"smtp_security": "none", "smtp_timeout": "5s",
		},
	}})
	expect(t, rec, http.StatusOK, "")
	got := decode[mailTestBody](t, rec)
	if got.Sent || got.Server != fmt.Sprintf("127.0.0.1:%d", nobody) || !strings.Contains(got.Problem, "refused") ||
		got.Setting != "smtp_host" {
		t.Fatalf("tried: %s", rec.Body)
	}

	// Saved for one server, the password is not sent to another by a test:
	// the server typed in its place is tried with no password, which a
	// username needs, so the test is refused before it goes anywhere.
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/mail", cookie: sam, body: map[string]any{
		"from_address": "billing@fjord.example", "smtp_host": "mail.fjord.example",
		"smtp_username": "billing@fjord.example", "smtp_password": "correct horse battery",
	}}), http.StatusOK, "")
	rec = a.do(request{method: http.MethodPost, path: path, cookie: sam, body: map[string]any{
		"to":       "sam@fjord.example",
		"settings": map[string]any{"smtp_host": "127.0.0.1", "smtp_port": nobody, "smtp_password": nil},
	}})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if body := decode[errorBody](t, rec); body.Details["setting"] != "smtp_password" ||
		!strings.Contains(body.Error, "typed for the server before it changed") {
		t.Fatalf("refused: %s", rec.Body)
	}
}

// The settings say how mail and the server stand, for the dots beside
// Sending mail and Server: a warning while email waits for a server and an
// address to send from, and failing while the mail server does.
func TestMailHealth(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	a.runs.Done(t.Context(), jobs.Cleanup)
	dots := func(rec *httptest.ResponseRecorder) map[string]string {
		t.Helper()
		expect(t, rec, http.StatusOK, "")
		return decode[settingsBody](t, rec).Health
	}

	if got := dots(a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings", cookie: sam})); len(got) != 2 ||
		got["mail"] != "warn" || got["server"] != "warn" {
		t.Fatalf("before a server: %v", got)
	}

	rec := a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/mail", cookie: sam, body: map[string]any{
		"from_address": "billing@fjord.example", "smtp_host": "mail.fjord.example", "smtp_security": "none",
	}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Settings settingsBody `json:"settings"`
	}](t, rec).Settings.Health; got["mail"] != "ok" || got["server"] != "ok" {
		t.Fatalf("with one: %v", got)
	}

	a.runs.Failed(t.Context(), jobs.Mail, errors.New("could not reach mail.fjord.example:25: the connection was refused"))
	if got := dots(a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings", cookie: sam})); got["mail"] != "danger" ||
		got["server"] != "danger" {
		t.Fatalf("with the server down: %v", got)
	}
}

// Each save is made whole or not at all: a database that fails partway
// answers 500, and leaves the settings as they were, in the table and as the
// server goes by them, with nothing on the trail. The side nav's dots are
// read from the workers' runs, so failing those fails reading the settings.
func TestSettingsWhenTheDatabaseFails(t *testing.T) {
	// Mail goes to the log, as in development, so that a test goes without
	// a mail server.
	a := newAPIFor(t, config.Config{App: config.AppConfig{PublicURL: "http://localhost:8080", MailSender: config.MailLog}})
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	level := a.settings.Current().Server.Level()
	entries := a.rows(&models.Activity{})

	tests := []struct {
		name  string
		req   request
		fault testsupport.Fault
	}{
		{"reading them", request{method: http.MethodGet, path: "/api/v1/admin/settings"},
			testsupport.Fault{Op: testsupport.Query, Table: "job_runs"}},
		{"reading when Stripe's last event came", request{method: http.MethodGet, path: "/api/v1/admin/settings"},
			testsupport.Fault{Op: testsupport.Query, Table: "payment_events", After: 1}},
		{"reading when PayPal's last event came", request{method: http.MethodGet, path: "/api/v1/admin/settings"},
			testsupport.Fault{Op: testsupport.Query, Table: "payment_events", After: 2}},
		{"counting the payments through PayPal", request{method: http.MethodGet, path: "/api/v1/admin/settings"},
			testsupport.Fault{Op: testsupport.Query, Table: "payments"}},
		{"counting the customers autopay charges a PayPal account", request{method: http.MethodGet,
			path: "/api/v1/admin/settings"}, testsupport.Fault{Op: testsupport.Query, Table: "customers"}},
		// Who each setting reaches counts the customers three times first.
		{"counting the customers autopay charges on each day", request{method: http.MethodGet,
			path: "/api/v1/admin/settings"}, testsupport.Fault{Op: testsupport.Row, Table: "customers", After: 3}},
		{"reading the saved cards that expire", request{method: http.MethodGet, path: "/api/v1/admin/settings"},
			testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"}},
		{"reading when a support code was last used", request{method: http.MethodGet, path: "/api/v1/admin/settings"},
			testsupport.Fault{Op: testsupport.Query, Table: "autopay_agreements"}},
		{"saving General", request{method: http.MethodPatch, path: "/api/v1/admin/settings/general",
			body: map[string]any{"business_name": "Fjord Works"}}, trail},
		{"saving Sending mail", request{method: http.MethodPatch, path: "/api/v1/admin/settings/mail",
			body: map[string]any{"from_address": "billing@fjord.example"}}, trail},
		{"saving Server", request{method: http.MethodPatch, path: "/api/v1/admin/settings/server",
			body: map[string]any{"log_level": "debug"}}, trail},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			tt.req.cookie = sam
			failed(t, a.do(tt.req))
		})
	}

	if v := a.settings.Current(); v.General.BusinessName != "" || v.Mail.FromAddress != "" || v.Server.Level() != level {
		t.Fatalf("the server goes by a business of %q, mail from %q and logging at %s", v.General.BusinessName,
			v.Mail.FromAddress, v.Server.Level())
	}
	if n := a.rows(&models.Setting{}); n != 0 {
		t.Fatalf("%d settings rows saved by saves that failed", n)
	}
	if n := a.rows(&models.Activity{}); n != entries {
		t.Fatalf("%d entries on the trail, want the %d there were", n, entries)
	}
}

// A test of Sending mail that went but cannot be written on the Activity
// page is answered with what came of it: it has happened, and a 500 would
// send whoever tried it to send another.
func TestATestSendThatCannotBeRecorded(t *testing.T) {
	// Mail goes to the log, as in development, so that a test goes without
	// a mail server.
	a := newAPIFor(t, config.Config{App: config.AppConfig{PublicURL: "http://localhost:8080", MailSender: config.MailLog}})
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	entries := a.rows(&models.Activity{})
	testsupport.Fail(t, a.db, trail)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/settings/mail/tests", cookie: sam,
		body: map[string]any{"to": "sam@fjord.example", "settings": map[string]any{"from_address": "billing@fjord.example"}}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Sent bool `json:"sent"`
		Log  bool `json:"log"`
	}](t, rec); !got.Sent || !got.Log {
		t.Fatalf("answered %s, want the test written to the log", rec.Body)
	}
	if n := a.rows(&models.Activity{}); n != entries {
		t.Fatalf("%d entries on the trail, want the %d there were", n, entries)
	}
}

// A save is answered with every setting as it now stands. The side nav's
// dots and who each setting reaches are read back from the database after
// it, and when they cannot be, the save is answered all the same, without
// them, for the page to keep those it had: a 500 would say the save had
// failed when it stands, in the table and as the server goes by it.
func TestASaveThatCannotBeReadBack(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleBilling, samPassword)
	cookie := a.signIn("sortiz", samPassword, computerUA)
	type saved struct {
		Changed  []string `json:"changed"`
		Settings struct {
			Sections []json.RawMessage `json:"sections"`
			Health   map[string]string `json:"health"`
			InUse    *json.RawMessage  `json:"in_use"`
			Expiring *json.RawMessage  `json:"expiring"`
			PayPal   struct {
				Payments *int64 `json:"payments"`
				Autopay  *int64 `json:"autopay"`
			} `json:"paypal"`
			ChargeDays *json.RawMessage `json:"charge_days"`
		} `json:"settings"`
	}
	tests := []struct {
		name, business string
		fault          testsupport.Fault
		// health, inUse, expiring, payments, autopay and days are whether
		// the answer has them, payments and autopay being the counts of the
		// payments through PayPal and of the customers autopay charges a
		// PayPal account, and days those of the customers autopay charges
		// on each day.
		health, inUse, expiring, payments, autopay, days bool
	}{
		{"the side nav's dots", "Fjord Works", testsupport.Fault{Op: testsupport.Query, Table: "job_runs"}, false, true,
			true, true, true, true},
		// A fault on every read of the customers' figures fails the days
		// autopay charges them on too, read after who each setting reaches.
		{"who each setting reaches", "Fjord Works LLC", testsupport.Fault{Op: testsupport.Row, Table: "customers"}, true,
			false, true, true, true, false},
		// The dots count the payment events waiting for staff first.
		{"when Stripe's last event came", "Fjord Works Inc", testsupport.Fault{Op: testsupport.Query, Table: "payment_events",
			After: 1}, true, true, true, true, true, true},
		{"when PayPal's last event came", "Fjord Works Group", testsupport.Fault{Op: testsupport.Query,
			Table: "payment_events", After: 2}, true, true, true, true, true, true},
		{"the payments through PayPal", "Fjord Works PLC", testsupport.Fault{Op: testsupport.Query, Table: "payments"},
			true, true, true, false, true, true},
		{"the customers autopay charges a PayPal account", "Fjord Works Corp", testsupport.Fault{Op: testsupport.Query,
			Table: "customers"}, true, true, true, true, false, true},
		// Who each setting reaches counts the customers three times first.
		{"the customers autopay charges on each day", "Fjord Works Partners", testsupport.Fault{Op: testsupport.Row,
			Table: "customers", After: 3}, true, true, true, true, true, false},
		{"the saved cards that expire", "Fjord Works Co", testsupport.Fault{Op: testsupport.Query,
			Table: "payment_methods"}, true, true, false, true, true, true},
		{"when a support code was last used", "Fjord Works Ltd", testsupport.Fault{Op: testsupport.Query,
			Table: "autopay_agreements"}, true, true, true, true, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var rec *httptest.ResponseRecorder
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, a.db, tt.fault)
				rec = a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/general", cookie: cookie,
					body: map[string]any{"business_name": tt.business}})
			})
			expect(t, rec, http.StatusOK, "")
			got := decode[saved](t, rec)
			if strings.Join(got.Changed, ",") != "business_name" || len(got.Settings.Sections) == 0 ||
				(got.Settings.Health != nil) != tt.health || (got.Settings.InUse != nil) != tt.inUse ||
				(got.Settings.Expiring != nil) != tt.expiring || (got.Settings.PayPal.Payments != nil) != tt.payments ||
				(got.Settings.PayPal.Autopay != nil) != tt.autopay || (got.Settings.ChargeDays != nil) != tt.days {
				t.Fatalf("answered %s", rec.Body)
			}
			if now := a.settings.Current().General.BusinessName; now != tt.business {
				t.Fatalf("the server goes by a business of %q, want the save to stand", now)
			}
		})
	}
}
