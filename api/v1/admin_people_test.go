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
	"fmt"
	"net/http"
	"testing"

	"github.com/billcycle/billcycle/models"
)

// peopleBody is a customer's People tab.
type peopleBody struct {
	Items []personBody `json:"items"`
}

// personBody is one of a customer's people as the tab lists them.
type personBody struct {
	ID        uint64  `json:"id"`
	Name      string  `json:"name"`
	Email     string  `json:"email"`
	Firm      string  `json:"firm"`
	Title     string  `json:"title"`
	Role      string  `json:"role"`
	Contact   bool    `json:"contact"`
	SignsIn   bool    `json:"signs_in"`
	Invoices  bool    `json:"invoices"`
	Receipts  bool    `json:"receipts"`
	Quotes    bool    `json:"quotes"`
	Reminders bool    `json:"reminders"`
	VisitedAt *string `json:"visited_at"`
	Also      []struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
		Role string `json:"role"`
	} `json:"also"`
}

// String is the person as a line of the tab: "name <address> role", with
// what they get, and where else they sign in.
func (p personBody) String() string {
	s := fmt.Sprintf("%s <%s> %s invoices=%t receipts=%t quotes=%t reminders=%t", p.Name, p.Email, p.Role, p.Invoices,
		p.Receipts, p.Quotes, p.Reminders)
	for _, a := range p.Also {
		s += "; also " + a.Name + " " + a.Role
	}
	return s
}

// jamieBody is Jamie Cole, an outside bookkeeper, as Add a person sends her.
func jamieBody(role string) map[string]any {
	return map[string]any{
		"name": "Jamie Cole", "email": "jamie.cole@bookkeeping.example", "title": "Outside bookkeeper",
		"firm": "Cole Bookkeeping", "role": role, "invoices": true, "receipts": true, "reminders": true,
	}
}

// Staff keep a customer's people on its People tab. An address that signs
// in for Kestrel Law already joins Harbor & Pine as it is, invited to it,
// and the tab says where else it signs in; Edit changes what she is there,
// Send a sign-in link sends her one, and Remove takes her off. The contact
// cannot be removed, and a role that only reads customers may list people
// but change none.
func TestStaffKeepACustomersPeople(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harborPine()}),
		http.StatusCreated, "")
	people := "/api/v1/admin/customers/harbor-pine-dental/people"

	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers/kestrel-law/people", cookie: sam,
		body: jamieBody(models.MemberOwner)}), http.StatusCreated, "")
	rec := a.do(request{method: http.MethodPost, path: people, cookie: sam, body: jamieBody(models.MemberPays)})
	expect(t, rec, http.StatusCreated, "")
	jamie := decode[personBody](t, rec)
	if jamie.String() != "Jamie Cole <jamie.cole@bookkeeping.example> pays invoices=true receipts=true quotes=false "+
		"reminders=true; also Kestrel Law owner" || jamie.Firm != "Cole Bookkeeping" || jamie.Title != "Outside bookkeeper" ||
		!jamie.SignsIn || jamie.Contact || jamie.VisitedAt != nil {
		t.Fatalf("added %s", rec.Body)
	}
	if templates, kept := a.emailsTo(jamie.Email); len(templates) != 2 || templates[1] != "portal_invite" ||
		kept[1]["customer"] != "Harbor & Pine Dental" {
		t.Fatalf("emailed %v %v", templates, kept)
	}
	desk := map[string]any{"email": "frontdesk@harborpine.example", "role": models.MemberEmail, "invoices": true}
	expect(t, a.do(request{method: http.MethodPost, path: people, cookie: sam, body: desk}), http.StatusCreated, "")
	if templates, _ := a.emailsTo("frontdesk@harborpine.example"); len(templates) != 0 {
		t.Fatalf("the front desk was emailed %v", templates)
	}

	rec = a.do(request{method: http.MethodGet, path: people, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	listed := decode[peopleBody](t, rec).Items
	if len(listed) != 3 || !listed[0].Contact || listed[0].Name != "Dana Whitfield" || listed[2].ID != jamie.ID ||
		listed[1].Name != "" || listed[1].SignsIn {
		t.Fatalf("the tab: %v", listed)
	}
	dana := listed[0]

	changed := jamieBody(models.MemberQuotes)
	changed["quotes"], changed["invoices"] = true, false
	rec = a.do(request{method: http.MethodPut, path: fmt.Sprintf("%s/%d", people, jamie.ID), cookie: sam, body: changed})
	expect(t, rec, http.StatusOK, "")
	if got := decode[personBody](t, rec); got.Role != models.MemberQuotes || !got.Quotes || got.Invoices {
		t.Fatalf("changed %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPost, path: fmt.Sprintf("%s/%d/sign-in-links", people, jamie.ID), cookie: sam}),
		http.StatusNoContent, "")
	if templates, _ := a.emailsTo(jamie.Email); len(templates) != 3 || templates[2] != "signin_link" {
		t.Fatalf("emailed %v", templates)
	}

	for _, tt := range []struct {
		name, method, path string
		body               any
		status             int
		code               string
	}{
		{"removing the contact", http.MethodDelete, fmt.Sprintf("%s/%d", people, dana.ID), nil, http.StatusConflict, "conflict"},
		{"the contact other than an owner", http.MethodPut, fmt.Sprintf("%s/%d", people, dana.ID),
			map[string]any{"name": "Dana Whitfield", "role": models.MemberPays, "invoices": true}, http.StatusUnprocessableEntity,
			"validation_failed"},
		{"adding her again", http.MethodPost, people, jamieBody(models.MemberPays), http.StatusUnprocessableEntity, "validation_failed"},
		{"a link for one who only gets copies", http.MethodPost, fmt.Sprintf("%s/%d/sign-in-links", people, listed[1].ID), nil,
			http.StatusConflict, "conflict"},
		{"changing nobody", http.MethodPut, people + "/99999", jamieBody(models.MemberPays), http.StatusNotFound, "not_found"},
		{"a person who is not a number", http.MethodPut, people + "/jamie", jamieBody(models.MemberPays), http.StatusBadRequest,
			"bad_request"},
		{"removing one who is not a number", http.MethodDelete, people + "/jamie", nil, http.StatusBadRequest, "bad_request"},
		{"a link for one who is not a number", http.MethodPost, people + "/jamie/sign-in-links", nil, http.StatusBadRequest,
			"bad_request"},
		{"a body that is not a person", http.MethodPost, people, []int{1}, http.StatusUnprocessableEntity, "validation_failed"},
		{"a change that is not a person", http.MethodPut, fmt.Sprintf("%s/%d", people, jamie.ID), []int{1},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"nobody's people", http.MethodGet, "/api/v1/admin/customers/nobody/people", nil, http.StatusNotFound, "not_found"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, a.do(request{method: tt.method, path: tt.path, cookie: sam, body: tt.body}), tt.status, tt.code)
		})
	}

	expect(t, a.do(request{method: http.MethodDelete, path: fmt.Sprintf("%s/%d", people, jamie.ID), cookie: sam}),
		http.StatusNoContent, "")
	if listed := decode[peopleBody](t, a.do(request{method: http.MethodGet, path: people, cookie: sam})).Items; len(listed) != 2 {
		t.Fatalf("after removing Jamie: %v", listed)
	}

	a.member("viewer", "Vic Moreno", models.RoleViewer, samPassword)
	vic := a.signIn("viewer", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodGet, path: people, cookie: vic}), http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodPost, path: people, cookie: vic, body: jamieBody(models.MemberPays)}),
		http.StatusForbidden, "forbidden")
}
