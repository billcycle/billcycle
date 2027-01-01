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
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/testsupport"
)

// viewingBody is who the portal says is signed in, and whether it is staff
// looking.
type viewingBody struct {
	portalSessionBody
	Viewing *struct {
		Back   string    `json:"back"`
		EndsAt time.Time `json:"ends_at"`
	} `json:"viewing"`
}

// viewCookie is the cookie of staff's view of the portal a response set, or
// nil.
func viewCookie(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if strings.HasSuffix(c.Name, "billcycle_portal_view") {
			return c
		}
	}
	return nil
}

// view starts staff's view of a customer's portal, from admin, and returns
// its cookie.
func (a *api) view(staffCookie *http.Cookie, slug string) *http.Cookie {
	a.t.Helper()
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers/" + slug + "/views", cookie: staffCookie})
	expect(a.t, rec, http.StatusCreated, "")
	c := viewCookie(rec)
	if c == nil {
		a.t.Fatalf("no view cookie in %v", rec.Header()["Set-Cookie"])
	}
	return c
}

// portalSignIn signs a customer's contact in to the portal with a link, and
// returns the session's cookie.
func (a *api) portalSignIn(hp models.Customer) *http.Cookie {
	a.t.Helper()
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/sessions",
		body: map[string]string{"token": a.askForLink(hp.ID, hp.Email)}})
	expect(a.t, rec, http.StatusCreated, "")
	return portalCookie(rec)
}

// Staff open a customer's portal from admin: the view's own cookie, an hour
// long; the portal as the contact sees it, saying it is a view and where
// stopping goes; every page to read, and nothing to change or pay; the look on the
// customer's Activity and no visit of the contact's; and stopping it ends it.
func TestViewingThePortalAsTheCustomer(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	hp := a.harborCustomer()
	sam := a.signIn("sortiz", samPassword, computerUA)

	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers/harbor-pine-dental/views", cookie: sam})
	expect(t, rec, http.StatusCreated, "")
	started := decode[struct {
		EndsAt time.Time `json:"ends_at"`
	}](t, rec)
	if d := time.Until(started.EndsAt); d < 59*time.Minute || d > time.Hour {
		t.Fatalf("the view ends %v", started.EndsAt)
	}
	view := viewCookie(rec)
	if view == nil || view.MaxAge != 60*60 || !view.HttpOnly || view.SameSite != http.SameSiteStrictMode || view.Path != "/" {
		t.Fatalf("view cookie %+v", view)
	}
	if portalCookie(rec) != nil {
		t.Fatal("starting a view wrote the portal's own cookie")
	}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/session", cookie: view})
	expect(t, rec, http.StatusOK, "")
	got := decode[viewingBody](t, rec)
	if got.Customer.Name != "Harbor & Pine Dental" || got.Person.Name != "Dana Whitfield" || got.Viewing == nil ||
		got.Viewing.Back != "/admin/customers/harbor-pine-dental" || !sameMoment(got.Viewing.EndsAt, started.EndsAt) {
		t.Fatalf("session %+v, viewing %+v", got, got.Viewing)
	}
	for _, path := range []string{"/overview", "/account", "/people", "/emails", "/signing-in", "/statement"} {
		expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal" + path, cookie: view}), http.StatusOK, "")
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/signing-in/password/checks", cookie: view,
		body: map[string]string{"password": "harbor-pine-front-desk"}}), http.StatusOK, "")

	for _, w := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPut, "/account/company", map[string]any{"name": "Harbor Pine"}},
		{http.MethodPost, "/account/addresses", map[string]any{"email": "front@harborpine.example"}},
		{http.MethodDelete, "/account/addresses/billing@harborpine.example", nil},
		{http.MethodPut, "/account/currency", map[string]any{"currency": "CAD"}},
		{http.MethodPut, "/account/language", map[string]any{"language": "fr"}},
		{http.MethodPost, "/people", map[string]any{"email": "front@harborpine.example", "role": "pays"}},
		{http.MethodPut, "/people/1", map[string]any{"role": "pays"}},
		{http.MethodDelete, "/people/1", nil},
		{http.MethodPut, "/emails/invoices", map[string]any{"on": false}},
		{http.MethodPut, "/emails/reminders", map[string]any{"on": false}},
		{http.MethodPut, "/signing-in/password", map[string]any{"password": "harbor-pine-front-desk"}},
		{http.MethodDelete, "/signing-in/password", nil},
		{http.MethodDelete, "/signing-in/sessions", nil},
		{http.MethodDelete, "/signing-in/sessions/1", nil},
		{http.MethodPost, "/payments", map[string]any{"invoices": []string{"INV-2026-0001"}, "method": "card",
			"token": "ctok_dev_4242424242424242_12_2030"}},
		{http.MethodPost, "/payments/a-reference/returns", nil},
		{http.MethodPost, "/payments/credit", map[string]any{"invoice": "INV-2026-0001"}},
	} {
		t.Run(w.method+" "+w.path, func(t *testing.T) {
			expect(t, a.do(request{method: w.method, path: "/api/v1/portal" + w.path, cookie: view, body: w.body}),
				http.StatusForbidden, "viewing_only")
		})
	}

	var entry models.Activity
	if err := a.db.Where("action = ?", "portal.viewed").First(&entry).Error; err != nil {
		t.Fatal(err)
	}
	if entry.ActorName != "Sam Ortiz" || entry.SubjectID == nil || *entry.SubjectID != hp.ID {
		t.Fatalf("the entry %+v", entry)
	}
	var after models.Customer
	if err := a.db.First(&after, hp.ID).Error; err != nil {
		t.Fatal(err)
	}
	var visits int64
	if err := a.db.Model(&models.Membership{}).Where("customer_id = ? AND visited_at IS NOT NULL", hp.ID).
		Count(&visits).Error; err != nil {
		t.Fatal(err)
	}
	if visits != 0 || after.Name != "Harbor & Pine Dental" {
		t.Fatalf("the customer after %+v, %d visits", after, visits)
	}

	rec = a.do(request{method: http.MethodDelete, path: "/api/v1/portal/sessions/current", cookie: view})
	expect(t, rec, http.StatusNoContent, "")
	if c := viewCookie(rec); c == nil || c.MaxAge >= 0 {
		t.Fatalf("view cookie on stopping %+v", c)
	}
	if portalCookie(rec) != nil {
		t.Fatal("stopping a view cleared the portal's own cookie")
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/session", cookie: view}),
		http.StatusUnauthorized, "unauthorized")
}

// Where admin has an address of its own, the site opens the view, with the
// ticket admin gave the browser: once, setting the view's cookie, which lasts
// an hour, and leaving a session the browser has of its own as it was.
func TestOpeningAViewHandedOver(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	hp := a.harborCustomer()
	own := a.portalSignIn(hp)
	var sam models.Staff
	if err := a.db.Where("username = ?", "sortiz").First(&sam).Error; err != nil {
		t.Fatal(err)
	}
	handed, err := a.portal.HandOver(t.Context(), audit.Staff(sam.ID, sam.Name), hp.Slug, 0, portal.Client{})
	if err != nil {
		t.Fatal(err)
	}
	open := func(body any) *httptest.ResponseRecorder {
		return a.do(request{method: http.MethodPost, path: "/api/v1/portal/views", cookie: own, body: body})
	}
	expect(t, open([]string{"no", "ticket"}), http.StatusUnprocessableEntity, "validation_failed")

	rec := open(map[string]string{"ticket": handed.Token})
	expect(t, rec, http.StatusNoContent, "")
	view := viewCookie(rec)
	if view == nil || view.MaxAge != 60*60 || !view.HttpOnly || view.SameSite != http.SameSiteStrictMode || view.Path != "/" ||
		view.Value == handed.Token {
		t.Fatalf("view cookie %+v", view)
	}
	if portalCookie(rec) != nil {
		t.Fatal("opening a view wrote the portal's own cookie")
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/session", cookie: view})
	expect(t, rec, http.StatusOK, "")
	if got := decode[viewingBody](t, rec); got.Viewing == nil || got.Customer.Name != "Harbor & Pine Dental" {
		t.Fatalf("session %+v", got)
	}

	rec = open(map[string]string{"ticket": handed.Token})
	expect(t, rec, http.StatusGone, "view_expired")
	if viewCookie(rec) != nil {
		t.Fatal("a view that was not opened set its cookie")
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/session", cookie: own}), http.StatusOK, "")
}

// Where admin has an address of its own, starting a view sets no cookie, as the
// portal would never read it: the answer has a ticket, which opens the view at
// the portal's address, and stopping it goes back to admin's.
func TestViewingFromAnAddressOfAdminsOwn(t *testing.T) {
	a := newAPIFor(t, config.Config{App: config.AppConfig{
		PublicURL: "https://billing.example.com", AdminPublicURL: "http://10.0.4.2:8081", MailSender: config.MailSMTP,
	}})
	a.harborCustomer()
	sam := a.signIn("sortiz", samPassword, computerUA)
	// Each side's cookies follow its own address: staff's are not secure
	// here, where admin is not https, and the portal's are.
	if sam.Secure || strings.HasPrefix(sam.Name, "__Host-") {
		t.Fatalf("staff's cookie %+v", sam)
	}
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers/harbor-pine-dental/views", cookie: sam})
	expect(t, rec, http.StatusCreated, "")
	started := decode[struct {
		EndsAt time.Time `json:"ends_at"`
		Ticket string    `json:"ticket"`
	}](t, rec)
	if d := time.Until(started.EndsAt); d < 59*time.Minute || d > time.Hour || started.Ticket == "" {
		t.Fatalf("started %+v", started)
	}
	if set := rec.Header()["Set-Cookie"]; len(set) != 0 {
		t.Fatalf("cookies set from admin's address: %v", set)
	}

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/portal/views", body: map[string]string{"ticket": started.Ticket}})
	expect(t, rec, http.StatusNoContent, "")
	view := viewCookie(rec)
	if view == nil || !view.Secure || !strings.HasPrefix(view.Name, "__Host-") {
		t.Fatalf("view cookie %+v", view)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/session", cookie: view})
	expect(t, rec, http.StatusOK, "")
	if got := decode[viewingBody](t, rec); got.Viewing == nil ||
		got.Viewing.Back != "http://10.0.4.2:8081/customers/harbor-pine-dental" || !sameMoment(got.Viewing.EndsAt, started.EndsAt) {
		t.Fatalf("session %+v, viewing %+v", got, got.Viewing)
	}
}

// Staff may see the portal as any of a customer's people who can sign in:
// What Jamie sees starts a view as Jamie Cole, who pays Harbor & Pine's
// invoices, and the portal holds the view to her role as it would hold her.
// Somebody who only gets copies has nothing to see, and the customer's page
// counts who can sign in, so that View as customer is offered only when
// somebody can.
func TestViewingThePortalAsOneOfTheirPeople(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	hp := a.harborCustomer()
	sam := a.signIn("sortiz", samPassword, computerUA)
	jamie := a.joins(hp, "Jamie Cole", "jamie@colebookkeeping.example", models.MemberPays)
	desk := a.joins(hp, "Front desk", "desk@harborpine.example", models.MemberEmail)
	views := "/api/v1/admin/customers/harbor-pine-dental/views"

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/harbor-pine-dental", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	counted := decode[struct {
		Portal struct {
			People  int `json:"people"`
			Signers int `json:"signers"`
		} `json:"portal"`
	}](t, rec).Portal
	if counted.People != 3 || counted.Signers != 2 {
		t.Fatalf("the portal counts %+v, want 3 people, 2 who sign in", counted)
	}

	rec = a.do(request{method: http.MethodPost, path: views, cookie: sam, body: map[string]any{"person": jamie.ID}})
	expect(t, rec, http.StatusCreated, "")
	view := viewCookie(rec)
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/session", cookie: view})
	expect(t, rec, http.StatusOK, "")
	got := decode[roleSessionBody](t, rec)
	if got.Person.Name != "Jamie Cole" || got.Role != models.MemberPays || slices.Contains(got.Can, "methods") {
		t.Fatalf("the view is of %+v", got)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/payment-methods", cookie: view}),
		http.StatusForbidden, "forbidden")
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/invoices", cookie: view}), http.StatusOK, "")
	var entry models.Activity
	if err := a.db.Where("action = ?", "portal.viewed").Order("id DESC").First(&entry).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(entry.Details, `"person":"Jamie Cole"`) {
		t.Fatalf("the entry says %s", entry.Details)
	}

	for _, tt := range []struct {
		name string
		body any
		code string
	}{
		{"one who only gets copies", map[string]any{"person": desk.ID}, "conflict"},
		{"nobody of theirs", map[string]any{"person": 99999}, "not_found"},
		{"not a person", map[string]any{"person": "Jamie"}, "validation_failed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := a.do(request{method: http.MethodPost, path: views, cookie: sam, body: tt.body})
			if rec.Code < 400 || !strings.Contains(rec.Body.String(), `"`+tt.code+`"`) || viewCookie(rec) != nil {
				t.Fatalf("POST views = %d %s", rec.Code, rec.Body)
			}
		})
	}
}

// A view comes before the browser's own portal session, and stopping it
// leaves that session as it was.
func TestAViewComesBeforeTheBrowsersOwnSession(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	hp := a.harborCustomer()
	sam := a.signIn("sortiz", samPassword, computerUA)
	own := a.portalSignIn(hp)
	view := a.view(sam, hp.Slug)

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/session", cookie: own, more: []*http.Cookie{view}})
	expect(t, rec, http.StatusOK, "")
	if decode[viewingBody](t, rec).Viewing == nil {
		t.Fatal("the browser's own session came first")
	}
	rec = a.do(request{method: http.MethodDelete, path: "/api/v1/portal/sessions/current", cookie: own, more: []*http.Cookie{view}})
	expect(t, rec, http.StatusNoContent, "")
	if portalCookie(rec) != nil {
		t.Fatal("stopping the view signed the browser out")
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/session", cookie: own})
	expect(t, rec, http.StatusOK, "")
	if decode[viewingBody](t, rec).Viewing != nil {
		t.Fatal("the browser's own session says it is a view")
	}
	// And its contact sees only their own session, which their writes may
	// change.
	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/portal/emails/reminders", cookie: own,
		body: map[string]any{"on": false}}), http.StatusOK, "")
}

// A view that has ended has its cookie cleared, and the request goes on with
// the browser's own session, or is asked to sign in.
func TestAViewThatHasEnded(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	hp := a.harborCustomer()
	sam := a.signIn("sortiz", samPassword, computerUA)
	own := a.portalSignIn(hp)
	view := a.view(sam, hp.Slug)
	ago := time.Now().UTC().Add(-time.Minute)
	if err := a.db.Model(&models.PortalSession{}).Where("viewer_id IS NOT NULL").Update("expires_at", ago).Error; err != nil {
		t.Fatal(err)
	}

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/session", cookie: own, more: []*http.Cookie{view}})
	expect(t, rec, http.StatusOK, "")
	if decode[viewingBody](t, rec).Viewing != nil {
		t.Fatal("an ended view was used")
	}
	if c := viewCookie(rec); c == nil || c.MaxAge >= 0 {
		t.Fatalf("the ended view's cookie %+v", c)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/overview", cookie: view})
	expect(t, rec, http.StatusUnauthorized, "unauthorized")
	if c := viewCookie(rec); c == nil || c.MaxAge >= 0 {
		t.Fatalf("the ended view's cookie %+v", c)
	}
}

// Viewing needs the role to allow it, a customer, and one whose portal is
// open; and signing out of admin ends the view in that browser.
func TestWhoMayViewThePortal(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	hp := a.harborCustomer()
	sam := a.signIn("sortiz", samPassword, computerUA)
	a.member("vpat", "Pat Lee", models.RoleViewer, patPassword)
	pat := a.signIn("vpat", patPassword, computerUA)

	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers/harbor-pine-dental/views", cookie: pat})
	expect(t, rec, http.StatusForbidden, "forbidden")
	if viewCookie(rec) != nil {
		t.Fatal("a refused view set its cookie")
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers/nobody/views", cookie: sam}),
		http.StatusNotFound, "not_found")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers/harbor-pine-dental/views"}),
		http.StatusUnauthorized, "unauthorized")

	view := a.view(sam, hp.Slug)
	rec = a.do(request{method: http.MethodDelete, path: "/api/v1/admin/sessions/current", cookie: sam, more: []*http.Cookie{view}})
	expect(t, rec, http.StatusNoContent, "")
	if c := viewCookie(rec); c == nil || c.MaxAge >= 0 {
		t.Fatalf("the view's cookie on signing out of admin %+v", c)
	}

	sam = a.signIn("sortiz", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/admin/customers/harbor-pine-dental/archive", cookie: sam}),
		http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers/harbor-pine-dental/views", cookie: sam}),
		http.StatusConflict, "conflict")
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/session", cookie: view}),
		http.StatusUnauthorized, "unauthorized")
}

// Starting a view, or finding one, when the database fails answers 500, and
// sets no cookie.
func TestViewingWhenTheDatabaseFails(t *testing.T) {
	t.Run("starting it", func(t *testing.T) {
		a := newAPI(t, "http://localhost:8080")
		a.harborCustomer()
		sam := a.signIn("sortiz", samPassword, computerUA)
		testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Create, Table: "portal_sessions"})
		rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers/harbor-pine-dental/views", cookie: sam})
		failed(t, rec)
		if viewCookie(rec) != nil {
			t.Fatal("a failed view set its cookie")
		}
	})
	t.Run("finding it", func(t *testing.T) {
		a := newAPI(t, "http://localhost:8080")
		hp := a.harborCustomer()
		sam := a.signIn("sortiz", samPassword, computerUA)
		view := a.view(sam, hp.Slug)
		testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "portal_sessions"})
		failed(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/session", cookie: view}))
	})
	// Stopping it, the view is ended by its cookie, and one that cannot be
	// ended keeps its cookie, for stopping it to be tried again.
	t.Run("stopping it", func(t *testing.T) {
		a := newAPI(t, "http://localhost:8080")
		hp := a.harborCustomer()
		sam := a.signIn("sortiz", samPassword, computerUA)
		view := a.view(sam, hp.Slug)
		t.Run("failing", func(t *testing.T) {
			testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Delete, Table: "portal_sessions"})
			rec := a.do(request{method: http.MethodDelete, path: "/api/v1/portal/sessions/current", cookie: view})
			failed(t, rec)
			if viewCookie(rec) != nil {
				t.Fatal("a view that could not be stopped had its cookie cleared")
			}
		})
		expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/session", cookie: view}), http.StatusOK, "")
	})
}

// sameMoment is whether a time read back from the database is the time
// written. MySQL and MariaDB keep a time to the millisecond, rounding what is
// finer, so the end a view reads back can be up to half a millisecond from
// the one its start answered with, which was never stored.
func sameMoment(read, written time.Time) bool {
	d := read.Sub(written)
	return d > -time.Millisecond && d < time.Millisecond
}
