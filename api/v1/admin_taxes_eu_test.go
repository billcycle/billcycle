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

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// euBody is VAT in the European Union on Settings › Taxes.
type euBody struct {
	Customers int `json:"customers"`
	Countries []struct {
		Country string `json:"country"`
		Rate    string `json:"rate"`
		Next    *struct {
			Rate string `json:"rate"`
			From string `json:"from"`
		} `json:"next"`
		Standard  string `json:"standard"`
		Own       bool   `json:"own"`
		Customers int    `json:"customers"`
		Quotes    []struct {
			Number string `json:"number"`
		} `json:"quotes"`
	} `json:"countries"`
}

// says is one of its countries as a test compares it: its rate, the change to
// come, its standard rate, and how many customers and open quotes it is on.
func (b euBody) says(country string) string {
	for _, c := range b.Countries {
		if c.Country != country {
			continue
		}
		next := ""
		if c.Next != nil {
			next = fmt.Sprintf(", %s from %s", c.Next.Rate, c.Next.From)
		}
		return fmt.Sprintf("%s%s, standard %s, own %v, %d customers, %d quotes", c.Rate, next, c.Standard, c.Own,
			c.Customers, len(c.Quotes))
	}
	return "not in it"
}

// euCustomer adds a customer in a country of the European Union, with the Tax
// ID given.
func (a *api) euCustomer(cookie *http.Cookie, name, country, city, taxID string) {
	a.t.Helper()
	expect(a.t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: cookie, body: map[string]any{
		"name": name, "contact": "Lena Brandt", "email": "billing@werk.example", "address_line1": "Ringstraße 4", "city": city,
		"country": country, "tax_id": taxID, "terms_days": 15,
	}}), http.StatusCreated, "")
}

// VAT in the European Union is turned on with the business's VAT number, and
// charged to a customer there at their country's rate, or at one set in its
// place until it is taken back. Their invoice prints the business's number,
// and Tax collected reports the country with it.
func TestVATInTheEUThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	set := func(body map[string]any, status int, code string) {
		t.Helper()
		expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/taxes", cookie: sam, body: body}), status, code)
	}
	set(map[string]any{"tax_eu_vat": true}, http.StatusUnprocessableEntity, "validation_failed")
	set(map[string]any{"tax_eu_vat": true, "tax_eu_number": "fr 12 345 678 901"}, http.StatusOK, "")
	a.euCustomer(sam, "Werk Drei", "DE", "Köln", "")

	page := decode[struct {
		EU euBody `json:"eu"`
	}](t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/taxes", cookie: sam})).EU
	if page.Customers != 1 || len(page.Countries) != 27 || page.says("DE") != "19, standard 19, own false, 1 customers, 0 quotes" {
		t.Errorf("the page has %d customers, %d countries, Germany at %s", page.Customers, len(page.Countries), page.says("DE"))
	}

	rates := "/api/v1/admin/taxes/eu/de/rates"
	change := func(req request, status int, code string) euBody {
		t.Helper()
		req.cookie = sam
		rec := a.do(req)
		expect(t, rec, status, code)
		return decode[struct {
			EU euBody `json:"eu"`
		}](t, rec).EU
	}
	got := change(request{method: http.MethodPost, path: rates, body: map[string]string{"rate": "21", "from": "2099-01-01"}}, http.StatusCreated, "")
	if got.says("DE") != "19, 21 from 2099-01-01, standard 19, own true, 1 customers, 0 quotes" {
		t.Errorf("changed from a day: %s", got.says("DE"))
	}
	if got = change(request{method: http.MethodDelete, path: rates}, http.StatusOK, ""); got.says("DE") != "19, standard 19, own false, 1 customers, 0 quotes" {
		t.Errorf("taken back: %s", got.says("DE"))
	}
	change(request{method: http.MethodDelete, path: rates}, http.StatusNotFound, "not_found")
	change(request{method: http.MethodPost, path: rates, body: "21"}, http.StatusUnprocessableEntity, "validation_failed")
	change(request{method: http.MethodPost, path: "/api/v1/admin/taxes/eu/no/rates", body: map[string]string{"rate": "25", "from": "2099-01-01"}},
		http.StatusNotFound, "not_found")

	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam, body: redesignBody("werk-drei")})
	expect(t, rec, http.StatusCreated, "")
	rec = a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d/send", decode[draftBody](t, rec).ID),
		cookie: sam, body: sendBody("billing@werk.example")})
	expect(t, rec, http.StatusOK, "")
	if got, want := decode[sentBody](t, rec).Taxes, (taxLineBody{
		Kind: "place", Region: "DE", Name: "VAT", Rate: "19", Base: 111600, Amount: 21204, Registration: "FR12345678901",
	}); len(got) != 1 || got[0] != want {
		t.Errorf("the invoice charges %+v, want %+v", got, want)
	}

	// The business's own country is reported though nothing was sold there.
	x := report[taxReportBody](a, sam, "tax")
	for _, want := range []reportRateBody{
		{Kind: "place", Region: "DE", Name: "VAT", Rate: "19", Registration: "FR12345678901", ToCollect: 21204},
		{Kind: "place", Region: "FR", Name: "VAT", Rate: "20", Registration: "FR12345678901"},
	} {
		if !slices.Contains(x.Rates, want) {
			t.Errorf("tax collected has no %+v: %+v", want, x.Rates)
		}
	}
	if x.EU == nil || x.EU.Country != "" || x.EU.Rate != "" {
		t.Errorf("how it is charged: %+v, want each customer their own country's", x.EU)
	}
	set(map[string]any{"tax_eu_consumers": "our_rate"}, http.StatusOK, "")
	if x = report[taxReportBody](a, sam, "tax"); x.EU == nil || x.EU.Country != "FR" || x.EU.Rate != "20" {
		t.Errorf("how it is charged: %+v, want everybody France's 20%%", x.EU)
	}

	// A change that cannot be made whole is not made.
	t.Run("a change that fails", func(t *testing.T) {
		before := a.rows(&models.TaxRegion{})
		testsupport.Fail(t, a.db, trail)
		failed(t, a.do(request{method: http.MethodPost, path: rates, cookie: sam, body: map[string]string{"rate": "21", "from": "2099-01-01"}}))
		if n := a.rows(&models.TaxRegion{}); n != before {
			t.Errorf("%d taxes kept, want %d", n, before)
		}
	})
}

// A customer in another country of the Union, by a VAT number of that country,
// is charged no VAT: the customer form says so as the number is typed, and that
// one of no country's is mistyped; their page says it, and their quote,
// invoice and credit note leave the VAT to them, which Tax collected lists by
// itself. A place outside the Union leaves its taxes so when it is listed to.
func TestTheReverseChargeThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/taxes", cookie: sam,
		body: map[string]any{"tax_eu_vat": true, "tax_eu_number": "FR12345678901"}}), http.StatusOK, "")

	place := func(query, want string, bad bool) {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/taxes/place?" + query, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		if got := decode[taxBody](t, rec); got.says() != "location "+want || got.BadNumber != bad {
			t.Errorf("%s pays %s, bad number %v; want %s, %v", query, got.says(), got.BadNumber, want, bad)
		}
	}
	place("country=DE&tax_id=de+123+456+789", "reverse:DEVAT=0", false)
	place("country=DE&tax_id=12-3456789", "place:DEVAT=19", true)
	place("country=FR&tax_id=FR98765432109", "place:FRVAT=20", false)

	norway := map[string]any{
		"country": "NO", "taxes": []map[string]any{{"name": "VAT", "rate": "25", "registration": "NO 987 654 321 MVA"}}, "reverse_charge": true,
	}
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/taxes/regions", cookie: sam, body: norway})
	expect(t, rec, http.StatusCreated, "")
	place("country=NO&tax_id=912345678MVA", "reverse:NOVAT=0", false)
	listed := decode[taxPageBody](t, rec).Regions
	last := listed[len(listed)-1]
	if !last.ReverseCharge || listed[0].ReverseCharge {
		t.Errorf("the places: %+v, want Norway alone to leave its VAT", listed)
	}
	rec = a.do(request{method: http.MethodPut, path: fmt.Sprintf("/api/v1/admin/taxes/regions/%d", last.ID), cookie: sam,
		body: map[string]any{"taxes": []map[string]any{{"id": last.ID, "name": "VAT"}}}})
	expect(t, rec, http.StatusOK, "")
	place("country=NO&tax_id=912345678MVA", "place:NOVAT=25", false)

	a.euCustomer(sam, "Werk Vier", "DE", "Köln", "DE123456789")
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/werk-vier", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Tax taxBody `json:"tax"`
	}](t, rec).Tax; got.says() != "location reverse:DEVAT=0" || got.BadNumber {
		t.Errorf("the customer pays %s, bad number %v", got.says(), got.BadNumber)
	}

	// left fails the test unless a document leaves the VAT on base to them.
	left := func(what string, got []taxLineBody, base int64) {
		t.Helper()
		want := []taxLineBody{{Kind: "reverse", Region: "DE", Name: "VAT", Rate: "0", Base: base, Registration: "FR12345678901"}}
		if !slices.Equal(got, want) {
			t.Errorf("%s charges %+v, want %+v", what, got, want)
		}
	}
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes", cookie: sam, body: planBody("werk-vier", a.quoteToday(sam))})
	expect(t, rec, http.StatusCreated, "")
	left("the quote", decode[quoteBody](t, rec).Taxes, 111600)
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam, body: redesignBody("werk-vier")})
	expect(t, rec, http.StatusCreated, "")
	rec = a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d/send", decode[draftBody](t, rec).ID),
		cookie: sam, body: sendBody("billing@werk.example")})
	expect(t, rec, http.StatusOK, "")
	sent := decode[sentBody](t, rec)
	left("the invoice", sent.Taxes, 111600)
	if sent.Total != 219600 {
		t.Errorf("the invoice comes to %d, want 219600", sent.Total)
	}
	paid := checkBody(sent.Total, sent.Number, sent.Total)
	paid["customer"] = "werk-vier"
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam, body: paid}), http.StatusCreated, "")
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes", cookie: sam,
		body: map[string]any{"customer": "werk-vier", "reason": "Down a day", "amount": 10000, "taxable": true}})
	expect(t, rec, http.StatusCreated, "")
	left("the credit note", decode[creditNoteBody](t, rec).Taxes, 10000)

	x := report[taxReportBody](a, sam, "tax")
	if len(x.Reversed) != 1 {
		t.Fatalf("left to customers: %+v, want one", x.Reversed)
	}
	if r := x.Reversed[0]; r.Slug != "werk-vier" || r.Name != "Werk Vier" || r.TaxID != "DE123456789" || r.Region != "DE" ||
		r.Tax != "VAT" || r.Invoices != 1 || r.Billed != 101600 {
		t.Errorf("left to customers: %+v", r)
	}
	if x.Collected != 0 || x.Taxable != 0 || x.Sales != 209600 {
		t.Errorf("collected %d on %d of %d, want none of 209600", x.Collected, x.Taxable, x.Sales)
	}
}
