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
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// invitationsBody is what inviting the customers on the list answers.
type invitationsBody struct {
	Invited int `json:"invited"`
}

// emailsTo are the templates of the emails queued to address, the first
// first, and the parameters each kept.
func (a *api) emailsTo(address string) ([]string, []map[string]any) {
	a.t.Helper()
	var rows []models.Email
	if err := a.db.Where("to_address = ?", address).Order("id").Find(&rows).Error; err != nil {
		a.t.Fatal(err)
	}
	templates, kept := make([]string, 0, len(rows)), make([]map[string]any, 0, len(rows))
	for _, e := range rows {
		templates, kept = append(templates, e.Template), append(kept, e.Kept)
	}
	return templates, kept
}

// A customer added with the invitation asked for is invited, and its
// contact emailed the invitation, which Activity says Sam sent; one added
// without it is never signed in, until Sam sends a link from the form, which
// says who sent it. Once the contact signs in, they have visited. The list
// finds each by how far it has come.
func TestInvitingACustomersContact(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)

	invited := harborPine()
	invited["invite"] = true
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: invited})
	expect(t, rec, http.StatusCreated, "")
	hp := decode[customerBody](t, rec)
	if hp.Portal.Standing != models.PortalInvited || hp.Portal.At == nil || hp.Portal.Contact.Standing != models.PortalInvited ||
		hp.Portal.Contact.At == nil || hp.Portal.Contact.Password {
		t.Fatalf("added: %s", rec.Body)
	}
	if templates, kept := a.emailsTo("billing@harborpine.example"); len(templates) != 1 || templates[0] != "portal_invite" ||
		kept[0]["by"] != "Sam Ortiz" || kept[0]["days"] != float64(7) || kept[0]["customer"] != "Harbor & Pine Dental" {
		t.Fatalf("emailed %v %v", templates, kept)
	}
	var e models.Activity
	if err := a.db.Order("id DESC").Take(&e).Error; err != nil {
		t.Fatal(err)
	}
	if e.Action != "portal.invited" || e.ActorName != "Sam Ortiz" ||
		e.Details != `{"contact":"Dana Whitfield","name":"Harbor & Pine Dental","to":"billing@harborpine.example"}` {
		t.Fatalf("the trail: %+v", e)
	}

	// Kestrel Law was added without one (billing's own customer).
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/kestrel-law", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if k := decode[customerBody](t, rec); k.Portal.Standing != models.PortalNever || k.Portal.At != nil {
		t.Fatalf("kestrel: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers/kestrel-law/sign-in-links", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if k := decode[customerBody](t, rec); k.Portal.Standing != models.PortalInvited || k.Portal.At == nil {
		t.Fatalf("sent a link: %s", rec.Body)
	}
	if templates, kept := a.emailsTo("billing@kestrel.example"); len(templates) != 1 || templates[0] != "signin_link" ||
		kept[0]["by"] != "Sam Ortiz" || kept[0]["minutes"] != float64(15) {
		t.Fatalf("emailed %v %v", templates, kept)
	}

	// Harbor & Pine's contact signs in with the invitation's link.
	var hpRow models.Customer
	if err := a.db.Where("slug = ?", hp.Slug).First(&hpRow).Error; err != nil {
		t.Fatal(err)
	}
	link, _ := a.signInLinkOf(hpRow.ID, "portal_invite")
	_, token, _ := strings.Cut(link, "#")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/sessions", body: map[string]string{"token": token}}),
		http.StatusCreated, "")
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/" + hp.Slug, cookie: sam})
	if got := decode[customerBody](t, rec); got.Portal.Standing != models.PortalVisited || got.Portal.At == nil {
		t.Fatalf("after signing in: %s", rec.Body)
	}

	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam,
		body: map[string]any{"name": "Maple Street Yoga", "email": "hello@maplestreetyoga.example"}}), http.StatusCreated, "")
	for portal, want := range map[string]string{"visited": "Harbor & Pine Dental", "invited": "Kestrel Law", "never": "Maple Street Yoga"} {
		list := a.customers(sam, "?portal="+portal)
		if len(list.Items) != 1 || list.Items[0].Name != want || list.Items[0].Portal.Standing != portal {
			t.Errorf("portal=%s: %+v", portal, list.Items)
		}
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers?portal=sometimes", cookie: sam}),
		http.StatusUnprocessableEntity, "validation_failed")
}

// Once others sign in for a customer, how far it has come into the portal
// is how far any of its people have, as the lists find it, while what the
// form says under the contact is the contact's own: the bookkeeper's visit
// and password are not theirs, and a link sent to them makes them invited.
func TestTheContactsOwnUseOfThePortal(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	hp := a.harborCustomer()
	sam := a.signIn("sortiz", samPassword, computerUA)
	jamie := a.joins(hp, "Jamie Cole", "jamie@colebookkeeping.example", models.MemberPays)
	a.personSignIn(hp.ID, "jamie@colebookkeeping.example")
	if err := a.db.Model(jamie).Update("password_hash", "a hash of Jamie's").Error; err != nil {
		t.Fatal(err)
	}
	read := func() customerBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/harbor-pine-dental", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[customerBody](t, rec)
	}

	got := read().Portal
	if got.Standing != models.PortalVisited || got.At == nil {
		t.Fatalf("the customer's: %+v", got)
	}
	if got.Contact.Standing != models.PortalNever || got.Contact.At != nil || got.Contact.Password {
		t.Fatalf("the contact's own: %+v", got.Contact)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers/harbor-pine-dental/sign-in-links",
		cookie: sam}), http.StatusOK, "")
	if got = read().Portal; got.Standing != models.PortalVisited || got.Contact.Standing != models.PortalInvited ||
		got.Contact.At == nil {
		t.Fatalf("after a link to the contact: %+v", got)
	}
}

// Only those who change customers send a link; none goes for a customer
// nobody has, nor to an archived customer's contact, nor past the bound on
// links to one address.
func TestSendingASignInLinkRefused(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harborPine()}),
		http.StatusCreated, "")
	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/admin/customers/harbor-pine-dental/archive", cookie: sam}),
		http.StatusOK, "")
	send := func(slug string, cookie *http.Cookie) request {
		return request{method: http.MethodPost, path: "/api/v1/admin/customers/" + slug + "/sign-in-links", cookie: cookie}
	}
	tests := []struct {
		name   string
		req    request
		status int
		code   string
	}{
		{"a Viewer sends one", send("kestrel-law", kim), http.StatusForbidden, ""},
		{"nobody sends one", send("kestrel-law", nil), http.StatusUnauthorized, ""},
		{"for a customer nobody has", send("nobody", sam), http.StatusNotFound, "not_found"},
		{"to an archived customer's contact", send("harbor-pine-dental", sam), http.StatusConflict, "conflict"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, a.do(tt.req), tt.status, tt.code)
		})
	}
	for range 3 {
		expect(t, a.do(send("kestrel-law", sam)), http.StatusOK, "")
	}
	expect(t, a.do(send("kestrel-law", sam)), http.StatusTooManyRequests, "rate_limited")
}

// Sending a link, when the database fails, answers 500, and says nothing of
// why.
func TestSendingASignInLinkWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Create, Table: "sign_in_links"})
	failed(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers/kestrel-law/sign-in-links", cookie: sam}))
}

// Invite them to the portal invites every customer on the list, when it
// holds as many as it showed: each contact is emailed the invitation, which
// each customer's Activity says Sam sent, and the list of those who never
// signed in holds nobody after. The same count again is refused, as the
// list has changed, and so is a Viewer, who changes no customer.
func TestInvitingEveryCustomerWhoNeverSignedIn(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harborPine()}),
		http.StatusCreated, "")
	invite := func(count int, cookie *http.Cookie) *httptest.ResponseRecorder {
		return a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers/invitations", cookie: cookie,
			body: map[string]any{"status": "", "q": "", "portal": "never", "autopay": "", "count": count}})
	}

	expect(t, invite(2, kim), http.StatusForbidden, "")
	rec := invite(3, sam)
	expect(t, rec, http.StatusConflict, "conflict")
	if got := decode[errorBody](t, rec).Error; got != "The list has changed: 2 customers now. Look again." {
		t.Errorf("a count that changed: %q", got)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers/invitations", cookie: sam,
		body: map[string]any{"portal": "invited", "count": 0}}), http.StatusUnprocessableEntity, "validation_failed")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers/invitations", cookie: sam,
		body: "not an object"}), http.StatusUnprocessableEntity, "validation_failed")

	rec = invite(2, sam)
	expect(t, rec, http.StatusOK, "")
	if got := decode[invitationsBody](t, rec); got.Invited != 2 {
		t.Errorf("invited %+v", got)
	}
	for address, customer := range map[string]string{
		"billing@harborpine.example": "Harbor & Pine Dental", "billing@kestrel.example": "Kestrel Law",
	} {
		if templates, kept := a.emailsTo(address); len(templates) != 1 || templates[0] != "portal_invite" ||
			kept[0]["by"] != "Sam Ortiz" || kept[0]["customer"] != customer {
			t.Errorf("emailed %s %v %v", address, templates, kept)
		}
	}
	if n := a.rows(&models.Activity{}, "action = ? AND actor_name = ?", "portal.invited", "Sam Ortiz"); n != 2 {
		t.Errorf("%d invitations on the trail", n)
	}
	if list := a.customers(sam, "?portal=never"); len(list.Items) != 0 {
		t.Errorf("never signed in after: %+v", list.Items)
	}
	rec = invite(2, sam)
	expect(t, rec, http.StatusConflict, "conflict")
	if got := decode[errorBody](t, rec).Error; got != "The list has changed: no customers now. Look again." {
		t.Errorf("again: %q", got)
	}
}
