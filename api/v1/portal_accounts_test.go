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
	"reflect"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/password"
)

// roleSessionBody is who is signed in, as the sign-in and switching answer
// it: with their role there, what it lets them do, how many customers they
// switch between, the contact, and whether they are to choose.
type roleSessionBody struct {
	portalSessionBody
	Role     string   `json:"role"`
	Can      []string `json:"can"`
	Accounts int      `json:"accounts"`
	Contact  *struct {
		Name      string `json:"name"`
		FirstName string `json:"first_name"`
	} `json:"contact"`
	Choose bool `json:"choose"`
}

// accountsBody is the customers a person switches between.
type accountsBody struct {
	Items []struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
		Role string `json:"role"`
		Open bool   `json:"open"`
		Owed []struct {
			Currency string `json:"currency"`
			Total    int64  `json:"total"`
		} `json:"owed"`
		Overdue  int  `json:"overdue"`
		Clearing bool `json:"clearing"`
	} `json:"items"`
}

// A bookkeeper signs in once for every customer that added them. Jamie owns
// Harbor & Pine and keeps Kestrel Law's books: her password opens Harbor &
// Pine, the first by name, and asks her to choose; the list says where each
// stands; switching opens Kestrel in the same session, as Pays invoices
// there, whose overview is its own; a customer she does not sign in for is
// not found; and staff viewing the portal switch nowhere.
func TestOneSignInSwitchesBetweenCustomers(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harborPine()}),
		http.StatusCreated, "")
	var hp, kestrel models.Customer
	if err := a.db.Where("slug = ?", "harbor-pine-dental").First(&hp).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.db.Where("slug = ?", "kestrel-law").First(&kestrel).Error; err != nil {
		t.Fatal(err)
	}
	a.joins(hp, "Jamie Cole", "jamie@colebookkeeping.example", models.MemberOwner)
	a.joins(kestrel, "Jamie Cole", "jamie@colebookkeeping.example", models.MemberPays)
	hash, err := password.Hash("cole-bookkeeping-books")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.db.Model(&models.Person{}).Where("email_key = ?", "jamie@colebookkeeping.example").
		Update("password_hash", hash).Error; err != nil {
		t.Fatal(err)
	}

	rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/sessions",
		body: map[string]string{"email": "jamie@colebookkeeping.example", "password": "cole-bookkeeping-books"}})
	expect(t, rec, http.StatusCreated, "")
	in := decode[roleSessionBody](t, rec)
	if !in.Choose || in.Customer.Name != "Harbor & Pine Dental" || in.Role != models.MemberOwner || in.Accounts != 2 ||
		in.Person.Name != "Jamie Cole" || in.Contact == nil || in.Contact.Name != "Dana Whitfield" ||
		in.Contact.FirstName != "Dana" || len(in.Can) != 9 {
		t.Fatalf("signed in: %s", rec.Body)
	}
	cookie := portalCookie(rec)

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/accounts", cookie: cookie})
	expect(t, rec, http.StatusOK, "")
	list := decode[accountsBody](t, rec)
	if len(list.Items) != 2 {
		t.Fatalf("accounts %s", rec.Body)
	}
	first, second := list.Items[0], list.Items[1]
	if first.Slug != "harbor-pine-dental" || first.Role != models.MemberOwner || !first.Open || len(first.Owed) != 0 ||
		first.Owed == nil || second.Slug != "kestrel-law" || second.Name != "Kestrel Law" ||
		second.Role != models.MemberPays || second.Open || second.Overdue != 0 || second.Clearing ||
		len(second.Owed) != 1 || second.Owed[0].Currency != "USD" || second.Owed[0].Total != sent.Total {
		t.Fatalf("accounts %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodPut, path: "/api/v1/portal/session/customer", cookie: cookie,
		body: map[string]string{"slug": "kestrel-law"}})
	expect(t, rec, http.StatusOK, "")
	now := decode[roleSessionBody](t, rec)
	if now.Customer.Name != "Kestrel Law" || now.Customer.Slug != "kestrel-law" || now.Role != models.MemberPays ||
		now.Contact == nil || now.Contact.Name != "Maya Brooks" || now.Accounts != 2 ||
		!reflect.DeepEqual(now.Can, []string{"invoices", "pay", "pay_saved", "payments", "subscriptions", "own"}) {
		t.Fatalf("switched: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/overview", cookie: cookie})
	expect(t, rec, http.StatusOK, "")
	if o := decode[overviewBody](t, rec); len(o.Open) != 1 || o.Open[0].Number != sent.Number {
		t.Fatalf("Kestrel's overview: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/payment-methods", cookie: cookie}),
		http.StatusForbidden, "forbidden")

	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/portal/session/customer", cookie: cookie,
		raw: []byte("kestrel-law")}), http.StatusUnprocessableEntity, "validation_failed")
	for _, slug := range []string{"nobody", ""} {
		expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/portal/session/customer", cookie: cookie,
			body: map[string]string{"slug": slug}}), http.StatusNotFound, "not_found")
	}

	view := a.view(sam, "harbor-pine-dental")
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/accounts", cookie: view})
	expect(t, rec, http.StatusOK, "")
	if l := decode[accountsBody](t, rec); len(l.Items) != 1 || l.Items[0].Slug != "harbor-pine-dental" {
		t.Fatalf("a view's accounts: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/portal/session/customer", cookie: view,
		body: map[string]string{"slug": "harbor-pine-dental"}}), http.StatusForbidden, "viewing_only")
}
