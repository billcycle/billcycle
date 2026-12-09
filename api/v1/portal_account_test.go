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
	"slices"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// accountBody is the customer's company as the portal's Company details reads
// it.
type accountBody struct {
	Name         string   `json:"name"`
	AddressLine1 string   `json:"address_line1"`
	AddressLine2 string   `json:"address_line2"`
	City         string   `json:"city"`
	Region       string   `json:"region"`
	Postcode     string   `json:"postcode"`
	Country      string   `json:"country"`
	TaxID        string   `json:"tax_id"`
	Phone        string   `json:"phone"`
	Contact      string   `json:"contact"`
	Email        string   `json:"email"`
	SendTo       []string `json:"send_to"`
	Language     string   `json:"language"`
	Languages    []string `json:"languages"`
	Currency     string   `json:"currency"`
	Currencies   []string `json:"currencies"`
	Choose       bool     `json:"choose"`
	Billed       bool     `json:"billed"`
	UpdatedAt    string   `json:"updated_at"`
	Whose        []struct {
		Email string `json:"email"`
		Name  string `json:"name"`
		Title string `json:"title"`
	} `json:"whose"`
}

// whose is who the account says is at each address invoices go to, as
// "address: name, title".
func (b accountBody) whose() []string {
	out := []string{}
	for _, w := range b.Whose {
		out = append(out, w.Email+": "+w.Name+", "+w.Title)
	}
	return out
}

// kestrelCard is Kestrel Law's Company card, as the portal saves it.
func kestrelCard() map[string]any {
	return map[string]any{
		"name": "Kestrel Law", "address_line1": "12 Church Street", "address_line2": "Floor 3", "city": "Burlington",
		"region": "VT", "postcode": "05401", "tax_id": "03-0427761", "phone": "(802) 555-0119",
	}
}

// A signed-in customer reads their company, saves its card, adds an address
// for invoices and takes it off again, each change on the trail as their
// contact's; their currency stays while there is one for everyone, and once
// they are billed. Each address invoices go to that is one of their
// people's names them, with their title there: an address nobody has, and
// somebody known by their address alone, name nobody.
func TestThePortalsAccount(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	cookie := a.kestrelSignedIn()
	get := func() accountBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/account", cookie: cookie})
		expect(t, rec, http.StatusOK, "")
		return decode[accountBody](t, rec)
	}

	got := get()
	if got.Name != "Kestrel Law" || got.Contact != "Maya Brooks" || got.Email != "billing@kestrel.example" ||
		!reflect.DeepEqual(got.SendTo, []string{"billing@kestrel.example"}) || got.AddressLine1 != "12 Church Street" ||
		got.City != "Burlington" || got.Region != "VT" || got.Country != "US" || got.Currency != "USD" ||
		!reflect.DeepEqual(got.Currencies, []string{"USD"}) || got.Choose || got.Billed || got.Language != "en" ||
		!reflect.DeepEqual(got.whose(), []string{"billing@kestrel.example: Maya Brooks, "}) {
		t.Fatalf("the account: %+v", got)
	}
	for _, p := range []map[string]any{
		{"name": "Jamie Cole", "email": "jamie@colebookkeeping.example", "title": "Outside bookkeeper",
			"role": "pays", "invoices": true},
		{"email": "desk@kestrel.example", "role": "email", "invoices": true},
	} {
		expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers/kestrel-law/people", cookie: sam,
			body: p}), http.StatusCreated, "")
	}
	if named := get(); !reflect.DeepEqual(named.whose(), []string{
		"billing@kestrel.example: Maya Brooks, ", "jamie@colebookkeeping.example: Jamie Cole, Outside bookkeeper",
	}) {
		t.Fatalf("whose: %q", named.whose())
	}

	rec := a.do(request{method: http.MethodPut, path: "/api/v1/portal/account/company", cookie: cookie, body: kestrelCard()})
	expect(t, rec, http.StatusOK, "")
	if saved := decode[accountBody](t, rec); saved.AddressLine2 != "Floor 3" || saved.TaxID != "03-0427761" ||
		saved.Phone != "(802) 555-0119" || saved.Country != "US" || saved.UpdatedAt == got.UpdatedAt {
		t.Fatalf("saved: %s", rec.Body)
	}
	if again := get(); again.TaxID != "03-0427761" {
		t.Fatalf("read again: %+v", again)
	}
	var e models.Activity
	if err := a.db.Order("id DESC").Take(&e).Error; err != nil {
		t.Fatal(err)
	}
	if e.ActorKind != models.ActorCustomer || e.ActorName != "Maya Brooks" || e.Action != "customers.changed" ||
		e.Details != `{"fields":["phone","tax_id","address"],"name":"Kestrel Law"}` {
		t.Fatalf("the trail: %+v", e)
	}

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/portal/account/addresses", cookie: cookie,
		body: map[string]string{"email": "jamie+books@kestrel.example"}})
	expect(t, rec, http.StatusOK, "")
	if added := decode[accountBody](t, rec); !reflect.DeepEqual(added.SendTo, []string{"billing@kestrel.example",
		"jamie@colebookkeeping.example", "desk@kestrel.example", "jamie+books@kestrel.example"}) ||
		len(added.Whose) != 2 {
		t.Fatalf("added: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodDelete, path: "/api/v1/portal/account/addresses/jamie%2Bbooks%40kestrel.example",
		cookie: cookie})
	expect(t, rec, http.StatusOK, "")
	if removed := decode[accountBody](t, rec); !reflect.DeepEqual(removed.SendTo, []string{"billing@kestrel.example",
		"jamie@colebookkeeping.example", "desk@kestrel.example"}) {
		t.Fatalf("taken off: %s", rec.Body)
	}

	// The currency they have is theirs to keep choosing; another is refused
	// while there is one for everyone.
	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/portal/account/currency", cookie: cookie,
		body: map[string]string{"currency": "USD"}}), http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/portal/account/currency", cookie: cookie,
		body: map[string]string{"currency": "CAD"}}), http.StatusUnprocessableEntity, "validation_failed")

	// They are written to in the language they choose of those offered, all
	// BillCycle writes in until the business says otherwise. One it no
	// longer offers stays theirs, and is listed after those it does.
	if !slices.Equal(got.Languages, utils.Languages()) || got.Language != "en" {
		t.Fatalf("in %q of %q", got.Language, got.Languages)
	}
	rec = a.do(request{method: http.MethodPut, path: "/api/v1/portal/account/language", cookie: cookie,
		body: map[string]string{"language": "de"}})
	expect(t, rec, http.StatusOK, "")
	if saved := decode[accountBody](t, rec); saved.Language != "de" {
		t.Fatalf("saved: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/portal/account/language", cookie: cookie,
		body: map[string]string{"language": "sv"}}), http.StatusUnprocessableEntity, "validation_failed")
	a.member("lchen", "Lee Chen", models.RoleAdmin, leePassword)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/general", cookie: a.signIn("lchen", leePassword, computerUA),
		body: map[string]any{"languages_offered": "fr"}}), http.StatusOK, "")
	if kept := get(); kept.Language != "de" || !slices.Equal(kept.Languages, []string{"en", "fr", "de"}) {
		t.Fatalf("in %q of %q", kept.Language, kept.Languages)
	}

	sentDraft(t, a, sam)
	if billed := get(); !billed.Billed {
		t.Fatalf("after an invoice: %+v", billed)
	}
}

// Only a customer signed in reads or changes their company; what cannot be
// kept is refused, as is taking off the last address or one invoices do not
// go to.
func TestThePortalsAccountRefused(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	cookie := a.kestrelSignedIn()
	nameless := kestrelCard()
	nameless["name"] = " "
	tests := []struct {
		name   string
		cookie *http.Cookie
		req    request
		status int
		code   string
	}{
		{"nobody reads it", nil, request{method: http.MethodGet, path: "/api/v1/portal/account"}, http.StatusUnauthorized, "unauthorized"},
		{"staff read it", sam, request{method: http.MethodGet, path: "/api/v1/portal/account"}, http.StatusUnauthorized, "unauthorized"},
		{"nobody saves the card", nil, request{method: http.MethodPut, path: "/api/v1/portal/account/company", body: kestrelCard()},
			http.StatusUnauthorized, "unauthorized"},
		{"a card with no name", cookie, request{method: http.MethodPut, path: "/api/v1/portal/account/company", body: nameless},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"a card that is no card", cookie, request{method: http.MethodPut, path: "/api/v1/portal/account/company", body: "[]"},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"an address that is none", cookie, request{method: http.MethodPost, path: "/api/v1/portal/account/addresses",
			body: map[string]string{"email": "nobody"}}, http.StatusUnprocessableEntity, "validation_failed"},
		{"an address that is no object", cookie, request{method: http.MethodPost, path: "/api/v1/portal/account/addresses",
			body: "[]"}, http.StatusUnprocessableEntity, "validation_failed"},
		{"one invoices do not go to", cookie, request{method: http.MethodDelete,
			path: "/api/v1/portal/account/addresses/nobody%40kestrel.example"}, http.StatusNotFound, "not_found"},
		{"the last address", cookie, request{method: http.MethodDelete,
			path: "/api/v1/portal/account/addresses/billing%40kestrel.example"}, http.StatusConflict, "conflict"},
		{"a currency that is no object", cookie, request{method: http.MethodPut, path: "/api/v1/portal/account/currency",
			body: "[]"}, http.StatusUnprocessableEntity, "validation_failed"},
		{"a language that is no object", cookie, request{method: http.MethodPut, path: "/api/v1/portal/account/language",
			body: "[]"}, http.StatusUnprocessableEntity, "validation_failed"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.req.cookie = tc.cookie
			expect(t, a.do(tc.req), tc.status, tc.code)
		})
	}
}

// Company details, when the database fails, whether reading what fixes the
// currency, the fields the portal shows or whose each address is, answers
// 500, and says nothing of why.
func TestThePortalsAccountWhenTheDatabaseFails(t *testing.T) {
	// The session reads the customer's people once before the page does.
	for _, f := range []testsupport.Fault{
		{Op: testsupport.Query, Table: "invoices"},
		{Op: testsupport.Query, Table: "custom_fields"},
		{Op: testsupport.Query, Table: "customer_people", After: 1},
	} {
		t.Run(f.Table, func(t *testing.T) {
			a := newAPI(t, "http://localhost:8080")
			billing(t, a)
			cookie := a.kestrelSignedIn()
			testsupport.Fail(t, a.db, f)
			failed(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/account", cookie: cookie}))
		})
	}
}
