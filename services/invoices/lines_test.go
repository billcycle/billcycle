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

package invoices_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// Lines are checked as a draft's are, with no customer and no tax: each
// comes to what it would on an invoice, beside the product it was filled in
// from, and a line with nothing typed on it is left out.
func TestCheckLines(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000, false)
	checked, err := w.svc.CheckLines(t.Context(), []invoices.LineInput{
		{Product: "web-care", Description: "Website care", Quantity: 1000, UnitPrice: 90000},
		{},
		{Description: "Changes", Quantity: 1500, UnitPrice: 10000, Taxable: true},
		{Kind: models.LineDiscount, Description: "Loyalty discount", DiscountPercent: 10000},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"1 item Website care 90000", "2 item Changes 15000", "3 discount Loyalty discount -10500"}
	if got := lineWords(checked.Lines); !slices.Equal(got, want) {
		t.Errorf("lines %q, want %q", got, want)
	}
	if !slices.Equal(checked.Products, []string{"web-care", "", ""}) || checked.Subtotal != 94500 {
		t.Errorf("products %q, subtotal %d", checked.Products, checked.Subtotal)
	}
	if id := checked.Lines[0].ProductID; id == nil || checked.Lines[1].ProductID != nil {
		t.Errorf("product IDs %v, %v", id, checked.Lines[1].ProductID)
	}

	none, err := w.svc.CheckLines(t.Context(), nil)
	if err != nil || none.Lines == nil || none.Products == nil || len(none.Lines) != 0 || none.Subtotal != 0 {
		t.Errorf("no lines checked as %+v (%v)", none, err)
	}
}

// A line is refused as saving a draft would refuse it, naming the part, and
// a failure to read the price list is the server's.
func TestCheckLinesRefuses(t *testing.T) {
	w := newWorld(t)
	tests := []struct {
		name  string
		lines []invoices.LineInput
		field string
	}{
		{"a price below nothing", []invoices.LineInput{
			{Description: "Website care", Quantity: 1000, UnitPrice: 90000},
			{Description: "Changes", Quantity: 1000, UnitPrice: -1},
		}, "lines.1.unit_price"},
		{"a product not on the price list", []invoices.LineInput{
			{Product: "web-care", Description: "Website care", Quantity: 1000, UnitPrice: 90000},
		}, "lines.0.product"},
		{"lines that come to more than an invoice may", []invoices.LineInput{
			{Description: "Everything", Quantity: 1_000_000_000, UnitPrice: 2_000_000},
		}, "lines"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := w.svc.CheckLines(t.Context(), tt.lines)
			if e, field := refusal(t, err); e.Code != apierr.CodeValidation || field != tt.field {
				t.Errorf("refused %s on %q, want %q", e.Code, field, tt.field)
			}
		})
	}

	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "products"})
	_, err := w.svc.CheckLines(t.Context(), tests[1].lines)
	if !errors.Is(err, testsupport.ErrInjected) || coded(err, apierr.CodeValidation) {
		t.Errorf("got %v, want the failure", err)
	}
}
