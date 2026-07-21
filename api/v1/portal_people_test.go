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
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// portalPersonBody is one of a customer's people as the portal's People
// lists them.
type portalPersonBody struct {
	ID        uint64  `json:"id"`
	Name      string  `json:"name"`
	Email     string  `json:"email"`
	Firm      string  `json:"firm"`
	Role      string  `json:"role"`
	Contact   bool    `json:"contact"`
	You       bool    `json:"you"`
	SignsIn   bool    `json:"signs_in"`
	Invoices  bool    `json:"invoices"`
	Receipts  bool    `json:"receipts"`
	Quotes    bool    `json:"quotes"`
	Reminders bool    `json:"reminders"`
	VisitedAt *string `json:"visited_at"`
	Elsewhere string  `json:"elsewhere"`
	NameFixed bool    `json:"name_fixed"`
}

// portalPeopleBody is the People page's list.
type portalPeopleBody struct {
	Items []portalPersonBody `json:"items"`
}

// said is each of people as "name <address> role", with what the page says
// of them: you, the contact, a name that is fixed, where else they sign in,
// and what they get by email.
func (b portalPeopleBody) said() []string {
	var out []string
	for _, p := range b.Items {
		s := fmt.Sprintf("%s <%s> %s", p.Name, p.Email, p.Role)
		for _, mark := range []struct {
			on   bool
			says string
		}{
			{p.You, "you"}, {p.Contact, "contact"}, {p.NameFixed, "fixed"}, {p.Elsewhere != "", "elsewhere " + p.Elsewhere},
			{p.Invoices, "invoices"}, {p.Receipts, "receipts"}, {p.Quotes, "quotes"}, {p.Reminders, "reminders"},
		} {
			if mark.on {
				s += " " + mark.says
			}
		}
		out = append(out, s)
	}
	return out
}

// invitedBy is who the invitation queued last for the customer with
// customerID says invited them, and whether it says they were added by
// somebody at the customer.
func (a *api) invitedBy(customerID uint64) (by string, added bool) {
	a.t.Helper()
	var e models.Email
	if err := a.db.Where("customer_id = ? AND template = ?", customerID, "portal_invite").Order("id DESC").
		First(&e).Error; err != nil {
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
	by, _ = params["by"].(string)
	added, _ = params["added"].(bool)
	return by, added
}

// Harbor & Pine's contact, an account owner, lists the company's people;
// adds Jamie Cole, a bookkeeper who pays for Kestrel Law already, whom the
// invitation, saying Dana added her, signs in with both accounts to switch
// between; and the front desk, who only gets copies, and is invited to
// nothing. Dana changes what Jamie can do and gets, but not her name, which
// is hers at Kestrel too, nor Dana's own place; and takes her off, which
// leaves her Kestrel's. Each change is on the customer's Activity as Dana's.
func TestThePortalsPeople(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	hp := a.harborCustomer()
	var kestrel models.Customer
	if err := a.db.Where("slug = ?", "kestrel-law").First(&kestrel).Error; err != nil {
		t.Fatal(err)
	}
	a.joins(kestrel, "Jamie Cole", "jamie.cole@bookkeeping.example", models.MemberPays)
	a.joins(kestrel, "Dr. Nora Fields", "nora@fields.example", models.MemberQuotes)
	dana := a.portalSignIn(hp)
	list := func() portalPeopleBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/people", cookie: dana})
		expect(t, rec, http.StatusOK, "")
		return decode[portalPeopleBody](t, rec)
	}
	if got := list().said(); !slices.Equal(got, []string{
		"Dana Whitfield <billing@harborpine.example> owner you contact fixed invoices receipts quotes reminders",
	}) {
		t.Fatalf("the people: %q", got)
	}

	rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/people", cookie: dana, body: map[string]any{
		"name": "J. Cole", "email": "Jamie.Cole@bookkeeping.example", "role": "pays", "invoices": true,
		"receipts": true, "reminders": true,
	}})
	expect(t, rec, http.StatusCreated, "")
	jamie := decode[portalPersonBody](t, rec)
	if jamie.Name != "Jamie Cole" || !jamie.SignsIn || jamie.Elsewhere != "pays" || !jamie.NameFixed || jamie.You ||
		jamie.VisitedAt != nil {
		t.Fatalf("added %s", rec.Body)
	}
	if by, added := a.invitedBy(hp.ID); by != "Dana Whitfield" || !added {
		t.Fatalf("the invitation says %q added her (%v)", by, added)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/people", cookie: dana, body: map[string]any{
		"name": "Front desk", "email": "frontdesk@harborpine.example", "role": "email", "invoices": true,
	}}), http.StatusCreated, "")
	if templates, _ := a.emailsTo("frontdesk@harborpine.example"); len(templates) != 0 {
		t.Fatalf("the front desk was sent %q", templates)
	}
	// Nora approves Kestrel's quotes, so signs in elsewhere for more than
	// paying.
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/people", cookie: dana, body: map[string]any{
		"email": "nora@fields.example", "role": "pays", "quotes": true,
	}}), http.StatusCreated, "")
	if got := list().said(); !slices.Equal(got, []string{
		"Dana Whitfield <billing@harborpine.example> owner you contact fixed invoices receipts quotes reminders",
		"Dr. Nora Fields <nora@fields.example> pays fixed elsewhere signs_in quotes",
		"Front desk <frontdesk@harborpine.example> email invoices",
		"Jamie Cole <jamie.cole@bookkeeping.example> pays fixed elsewhere pays invoices receipts reminders",
	}) {
		t.Fatalf("the people: %q", got)
	}

	// Jamie signs in with the invitation, and has both accounts.
	link, _ := a.signInLinkOf(hp.ID, "portal_invite")
	_, token, _ := strings.Cut(link, "#")
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/portal/sessions", body: map[string]string{"token": token}})
	expect(t, rec, http.StatusCreated, "")
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/accounts", cookie: portalCookie(rec)})
	expect(t, rec, http.StatusOK, "")
	if l := decode[accountsBody](t, rec); len(l.Items) != 2 || l.Items[0].Name != "Harbor & Pine Dental" ||
		l.Items[1].Name != "Kestrel Law" {
		t.Fatalf("Jamie's accounts: %s", rec.Body)
	}

	path := fmt.Sprintf("/api/v1/portal/people/%d", jamie.ID)
	rec = a.do(request{method: http.MethodPut, path: path, cookie: dana, body: map[string]any{
		"name": "Jamie Cole", "role": "quotes", "quotes": true, "reminders": true,
	}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[portalPersonBody](t, rec); got.Role != "quotes" || got.Invoices || got.Receipts || !got.Quotes ||
		got.Elsewhere != "pays" {
		t.Fatalf("changed %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPut, path: path, cookie: dana, body: map[string]any{
		"name": "Jamie Cole-Park", "role": "quotes",
	}})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if e := decode[errorBody](t, rec); e.Details["field"] != "name" {
		t.Fatalf("renaming Jamie: %s", rec.Body)
	}
	self := fmt.Sprintf("/api/v1/portal/people/%d", list().Items[0].ID)
	expect(t, a.do(request{method: http.MethodPut, path: self, cookie: dana, body: map[string]any{"role": "pays"}}),
		http.StatusConflict, "conflict")
	expect(t, a.do(request{method: http.MethodDelete, path: self, cookie: dana}), http.StatusConflict, "conflict")
	expect(t, a.do(request{method: http.MethodDelete, path: "/api/v1/portal/people/9999", cookie: dana}),
		http.StatusNotFound, "not_found")
	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/portal/people/jamie", cookie: dana,
		body: map[string]any{"role": "pays"}}), http.StatusBadRequest, "bad_request")
	expect(t, a.do(request{method: http.MethodDelete, path: "/api/v1/portal/people/jamie", cookie: dana}),
		http.StatusBadRequest, "bad_request")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/people", cookie: dana,
		body: map[string]any{"email": "nora@harborpine.example", "role": "boss"}}), http.StatusUnprocessableEntity,
		"validation_failed")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/people", cookie: dana, raw: []byte("[]")}),
		http.StatusUnprocessableEntity, "validation_failed")
	expect(t, a.do(request{method: http.MethodPut, path: path, cookie: dana, raw: []byte("[]")}),
		http.StatusUnprocessableEntity, "validation_failed")

	expect(t, a.do(request{method: http.MethodDelete, path: path, cookie: dana}), http.StatusNoContent, "")
	if got := list().said(); len(got) != 3 || strings.Contains(strings.Join(got, "\n"), "Jamie") {
		t.Fatalf("the people after Jamie was removed: %q", got)
	}
	var places int64
	if err := a.db.Model(&models.Membership{}).Where("person_id = ? AND customer_id = ?", jamie.ID, kestrel.ID).
		Count(&places).Error; err != nil || places != 1 {
		t.Fatalf("Jamie's place at Kestrel: %d, %v", places, err)
	}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/" + hp.Slug + "/activity", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	var trail struct {
		Items []struct {
			ActorKind string `json:"actor_kind"`
			ActorName string `json:"actor_name"`
			Action    string `json:"action"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &trail); err != nil {
		t.Fatal(err)
	}
	var did []string
	for _, e := range trail.Items {
		if e.ActorKind == models.ActorCustomer {
			did = append(did, e.ActorName+" "+e.Action)
		}
	}
	if want := []string{
		"Dana Whitfield customers.person_removed", "Dana Whitfield customers.person_changed",
		"Dana Whitfield customers.person_added", "Dana Whitfield portal.invited",
		"Dana Whitfield customers.person_added", "Dana Whitfield customers.person_added",
		"Dana Whitfield portal.invited",
	}; !slices.Equal(did[:len(want)], want) {
		t.Fatalf("the trail: %q", did)
	}
}

// A customer's owners add at most ten people an hour in the portal: the
// eleventh is refused, saying so, and nobody is added.
func TestTheLimitOnPeopleAddedInThePortal(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	hp := a.harborCustomer()
	dana := a.portalSignIn(hp)
	add := func(i int) *httptest.ResponseRecorder {
		return a.do(request{method: http.MethodPost, path: "/api/v1/portal/people", cookie: dana, body: map[string]any{
			"email": fmt.Sprintf("person%d@harborpine.example", i), "role": "email",
		}})
	}
	for i := range 10 {
		expect(t, add(i), http.StatusCreated, "")
	}
	rec := add(10)
	expect(t, rec, http.StatusTooManyRequests, "rate_limited")
	if e := decode[errorBody](t, rec); e.Error !=
		"10 people have been added to your account in the last hour. Wait a while before adding anyone else." {
		t.Fatalf("refused: %s", rec.Body)
	}
	if n := a.rows(&models.Membership{}, "customer_id = ?", hp.ID); n != 11 {
		t.Fatalf("%d people at Harbor & Pine, want the contact and ten", n)
	}
}

// The People page, its list unread when the database fails, answers the
// failure, and nothing of why.
func TestThePortalsPeopleWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	dana := a.portalSignIn(a.harborCustomer())
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "customer_people", After: 1})
	failed(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/people", cookie: dana}))
}
