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
)

// quebecBody is Quebec as Add a country sends it, with both of its taxes.
func quebecBody() map[string]any {
	return map[string]any{
		"country": "ca", "region": "Québec",
		"taxes": []map[string]string{
			{"name": "GST", "rate": "5", "registration": "123456789 RT0001"},
			{"name": "QST", "rate": "9.975", "registration": "1234567890 TQ0001"},
		},
	}
}

// A place outside the United States is listed with every tax it charges, each
// by its name and number, whose rates change one at a time. A customer there
// is billed all of them, and their invoice, quote and credit note each keep
// the numbers they print. Tax collected reports the place.
func TestTaxesOfAnotherCountryThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/taxes/regions", cookie: sam, body: quebecBody()})
	expect(t, rec, http.StatusCreated, "")
	page := decode[taxPageBody](t, rec)
	if len(page.Regions) != 2 || page.Regions[1].Country != "CA" || page.Regions[1].Region != "QC" ||
		len(page.Regions[1].Taxes) != 2 || len(page.Regions[1].Locals) != 0 || page.Regions[1].Taxes[0].Name != "GST" ||
		page.Regions[1].Taxes[0].ID != page.Regions[1].ID || page.Regions[1].Taxes[1].Name != "QST" ||
		page.Regions[1].Taxes[1].Rate != "9.975" || page.Regions[1].Taxes[1].Registration != "1234567890 TQ0001" {
		t.Fatalf("listed: %s", rec.Body)
	}
	gst, qst := page.Regions[1].Taxes[0].ID, page.Regions[1].Taxes[1].ID
	rec = a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/taxes/regions/%d/rates", qst), cookie: sam,
		body: map[string]string{"rate": "10", "from": "2099-01-01"}})
	expect(t, rec, http.StatusCreated, "")
	if r := decode[taxPageBody](t, rec).Regions[1]; r.Taxes[0].Next != nil || r.Taxes[1].Next == nil || r.Taxes[1].Next.Rate != "10" {
		t.Fatalf("the QST changed from a day: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/taxes/place?country=CA&region=quebec&city=Laval", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[taxBody](t, rec).says(); got != "location place:CA-QCGST=5 place:CA-QCQST=9.975" {
		t.Errorf("Laval pays %s", got)
	}

	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: map[string]any{
		"name": "Atelier Nord", "contact": "Maya Brooks", "email": "billing@atelier.example", "address_line1": "4200 rue Saint-Denis",
		"city": "Montréal", "region": "Québec", "postcode": "H2J 2K8", "country": "CA", "terms_days": 15,
	}}), http.StatusCreated, "")

	// billed fails the test unless a document's taxes are Quebec's two, on
	// base, each with its number.
	billed := func(what string, got []taxLineBody, base, first, second int64) {
		t.Helper()
		want := []taxLineBody{
			{Kind: "place", Region: "CA-QC", Name: "GST", Rate: "5", Base: base, Amount: first, Registration: "123456789 RT0001"},
			{Kind: "place", Region: "CA-QC", Name: "QST", Rate: "9.975", Base: base, Amount: second, Registration: "1234567890 TQ0001"},
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s charges %+v, want %+v", what, got, want)
		}
	}
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam, body: redesignBody("atelier-nord")})
	expect(t, rec, http.StatusCreated, "")
	draft := decode[draftBody](t, rec)
	billed("the draft", draft.Taxes, 111600, 5580, 11132)
	rec = a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d/send", draft.ID), cookie: sam,
		body: sendBody("billing@atelier.example")})
	expect(t, rec, http.StatusOK, "")
	sent := decode[sentBody](t, rec)
	billed("the invoice", sent.Taxes, 111600, 5580, 11132)

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes", cookie: sam,
		body: planBody("atelier-nord", a.quoteToday(sam))})
	expect(t, rec, http.StatusCreated, "")
	billed("the quote", decode[quoteBody](t, rec).Taxes, 111600, 5580, 11132)

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes", cookie: sam, body: map[string]any{
		"customer": "atelier-nord", "invoice": sent.Number, "reason": "Two seats removed", "amount": 10000, "taxable": true,
		"apply": true,
	}})
	expect(t, rec, http.StatusCreated, "")
	billed("the credit note", decode[creditNoteBody](t, rec).Taxes, 10000, 500, 998)

	x := report[taxReportBody](a, sam, "tax")
	i := slices.IndexFunc(x.Rates, func(r reportRateBody) bool { return r.Kind == "place" })
	if i < 0 || x.Rates[i].Region != "CA-QC" || x.Rates[i].Name != "GST" || x.Rates[i].Registration != "123456789 RT0001" ||
		len(x.Regions) != 2 || x.Regions[1].Country != "CA" || x.Regions[1].Region != "QC" ||
		fmt.Sprint(x.Regions[1].Taxes) != "[{GST 5} {QST 9.975}]" {
		t.Errorf("tax collected: %+v", x)
	}

	// Edited, a tax left out is taken off, and one with no id is added.
	path := fmt.Sprintf("/api/v1/admin/taxes/regions/%d", page.Regions[1].ID)
	rec = a.do(request{method: http.MethodPut, path: path, cookie: sam, body: map[string]any{"taxes": []map[string]any{
		{"id": gst, "name": "TPS", "registration": "123456789 RT0001"}, {"name": "TVQ", "rate": "9.975"},
	}}})
	expect(t, rec, http.StatusOK, "")
	if r := decode[taxPageBody](t, rec).Regions[1]; len(r.Taxes) != 2 || r.Taxes[0].ID != gst || r.Taxes[0].Name != "TPS" ||
		r.Taxes[1].Name != "TVQ" || r.Taxes[1].ID == qst {
		t.Fatalf("edited: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodDelete, path: path, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if n := a.rows(&models.TaxRegion{}); n != 1 {
		t.Fatalf("%d taxes left, want Vermont's alone", n)
	}
}
