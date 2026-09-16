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
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// countBody is a count as the API sends it.
type countBody struct {
	Kind     string     `json:"kind"`
	Year     int        `json:"year"`
	Next     int64      `json:"next"`
	Issued   int64      `json:"issued"`
	Skipped  int64      `json:"skipped"`
	RaisedAt *time.Time `json:"raised_at"`
	RaisedBy string     `json:"raised_by"`
}

// Billing changes how invoices are numbered and drawn, and the terms a new
// customer starts on, which the next customer added is given. What cannot be
// saved is refused, naming the setting and saying why; a Viewer may read
// these settings and not change them.
func TestChangingInvoicing(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("pnguyen", "Pat Nguyen", models.RoleBilling, patPassword)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	pat := a.signIn("pnguyen", patPassword, computerUA)
	path := "/api/v1/admin/settings/invoicing"

	rec := a.do(request{method: http.MethodPatch, path: path, cookie: pat, body: map[string]any{
		"invoice_format": "{year}-{number}", "invoice_digits": 5, "payment_terms": 15, "paper_size": "A4",
		"invoice_note": "Thank you for your business.\n",
	}})
	expect(t, rec, http.StatusOK, "")
	saved := decode[struct {
		Changed  []string     `json:"changed"`
		Settings settingsBody `json:"settings"`
	}](t, rec)
	if got := strings.Join(saved.Changed, ","); got != "invoice_format,invoice_digits,payment_terms,invoice_note,paper_size" {
		t.Fatalf("changed %s", got)
	}
	digits := saved.Settings.setting(t, "invoicing", "invoice_digits")
	if digits.Value != float64(5) || digits.Default != float64(4) || !slices.Equal(digits.Choices, []string{"1", "2", "3", "4", "5", "6"}) ||
		digits.Changed == nil || digits.Changed.By != "Pat Nguyen" {
		t.Fatalf("invoice_digits: %+v", digits)
	}
	if paper := saved.Settings.setting(t, "invoicing", "paper_size"); paper.Value != "a4" || !slices.Equal(paper.Choices, []string{"letter", "a4"}) {
		t.Fatalf("paper_size: %+v", paper)
	}
	if v := a.settings.Current().Invoicing; v.InvoiceFormat != "{year}-{number}" || v.PaymentTerms != 15 ||
		v.InvoiceNote != "Thank you for your business." {
		t.Fatalf("the server goes by %+v", v)
	}

	// The next customer added starts on the terms saved.
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: pat, body: map[string]any{
		"name": "Juniper Ridge Veterinary", "email": "office@juniper.example",
	}})
	expect(t, rec, http.StatusCreated, "")
	if got := decode[customerBody](t, rec).TermsDays; got != 15 {
		t.Fatalf("a new customer's terms are %d days, want 15", got)
	}

	tests := []struct {
		name    string
		body    map[string]any
		setting string
		says    string
	}{
		{"a number with no year while each year starts again", map[string]any{"invoice_format": "INV-{number}"},
			"invoice_format", "The invoice number must have {year} in it while each year starts again at 1, or the numbers would repeat."},
		{"seven digits", map[string]any{"invoice_digits": 7}, "invoice_digits", ""},
		{"Net 20", map[string]any{"payment_terms": 20}, "payment_terms", ""},
		{"legal paper", map[string]any{"paper_size": "legal"}, "paper_size", ""},
		{"a file name that is not a PDF", map[string]any{"pdf_name": "{number}.txt"}, "pdf_name", "The file name must end with .pdf."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := a.do(request{method: http.MethodPatch, path: path, cookie: pat, body: tt.body})
			expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
			refused := decode[errorBody](t, rec)
			if refused.Details["setting"] != tt.setting || (tt.says != "" && refused.Error != tt.says) {
				t.Fatalf("refused %s", rec.Body)
			}
		})
	}

	// A number without the year is saved with each year counting on.
	rec = a.do(request{method: http.MethodPatch, path: path, cookie: pat, body: map[string]any{
		"restart_each_year": false, "invoice_format": "INV-{number}",
	}})
	expect(t, rec, http.StatusOK, "")

	// A Viewer may not change them.
	expect(t, a.do(request{method: http.MethodPatch, path: path, cookie: a.signIn("kpark", kimPassword, computerUA),
		body: map[string]any{"stamps": false}}), http.StatusForbidden, "forbidden")
}

// The counts invoices are numbered by: whoever may read the settings sees
// where each stands, and Billing may raise one, which Activity records with
// the numbers skipped. A raise that would lower the count, or a count that is
// not one, is refused; nobody else may raise one.
func TestRaisingTheNextInvoiceNumber(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("pnguyen", "Pat Nguyen", models.RoleBilling, patPassword)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	pat := a.signIn("pnguyen", patPassword, computerUA)
	kim := a.signIn("kpark", kimPassword, computerUA)
	path := "/api/v1/admin/counters"
	// The business's time zone is UTC, as a first start leaves it.
	year := time.Now().UTC().Year()

	counts := func() []countBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: path, cookie: kim})
		expect(t, rec, http.StatusOK, "")
		return decode[struct {
			Items []countBody `json:"items"`
		}](t, rec).Items
	}
	if got := counts(); len(got) != 4 || got[0] != (countBody{Kind: "invoice", Year: year, Next: 1}) ||
		got[1] != (countBody{Kind: "quote", Year: year, Next: 1}) ||
		got[2] != (countBody{Kind: "credit_note", Year: year, Next: 1}) ||
		got[3] != (countBody{Kind: "payment", Year: year, Next: 1}) {
		t.Fatalf("before anything is numbered: %+v", got)
	}
	expect(t, a.do(request{method: http.MethodGet, path: path, cookie: a.signIn("lchen", leePassword, computerUA)}),
		http.StatusForbidden, "forbidden")

	rec := a.do(request{method: http.MethodPut, path: path + "/invoice", cookie: pat, body: map[string]any{"next": 500}})
	expect(t, rec, http.StatusOK, "")
	raised := decode[countBody](t, rec)
	if raised.Next != 500 || raised.Skipped != 499 || raised.RaisedBy != "Pat Nguyen" || raised.RaisedAt == nil {
		t.Fatalf("raised %s", rec.Body)
	}
	if got := counts(); len(got) != 4 || got[0].Next != 500 || got[0].RaisedBy != "Pat Nguyen" || got[1].Next != 1 ||
		got[2].Next != 1 || got[3].Next != 1 {
		t.Fatalf("after the raise: %+v", got)
	}
	var entry models.Activity
	if err := a.db.Where("action = ?", "counters.raised").First(&entry).Error; err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf(`"first_skipped":"INV-%d-0001","from":1,"kind":"invoice","last_skipped":"INV-%d-0499"`, year, year)
	if entry.ActorName != "Pat Nguyen" || !strings.Contains(entry.Details, want) {
		t.Fatalf("the raise's entry %+v", entry)
	}

	tests := []struct {
		name   string
		path   string
		body   any
		status int
		code   string
		says   string
	}{
		{"lower", path + "/invoice", map[string]any{"next": 400}, http.StatusUnprocessableEntity, "validation_failed",
			fmt.Sprintf("The next invoice is already INV-%d-0500: a number can go up, never down.", year)},
		{"not a number", path + "/invoice", map[string]any{"next": "five hundred"}, http.StatusUnprocessableEntity, "validation_failed", ""},
		{"of estimates", path + "/estimate", map[string]any{"next": 10}, http.StatusNotFound, "not_found", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := a.do(request{method: http.MethodPut, path: tt.path, cookie: pat, body: tt.body})
			expect(t, rec, tt.status, tt.code)
			if refused := decode[errorBody](t, rec); tt.says != "" && (refused.Error != tt.says || refused.Details["field"] != "next") {
				t.Fatalf("refused %s", rec.Body)
			}
		})
	}
	expect(t, a.do(request{method: http.MethodPut, path: path + "/invoice", cookie: kim, body: map[string]any{"next": 600}}),
		http.StatusForbidden, "forbidden")
	if got := counts(); got[0].Next != 500 {
		t.Fatalf("after the refusals: %+v", got)
	}
}

// A count that cannot be read is a server error, and so is a raise whose
// entry on the trail cannot be written, which leaves the count where it was.
func TestCountersWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	tests := []struct {
		name  string
		req   request
		fault testsupport.Fault
	}{
		{"reading them", request{method: http.MethodGet, path: "/api/v1/admin/counters"},
			testsupport.Fault{Op: testsupport.Query, Table: "counters"}},
		{"raising one", request{method: http.MethodPut, path: "/api/v1/admin/counters/invoice", body: map[string]any{"next": 9}}, trail},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			tt.req.cookie = sam
			failed(t, a.do(tt.req))
		})
	}
	if n := a.rows(&models.Counter{}); n != 0 {
		t.Fatalf("%d counts kept by a raise that failed", n)
	}
}
