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
	"fmt"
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

// Lines billed every month are worked out apart from those billed once, as
// a quote's are: each comes to its quantity times its price, never taxed and
// never under a discount, and they come to Monthly; the lines billed once
// are worked out as an invoice's, taxed by the customer's rates on the day.
func TestWorkLines(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "hosting", "Online store hosting", 15000, false)
	in := []invoices.LineInput{
		{Description: "Web development", Quantity: 30000, UnitPrice: 13500, Taxable: true},
		{Product: "hosting", Description: "Online store hosting", Quantity: 1000, UnitPrice: 15000, Taxable: true,
			Monthly: true},
		{Kind: models.LineDiscount, Description: "Launch discount", DiscountPercent: 10000},
		{Description: "Backups", Quantity: 2000, UnitPrice: 2500, Monthly: true},
	}
	tests := []struct {
		name     string
		customer func(t *testing.T) *models.Customer
		want     string
	}{
		{"for a customer in Burlington, on the day", func(t *testing.T) *models.Customer { return w.kestrel(t) },
			"lines [405000 15000 -40500 5000]; subtotal 364500; " +
				"taxes [state VT/ 6000 on 364500 = 21870 local VT/Burlington 1000 on 364500 = 3645] = 25515; " +
				`total 390015; none "" by "location"; including false; monthly 20000`},
		{"before a customer is chosen", func(*testing.T) *models.Customer { return nil },
			`lines [405000 15000 -40500 5000]; subtotal 364500; taxes [] = 0; total 364500; none "no_customer" by ""; ` +
				"including false; monthly 20000"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checked, err := w.svc.WorkLines(t.Context(), tt.customer(t), today, in)
			if err != nil {
				t.Fatal(err)
			}
			got := worked(checked.Worked) + fmt.Sprintf("; monthly %d", checked.Worked.Monthly)
			if got != tt.want {
				t.Errorf("worked\n%s\nwant\n%s", got, tt.want)
			}
			if !slices.Equal(checked.Monthly, []bool{false, true, false, true}) || checked.Subtotal != 364500 ||
				!slices.Equal(checked.Products, []string{"", "hosting", "", ""}) || checked.Lines[1].ProductID == nil {
				t.Errorf("checked %+v", checked)
			}
		})
	}
}

// A discount comes off what is billed once, so one marked monthly is
// refused, and so is an invoice's line marked so: an invoice bills each of
// its lines once. Monthly lines past what a document can come to are
// refused as an invoice's lines are.
func TestWorkLinesRefuses(t *testing.T) {
	w := newWorld(t)
	_, err := w.svc.WorkLines(t.Context(), nil, today, []invoices.LineInput{
		{Description: "Hosting", Quantity: 1000, UnitPrice: 15000, Monthly: true},
		{Kind: models.LineDiscount, Description: "Discount", DiscountPercent: 10000, Monthly: true},
	})
	if e, field := refusal(t, err); field != "lines.1.monthly" || e.Message != "A discount comes off what is billed once." {
		t.Errorf("refused %q on %q", e.Message, field)
	}
	_, err = w.svc.WorkLines(t.Context(), nil, today, slices.Repeat([]invoices.LineInput{
		{Description: "A lot", Quantity: 1000, UnitPrice: 99_999_999_999, Monthly: true},
	}, 11))
	if _, field := refusal(t, err); field != "lines" {
		t.Errorf("monthly lines past ten billion refused on %q", field)
	}
	_, err = w.svc.WorkOut(t.Context(), invoices.Input{IssuedOn: today, Lines: []invoices.LineInput{
		{Description: "Hosting", Quantity: 1000, UnitPrice: 15000, Monthly: true},
	}})
	if e, field := refusal(t, err); field != "lines.0.monthly" || e.Message != "An invoice bills each of its lines once." {
		t.Errorf("an invoice's monthly line refused %q on %q", e.Message, field)
	}
}
