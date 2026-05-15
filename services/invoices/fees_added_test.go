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
	"reflect"
	"testing"

	"github.com/billcycle/billcycle/services/invoices"
)

// The late fees added lately are those standing on invoices still owed, the
// newest first, and of those added the same day the last added first. Each
// invoice is there once, by its newest fee; one added before the day asked
// from, one removed, and one on an invoice void since are left out.
func TestFeesAdded(t *testing.T) {
	w := feeing(t)
	w.rules.v.LateFees.FeeEvery = 7
	kestrel := w.fields(t)
	harbor := w.customer(t, "Harbor & Pine Dental", "Burlington", "VT")
	to := []string{"billing@kestrel.example"}
	if got, err := w.svc.FeesAdded(t.Context(), "2026-11-25"); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("FeesAdded of nothing = %v, %v; want none", got, err)
	}

	// From November 20, a fee a week on what was due November 1, three at
	// most, and one alone on what was sent while a fee came only once.
	w.on(t, "2026-11-20")
	weekly := w.owing(t, kestrel, "Weekly", "2026-11-01", to).Invoice
	w.rules.v.LateFees.FeeMost = 1
	stale := w.owing(t, harbor, "Stale", "2026-11-01", to).Invoice
	w.rules.v.LateFees.FeeMost = 3
	older := w.owing(t, harbor, "Older", "2026-11-13", to).Invoice
	voided := w.owing(t, kestrel, "Voided", "2026-11-13", to).Invoice
	newest := w.owing(t, harbor, "Newest", "2026-11-24", to).Invoice
	removed := w.owing(t, kestrel, "Removed", "2026-11-24", to).Invoice
	w.addFees(t, 2)
	w.on(t, "2026-11-27")
	w.addFees(t, 3)
	w.on(t, "2026-12-04")
	w.addFees(t, 3)
	w.on(t, "2026-12-08")
	w.addFees(t, 2)
	if _, err := w.svc.Void(t.Context(), sam, *voided.Number, "Sent twice.", *voided.Number); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.RemoveLateFee(t.Context(), sam, *removed.Number, 1); err != nil {
		t.Fatal(err)
	}
	if n := len(w.feesOn(t, stale.ID)); n != 1 {
		t.Fatalf("the stale invoice has %d fees", n)
	}

	got, err := w.svc.FeesAdded(t.Context(), "2026-11-25")
	if err != nil {
		t.Fatal(err)
	}
	fee := func(inv uint64, number, due, customer, slug, on string) invoices.FeeAdded {
		return invoices.FeeAdded{ID: inv, Number: number, Currency: "USD", DueOn: due, Customer: customer, Slug: slug,
			Total: 2500, AddedOn: on}
	}
	want := []invoices.FeeAdded{
		fee(newest.ID, *newest.Number, "2026-11-24", "Harbor & Pine Dental", harbor.Slug, "2026-12-08"),
		fee(older.ID, *older.Number, "2026-11-13", "Harbor & Pine Dental", harbor.Slug, "2026-12-04"),
		fee(weekly.ID, *weekly.Number, "2026-11-01", "Kestrel Law", kestrel.Slug, "2026-12-04"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("FeesAdded =\n%+v\nwant\n%+v", got, want)
	}
}
