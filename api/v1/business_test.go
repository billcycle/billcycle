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
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	settingsvc "github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

type businessBody struct {
	Name      string   `json:"name"`
	Email     string   `json:"email"`
	Phone     string   `json:"phone"`
	Version   string   `json:"version"`
	Site      string   `json:"site"`
	TimeZone  string   `json:"time_zone"`
	Language  string   `json:"language"`
	Languages []string `json:"languages"`
}

// Every page asks for the business's name and how to reach it, the time zone
// it writes its times in, the languages it can be read in, and the version
// running, with no credential: the site's pages ask the site's API and
// admin's pages admin's, and both say the same. Before setup names the
// business there is only the version to show, and the address customers sign
// in at; the zone is UTC, and the languages all of BillCycle's.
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
		want := businessBody{
			Version: "0.1.0", Site: "localhost:8080", TimeZone: "UTC", Language: "en", Languages: utils.Languages(),
		}
		if got := facts(path); !reflect.DeepEqual(got, want) {
			t.Fatalf("GET %s before setup = %+v, want %+v", path, got, want)
		}
	}

	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/general", cookie: sam,
		body: map[string]any{
			"business_name": "Larkspur Studio", "billing_email": "accounts@larkspur.example",
			"phone": "(802) 555-0188", "time_zone": "America/New_York", "language": "es", "languages_offered": "en",
		}}), http.StatusOK, "")
	want := businessBody{
		Name: "Larkspur Studio", Email: "accounts@larkspur.example", Phone: "(802) 555-0188", Version: "0.1.0",
		Site: "localhost:8080", TimeZone: "America/New_York", Language: "es", Languages: []string{"en", "es"},
	}
	for _, path := range []string{"/api/v1/business", "/api/v1/admin/business"} {
		if got := facts(path); !reflect.DeepEqual(got, want) {
			t.Fatalf("GET %s once named = %+v, want %+v", path, got, want)
		}
	}
}

// portalBody is what customers can do in the portal, as GET /business says
// it.
type portalBody struct {
	Portal struct {
		Pay             bool   `json:"pay"`
		Approve         bool   `json:"approve"`
		SaveMethods     bool   `json:"save_methods"`
		Autopay         bool   `json:"autopay"`
		CompanyDetails  bool   `json:"company_details"`
		People          bool   `json:"people"`
		Cancel          bool   `json:"cancel"`
		Invite          bool   `json:"invite"`
		Passwords       bool   `json:"passwords"`
		LinkFor         string `json:"link_for"`
		StayFor         string `json:"stay_for"`
		LinksFor        string `json:"links_for"`
		ApproveFromLink bool   `json:"approve_from_link"`
		PayFromLink     bool   `json:"pay_from_link"`
		TellStaffAt     string `json:"tell_staff_at"`
	} `json:"portal"`
}

// The portal's pages follow Settings › Customer portal, so GET /business says
// what customers can do there and how long their sign-in and links last:
// everything on, and 15 minutes, 30 days and 90 days, until the settings say
// otherwise, and then as they say. Where staff are told of a cancellation is
// staff's own, and is not said.
func TestTheBusinessSaysWhatThePortalAllows(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	portal := func() portalBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/business"})
		expect(t, rec, http.StatusOK, "")
		return decode[portalBody](t, rec)
	}
	got := portal().Portal
	if !got.Pay || !got.Approve || !got.SaveMethods || !got.Autopay || !got.CompanyDetails || !got.People ||
		!got.Cancel || !got.Invite || !got.Passwords || !got.ApproveFromLink || !got.PayFromLink ||
		got.LinkFor != "15m" || got.StayFor != "720h" || got.LinksFor != "2160h" {
		t.Fatalf("before any setting: %+v", got)
	}

	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/portal", cookie: sam,
		body: map[string]any{
			"pay": false, "people": false, "passwords": false, "link_for": "1h", "stay_for": "24h",
			"links_for": "8760h", "pay_from_link": false, "tell_staff_at": "desk@larkspur.example",
		}}), http.StatusOK, "")
	got = portal().Portal
	if got.Pay || got.People || got.Passwords || got.PayFromLink || !got.Approve || !got.Cancel ||
		got.LinkFor != "1h" || got.StayFor != "24h" || got.LinksFor != "8760h" || got.TellStaffAt != "" {
		t.Fatalf("once set: %+v", got)
	}
}

// Every page a customer sees shows the portal's notice under its bar while it
// shows, so GET /business says it then, and nothing before its first day.
func TestTheBusinessSaysTheNotice(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	notice := func(path string) string {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: path})
		expect(t, rec, http.StatusOK, "")
		return decode[struct {
			Notice string `json:"notice"`
		}](t, rec).Notice
	}
	if got := notice("/api/v1/business"); got != "" {
		t.Fatalf("before one is written: %q", got)
	}
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	const closed = "Our office is closed December 24 to January 1."
	for _, c := range []struct {
		from, want string
	}{{"", closed}, {"2099-12-24", ""}} {
		expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/portal", cookie: sam,
			body: map[string]any{"notice": closed, "notice_from": c.from}}), http.StatusOK, "")
		for _, path := range []string{"/api/v1/business", "/api/v1/admin/business"} {
			if got := notice(path); got != c.want {
				t.Errorf("from %q, %s says %q, want %q", c.from, path, got, c.want)
			}
		}
	}
}

// lookBody is how the business looks, as GET /business says it.
type lookBody struct {
	Brand *struct {
		Logo      string `json:"logo"`
		LogoDark  string `json:"logo_dark"`
		Icon      string `json:"icon"`
		Own       bool   `json:"own"`
		PoweredBy string `json:"powered_by"`
		Accent    struct {
			Light   string `json:"light"`
			OnLight string `json:"on_light"`
			Dark    string `json:"dark"`
			OnDark  string `json:"on_dark"`
		} `json:"accent"`
	} `json:"brand"`
}

// The business looks like BillCycle until Settings › Branding says
// otherwise, and then like itself: its own logo and icon, with Powered by
// BillCycle at the foot, and its accent with the shade of it for dark pages.
// When the look cannot be read the rest is said all the same, every foot
// needing it, and the page stays BillCycle's.
func TestTheBusinessLooks(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	look := func() lookBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/business"})
		expect(t, rec, http.StatusOK, "")
		return decode[lookBody](t, rec)
	}
	billcycle := look().Brand
	if billcycle == nil || !regexp.MustCompile(`^/brand/billcycle-logo-[0-9a-f]{64}\.png$`).MatchString(billcycle.Logo) ||
		billcycle.LogoDark != "" || billcycle.Icon != "" || billcycle.Own ||
		!strings.HasPrefix(billcycle.PoweredBy, "/brand/billcycle-powered-by-") ||
		billcycle.Accent.Light != "#2F5BFF" || billcycle.Accent.OnLight != "#FFFFFF" ||
		billcycle.Accent.Dark != "#6E8BFF" || billcycle.Accent.OnDark != "#0E1017" {
		t.Fatalf("before any branding: %+v", billcycle)
	}

	a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sam", samPassword, computerUA)
	put := func(purpose string, w, h int) uint64 {
		t.Helper()
		rec := a.upload("/api/v1/admin/settings/branding/files", sam, purpose+".png", pngOf(t, w, h),
			map[string]string{"purpose": purpose})
		expect(t, rec, http.StatusCreated, "")
		return decode[fileBody](t, rec).ID
	}
	logo, icon := put("logo", 480, 120), put("icon", 64, 64)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/branding", cookie: sam,
		body: map[string]any{"logo": logo, "icon": icon, "accent": "#197F64"}}), http.StatusOK, "")
	own := look().Brand
	if own == nil || !strings.HasPrefix(own.Logo, "/brand/logo-") || !strings.HasPrefix(own.Icon, "/brand/icon-") ||
		own.LogoDark != "" || !own.Own || own.PoweredBy != billcycle.PoweredBy ||
		own.Accent.Light != "#197F64" || own.Accent.Dark != "#3C927B" || own.Accent.OnDark != "#0E1017" {
		t.Fatalf("with its own: %+v", own)
	}

	// A light version, saved by the service itself, so that it is not read
	// before the foot asks.
	dark := put("logo_dark", 480, 120)
	if _, err := a.settings.Save(t.Context(), settingsvc.Edit{Section: settingsvc.SectionBranding,
		Actor:  audit.Actor{Kind: models.ActorStaff, Name: "Sam Ortiz"},
		Values: map[string]json.RawMessage{"logo_dark": json.RawMessage(fmt.Sprint(dark))}}); err != nil {
		t.Fatal(err)
	}
	var rec *httptest.ResponseRecorder
	t.Run("failing", func(t *testing.T) {
		testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "stored_files"})
		rec = a.do(request{method: http.MethodGet, path: "/api/v1/business"})
	})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Name  string          `json:"name"`
		Brand json.RawMessage `json:"brand"`
	}](t, rec); string(got.Brand) != "null" {
		t.Fatalf("answered %s, want no look", rec.Body)
	}
	if got := look().Brand; got == nil || !strings.HasPrefix(got.LogoDark, "/brand/logo_dark-") {
		t.Fatalf("read again: %+v", got)
	}
}

// The portal's sign-in says customers sign in to pay their invoices while
// they can, so GET /business says whether they can pay online: while a way
// to pay goes through a provider that takes payments, and Settings ›
// Customer portal lets them pay. It is the same for every customer, and
// admin's API says what the site's does.
func TestTheBusinessSaysWhetherCustomersCanPay(t *testing.T) {
	canPay := func(t *testing.T, a *api, path string) bool {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: path})
		expect(t, rec, http.StatusOK, "")
		return decode[struct {
			CanPay bool `json:"can_pay"`
		}](t, rec).CanPay
	}
	app := config.AppConfig{PublicURL: "http://localhost:8080", MailSender: config.MailLog}
	stand := app
	stand.BillingProvider = config.ProviderDev
	for _, c := range []struct {
		name string
		app  config.AppConfig
		// portal is Settings › Customer portal as an Admin saves it, nil
		// for as it starts.
		portal map[string]any
		want   bool
	}{
		{"with no provider taking payments", app, nil, false},
		{"with a provider taking payments", stand, nil, true},
		{"with Pay invoices off", stand, map[string]any{"pay": false}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := newAPIFor(t, config.Config{App: c.app})
			if c.portal != nil {
				a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
				sam := a.signIn("sortiz", samPassword, computerUA)
				expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/portal", cookie: sam,
					body: c.portal}), http.StatusOK, "")
			}
			for _, path := range []string{"/api/v1/business", "/api/v1/admin/business"} {
				if got := canPay(t, a, path); got != c.want {
					t.Errorf("GET %s says customers can pay: %v, want %v", path, got, c.want)
				}
			}
		})
	}
}
