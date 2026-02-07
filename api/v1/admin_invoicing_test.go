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
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
)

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
	if digits.Value != float64(5) || digits.Default != float64(4) || !slices.Equal(digits.Choices, []string{"3", "4", "5", "6"}) ||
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
		{"two digits", map[string]any{"invoice_digits": 2}, "invoice_digits", ""},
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
