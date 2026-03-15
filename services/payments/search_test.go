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

package payments_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/payments"
)

// hitNumbers is the numbers of the payments the search box shows.
func hitNumbers(hits []payments.Hit) []string {
	out := make([]string, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.Payment.Number)
	}
	return out
}

// The search box finds a payment by its number, its reference, its amount or
// the number of an invoice it paid, the latest received first, a few at a
// time with how many there are in all; never by its customer's name, which
// finds the customer.
func TestSearch(t *testing.T) {
	w := ledger(t)
	tests := []struct {
		name  string
		text  string
		want  []string
		total int64
	}{
		{"its number", "PAY-2026-0002", []string{"PAY-2026-0002"}, 1},
		{"part of every number, the latest three", "pay-2026", []string{"PAY-2026-0005", "PAY-2026-0004", "PAY-2026-0003"}, 5},
		{"a check's number", "10482", []string{"PAY-2026-0005"}, 1},
		{"a bank's reference, whatever its case", "NEWPORT", []string{"PAY-2026-0003"}, 1},
		{"an invoice it paid", "INV-2026-0100", []string{"PAY-2026-0002"}, 1},
		{"part of an invoice's number", "0200", []string{"PAY-2026-0003"}, 1},
		{"its amount", "1,475.00", []string{"PAY-2026-0005"}, 1},
		{"an amount in euros", " 333 ", []string{"PAY-2026-0004"}, 1},
		{"the customer's name", "copperline", []string{}, 0},
		{"nothing typed", "  ", []string{}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := w.svc.Search(t.Context(), tt.text, 3)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(hitNumbers(got.Payments), tt.want) || got.Total != tt.total {
				t.Fatalf("found %v of %d, want %v of %d", hitNumbers(got.Payments), got.Total, tt.want, tt.total)
			}
		})
	}
	got, err := w.svc.Search(t.Context(), "10482", 3)
	if err != nil || got.Payments[0].Customer.Name != "Copperline Logistics" ||
		!slices.Equal(got.Payments[0].Invoices, []string{"INV-2026-0400"}) {
		t.Fatalf("found %+v, %v, with its customer and the invoice it paid", got, err)
	}
}

// What the payments opened lately are now is read by their numbers, each with
// its customer; a number no payment has is left out.
func TestByNumbers(t *testing.T) {
	w := ledger(t)
	got, err := w.svc.ByNumbers(t.Context(), []string{"PAY-2026-0004", "PAY-2026-0002", "PAY-2026-9999"})
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(got, func(a, b payments.Hit) int { return strings.Compare(a.Payment.Number, b.Payment.Number) })
	if !slices.Equal(hitNumbers(got), []string{"PAY-2026-0002", "PAY-2026-0004"}) ||
		got[0].Customer.Name != "Kestrel Law" || got[1].Customer.Name != "Harbor Euro" ||
		!slices.Equal(got[0].Invoices, []string{"INV-2026-0100"}) || !slices.Equal(got[1].Invoices, []string{"INV-2026-0300"}) {
		t.Fatalf("found %+v", got)
	}
	none, err := w.svc.ByNumbers(t.Context(), nil)
	if err != nil || none == nil || len(none) != 0 {
		t.Fatalf("none asked: %v, %v", none, err)
	}
}
