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

package products_test

import (
	"slices"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/products"
)

// listWorld is a price list of five products, one of them archived.
func listWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	for _, in := range []products.Input{
		websiteCare(),
		workstation(),
		{Name: "IT support", SKU: "IT-HR", Kind: models.ProductTime, Unit: "hour", Price: 12500},
		{Name: "firewall appliance", SKU: "FW-60F", Kind: models.ProductGoods, Unit: "each", Price: 89000, Taxable: true},
		{Name: "Domain renewal", SKU: "DOM-REN", Kind: models.ProductRecurring, Unit: "year", Price: 2400},
	} {
		w.add(t, in)
	}
	if _, err := w.svc.Archive(t.Context(), sam, "dom-ren"); err != nil {
		t.Fatal(err)
	}
	return w
}

// The price list is by name, whatever the case, without the archived unless
// asked for them, and narrowed by kind and by words in the name or the SKU.
func TestListingProducts(t *testing.T) {
	w := listWorld(t)
	tests := []struct {
		name  string
		o     products.ListOptions
		want  []string
		total int64
	}{
		{"the price list", products.ListOptions{}, []string{"hw-7020", "fw-60f", "it-hr", "web-care"}, 4},
		{"with the archived", products.ListOptions{Archived: true}, []string{"hw-7020", "dom-ren", "fw-60f", "it-hr", "web-care"}, 5},
		{"a kind", products.ListOptions{Kind: models.ProductGoods}, []string{"hw-7020", "fw-60f"}, 2},
		{"an archived kind", products.ListOptions{Kind: models.ProductRecurring, Archived: true}, []string{"dom-ren", "web-care"}, 2},
		{"words in the name", products.ListOptions{Query: "CARE"}, []string{"web-care"}, 1},
		{"words in the SKU", products.ListOptions{Query: "hw-"}, []string{"hw-7020"}, 1},
		{"words in the SKU of an archived one", products.ListOptions{Query: "dom", Archived: true}, []string{"dom-ren"}, 1},
		{"words nothing has", products.ListOptions{Query: "printer"}, nil, 0},
		{"a page", products.ListOptions{Limit: 2, Offset: 1}, []string{"fw-60f", "it-hr"}, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := tt.o
			if o.Limit == 0 {
				o.Limit = 50
			}
			list, total, err := w.svc.List(t.Context(), o)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, p := range list {
				got = append(got, p.Slug)
			}
			if !slices.Equal(got, tt.want) || total != tt.total {
				t.Fatalf("List = %q of %d, want %q of %d", got, total, tt.want, tt.total)
			}
		})
	}
}

// A kind there is not is refused, rather than taken for every kind or none.
func TestListRefusesAKindThereIsNot(t *testing.T) {
	w := newWorld(t)
	_, _, err := w.svc.List(t.Context(), products.ListOptions{Kind: "hardware", Limit: 50})
	if e, _ := refusal(t, err); e.Code != apierr.CodeValidation || e.Message != `There is no kind of product "hardware".` {
		t.Fatalf("List = %v, want the kind refused", err)
	}
}

// The counts are of the price list and the archived, whatever a list's
// options.
func TestCountingProducts(t *testing.T) {
	if c, err := newWorld(t).svc.Counts(t.Context()); err != nil || c != (products.Counts{}) {
		t.Fatalf("Counts of nothing = %+v, %v", c, err)
	}
	if c, err := listWorld(t).svc.Counts(t.Context()); err != nil || c != (products.Counts{All: 4, Archived: 1}) {
		t.Fatalf("Counts = %+v, %v", c, err)
	}
}
