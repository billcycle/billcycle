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
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

type customerBody struct {
	Slug       string   `json:"slug"`
	Name       string   `json:"name"`
	Contact    string   `json:"contact"`
	Email      string   `json:"email"`
	SendTo     []string `json:"send_to"`
	Phone      string   `json:"phone"`
	TaxID      string   `json:"tax_id"`
	Line1      string   `json:"address_line1"`
	Line2      string   `json:"address_line2"`
	City       string   `json:"city"`
	Region     string   `json:"region"`
	Postcode   string   `json:"postcode"`
	Country    string   `json:"country"`
	TermsDays  int      `json:"terms_days"`
	Currency   string   `json:"currency"`
	Language   string   `json:"language"`
	Since      string   `json:"since"`
	AddedBy    string   `json:"added_by"`
	ArchivedAt *string  `json:"archived_at"`
	CreatedAt  string   `json:"created_at"`
	Reminders  bool     `json:"reminders"`
	Fixed      string   `json:"fixed"`
	Portal     struct {
		Standing string  `json:"standing"`
		At       *string `json:"at"`
		Contact  struct {
			Standing string  `json:"standing"`
			At       *string `json:"at"`
			Password bool    `json:"password"`
		} `json:"contact"`
	} `json:"portal"`
}

type customersBody struct {
	Items  []customerBody `json:"items"`
	Total  int64          `json:"total"`
	Limit  int            `json:"limit"`
	Offset int            `json:"offset"`
	Counts struct {
		All      int64 `json:"all"`
		Archived int64 `json:"archived"`
	} `json:"counts"`
}

type clashBody struct {
	Field   string `json:"field"`
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	AddedBy string `json:"added_by"`
	AddedAt string `json:"added_at"`
}

type noteBody struct {
	ID         uint64 `json:"id"`
	AuthorName string `json:"author_name"`
	Body       string `json:"body"`
	Pinned     bool   `json:"pinned"`
}

type entryBody struct {
	ActorKind string         `json:"actor_kind"`
	ActorName string         `json:"actor_name"`
	Action    string         `json:"action"`
	Details   map[string]any `json:"details"`
}

// harborPine is a customer as the form sends one.
func harborPine() map[string]any {
	return map[string]any{
		"name": "Harbor & Pine Dental", "contact": "Dana Whitfield", "email": "billing@harborpine.example",
		"phone": "(207) 555-0186", "tax_id": "47-2918360", "address_line1": "88 Commercial Street",
		"address_line2": "Suite 2", "city": "Portland", "region": "Maine", "postcode": "04101", "country": "us",
		"terms_days": 15,
	}
}

func (a *api) customers(cookie *http.Cookie, query string) customersBody {
	a.t.Helper()
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers" + query, cookie: cookie})
	expect(a.t, rec, http.StatusOK, "")
	return decode[customersBody](a.t, rec)
}

// A customer is added, found, changed, written about, archived and brought
// back through the API, each step said on the customer's activity, and
// General counts them by currency and language.
func TestCustomersThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)

	if got := a.customers(sam, ""); len(got.Items) != 0 || got.Total != 0 || got.Counts.All != 0 || got.Limit != 50 {
		t.Fatalf("before any customer: %+v", got)
	}

	// What the form offers, as the settings stand: one currency for everyone.
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/choices", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	choices := decode[struct {
		Currencies []string            `json:"currencies"`
		Choose     bool                `json:"choose"`
		Currency   string              `json:"currency"`
		Languages  []string            `json:"languages"`
		Language   string              `json:"language"`
		Terms      []int               `json:"terms"`
		TermsDays  int                 `json:"terms_days"`
		Countries  []string            `json:"countries"`
		Regions    map[string][]string `json:"regions"`
		Reminders  struct {
			Before bool  `json:"before"`
			After  []int `json:"after"`
		} `json:"reminders"`
		Invite bool `json:"invite"`
	}](t, rec)
	if !slices.Equal(choices.Currencies, []string{"USD"}) || choices.Choose || choices.Currency != "USD" ||
		!slices.Equal(choices.Languages, utils.Languages()) || choices.Language != "en" || !choices.Invite ||
		!slices.Equal(choices.Terms, []int{0, 7, 15, 30, 45, 60}) || choices.TermsDays != 30 ||
		!slices.Contains(choices.Countries, "US") || !slices.Contains(choices.Regions["US"], "ME") || !slices.Contains(choices.Regions["CA"], "ON") ||
		!choices.Reminders.Before || !slices.Equal(choices.Reminders.After, []int{3, 7, 14}) {
		t.Fatalf("choices %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harborPine()})
	expect(t, rec, http.StatusCreated, "")
	c := decode[customerBody](t, rec)
	if c.Slug != "harbor-pine-dental" || c.Region != "ME" || c.Country != "US" || c.TermsDays != 15 ||
		c.Currency != "USD" || c.Language != "en" || !slices.Equal(c.SendTo, []string{"billing@harborpine.example"}) ||
		c.AddedBy != "Sam Ortiz" || c.ArchivedAt != nil || c.Since == "" || c.Line2 != "Suite 2" || !c.Reminders {
		t.Fatalf("added %s", rec.Body)
	}
	path := "/api/v1/admin/customers/" + c.Slug

	// The form asks as it is filled in, and a customer is no clash with
	// themselves.
	check := func(body map[string]string) []clashBody {
		t.Helper()
		rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers/checks", cookie: sam, body: body})
		expect(t, rec, http.StatusOK, "")
		return decode[struct {
			Clashes []clashBody `json:"clashes"`
		}](t, rec).Clashes
	}
	if got := check(map[string]string{"name": "harbor &  pine DENTAL", "email": "BILLING@harborpine.example"}); len(got) != 2 ||
		got[0].Field != "name" || got[1].Field != "email" || got[0].Slug != c.Slug || got[0].AddedBy != "Sam Ortiz" ||
		got[0].AddedAt == "" {
		t.Fatalf("clashes %+v", got)
	}
	if got := check(map[string]string{"name": "Harbor & Pine Dental", "except": c.Slug}); len(got) != 0 {
		t.Fatalf("clashes with itself %+v", got)
	}
	if got := check(map[string]string{"name": "Juniper Ridge Veterinary"}); got == nil || len(got) != 0 {
		t.Fatalf("clashes of a new name %+v, want an empty list", got)
	}

	// Saved anyway, the second is refused, naming the first.
	second := harborPine()
	second["name"] = "Harbor and Pine"
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: second})
	expect(t, rec, http.StatusConflict, "conflict")
	refused := decode[errorBody](t, rec)
	clashes, _ := refused.Details["clashes"].([]any)
	if refused.Error != "Used by Harbor & Pine Dental." || refused.Details["field"] != "email" || len(clashes) != 1 {
		t.Fatalf("the second %s", rec.Body)
	}

	// Found by a search, and on its own.
	a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: map[string]any{
		"name": "Juniper Ridge Veterinary", "email": "office@juniper.example",
	}})
	if got := a.customers(sam, "?q=dental"); got.Total != 1 || got.Items[0].Slug != c.Slug || got.Counts.All != 2 {
		t.Fatalf("searched %+v", got)
	}
	if got := a.customers(sam, "?sort=newest&limit=1"); got.Total != 2 || len(got.Items) != 1 ||
		got.Items[0].Slug != "juniper-ridge-veterinary" || got.Limit != 1 {
		t.Fatalf("newest first %+v", got)
	}
	rec = a.do(request{method: http.MethodGet, path: path, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[customerBody](t, rec); got.Name != "Harbor & Pine Dental" || got.TaxID != "47-2918360" ||
		got.Fixed != "" {
		t.Fatalf("read %s", rec.Body)
	}

	// Changed: the slug stays, and what was left out is emptied, but for the
	// terms, which are kept; and they are left out of reminders.
	changed := map[string]any{
		"name": "Harbor & Pine Family Dental", "contact": "Dana Whitfield", "email": "billing@harborpine.example",
		"send_to": []string{"billing@harborpine.example", "dana@harborpine.example"}, "city": "Portland",
		"region": "ME", "country": "US", "reminders": false,
	}
	rec = a.do(request{method: http.MethodPut, path: path, cookie: sam, body: changed})
	expect(t, rec, http.StatusOK, "")
	if got := decode[customerBody](t, rec); got.Slug != c.Slug || got.Name != "Harbor & Pine Family Dental" ||
		got.Phone != "" || got.Line1 != "" || got.TermsDays != 15 || len(got.SendTo) != 2 || got.Reminders {
		t.Fatalf("changed %s", rec.Body)
	}

	// A note, pinned.
	rec = a.do(request{method: http.MethodPost, path: path + "/notes", cookie: sam,
		body: map[string]string{"body": "The front desk closes at 4."}})
	expect(t, rec, http.StatusCreated, "")
	note := decode[noteBody](t, rec)
	if note.AuthorName != "Sam Ortiz" || note.Body != "The front desk closes at 4." || note.Pinned {
		t.Fatalf("note %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPatch, path: fmt.Sprintf("%s/notes/%d", path, note.ID), cookie: sam,
		body: map[string]bool{"pinned": true}})
	expect(t, rec, http.StatusOK, "")
	if !decode[noteBody](t, rec).Pinned {
		t.Fatalf("pinned %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: path + "/notes", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if notes := decode[struct {
		Items []noteBody `json:"items"`
	}](t, rec).Items; len(notes) != 1 || !notes[0].Pinned {
		t.Fatalf("notes %s", rec.Body)
	}

	// Archived, and brought back.
	rec = a.do(request{method: http.MethodPut, path: path + "/archive", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if decode[customerBody](t, rec).ArchivedAt == nil {
		t.Fatalf("archived %s", rec.Body)
	}
	if got := a.customers(sam, "?status=archived"); got.Total != 1 || got.Counts.All != 1 || got.Counts.Archived != 1 {
		t.Fatalf("archived list %+v", got)
	}
	rec = a.do(request{method: http.MethodDelete, path: path + "/archive", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if decode[customerBody](t, rec).ArchivedAt != nil {
		t.Fatalf("brought back %s", rec.Body)
	}

	// Each step is on the customer's activity, newest first, with what its
	// words need.
	rec = a.do(request{method: http.MethodGet, path: path + "/activity?limit=3", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	entries := decode[struct {
		Items []entryBody `json:"items"`
	}](t, rec).Items
	var actions []string
	for _, e := range entries {
		actions = append(actions, e.Action)
	}
	if want := []string{"customers.restored", "customers.archived", "customers.note_pinned"}; !slices.Equal(actions, want) {
		t.Fatalf("activity %q, want %q", actions, want)
	}
	if e := entries[2]; e.ActorKind != models.ActorStaff || e.ActorName != "Sam Ortiz" ||
		e.Details["note"] != "The front desk closes at 4." || e.Details["name"] != "Harbor & Pine Family Dental" {
		t.Fatalf("the pin's entry %+v", e)
	}
	rec = a.do(request{method: http.MethodGet, path: path + "/activity", cookie: sam})
	if all := decode[struct {
		Items []entryBody `json:"items"`
	}](t, rec).Items; len(all) != 6 || all[5].Action != "customers.added" {
		t.Fatalf("all the activity %s", rec.Body)
	}

	// General says how many customers each currency and language has, and
	// Invoices & quotes how many are on each terms: Harbor & Pine on the 15
	// days it was given, Juniper Ridge on the 30 a new customer starts on.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	inUse := decode[struct {
		InUse struct {
			Currencies map[string]int64 `json:"currencies"`
			Languages  map[string]int64 `json:"languages"`
			Terms      map[string]int64 `json:"terms"`
		} `json:"in_use"`
	}](t, rec).InUse
	if inUse.Currencies["USD"] != 2 || len(inUse.Currencies) != 1 || inUse.Languages["en"] != 2 ||
		len(inUse.Terms) != 2 || inUse.Terms["15"] != 1 || inUse.Terms["30"] != 1 {
		t.Fatalf("in use %s", rec.Body)
	}
}

// The customer form says what a contact invited could save in the portal, in
// each currency a customer may be billed in: nothing while no provider takes
// payments, and while one does, each way Settings › Payments offers in that
// currency, with those autopay charges.
func TestWhatTheCustomerFormSaysCanBeSaved(t *testing.T) {
	type saving struct {
		Ways    []string `json:"ways"`
		Autopay []string `json:"autopay"`
	}
	every := []string{models.MethodCard, models.MethodPayPal, models.MethodBankAccount}
	tests := []struct {
		name    string
		api     func(t *testing.T) *api
		general map[string]any
		want    map[string]saving
	}{
		{
			name: "no provider takes payments",
			api:  func(t *testing.T) *api { return newAPI(t, "http://localhost:8080") },
			want: map[string]saving{"USD": {Ways: []string{}, Autopay: []string{}}},
		},
		{
			name: "the providers take them",
			api:  standIn,
			want: map[string]saving{"USD": {Ways: every, Autopay: every}},
		},
		{
			name: "customers choose their currency",
			api:  standIn, general: map[string]any{"customers_choose_currency": true, "currencies_offered": "USD,CAD,HUF"},
			want: map[string]saving{
				"USD": {Ways: every, Autopay: every},
				"CAD": {Ways: every[:2], Autopay: every[:2]},
				"HUF": {Ways: every[:1], Autopay: every[:1]},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := tt.api(t)
			a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
			sam := a.signIn("sortiz", samPassword, computerUA)
			if tt.general != nil {
				expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/general", cookie: sam,
					body: tt.general}), http.StatusOK, "")
			}
			rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/choices", cookie: sam})
			expect(t, rec, http.StatusOK, "")
			got := decode[struct {
				Saving map[string]saving `json:"saving"`
			}](t, rec).Saving
			if len(got) != len(tt.want) {
				t.Fatalf("saving %s", rec.Body)
			}
			for currency, want := range tt.want {
				if s, ok := got[currency]; !ok || s.Ways == nil || s.Autopay == nil || !slices.Equal(s.Ways, want.Ways) ||
					!slices.Equal(s.Autopay, want.Autopay) {
					t.Errorf("saving in %s: %s", currency, rec.Body)
				}
			}
		})
	}
}

// An entry whose details are not JSON, as a row brought in from elsewhere
// might be, is sent with none rather than spoiling the whole answer.
func TestAnEntryWithoutDetails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harborPine()})
	expect(t, rec, http.StatusCreated, "")
	if err := a.db.Model(&models.Activity{}).Where("action = ?", "customers.added").Update("details", "").Error; err != nil {
		t.Fatal(err)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/harbor-pine-dental/activity", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	var got struct {
		Items []struct {
			Details json.RawMessage `json:"details"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got.Items) != 1 || string(got.Items[0].Details) != "{}" {
		t.Fatalf("activity %s (%v)", rec.Body, err)
	}
}

// Everybody signed in sees the customers; a Viewer changes none and does not
// get the form's choices; Staff add and change them but do not see Activity;
// nobody signed out reaches any of it.
func TestWhoReachesTheCustomers(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harborPine()}),
		http.StatusCreated, "")
	kim := a.signIn("kpark", kimPassword, computerUA)
	lee := a.signIn("lchen", leePassword, computerUA)
	path := "/api/v1/admin/customers/harbor-pine-dental"

	tests := []struct {
		name   string
		cookie *http.Cookie
		req    request
		status int
	}{
		{"a Viewer lists them", kim, request{method: http.MethodGet, path: "/api/v1/admin/customers"}, http.StatusOK},
		{"a Viewer opens one", kim, request{method: http.MethodGet, path: path}, http.StatusOK},
		{"a Viewer reads the notes", kim, request{method: http.MethodGet, path: path + "/notes"}, http.StatusOK},
		{"a Viewer reads the activity", kim, request{method: http.MethodGet, path: path + "/activity"}, http.StatusOK},
		{"a Viewer reads where one stands", kim, request{method: http.MethodGet, path: path + "/account"}, http.StatusOK},
		{"Staff read where one stands", lee, request{method: http.MethodGet, path: path + "/account"}, http.StatusOK},
		{"a Viewer asks for the form's choices", kim, request{method: http.MethodGet, path: "/api/v1/admin/customers/choices"},
			http.StatusForbidden},
		{"a Viewer adds one", kim, request{method: http.MethodPost, path: "/api/v1/admin/customers",
			body: map[string]string{"name": "Juniper Ridge", "email": "office@juniper.example"}}, http.StatusForbidden},
		{"a Viewer asks who has a name", kim, request{method: http.MethodPost, path: "/api/v1/admin/customers/checks",
			body: map[string]string{"name": "Juniper Ridge"}}, http.StatusForbidden},
		{"a Viewer changes one", kim, request{method: http.MethodPut, path: path, body: harborPine()}, http.StatusForbidden},
		{"a Viewer archives one", kim, request{method: http.MethodPut, path: path + "/archive"}, http.StatusForbidden},
		{"a Viewer brings one back", kim, request{method: http.MethodDelete, path: path + "/archive"}, http.StatusForbidden},
		{"a Viewer writes a note", kim, request{method: http.MethodPost, path: path + "/notes",
			body: map[string]string{"body": "Hello."}}, http.StatusForbidden},
		{"a Viewer pins a note", kim, request{method: http.MethodPatch, path: path + "/notes/1",
			body: map[string]bool{"pinned": true}}, http.StatusForbidden},
		{"Staff ask for the form's choices", lee, request{method: http.MethodGet, path: "/api/v1/admin/customers/choices"},
			http.StatusOK},
		{"Staff add one", lee, request{method: http.MethodPost, path: "/api/v1/admin/customers",
			body: map[string]string{"name": "Juniper Ridge", "email": "office@juniper.example"}}, http.StatusCreated},
		{"Staff write a note", lee, request{method: http.MethodPost, path: path + "/notes",
			body: map[string]string{"body": "Hello."}}, http.StatusCreated},
		{"Staff read the activity", lee, request{method: http.MethodGet, path: path + "/activity"}, http.StatusForbidden},
		{"nobody lists them", nil, request{method: http.MethodGet, path: "/api/v1/admin/customers"}, http.StatusUnauthorized},
		{"nobody adds one", nil, request{method: http.MethodPost, path: "/api/v1/admin/customers", body: harborPine()},
			http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = tt.cookie
			expect(t, a.do(tt.req), tt.status, "")
		})
	}
}

// What cannot be read is refused before anything is done: a body that is not
// the form, a note's id that is not one, a pin that says nothing, a status
// there is none of, and a customer nobody is.
func TestTheCustomersRefuseWhatTheyCannotRead(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harborPine()}),
		http.StatusCreated, "")
	entries := a.rows(&models.Activity{})
	path := "/api/v1/admin/customers/harbor-pine-dental"
	nobody := "/api/v1/admin/customers/nobody"

	tests := []struct {
		name   string
		req    request
		status int
		code   string
	}{
		{"a customer who is not an object", request{method: http.MethodPost, path: "/api/v1/admin/customers",
			body: "Harbor & Pine Dental"}, http.StatusUnprocessableEntity, "validation_failed"},
		{"terms that are not a number", request{method: http.MethodPut, path: path,
			body: map[string]any{"name": "Harbor", "email": "a@b.example", "terms_days": "net 30"}},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"a customer with no name", request{method: http.MethodPost, path: "/api/v1/admin/customers",
			body: map[string]string{"email": "office@juniper.example"}}, http.StatusUnprocessableEntity, "validation_failed"},
		{"a check that is not an object", request{method: http.MethodPost, path: "/api/v1/admin/customers/checks",
			body: []string{"Harbor"}}, http.StatusUnprocessableEntity, "validation_failed"},
		{"a check except for nobody", request{method: http.MethodPost, path: "/api/v1/admin/customers/checks",
			body: map[string]string{"name": "Harbor", "except": "nobody"}}, http.StatusNotFound, "not_found"},
		{"a note that is not text", request{method: http.MethodPost, path: path + "/notes",
			body: map[string]int{"body": 4}}, http.StatusUnprocessableEntity, "validation_failed"},
		{"a pin for a note that is not one", request{method: http.MethodPatch, path: path + "/notes/first",
			body: map[string]bool{"pinned": true}}, http.StatusBadRequest, "bad_request"},
		{"a pin that is not an object", request{method: http.MethodPatch, path: path + "/notes/1", body: true},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"a pin that says nothing", request{method: http.MethodPatch, path: path + "/notes/1", body: map[string]any{}},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"a pin for a note nobody wrote", request{method: http.MethodPatch, path: path + "/notes/99",
			body: map[string]bool{"pinned": true}}, http.StatusNotFound, "not_found"},
		{"a status there is none of", request{method: http.MethodGet, path: "/api/v1/admin/customers?status=late"},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"reading nobody", request{method: http.MethodGet, path: nobody}, http.StatusNotFound, "not_found"},
		{"changing nobody", request{method: http.MethodPut, path: nobody, body: harborPine()}, http.StatusNotFound, "not_found"},
		{"archiving nobody", request{method: http.MethodPut, path: nobody + "/archive"}, http.StatusNotFound, "not_found"},
		{"bringing nobody back", request{method: http.MethodDelete, path: nobody + "/archive"}, http.StatusNotFound, "not_found"},
		{"nobody's notes", request{method: http.MethodGet, path: nobody + "/notes"}, http.StatusNotFound, "not_found"},
		{"a note about nobody", request{method: http.MethodPost, path: nobody + "/notes",
			body: map[string]string{"body": "Hello."}}, http.StatusNotFound, "not_found"},
		{"nobody's activity", request{method: http.MethodGet, path: nobody + "/activity"}, http.StatusNotFound, "not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = sam
			expect(t, a.do(tt.req), tt.status, tt.code)
		})
	}
	if n, now := a.rows(&models.Customer{}), a.rows(&models.Activity{}); n != 1 || now != entries {
		t.Fatalf("%d customers and %d entries on the trail, want 1 and %d", n, now, entries)
	}
}

// Each change to a customer is made whole or not at all: a database that
// fails partway answers 500 and leaves the customer, their notes and the
// trail as they were. Reading fails as plainly.
func TestCustomersWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harborPine()}),
		http.StatusCreated, "")
	path := "/api/v1/admin/customers/harbor-pine-dental"
	rec := a.do(request{method: http.MethodPost, path: path + "/notes", cookie: sam, body: map[string]string{"body": "Closes at 4."}})
	expect(t, rec, http.StatusCreated, "")
	note := decode[noteBody](t, rec)
	entries := a.rows(&models.Activity{})
	customers := testsupport.Fault{Op: testsupport.Query, Table: "customers"}
	// The list counts its customers, reads its page, then counts each tab;
	// then it reads what those on the page owe, and adds up what everybody
	// owes and what those it holds owe.
	counting := testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 2}
	owes := testsupport.Fault{Op: testsupport.Row, Table: "invoices"}

	tests := []struct {
		name  string
		req   request
		fault testsupport.Fault
	}{
		{"listing them", request{method: http.MethodGet, path: "/api/v1/admin/customers"}, customers},
		{"counting the tabs", request{method: http.MethodGet, path: "/api/v1/admin/customers"}, counting},
		{"reading what they owe", request{method: http.MethodGet, path: "/api/v1/admin/customers"}, owes},
		{"adding up what everybody owes", request{method: http.MethodGet, path: "/api/v1/admin/customers"},
			testsupport.Fault{Op: testsupport.Row, Table: "invoices", After: 1}},
		{"adding up what those listed owe", request{method: http.MethodGet, path: "/api/v1/admin/customers"},
			testsupport.Fault{Op: testsupport.Row, Table: "invoices", After: 2}},
		{"reading their subscriptions", request{method: http.MethodGet, path: "/api/v1/admin/customers"},
			testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"}},
		{"reading where one stands: the customer", request{method: http.MethodGet, path: path + "/account"}, customers},
		{"reading where one stands: the invoices", request{method: http.MethodGet, path: path + "/account"},
			testsupport.Fault{Op: testsupport.Query, Table: "invoices"}},
		{"reading where one stands: the subscription", request{method: http.MethodGet, path: path + "/account"},
			testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"}},
		{"reading one", request{method: http.MethodGet, path: path}, customers},
		{"reading whether one was billed", request{method: http.MethodGet, path: path},
			testsupport.Fault{Op: testsupport.Query, Table: "invoices"}},
		{"reading whether one has paid", request{method: http.MethodGet, path: path},
			testsupport.Fault{Op: testsupport.Query, Table: "payments"}},
		{"asking who has a name", request{method: http.MethodPost, path: "/api/v1/admin/customers/checks",
			body: map[string]string{"name": "Harbor & Pine Dental"}}, customers},
		{"asking who else has a name", request{method: http.MethodPost, path: "/api/v1/admin/customers/checks",
			body: map[string]string{"name": "Harbor & Pine Dental", "except": "harbor-pine-dental"}}, customers},
		{"adding one", request{method: http.MethodPost, path: "/api/v1/admin/customers",
			body: map[string]string{"name": "Juniper Ridge", "email": "office@juniper.example"}}, trail},
		{"changing one", request{method: http.MethodPut, path: path, body: map[string]any{
			"name": "Harbor & Pine Family Dental", "email": "billing@harborpine.example"}}, trail},
		{"archiving one", request{method: http.MethodPut, path: path + "/archive"}, trail},
		{"reading the notes' customer", request{method: http.MethodGet, path: path + "/notes"}, customers},
		{"reading the notes", request{method: http.MethodGet, path: path + "/notes"},
			testsupport.Fault{Op: testsupport.Query, Table: "customer_notes"}},
		{"writing a note", request{method: http.MethodPost, path: path + "/notes", body: map[string]string{"body": "Hello."}}, trail},
		{"pinning a note", request{method: http.MethodPatch, path: fmt.Sprintf("%s/notes/%d", path, note.ID),
			body: map[string]bool{"pinned": true}}, trail},
		{"reading the activity's customer", request{method: http.MethodGet, path: path + "/activity"}, customers},
		{"reading the activity", request{method: http.MethodGet, path: path + "/activity"},
			testsupport.Fault{Op: testsupport.Query, Table: "activity"}},
		{"counting the customers for General", request{method: http.MethodGet, path: "/api/v1/admin/settings"},
			testsupport.Fault{Op: testsupport.Row, Table: "customers"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			tt.req.cookie = sam
			failed(t, a.do(tt.req))
		})
	}

	// The list reads the saved method autopay charges, and the invoices it
	// is retrying, only for a customer it charges, which Harbor is for the
	// moment.
	var harbor models.Customer
	if err := a.db.Where("slug = ?", "harbor-pine-dental").Take(&harbor).Error; err != nil {
		t.Fatal(err)
	}
	a.chargesCard(t, harbor.ID)
	for name, fault := range map[string]testsupport.Fault{
		"reading the methods autopay charges":      {Op: testsupport.Query, Table: "payment_methods"},
		"reading the invoices autopay is retrying": {Op: testsupport.Query, Table: "invoices"},
	} {
		t.Run(name, func(t *testing.T) {
			testsupport.Fail(t, a.db, fault)
			failed(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers", cookie: sam}))
		})
	}
	if err := a.db.Model(&harbor).UpdateColumns(map[string]any{"autopay": models.AutopayOff, "autopay_method_id": nil}).
		Error; err != nil {
		t.Fatal(err)
	}

	// Bringing one back has nothing to undo while it is on the lists, so it
	// is tried on one archived.
	expect(t, a.do(request{method: http.MethodPut, path: path + "/archive", cookie: sam}), http.StatusOK, "")
	entries++
	t.Run("bringing one back", func(t *testing.T) {
		testsupport.Fail(t, a.db, trail)
		failed(t, a.do(request{method: http.MethodDelete, path: path + "/archive", cookie: sam}))
	})

	var got models.Customer
	if err := a.db.Where("slug = ?", "harbor-pine-dental").First(&got).Error; err != nil {
		t.Fatal(err)
	}
	if got.Name != "Harbor & Pine Dental" || got.Phone != "(207) 555-0186" || got.ArchivedAt == nil {
		t.Fatalf("the customer after the failures: %q, %q, archived %v", got.Name, got.Phone, got.ArchivedAt)
	}
	var notes []models.CustomerNote
	if err := a.db.Find(&notes).Error; err != nil || len(notes) != 1 || notes[0].Pinned {
		t.Fatalf("notes after the failures: %+v (%v)", notes, err)
	}
	if n, now := a.rows(&models.Customer{}), a.rows(&models.Activity{}); n != 1 || now != entries {
		t.Fatalf("%d customers and %d entries on the trail, want 1 and %d", n, now, entries)
	}
	if body := a.do(request{method: http.MethodGet, path: path, cookie: sam}).Body.String(); !strings.Contains(body, "archived_at") {
		t.Fatalf("read after the failures: %s", body)
	}
}

// What admin says of a customer's people is read with each answer about the
// customer: a database that fails to read them answers 500, after a change
// it was asked for, which stands, as much as on a page only read.
func TestACustomersPeopleWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harborPine()}),
		http.StatusCreated, "")
	path := "/api/v1/admin/customers/harbor-pine-dental"
	people := func(after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: "customer_people", After: after}
	}
	tests := []struct {
		name  string
		req   request
		fault testsupport.Fault
	}{
		{"listing them", request{method: http.MethodGet, path: "/api/v1/admin/customers"}, people(0)},
		{"reading one", request{method: http.MethodGet, path: path}, people(0)},
		// Adding one reads whether its contact belongs to it already, and who
		// its contact was, before the answer reads its people.
		{"adding one", request{method: http.MethodPost, path: "/api/v1/admin/customers",
			body: map[string]string{"name": "Juniper Ridge", "email": "office@juniper.example"}}, people(2)},
		{"changing one", request{method: http.MethodPut, path: path, body: map[string]any{
			"name": "Harbor & Pine Family Dental", "contact": "Dana Whitfield", "email": "billing@harborpine.example"}}, people(0)},
		{"archiving one", request{method: http.MethodPut, path: path + "/archive"}, people(0)},
		{"bringing one back", request{method: http.MethodDelete, path: path + "/archive"}, people(0)},
		// Sending a link reads the contact it goes to first.
		{"sending a sign-in link", request{method: http.MethodPost, path: path + "/sign-in-links"}, people(1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			tt.req.cookie = sam
			failed(t, a.do(tt.req))
		})
	}
}
