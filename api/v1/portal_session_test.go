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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/password"
	"github.com/billcycle/billcycle/testsupport"
)

// portalSessionBody is who is signed in to the portal.
type portalSessionBody struct {
	Person struct {
		Name      string `json:"name"`
		FirstName string `json:"first_name"`
		Email     string `json:"email"`
	} `json:"person"`
	Customer struct {
		Slug     string `json:"slug"`
		Name     string `json:"name"`
		Since    string `json:"since"`
		Currency string `json:"currency"`
		Language string `json:"language"`
	} `json:"customer"`
}

// harborCustomer adds Harbor & Pine Dental through admin, as staff do, and
// returns it.
func (a *api) harborCustomer() models.Customer {
	a.t.Helper()
	if a.rows(&models.Staff{}, "username = ?", "sortiz") == 0 {
		a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	}
	sam := a.signIn("sortiz", samPassword, computerUA)
	expect(a.t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harborPine()}),
		http.StatusCreated, "")
	var c models.Customer
	if err := a.db.Where("email_key = ?", "billing@harborpine.example").First(&c).Error; err != nil {
		a.t.Fatal(err)
	}
	return c
}

// signInLink is the link in the sign-in email queued last for a customer,
// opened as the worker would open it, and the email.
func (a *api) signInLink(customerID uint64) (string, models.Email) {
	a.t.Helper()
	return a.signInLinkOf(customerID, "signin_link")
}

// signInLinkOf is the link in the email with template queued last for a
// customer, opened as the worker would open it, and the email.
func (a *api) signInLinkOf(customerID uint64, template string) (string, models.Email) {
	a.t.Helper()
	var e models.Email
	if err := a.db.Where("customer_id = ? AND template = ?", customerID, template).Order("id DESC").First(&e).Error; err != nil {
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

// askForLink asks for a sign-in link to email, and returns the token in the
// one sent to the customer.
func (a *api) askForLink(customerID uint64, email string) string {
	a.t.Helper()
	expect(a.t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/sign-in-links", body: map[string]string{"email": email}}),
		http.StatusOK, "")
	link, _ := a.signInLink(customerID)
	_, token, _ := strings.Cut(link, "#")
	return token
}

// portalCookie is the portal session cookie a response set, or nil.
func portalCookie(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if strings.HasSuffix(c.Name, "billcycle_portal") {
			return c
		}
	}
	return nil
}

// linkCheckBody is whom a sign-in link is for, as the page it opens is told.
type linkCheckBody struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Customer string `json:"customer"`
	Choose   bool   `json:"choose"`
	Asked    bool   `json:"asked"`
	SignedIn bool   `json:"signed_in"`
}

// A sign-in link says whom it is for before it signs anybody in, wherever
// it is opened. One passed on to Dana, whose own session her browser has,
// says it was sent to another address, however like hers the names are, and
// leaves her signed in as she was; her own says it is hers. Neither is used
// up by it, and one that no longer works says so as signing in does.
func TestASignInLinkSaysWhoseItIs(t *testing.T) {
	a := standIn(t)
	billing(t, a)
	dana := a.portalSignIn(a.harborCustomer())
	maya := a.kestrelSignedIn()
	check := func(token string, cookie *http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/sign-in-links/checks", cookie: cookie,
			body: map[string]string{"token": token}})
		if set := portalCookie(rec); set != nil {
			t.Fatalf("being told whom a link is for set the cookie %+v", set)
		}
		return rec
	}
	told := func(token string, cookie *http.Cookie, want linkCheckBody) {
		t.Helper()
		rec := check(token, cookie)
		expect(t, rec, http.StatusOK, "")
		if got := decode[linkCheckBody](t, rec); got != want {
			t.Fatalf("told %+v, want %+v", got, want)
		}
	}

	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/portal/account/company", cookie: maya, body: map[string]any{
		"name": "Harbor & Pine Dental.", "address_line1": "12 Church Street", "city": "Burlington", "region": "VT",
		"postcode": "05401"}}), http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/people", cookie: maya, body: map[string]any{
		"name": "Dana Whitfield", "email": "second@kestrel.example", "role": "owner"}}), http.StatusCreated, "")
	var kestrel, harbor models.Customer
	if err := a.db.Where("slug = ?", "kestrel-law").Take(&kestrel).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.db.Where("slug = ?", "harbor-pine-dental").Take(&harbor).Error; err != nil {
		t.Fatal(err)
	}
	link, _ := a.signInLinkOf(kestrel.ID, "portal_invite")
	_, passedOn, _ := strings.Cut(link, "#")
	theirs := linkCheckBody{Name: "Dana Whitfield", Email: "second@kestrel.example", Customer: "Harbor & Pine Dental."}
	told(passedOn, dana, theirs)
	told(passedOn, nil, theirs)
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/session", cookie: dana})
	expect(t, rec, http.StatusOK, "")
	if s := decode[portalSessionBody](t, rec); s.Person.Email != "billing@harborpine.example" || s.Customer.Slug != harbor.Slug {
		t.Fatalf("signed in after as %+v", s)
	}

	own := a.askForLink(harbor.ID, "billing@harborpine.example")
	hers := linkCheckBody{Name: "Dana Whitfield", Email: "billing@harborpine.example", Customer: "Harbor & Pine Dental", Asked: true}
	told(own, nil, hers)
	told(own, maya, hers)
	hers.SignedIn = true
	told(own, dana, hers)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/sessions", cookie: dana,
		body: map[string]string{"token": own}}), http.StatusCreated, "")

	rec = check(own, dana)
	expect(t, rec, http.StatusGone, "sign_in_link_expired")
	if e := decode[errorBody](t, rec); e.Details["email"] != "billing@harborpine.example" {
		t.Fatalf("used, it is refused as %+v", e)
	}
	rec = check("never-a-token", nil)
	expect(t, rec, http.StatusGone, "sign_in_link_expired")
	if e := decode[errorBody](t, rec); len(e.Details) != 0 {
		t.Fatalf("one never sent is refused as %+v", e)
	}
}

// A customer's contact asks for a link, signs in with it, sees who they are,
// and signs out; a link works once, and neither site's cookie opens the
// other.
func TestSigningInToThePortal(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	hp := a.harborCustomer()

	// The same answer for the contact's address, in any case, and for one
	// nobody has; only an address is taken.
	for _, email := range []string{"Billing@HarborPine.example", "nobody@harborpine.example"} {
		rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/sign-in-links", body: map[string]string{"email": email}})
		expect(t, rec, http.StatusOK, "")
		if got := strings.TrimSpace(rec.Body.String()); got != `{"minutes":15}` {
			t.Fatalf("for %s: %s", email, got)
		}
	}
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/sign-in-links", body: map[string]string{"email": "harborpine"}})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if got := decode[errorBody](t, rec).Details["field"]; got != "email" {
		t.Fatalf("field %v", got)
	}

	// One email, to the contact, that is not sent once its link has run out;
	// the link opens the site's sign-in page, with the token after the "#".
	if n := a.rows(&models.Email{}, "template = ?", "signin_link"); n != 1 {
		t.Fatalf("%d sign-in emails queued", n)
	}
	link, email := a.signInLink(hp.ID)
	page, token, _ := strings.Cut(link, "#")
	if page != "http://localhost:8080/sign-in/link" || len(token) != 43 || email.ToAddress != "billing@harborpine.example" ||
		email.ToName != "Dana Whitfield" || email.Subject != "Sign-in link" || email.ExpiresAt == nil ||
		email.ExpiresAt.Sub(email.CreatedAt) > 15*time.Minute || email.ExpiresAt.Sub(email.CreatedAt) < 15*time.Minute-time.Second {
		t.Fatalf("queued %s for %+v", link, email)
	}

	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/session"}), http.StatusUnauthorized, "unauthorized")
	signIn := request{method: http.MethodPost, path: "/api/v1/portal/sessions", body: map[string]string{"token": token}}
	rec = a.do(signIn)
	expect(t, rec, http.StatusCreated, "")
	// Asked for without "Keep me signed in on this device", the cookie ends
	// with the browser.
	cookie := portalCookie(rec)
	if cookie == nil || cookie.Name != "billcycle_portal" || cookie.MaxAge != 0 || !cookie.HttpOnly ||
		cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" {
		t.Fatalf("cookie %+v", cookie)
	}
	who := decode[portalSessionBody](t, rec)
	if who.Person.Name != "Dana Whitfield" || who.Person.FirstName != "Dana" || who.Person.Email != "billing@harborpine.example" ||
		who.Customer.Name != "Harbor & Pine Dental" || who.Customer.Since != hp.Since || who.Customer.Currency != "USD" ||
		who.Customer.Language != "en" {
		t.Fatalf("signed in: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/session", cookie: cookie})
	expect(t, rec, http.StatusOK, "")
	if got := decode[portalSessionBody](t, rec); got != who {
		t.Fatalf("session: %s", rec.Body)
	}
	// Used within a minute of signing in, the cookie is not written again.
	if c := portalCookie(rec); c != nil {
		t.Fatalf("cookie written again: %+v", c)
	}

	// Admin's cookie is not a portal session, nor the portal's an admin one.
	sam := a.signIn("sortiz", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/session", cookie: sam}), http.StatusUnauthorized, "")
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/session",
		cookie: &http.Cookie{Name: "billcycle_admin", Value: cookie.Value}}), http.StatusUnauthorized, "")

	// It works once, and says where it went.
	rec = a.do(signIn)
	expect(t, rec, http.StatusGone, "sign_in_link_expired")
	if got := decode[errorBody](t, rec).Details["email"]; got != "billing@harborpine.example" {
		t.Fatalf("email %v", got)
	}

	// No password was chosen, so none signs in.
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/sessions",
		body: map[string]string{"email": "billing@harborpine.example", "password": "harbor-pine-front-desk"}}),
		http.StatusUnauthorized, "invalid_credentials")

	// Signing out ends the session and clears the cookie, and answers alike
	// when there was none.
	rec = a.do(request{method: http.MethodDelete, path: "/api/v1/portal/sessions/current", cookie: cookie})
	expect(t, rec, http.StatusNoContent, "")
	if c := portalCookie(rec); c == nil || c.MaxAge >= 0 {
		t.Fatalf("cookie not cleared: %+v", c)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/session", cookie: cookie}), http.StatusUnauthorized, "")
	expect(t, a.do(request{method: http.MethodDelete, path: "/api/v1/portal/sessions/current"}), http.StatusNoContent, "")
	if n := a.rows(&models.PortalSession{}); n != 0 {
		t.Fatalf("%d sessions", n)
	}
}

// A contact who chose a password signs in with it; a wrong one is answered
// as wrong, and five lock it.
func TestSigningInToThePortalWithAPassword(t *testing.T) {
	a := newAPI(t, "https://billing.fjord.example")
	hp := a.harborCustomer()
	hash, err := password.Hash("harbor-pine-front-desk")
	if err != nil {
		t.Fatal(err)
	}
	dana := a.db.Model(&models.Person{}).Where("email_key = ?", hp.EmailKey)
	if err := dana.Update("password_hash", hash).Error; err != nil {
		t.Fatal(err)
	}
	wrong := request{method: http.MethodPost, path: "/api/v1/portal/sessions",
		body: map[string]string{"email": "billing@harborpine.example", "password": "harbor-pine-back-door"}}
	for range password.FailuresToLock - 1 {
		expect(t, a.do(wrong), http.StatusUnauthorized, "invalid_credentials")
	}
	rec := a.do(wrong)
	expect(t, rec, http.StatusLocked, "account_locked")
	if decode[errorBody](t, rec).Details["until"] == nil {
		t.Fatalf("locked without saying until when: %s", rec.Body)
	}
	if err := a.db.Model(&models.Person{}).Where("email_key = ?", hp.EmailKey).
		Updates(map[string]any{"locked_until": nil, "failed_sign_ins": 0}).Error; err != nil {
		t.Fatal(err)
	}

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/portal/sessions",
		body: map[string]string{"email": " billing@harborpine.example", "password": "harbor-pine-front-desk"}})
	expect(t, rec, http.StatusCreated, "")
	// Over https the cookie is one only this site can set; without "Keep me
	// signed in on this device", it ends with the browser.
	cookie := portalCookie(rec)
	if cookie == nil || cookie.Name != "__Host-billcycle_portal" || !cookie.Secure || cookie.MaxAge != 0 {
		t.Fatalf("cookie %+v", cookie)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/session", cookie: cookie}), http.StatusOK, "")

	// With it, the cookie lasts as long as the settings keep a device signed
	// in.
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/portal/sessions",
		body: map[string]any{"email": "billing@harborpine.example", "password": "harbor-pine-front-desk", "remember": true}})
	expect(t, rec, http.StatusCreated, "")
	if kept := portalCookie(rec); kept == nil || kept.MaxAge != 30*24*60*60 {
		t.Fatalf("kept signed in, the cookie %+v", kept)
	}
}

// A session on a device the person ticked as their own, used after a
// minute, lasts thirty days from then, and its cookie is written again to
// last as long. One on a device nobody ticked lasts twelve hours from its
// last use, and its cookie, written again, still ends with the browser.
func TestThePortalCookieSlides(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	hp := a.harborCustomer()
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/sign-in-links",
		body: map[string]any{"email": "billing@harborpine.example", "remember": true}}), http.StatusOK, "")
	link, _ := a.signInLink(hp.ID)
	_, token, _ := strings.Cut(link, "#")
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/sessions", body: map[string]string{"token": token}})
	expect(t, rec, http.StatusCreated, "")
	cookie := portalCookie(rec)
	if cookie == nil || cookie.MaxAge != 30*24*60*60 {
		t.Fatalf("kept signed in, the cookie %+v", cookie)
	}

	// As if it had last been used ten days ago.
	ago := time.Now().UTC().Add(-10 * 24 * time.Hour)
	if err := a.db.Model(&models.PortalSession{}).Where("customer_id = ?", hp.ID).
		Updates(map[string]any{"last_seen_at": ago, "expires_at": ago.Add(30 * 24 * time.Hour)}).Error; err != nil {
		t.Fatal(err)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/session", cookie: cookie})
	expect(t, rec, http.StatusOK, "")
	again := portalCookie(rec)
	if again == nil || again.Value != cookie.Value || again.MaxAge != 30*24*60*60 {
		t.Fatalf("cookie written again as %+v", again)
	}
	var sess models.PortalSession
	if err := a.db.Where("customer_id = ?", hp.ID).First(&sess).Error; err != nil {
		t.Fatal(err)
	}
	if time.Until(sess.ExpiresAt) < 30*24*time.Hour-time.Minute || !sess.Remember {
		t.Fatalf("the session ends %v", sess.ExpiresAt)
	}

	// Without the tick: last used ten hours ago, it goes on, for twelve
	// hours from now; thirteen hours unused, it has ended.
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/portal/sessions",
		body: map[string]string{"token": a.askForLink(hp.ID, "billing@harborpine.example")}})
	expect(t, rec, http.StatusCreated, "")
	once := portalCookie(rec)
	for _, tt := range []struct {
		ago  time.Duration
		code int
	}{{10 * time.Hour, http.StatusOK}, {13 * time.Hour, http.StatusUnauthorized}} {
		ago := time.Now().UTC().Add(-tt.ago)
		if err := a.db.Model(&models.PortalSession{}).Where("customer_id = ? AND remember = ?", hp.ID, false).
			Updates(map[string]any{"last_seen_at": ago, "expires_at": ago.Add(12 * time.Hour)}).Error; err != nil {
			t.Fatal(err)
		}
		rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/session", cookie: once})
		if rec.Code != tt.code {
			t.Fatalf("last used %v ago: %d %s", tt.ago, rec.Code, rec.Body)
		}
		if again := portalCookie(rec); tt.code == http.StatusOK && (again == nil || again.MaxAge != 0) {
			t.Fatalf("not kept, the cookie written again as %+v", again)
		}
	}
}

// The portal's sign-in when the database fails answers 500, and says
// nothing of why.
func TestThePortalsSignInWhenTheDatabaseFails(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		// call is the request, given a token and a session's cookie.
		call func(token string, cookie *http.Cookie) request
	}{
		{"asking for a link", testsupport.Fault{Op: testsupport.Create, Table: "sign_in_links"},
			func(string, *http.Cookie) request {
				return request{method: http.MethodPost, path: "/api/v1/portal/sign-in-links",
					body: map[string]string{"email": "billing@harborpine.example"}}
			}},
		{"asking whom a link is for", testsupport.Fault{Op: testsupport.Query, Table: "sign_in_links"},
			func(token string, _ *http.Cookie) request {
				return request{method: http.MethodPost, path: "/api/v1/portal/sign-in-links/checks", body: map[string]string{"token": token}}
			}},
		{"signing in", testsupport.Fault{Op: testsupport.Create, Table: "portal_sessions"},
			func(token string, _ *http.Cookie) request {
				return request{method: http.MethodPost, path: "/api/v1/portal/sessions", body: map[string]string{"token": token}}
			}},
		{"finding the session", testsupport.Fault{Op: testsupport.Query, Table: "portal_sessions"},
			func(_ string, cookie *http.Cookie) request {
				return request{method: http.MethodGet, path: "/api/v1/portal/session", cookie: cookie}
			}},
		{"signing out", testsupport.Fault{Op: testsupport.Delete, Table: "portal_sessions"},
			func(_ string, cookie *http.Cookie) request {
				return request{method: http.MethodDelete, path: "/api/v1/portal/sessions/current", cookie: cookie}
			}},
		// The customer is read once to find the session; the person's
		// customers are read after it, for how many they switch between.
		{"saying who is signed in", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1},
			func(_ string, cookie *http.Cookie) request {
				return request{method: http.MethodGet, path: "/api/v1/portal/session", cookie: cookie}
			}},
		{"listing the customers to switch between", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1},
			func(_ string, cookie *http.Cookie) request {
				return request{method: http.MethodGet, path: "/api/v1/portal/accounts", cookie: cookie}
			}},
		{"saying where each stands", testsupport.Fault{Op: testsupport.Query, Table: "invoices"},
			func(_ string, cookie *http.Cookie) request {
				return request{method: http.MethodGet, path: "/api/v1/portal/accounts", cookie: cookie}
			}},
		// Signing in reads the customer, and the person's customers to say
		// whether they choose, before saying who signed in.
		{"saying who signed in", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 2},
			func(token string, _ *http.Cookie) request {
				return request{method: http.MethodPost, path: "/api/v1/portal/sessions", body: map[string]string{"token": token}}
			}},
		{"saying who is signed in after switching", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 2},
			func(_ string, cookie *http.Cookie) request {
				return request{method: http.MethodPut, path: "/api/v1/portal/session/customer", cookie: cookie,
					body: map[string]string{"slug": "harbor-pine-dental"}}
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := newAPI(t, "http://localhost:8080")
			hp := a.harborCustomer()
			rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/sessions",
				body: map[string]string{"token": a.askForLink(hp.ID, "billing@harborpine.example")}})
			expect(t, rec, http.StatusCreated, "")
			cookie := portalCookie(rec)
			token := a.askForLink(hp.ID, "billing@harborpine.example")
			testsupport.Fail(t, a.db, tt.fault)
			failed(t, a.do(tt.call(token, cookie)))
		})
	}
}

// Signing out of the portal ends the session by its cookie, so a database
// that cannot read the session as the request comes in still sees it ended.
func TestSigningOutOfAPortalSessionThatCannotBeRead(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	hp := a.harborCustomer()
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/sessions",
		body: map[string]string{"token": a.askForLink(hp.ID, "billing@harborpine.example")}})
	expect(t, rec, http.StatusCreated, "")
	cookie := portalCookie(rec)
	t.Run("read failing", func(t *testing.T) {
		testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "portal_sessions"})
		rec := a.do(request{method: http.MethodDelete, path: "/api/v1/portal/sessions/current", cookie: cookie})
		expect(t, rec, http.StatusNoContent, "")
		if c := portalCookie(rec); c == nil || c.MaxAge >= 0 {
			t.Fatalf("cookie not cleared: %+v", c)
		}
	})
	if n := a.rows(&models.PortalSession{}); n != 0 {
		t.Fatalf("%d sessions, want the one signed out of gone", n)
	}
}

// A body that is not the sign-in's is refused, before anything is asked of
// the service.
func TestThePortalsSignInRefusesABodyItCannotRead(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	for _, path := range []string{"sign-in-links", "sign-in-links/checks", "sessions"} {
		t.Run(path, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/" + path,
				body: []string{"billing@harborpine.example"}}), http.StatusUnprocessableEntity, "validation_failed")
		})
	}
	if n := a.rows(&models.SignInLink{}); n != 0 {
		t.Fatalf("%d links", n)
	}
}
