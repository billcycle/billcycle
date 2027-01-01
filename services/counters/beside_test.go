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

package counters_test

import (
	"errors"
	"slices"
	"testing"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/testsupport"
)

// beside moves the invoice count on past held and gives it give numbers,
// in a transaction of its own, as an import of a CSV file does.
func (w *world) beside(t *testing.T, give int, held ...counters.Held) (counters.Moved, []string, error) {
	t.Helper()
	var moved counters.Moved
	var given []string
	err := db.WithTx(t.Context(), w.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var err error
		moved, given, err = w.svc.Beside(t.Context(), tx, models.CounterInvoice, held, give)
		return err
	})
	return moved, given, err
}

func TestBeside(t *testing.T) {
	for _, tc := range []struct {
		name string
		// noRestart counts on across the years, in the form INV-{number}.
		noRestart bool
		// issued is how many numbers BillCycle gives first, and raised what
		// it raises the count to after, unless 0.
		issued int
		raised int64
		held   []counters.Held
		give   int
		// year, next, issued and skipped are the count after.
		year                     int
		next, nowIssued, skipped int64
		last, nextNumber         string
		given                    []string
		misfits                  int
	}{
		{
			name: "past the numbers BillCycle gave", issued: 3,
			held: []counters.Held{on("INV-2026-0007", "2026-11-02"), on("INV-2025-0100", "2025-06-01")},
			year: 2026, next: 8, nowIssued: 4, skipped: 3, last: "INV-2026-0007", nextNumber: "INV-2026-0008",
		},
		{
			name: "a place passed over before", issued: 1, raised: 10,
			held: []counters.Held{on("INV-2026-0003", "2026-02-02")},
			year: 2026, next: 10, nowIssued: 2, skipped: 7, last: "INV-2026-0003", nextNumber: "INV-2026-0010",
		},
		{
			name: "numbers given to what the import numbers", issued: 2, give: 2,
			year: 2026, next: 5, nowIssued: 4, nextNumber: "INV-2026-0005",
			given: []string{"INV-2026-0003", "INV-2026-0004"},
		},
		{
			name: "both", issued: 1, give: 1, held: []counters.Held{on("INV-2026-0002", "2026-03-01")},
			year: 2026, next: 4, nowIssued: 3, last: "INV-2026-0002", nextNumber: "INV-2026-0004",
			given: []string{"INV-2026-0003"},
		},
		{
			name: "a count that goes on across the years", noRestart: true, issued: 2,
			held: []counters.Held{on("INV-0420", "2025-12-01"), on("INV-0005", "2026-01-02"), on("INV-0005", "2026-01-02")},
			year: 2026, next: 421, nowIssued: 3, skipped: 416, last: "INV-0420", nextNumber: "INV-0421",
		},
		{
			name: "a number of next year, which the count moves into",
			held: []counters.Held{on("INV-2027-0002", "2027-01-02")},
			year: 2027, next: 3, nowIssued: 1, skipped: 1, last: "INV-2027-0002", nextNumber: "INV-2027-0003",
		},
		{
			name: "none that fits", issued: 1, held: []counters.Held{on("A1", "2026-01-05")},
			year: 2026, next: 2, nowIssued: 1, nextNumber: "INV-2026-0002", misfits: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			if tc.noRestart {
				w.rules.v.Invoicing.InvoiceFormat, w.rules.v.Invoicing.RestartEachYear = "INV-{number}", false
			}
			for range tc.issued {
				w.issue(t)
			}
			if tc.raised > 0 {
				if _, err := w.svc.Raise(t.Context(), sam, models.CounterInvoice, tc.raised); err != nil {
					t.Fatal(err)
				}
			}
			before := w.count(t)
			moved, given, err := w.beside(t, tc.give, tc.held...)
			if err != nil {
				t.Fatal(err)
			}
			after := w.count(t)
			if after.Year != tc.year || after.Next != tc.next || after.Issued != tc.nowIssued ||
				after.Skipped != tc.skipped {
				t.Errorf("count after = %+v, want year %d, next %d, issued %d, skipped %d", after, tc.year, tc.next,
					tc.nowIssued, tc.skipped)
			}
			if moved.Before.Next != before.Next || moved.After.Next != after.Next || moved.Last != tc.last ||
				moved.Next != tc.nextNumber || moved.Misfits != tc.misfits || !slices.Equal(given, tc.given) {
				t.Errorf("moved = %+v, given %v", moved, given)
			}
			// The count can be put back as it was, as an undo puts it.
			if back, err := w.putBack(t, moved); !back || err != nil || w.count(t).Next != before.Next {
				t.Errorf("put back %v, %v: %+v", back, err, w.count(t))
			}
		})
	}
}

func TestBesideRefuses(t *testing.T) {
	w := newWorld(t)
	err := db.WithTx(t.Context(), w.db, 0, func(tx *gorm.DB) error {
		_, _, err := w.svc.Beside(t.Context(), tx, "receipt", nil, 1)
		return err
	})
	if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeNotFound {
		t.Errorf("err = %v", err)
	}
}

func TestBesideFails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fault testsupport.Fault
	}{
		{"reading the count", testsupport.Fault{Op: testsupport.Query, Table: "counters"}},
		{"moving it on", testsupport.Fault{Op: testsupport.Update, Table: "counters"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			w.issue(t)
			testsupport.Fail(t, w.db, tc.fault)
			if _, _, err := w.beside(t, 1, on("INV-2026-0007", "2026-05-01")); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("err = %v, want the injected failure", err)
			}
		})
	}
}
