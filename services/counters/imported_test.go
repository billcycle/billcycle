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
	"testing"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/testsupport"
)

func TestFit(t *testing.T) {
	for _, tc := range []struct {
		form   string
		digits int
		number string
		year   int
		seq    int64
		fits   bool
	}{
		{"INV-{year}-{number}", 4, "INV-2025-0418", 2025, 418, true},
		{"INV-{year}-{number}", 4, "INV-2025-12345", 2025, 12345, true},
		{"INV-{year}-{number}", 4, "INV-2025-418", 0, 0, false},
		{"INV-{year}-{number}", 4, "INV-25-0418", 0, 0, false},
		{"INV-{year}-{number}", 4, "2025/418", 0, 0, false},
		{"INV-{year}-{number}", 4, "INV-2025-0000", 0, 0, false},
		{"INV-{year}-{number}", 4, "INV-2025-1000000000", 0, 0, false},
		{"INV-{year}-{number}", 4, "INV-2025-99999999999999999999", 0, 0, false},
		{"{number}", 6, "000123", 0, 123, true},
		{"{number}", 6, "123", 0, 0, false},
		{"{year}{number}", 3, "2025001", 2025, 1, true},
		{"{number}/{year}", 2, "07/2026", 2026, 7, true},
		{"INV-{year}-{number}", 1, "INV-2026-80", 2026, 80, true},
		{"INV-{year}-{number}", 1, "INV-2026-7", 2026, 7, true},
		{"INV-{year}-{number}", 1, "INV-2026-07", 0, 0, false},
		{"No. {number} (A)", 4, "No. 0007 (A)", 0, 7, true},
		{"No. {number} (A)", 4, "No. 0007 A", 0, 0, false},
	} {
		t.Run(tc.form+" "+tc.number, func(t *testing.T) {
			year, seq, fits := counters.Fit(tc.form, tc.digits, tc.number)
			if year != tc.year || seq != tc.seq || fits != tc.fits {
				t.Errorf("Fit = %d, %d, %v, want %d, %d, %v", year, seq, fits, tc.year, tc.seq, tc.fits)
			}
		})
	}
}

// imported moves the invoice count on from held in a transaction of its
// own, as an import does, failing the test if it cannot.
func (w *world) imported(t *testing.T, held ...counters.Held) counters.Moved {
	t.Helper()
	moved, err := w.tryImported(t, held...)
	if err != nil {
		t.Fatal(err)
	}
	return moved
}

func (w *world) tryImported(t *testing.T, held ...counters.Held) (counters.Moved, error) {
	t.Helper()
	var moved counters.Moved
	err := db.WithTx(t.Context(), w.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var err error
		moved, err = w.svc.Imported(t.Context(), tx, models.CounterInvoice, held)
		return err
	})
	return moved, err
}

// on is number held by a document dated day.
func on(number, day string) counters.Held { return counters.Held{Number: number, On: day} }

func TestImported(t *testing.T) {
	for _, tc := range []struct {
		name string
		// noRestart counts on across the years, in the form INV-{number}.
		noRestart bool
		// raised raises the count to this first, unless 0.
		raised int64
		held   []counters.Held
		// year, next, issued and skipped are the count after.
		year                  int
		next, issued, skipped int64
		last, nextNumber      string
		misfits               int
		firstMisfit, lastMis  string
	}{
		{
			name: "the year's numbers, with one skipped",
			held: []counters.Held{
				on("INV-2025-0418", "2025-12-01"), on("INV-2026-0001", "2026-01-02"), on("INV-2026-0002", "2026-01-05"),
				on("INV-2026-0003", "2026-02-01"), on("INV-2026-0005", "2026-03-01"),
			},
			year: 2026, next: 6, issued: 4, skipped: 1, last: "INV-2026-0005", nextNumber: "INV-2026-0006",
		},
		{
			name: "only last year's, which this year's count starts again from",
			held: []counters.Held{on("INV-2025-0418", "2025-12-01"), on("INV-2025-0431", "2025-12-10")},
			year: 2026, next: 1, last: "INV-2025-0431", nextNumber: "INV-2026-0001",
		},
		{
			name: "some that do not fit",
			held: []counters.Held{
				on("2024-001", "2024-01-03"), on("INV-2026-0002", "2026-01-05"), on("2025-117", "2025-06-01"),
			},
			year: 2026, next: 3, issued: 1, skipped: 1, last: "INV-2026-0002", nextNumber: "INV-2026-0003",
			misfits: 2, firstMisfit: "2024-001", lastMis: "2025-117",
		},
		{
			name: "none that fits",
			held: []counters.Held{on("A1", "2026-01-05"), on("A2", "2026-01-06")},
			year: 2026, next: 1, nextNumber: "INV-2026-0001", misfits: 2, firstMisfit: "A1", lastMis: "A2",
		},
		{
			name: "none at all", year: 2026, next: 1, nextNumber: "INV-2026-0001",
		},
		{
			name:   "a count raised first, which is never lowered",
			raised: 50,
			held:   []counters.Held{on("INV-2026-0001", "2026-01-02"), on("INV-2026-0010", "2026-04-02")},
			year:   2026, next: 50, issued: 2, skipped: 47, last: "INV-2026-0010", nextNumber: "INV-2026-0050",
		},
		{
			name: "a number of next year, which the count moves into",
			held: []counters.Held{on("INV-2026-0005", "2026-11-02"), on("INV-2027-0002", "2027-01-02")},
			year: 2027, next: 3, issued: 1, skipped: 1, last: "INV-2027-0002", nextNumber: "INV-2027-0003",
		},
		{
			name:      "a count that goes on across the years",
			noRestart: true,
			held: []counters.Held{
				on("INV-0420", "2025-12-01"), on("INV-0430", "2026-01-02"), on("INV-0432", "2026-02-01"),
			},
			year: 2026, next: 433, issued: 2, skipped: 1, last: "INV-0432", nextNumber: "INV-0433",
		},
		{
			name:      "a count that goes on, with nothing this year",
			noRestart: true,
			raised:    5,
			held:      []counters.Held{on("INV-0420", "2025-12-01")},
			year:      2026, next: 421, skipped: 4, last: "INV-0420", nextNumber: "INV-0421",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			if tc.noRestart {
				w.rules.v.Invoicing.InvoiceFormat, w.rules.v.Invoicing.RestartEachYear = "INV-{number}", false
			}
			if tc.raised > 0 {
				if _, err := w.svc.Raise(t.Context(), sam, models.CounterInvoice, tc.raised); err != nil {
					t.Fatal(err)
				}
			}
			before := w.count(t)
			moved := w.imported(t, tc.held...)
			after := w.count(t)
			if after.Year != tc.year || after.Next != tc.next || after.Issued != tc.issued || after.Skipped != tc.skipped {
				t.Errorf("count after = %+v, want year %d, next %d, issued %d, skipped %d", after, tc.year, tc.next,
					tc.issued, tc.skipped)
			}
			if moved.Kind != models.CounterInvoice || moved.Before.Next != before.Next ||
				moved.Before.Skipped != before.Skipped || moved.After.Next != after.Next ||
				moved.After.Year != after.Year || moved.Last != tc.last || moved.Next != tc.nextNumber ||
				moved.Misfits != tc.misfits || moved.FirstMisfit != tc.firstMisfit || moved.LastMisfit != tc.lastMis {
				t.Errorf("moved = %+v", moved)
			}
			if tc.raised > 0 && after.RaisedAt == nil {
				t.Error("the raise is forgotten")
			}
			// The count moves on as an import, never as a raise.
			raises := 0
			for _, e := range w.entries(t) {
				if e.Action == counters.ActionRaised {
					raises++
				}
			}
			if want := map[bool]int{true: 1, false: 0}[tc.raised > 0]; raises != want {
				t.Errorf("%d raises in the trail, want %d", raises, want)
			}
		})
	}
}

func TestImportedGoesOnAfterTheNumbers(t *testing.T) {
	w := newWorld(t)
	w.imported(t, on("INV-2026-0007", "2026-05-01"))
	if n := w.issue(t); n.Text != "INV-2026-0008" {
		t.Errorf("the next invoice is %s", n.Text)
	}
}

func TestImportedRefuses(t *testing.T) {
	w := newWorld(t)
	err := db.WithTx(t.Context(), w.db, 0, func(tx *gorm.DB) error {
		_, err := w.svc.Imported(t.Context(), tx, "receipt", nil)
		return err
	})
	if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeNotFound {
		t.Errorf("err = %v", err)
	}
}

func TestImportedFails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fault testsupport.Fault
	}{
		{"reading the count", testsupport.Fault{Op: testsupport.Query, Table: "counters"}},
		{"moving it on", testsupport.Fault{Op: testsupport.Update, Table: "counters"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			testsupport.Fail(t, w.db, tc.fault)
			if _, err := w.tryImported(t, on("INV-2026-0007", "2026-05-01")); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("err = %v, want the injected failure", err)
			}
		})
	}
}

// putBack puts the count m moved back in a transaction of its own, as an
// undo does.
func (w *world) putBack(t *testing.T, m counters.Moved) (bool, error) {
	t.Helper()
	var back bool
	err := db.WithTx(t.Context(), w.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var err error
		back, err = w.svc.PutBack(t.Context(), tx, m)
		return err
	})
	return back, err
}

func TestPutBack(t *testing.T) {
	w := newWorld(t)
	moved := w.imported(t, on("INV-2026-0007", "2026-05-01"))
	if back, err := w.putBack(t, moved); err != nil || !back {
		t.Fatalf("PutBack = %v, %v", back, err)
	}
	if n := w.issue(t); n.Text != "INV-2026-0001" {
		t.Errorf("the next invoice is %s, as if nothing was imported", n.Text)
	}
}

// A count moved since the import, by an invoice sent, stays: its number is
// never given again.
func TestPutBackLeavesACountMovedSince(t *testing.T) {
	w := newWorld(t)
	moved := w.imported(t, on("INV-2026-0007", "2026-05-01"))
	w.issue(t)
	if back, err := w.putBack(t, moved); err != nil || back {
		t.Fatalf("PutBack = %v, %v", back, err)
	}
	if n := w.issue(t); n.Text != "INV-2026-0009" {
		t.Errorf("the next invoice is %s", n.Text)
	}
}

func TestPutBackFails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fault testsupport.Fault
		moved counters.Moved
	}{
		{"a count there is not", testsupport.Fault{}, counters.Moved{Kind: "receipt"}},
		{"reading the count", testsupport.Fault{Op: testsupport.Query, Table: "counters"}, counters.Moved{}},
		{"putting it back", testsupport.Fault{Op: testsupport.Update, Table: "counters"}, counters.Moved{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			moved := w.imported(t, on("INV-2026-0007", "2026-05-01"))
			if tc.moved.Kind != "" {
				moved = tc.moved
			}
			if tc.fault.Op != "" {
				testsupport.Fail(t, w.db, tc.fault)
			}
			if _, err := w.putBack(t, moved); err == nil {
				t.Error("put back")
			}
		})
	}
}
