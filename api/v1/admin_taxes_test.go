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
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// taxPageBody is Settings › Taxes as the API answers it.
type taxPageBody struct {
	Today     string   `json:"today"`
	Countries []string `json:"countries"`
	Regions   []struct {
		ID      uint64 `json:"id"`
		Country string `json:"country"`
		Region  string `json:"region"`
		Taxes   []struct {
			ID           uint64 `json:"id"`
			Name         string `json:"name"`
			Registration string `json:"registration"`
			Rate         string `json:"rate"`
			Next         *struct {
				Rate string `json:"rate"`
				From string `json:"from"`
			} `json:"next"`
		} `json:"taxes"`
		Locals []struct {
			Town string `json:"town"`
			Rate string `json:"rate"`
		} `json:"locals"`
		ReverseCharge bool `json:"reverse_charge"`
		Customers     int  `json:"customers"`
		InTowns       int  `json:"in_towns"`
		Quotes        []struct {
			Number   string `json:"number"`
			Customer string `json:"customer"`
		} `json:"quotes"`
	} `json:"regions"`
	Elsewhere struct {
		Customers int `json:"customers"`
		Places    []struct {
			Country   string `json:"country"`
			Region    string `json:"region"`
			Customers int    `json:"customers"`
		} `json:"places"`
		NoPlace int `json:"no_place"`
	} `json:"elsewhere"`
	Rates []struct {
		ID       uint64 `json:"id"`
		Name     string `json:"name"`
		Rate     string `json:"rate"`
		Default  bool   `json:"default"`
		Invoices int    `json:"invoices"`
	} `json:"rates"`
	Exempt []struct {
		Slug        string `json:"slug"`
		Name        string `json:"name"`
		Certificate string `json:"certificate"`
		Expires     string `json:"expires"`
	} `json:"exempt"`
	Counts    string `json:"counts"`
	Collected []struct {
		Currency string `json:"currency"`
		Amount   int64  `json:"amount"`
	} `json:"collected"`
	ExemptInvoices int `json:"exempt_invoices"`
}

// taxBody is what a customer, or a place, pays today.
type taxBody struct {
	By    string `json:"by"`
	Rates []struct {
		Kind   string `json:"kind"`
		Region string `json:"region"`
		Town   string `json:"town"`
		Name   string `json:"name"`
		Rate   string `json:"rate"`
	} `json:"rates"`
	None      string `json:"none"`
	BadNumber bool   `json:"bad_number"`
}

// says is a tax as a test compares it: each rate as kind:where=rate, or why
// there are none.
func (b taxBody) says() string {
	if len(b.Rates) == 0 {
		return b.By + " none=" + b.None
	}
	s := b.By
	for _, r := range b.Rates {
		s += fmt.Sprintf(" %s:%s%s%s=%s", r.Kind, r.Region, r.Town, r.Name, r.Rate)
	}
	return s
}

// vermontBody is Vermont as Add a state or region sends it.
func vermontBody() map[string]any {
	return map[string]any{
		"country": "US", "region": "Vermont",
		"taxes":  []map[string]string{{"rate": "6", "registration": "SUT-0042871"}},
		"locals": []map[string]string{{"town": "Burlington", "rate": "1"}},
	}
}

// newHampshireBody is New Hampshire, which charges no sales tax.
func newHampshireBody() map[string]any {
	return map[string]any{"country": "US", "region": "NH", "taxes": []map[string]string{{"rate": "0"}}}
}

// taxPage is Settings › Taxes, as the person signed in with cookie reads it.
func (a *api) taxPage(cookie *http.Cookie) taxPageBody {
	a.t.Helper()
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/taxes", cookie: cookie})
	expect(a.t, rec, http.StatusOK, "")
	return decode[taxPageBody](a.t, rec)
}

// Sales tax is set up through the API: charged by location, a state listed
// with a town's rate, a rate changed from a day, a customer there paying
// both and then marked exempt; the one-rate way's named rates added,
// changed and taken off; and each change is on the trail.
func TestTaxesThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)

	page := a.taxPage(sam)
	if page.Today != time.Now().UTC().Format(time.DateOnly) || !slices.Contains(page.Countries, "NZ") || page.Regions == nil || len(page.Regions) != 0 ||
		page.Rates == nil || page.Exempt == nil || page.Elsewhere.Places == nil || len(page.Collected) != 1 ||
		page.Collected[0].Currency != "USD" || page.Collected[0].Amount != 0 || page.ExemptInvoices != 0 {
		t.Fatalf("before anything: %+v", page)
	}

	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/taxes", cookie: sam,
		body: map[string]any{"tax_by": "location"}}), http.StatusOK, "")

	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/taxes/regions", cookie: sam, body: vermontBody()})
	expect(t, rec, http.StatusCreated, "")
	page = decode[taxPageBody](t, rec)
	if len(page.Regions) != 1 || page.Regions[0].Region != "VT" || len(page.Regions[0].Taxes) != 1 ||
		page.Regions[0].Taxes[0].ID != page.Regions[0].ID || page.Regions[0].Taxes[0].Name != "" ||
		page.Regions[0].Taxes[0].Rate != "6" || page.Regions[0].Taxes[0].Next != nil || len(page.Regions[0].Locals) != 1 || page.Regions[0].Locals[0].Town != "Burlington" || page.Regions[0].Locals[0].Rate != "1" ||
		page.Regions[0].Quotes == nil || len(page.Regions[0].Quotes) != 0 {
		t.Fatalf("listed: %s", rec.Body)
	}
	vt := fmt.Sprintf("/api/v1/admin/taxes/regions/%d", page.Regions[0].ID)

	rec = a.do(request{method: http.MethodPost, path: vt + "/rates", cookie: sam, body: map[string]string{"rate": "6.5", "from": "2099-01-01"}})
	expect(t, rec, http.StatusCreated, "")
	if next := decode[taxPageBody](t, rec).Regions[0].Taxes[0].Next; next == nil || next.Rate != "6.5" || next.From != "2099-01-01" {
		t.Fatalf("changed from a day: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPut, path: vt, cookie: sam, body: map[string]any{
		"taxes":  []map[string]any{{"id": page.Regions[0].ID, "registration": "SUT-0042872"}},
		"locals": []map[string]string{{"town": "Burlington", "rate": "1"}, {"town": "Winooski", "rate": "1"}},
	}})
	expect(t, rec, http.StatusOK, "")
	if r := decode[taxPageBody](t, rec).Regions[0]; len(r.Taxes) != 1 || r.Taxes[0].Registration != "SUT-0042872" || len(r.Locals) != 2 {
		t.Fatalf("edited: %s", rec.Body)
	}

	// The customer form says what an address pays as it is typed.
	place := func(query string) string {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/taxes/place" + query, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[taxBody](t, rec).says()
	}
	if got := place("?country=us&region=Vermont&city=burlington"); got != "location state:VT=6 local:VTBurlington=1" {
		t.Errorf("Burlington pays %s", got)
	}
	if got := place("?country=US&region=NY&city=Albany"); got != "location none=not_registered" {
		t.Errorf("Albany pays %s", got)
	}
	if got := place(""); got != "location none=no_place" {
		t.Errorf("nowhere pays %s", got)
	}

	// A customer there pays both, said on their own page alone.
	body := harborPine()
	body["city"], body["region"] = "Burlington", "VT"
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: body})
	expect(t, rec, http.StatusCreated, "")
	type customerTax struct {
		Slug        string   `json:"slug"`
		Exempt      bool     `json:"tax_exempt"`
		Certificate string   `json:"exemption_certificate"`
		Expires     string   `json:"exemption_expires"`
		Tax         *taxBody `json:"tax"`
	}
	added := decode[customerTax](t, rec)
	if added.Tax != nil || added.Exempt {
		t.Fatalf("added: %s", rec.Body)
	}

	// An open quote to them the state's rate taxes is named, with them, for
	// a change to say so.
	var harbor models.Customer
	if err := a.db.Where("slug = ?", added.Slug).First(&harbor).Error; err != nil {
		t.Fatal(err)
	}
	open := models.Quote{
		CustomerID: harbor.ID, Number: "QUO-2099-0001", Status: models.QuotePending, Title: "Phones",
		IssuedOn: "2099-01-01", ValidUntil: "2099-12-31", Currency: "USD", SendTo: []string{}, PreparedByID: 1,
		CreatedBy: "Sam Ortiz", CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if err := a.db.Create(&open).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.db.Create(&models.QuoteTax{QuoteID: open.ID, LineNo: 1, Kind: "state", Region: "VT", Rate: 6000}).Error; err != nil {
		t.Fatal(err)
	}
	if got := a.taxPage(sam).Regions[0].Quotes; len(got) != 1 || got[0].Number != "QUO-2099-0001" ||
		got[0].Customer != "Harbor & Pine Dental" {
		t.Fatalf("open quotes: %+v", got)
	}
	path := "/api/v1/admin/customers/" + added.Slug
	read := func() customerTax {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: path, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[customerTax](t, rec)
	}
	if got := read(); got.Tax == nil || got.Tax.says() != "location state:VT=6 local:VTBurlington=1" {
		t.Fatalf("the customer pays %+v", got.Tax)
	}

	// Marked exempt, with the certificate the form asks for, they pay none.
	body["tax_exempt"], body["exemption_certificate"], body["exemption_expires"] = true, "EX-1", "2027-06-30"
	rec = a.do(request{method: http.MethodPut, path: path, cookie: sam, body: body})
	expect(t, rec, http.StatusOK, "")
	if got := decode[customerTax](t, rec); !got.Exempt || got.Certificate != "EX-1" || got.Expires != "2027-06-30" {
		t.Fatalf("marked exempt: %s", rec.Body)
	}
	if got := read(); got.Tax.says() != "location none=exempt" {
		t.Errorf("exempt, the customer pays %s", got.Tax.says())
	}
	body["exemption_certificate"] = ""
	expect(t, a.do(request{method: http.MethodPut, path: path, cookie: sam, body: body}), http.StatusUnprocessableEntity, "validation_failed")
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/choices", cookie: sam})
	if !decode[struct {
		Ask bool `json:"ask_certificate"`
	}](t, rec).Ask {
		t.Errorf("the form is not told a certificate number is needed: %s", rec.Body)
	}
	page = a.taxPage(sam)
	if r := page.Regions[0]; r.Customers != 1 || r.InTowns != 1 || len(page.Exempt) != 1 ||
		page.Exempt[0].Slug != added.Slug || page.Exempt[0].Certificate != "EX-1" || page.Exempt[0].Expires != "2027-06-30" {
		t.Errorf("the page with the customer: %+v", page)
	}

	// The one-rate way's named rates.
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/taxes/rates", cookie: sam,
		body: map[string]any{"name": "Sales tax", "rate": "6.25"}})
	expect(t, rec, http.StatusCreated, "")
	rates := decode[taxPageBody](t, rec).Rates
	if len(rates) != 1 || rates[0].Name != "Sales tax" || rates[0].Rate != "6.25" || !rates[0].Default {
		t.Fatalf("rate added: %s", rec.Body)
	}
	rate := fmt.Sprintf("/api/v1/admin/taxes/rates/%d", rates[0].ID)
	rec = a.do(request{method: http.MethodPut, path: rate, cookie: sam, body: map[string]any{"name": "Sales tax", "rate": "7", "default": true}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[taxPageBody](t, rec).Rates; got[0].Rate != "7" || got[0].Invoices != 0 {
		t.Fatalf("rate changed: %s", rec.Body)
	}

	// This year's tax is said beside the rates and the exemptions, as
	// Reports › Tax collected adds it up: an invoice paid at the rate today,
	// to the customer marked exempt since.
	var customer models.Customer
	if err := a.db.Where("slug = ?", added.Slug).First(&customer).Error; err != nil {
		t.Fatal(err)
	}
	today, number := time.Now().UTC().Format(time.DateOnly), "INV-2026-0001"
	paid := models.Invoice{
		CustomerID: customer.ID, Status: models.InvoicePaid, Number: &number, Title: "Phones", IssuedOn: today,
		DueOn: today, Currency: "USD", SendTo: []string{}, Subtotal: 10000, TaxTotal: 700, Total: 10700,
		AmountPaid: 10700, PaidOn: today, CreatedBy: "Sam Ortiz", CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if err := a.db.Create(&paid).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.db.Create(&models.InvoiceTax{
		InvoiceID: paid.ID, LineNo: 1, Kind: "rate", Name: "Sales tax", Rate: 7000, Base: 10000, Amount: 700,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if page := a.taxPage(sam); page.Rates[0].Invoices != 1 || len(page.Collected) != 1 ||
		page.Collected[0].Amount != 700 || page.ExemptInvoices != 1 {
		t.Fatalf("this year: %+v", page)
	}
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/taxes", cookie: sam,
		body: map[string]any{"tax_by": "one_rate"}}), http.StatusOK, "")
	if got := place("?country=US&region=NY"); got != "one_rate rate:Sales tax=7" {
		t.Errorf("the one-rate way, Albany pays %s", got)
	}

	rec = a.do(request{method: http.MethodDelete, path: rate, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[taxPageBody](t, rec).Rates; len(got) != 0 {
		t.Fatalf("rate removed: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodDelete, path: vt, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[taxPageBody](t, rec); len(got.Regions) != 0 || got.Elsewhere.Customers != 1 || len(got.Elsewhere.Places) != 1 ||
		got.Elsewhere.Places[0].Country != "US" || got.Elsewhere.Places[0].Region != "VT" || got.Elsewhere.Places[0].Customers != 1 {
		t.Fatalf("state removed: %s", rec.Body)
	}

	var actions []string
	if err := a.db.Model(&models.Activity{}).Where("action LIKE ?", "taxes.%").Order("id").Pluck("action", &actions).Error; err != nil {
		t.Fatal(err)
	}
	want := []string{
		"taxes.region_added", "taxes.region_rate_changed", "taxes.region_changed",
		"taxes.rate_added", "taxes.rate_changed", "taxes.rate_removed", "taxes.region_removed",
	}
	if !slices.Equal(actions, want) {
		t.Errorf("the trail says %q, want %q", actions, want)
	}
}

// Whoever may see settings sees Settings › Taxes; Admins and Billing change
// it; whoever adds customers asks what a place pays, for the form; nobody
// signed out reaches any of it.
func TestWhoReachesTheTaxes(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("pnguyen", "Pat Nguyen", models.RoleBilling, patPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/taxes/regions", cookie: sam, body: vermontBody()})
	expect(t, rec, http.StatusCreated, "")
	listed := decode[taxPageBody](t, rec).Regions[0].ID
	vt := fmt.Sprintf("/api/v1/admin/taxes/regions/%d", listed)
	pat := a.signIn("pnguyen", patPassword, computerUA)
	lee := a.signIn("lchen", leePassword, computerUA)
	kim := a.signIn("kpark", kimPassword, computerUA)

	tests := []struct {
		name   string
		cookie *http.Cookie
		req    request
		status int
	}{
		{"a Viewer reads the page", kim, request{method: http.MethodGet, path: "/api/v1/admin/taxes"}, http.StatusOK},
		{"a Viewer asks what a place pays", kim, request{method: http.MethodGet, path: "/api/v1/admin/taxes/place"}, http.StatusForbidden},
		{"a Viewer lists a state", kim, request{method: http.MethodPost, path: "/api/v1/admin/taxes/regions",
			body: newHampshireBody()}, http.StatusForbidden},
		{"a Viewer changes how tax is charged", kim, request{method: http.MethodPatch, path: "/api/v1/admin/settings/taxes",
			body: map[string]any{"tax_by": "location"}}, http.StatusForbidden},
		{"Staff read the page", lee, request{method: http.MethodGet, path: "/api/v1/admin/taxes"}, http.StatusForbidden},
		{"Staff ask what a place pays", lee, request{method: http.MethodGet, path: "/api/v1/admin/taxes/place?country=US&region=VT"}, http.StatusOK},
		{"Staff change a state's rate", lee, request{method: http.MethodPost, path: vt + "/rates",
			body: map[string]string{"rate": "7", "from": "2099-01-01"}}, http.StatusForbidden},
		{"Staff add a rate", lee, request{method: http.MethodPost, path: "/api/v1/admin/taxes/rates",
			body: map[string]string{"name": "Sales tax", "rate": "6"}}, http.StatusForbidden},
		{"Billing add a rate", pat, request{method: http.MethodPost, path: "/api/v1/admin/taxes/rates",
			body: map[string]string{"name": "Sales tax", "rate": "6"}}, http.StatusCreated},
		{"Billing edit a state", pat, request{method: http.MethodPut, path: vt,
			body: map[string]any{"taxes": []map[string]any{{"id": listed, "registration": "SUT-1"}}}}, http.StatusOK},
		{"Billing change how tax is charged", pat, request{method: http.MethodPatch, path: "/api/v1/admin/settings/taxes",
			body: map[string]any{"tax_by": "location"}}, http.StatusOK},
		{"Billing ask what a place pays", pat, request{method: http.MethodGet, path: "/api/v1/admin/taxes/place"}, http.StatusOK},
		{"nobody reads the page", nil, request{method: http.MethodGet, path: "/api/v1/admin/taxes"}, http.StatusUnauthorized},
		{"nobody asks what a place pays", nil, request{method: http.MethodGet, path: "/api/v1/admin/taxes/place"}, http.StatusUnauthorized},
		{"nobody takes off a state", nil, request{method: http.MethodDelete, path: vt}, http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = tt.cookie
			expect(t, a.do(tt.req), tt.status, "")
		})
	}
}

// What cannot be read is refused before anything is done: a body that is
// not the form, an id that is not one, and a state or a rate there is none
// of. A refusal of the form names its field.
func TestTheTaxesRefuseWhatTheyCannotRead(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/taxes/regions", cookie: sam, body: vermontBody()}),
		http.StatusCreated, "")
	entries := a.rows(&models.Activity{})
	regions, rates := "/api/v1/admin/taxes/regions", "/api/v1/admin/taxes/rates"

	tests := []struct {
		name   string
		req    request
		status int
		code   string
		field  string
	}{
		{"a state that is not an object", request{method: http.MethodPost, path: regions, body: "Vermont"},
			http.StatusUnprocessableEntity, "validation_failed", ""},
		{"a state that is not one", request{method: http.MethodPost, path: regions,
			body: map[string]any{"country": "US", "region": "ZZ", "taxes": []map[string]string{{"rate": "6"}}}},
			http.StatusUnprocessableEntity, "validation_failed", "region"},
		{"a place with no tax", request{method: http.MethodPost, path: regions, body: map[string]string{"country": "GB"}},
			http.StatusUnprocessableEntity, "validation_failed", "taxes"},
		{"a tax with no name", request{method: http.MethodPost, path: regions,
			body: map[string]any{"country": "GB", "taxes": []map[string]string{{"rate": "20"}}}},
			http.StatusUnprocessableEntity, "validation_failed", "taxes.0.name"},
		{"a state listed already", request{method: http.MethodPost, path: regions, body: vermontBody()},
			http.StatusConflict, "conflict", "region"},
		{"an edit that is not an object", request{method: http.MethodPut, path: regions + "/1", body: []string{"SUT-1"}},
			http.StatusUnprocessableEntity, "validation_failed", ""},
		{"an edit of a state that is not a number", request{method: http.MethodPut, path: regions + "/vt", body: map[string]any{}},
			http.StatusBadRequest, "bad_request", ""},
		{"an edit of a state nobody listed", request{method: http.MethodPut, path: regions + "/99", body: map[string]any{}},
			http.StatusNotFound, "not_found", ""},
		{"taking off a state that is not a number", request{method: http.MethodDelete, path: regions + "/vt"},
			http.StatusBadRequest, "bad_request", ""},
		{"taking off a state nobody listed", request{method: http.MethodDelete, path: regions + "/99"},
			http.StatusNotFound, "not_found", ""},
		{"a change of rate that is not an object", request{method: http.MethodPost, path: regions + "/1/rates", body: 6.5},
			http.StatusUnprocessableEntity, "validation_failed", ""},
		{"a change of rate for a state that is not a number", request{method: http.MethodPost, path: regions + "/vt/rates",
			body: map[string]string{"rate": "7", "from": "2099-01-01"}}, http.StatusBadRequest, "bad_request", ""},
		{"a change of rate for a state nobody listed", request{method: http.MethodPost, path: regions + "/99/rates",
			body: map[string]string{"rate": "7", "from": "2099-01-01"}}, http.StatusNotFound, "not_found", ""},
		{"a change of rate from a day gone", request{method: http.MethodPost, path: regions + "/1/rates",
			body: map[string]string{"rate": "7", "from": "2020-01-01"}}, http.StatusUnprocessableEntity, "validation_failed", "from"},
		{"a rate that is not an object", request{method: http.MethodPost, path: rates, body: "Sales tax"},
			http.StatusUnprocessableEntity, "validation_failed", ""},
		{"a rate with no name", request{method: http.MethodPost, path: rates, body: map[string]string{"rate": "6"}},
			http.StatusUnprocessableEntity, "validation_failed", "name"},
		{"an edit of a rate that is not an object", request{method: http.MethodPut, path: rates + "/1", body: true},
			http.StatusUnprocessableEntity, "validation_failed", ""},
		{"an edit of a rate that is not a number", request{method: http.MethodPut, path: rates + "/first",
			body: map[string]string{"name": "Sales tax", "rate": "6"}}, http.StatusBadRequest, "bad_request", ""},
		{"an edit of a rate nobody added", request{method: http.MethodPut, path: rates + "/99",
			body: map[string]string{"name": "Sales tax", "rate": "6"}}, http.StatusNotFound, "not_found", ""},
		{"taking off a rate that is not a number", request{method: http.MethodDelete, path: rates + "/first"},
			http.StatusBadRequest, "bad_request", ""},
		{"taking off a rate nobody added", request{method: http.MethodDelete, path: rates + "/99"},
			http.StatusNotFound, "not_found", ""},
		{"a way of charging tax there is none of", request{method: http.MethodPatch, path: "/api/v1/admin/settings/taxes",
			body: map[string]any{"tax_by": "customer"}}, http.StatusUnprocessableEntity, "validation_failed", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = sam
			rec := a.do(tt.req)
			expect(t, rec, tt.status, tt.code)
			if tt.field != "" {
				if got := decode[errorBody](t, rec).Details["field"]; got != tt.field {
					t.Fatalf("field %v, want %s: %s", got, tt.field, rec.Body)
				}
			}
		})
	}
	if n, now := a.rows(&models.TaxRegion{}), a.rows(&models.Activity{}); n != 1 || now != entries {
		t.Fatalf("%d states and %d entries on the trail, want 1 and %d", n, now, entries)
	}
}

// Each change made through the API is made whole or not at all: a database
// that fails partway answers 500 and leaves the taxes and the trail as they
// were. Reading fails as plainly, and so does the page a change answers
// with, read after the change.
func TestTaxesWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/taxes", cookie: sam,
		body: map[string]any{"tax_by": "location"}}), http.StatusOK, "")
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/taxes/regions", cookie: sam, body: vermontBody()})
	expect(t, rec, http.StatusCreated, "")
	listed := decode[taxPageBody](t, rec).Regions[0].ID
	vt := fmt.Sprintf("/api/v1/admin/taxes/regions/%d", listed)
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/taxes/rates", cookie: sam, body: map[string]string{"name": "Sales tax", "rate": "6"}})
	expect(t, rec, http.StatusCreated, "")
	rate := fmt.Sprintf("/api/v1/admin/taxes/rates/%d", decode[taxPageBody](t, rec).Rates[0].ID)
	body := harborPine()
	body["city"], body["region"] = "Burlington", "VT"
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: body}), http.StatusCreated, "")
	entries := a.rows(&models.Activity{})
	regions := testsupport.Fault{Op: testsupport.Query, Table: "tax_regions"}

	tests := []struct {
		name  string
		req   request
		fault testsupport.Fault
	}{
		{"reading the page", request{method: http.MethodGet, path: "/api/v1/admin/taxes"}, regions},
		{"reading this year's tax", request{method: http.MethodGet, path: "/api/v1/admin/taxes"},
			testsupport.Fault{Op: testsupport.Row, Table: "credit_notes"}},
		{"asking what a place pays", request{method: http.MethodGet, path: "/api/v1/admin/taxes/place?country=US&region=VT"}, regions},
		{"reading what a customer pays", request{method: http.MethodGet, path: "/api/v1/admin/customers/harbor-pine-dental"}, regions},
		{"listing a state", request{method: http.MethodPost, path: "/api/v1/admin/taxes/regions",
			body: newHampshireBody()}, trail},
		{"editing a state", request{method: http.MethodPut, path: vt,
			body: map[string]any{"taxes": []map[string]any{{"id": listed, "registration": "SUT-1"}}}}, trail},
		{"changing a state's rate", request{method: http.MethodPost, path: vt + "/rates", body: map[string]string{"rate": "7", "from": "2099-01-01"}}, trail},
		{"taking off a state", request{method: http.MethodDelete, path: vt}, trail},
		{"adding a rate", request{method: http.MethodPost, path: "/api/v1/admin/taxes/rates", body: map[string]string{"name": "Reduced", "rate": "2"}}, trail},
		{"changing a rate", request{method: http.MethodPut, path: rate, body: map[string]any{"name": "Sales tax", "rate": "7", "default": true}}, trail},
		{"taking off a rate", request{method: http.MethodDelete, path: rate}, trail},
		{"changing how tax is charged", request{method: http.MethodPatch, path: "/api/v1/admin/settings/taxes",
			body: map[string]any{"tax_rounding": "line"}}, trail},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			tt.req.cookie = sam
			failed(t, a.do(tt.req))
		})
	}
	if n, now := a.rows(&models.TaxRegion{}), a.rows(&models.Activity{}); n != 1 || now != entries {
		t.Fatalf("%d states and %d entries on the trail, want 1 and %d", n, now, entries)
	}
	if n := a.rows(&models.TaxRate{}); n != 1 {
		t.Fatalf("%d rates, want the one there was", n)
	}

	// The page a change answers with is read after the change is made: a
	// read that fails then answers 500, with the change kept.
	t.Run("reading the page after a change", func(t *testing.T) {
		testsupport.Fail(t, a.db, regions)
		failed(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/taxes/rates", cookie: sam,
			body: map[string]string{"name": "Reduced", "rate": "2"}}))
	})
	if n := a.rows(&models.TaxRate{}); n != 2 {
		t.Fatalf("%d rates, want the one added kept", n)
	}
}

// An invoice that charges tax is headed "Tax invoice" while Settings › Taxes
// says so: the editor is told for its preview, and an invoice sent keeps the
// heading it had, whatever the setting is after.
func TestTheTaxInvoiceHeadingThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	heading := func(on bool) {
		t.Helper()
		expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/taxes", cookie: sam,
			body: map[string]any{"tax_invoice_heading": on}}), http.StatusOK, "")
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/choices", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		if got := decode[invoiceChoicesBody](t, rec).TaxHeading; got != on {
			t.Errorf("the editor's heading is %v, want %v", got, on)
		}
	}
	heading(true)
	sent := sentDraft(t, a, sam)
	heading(false)
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/" + sent.Number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if !decode[sentBody](t, rec).SentAs.TaxHeading {
		t.Error("the invoice lost the heading it was sent with")
	}
	if sentDraft(t, a, sam).SentAs.TaxHeading {
		t.Error("an invoice sent since is headed so too")
	}
}
