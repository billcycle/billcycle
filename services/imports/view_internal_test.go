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

package imports

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// get is the import with id as the page shows it.
func (l *lab) get(t *testing.T, id uint64) *One {
	t.Helper()
	o, err := l.svc.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// The sample's kinds, as counting finds them.
var sampleFound = []FoundKind{
	{Kind: "customers", Count: 8, Logins: 5},
	{Kind: "invoices", Count: 20, Needs: []string{"customers", "tax_rates"}, First: "INV-2025-0418",
		Last: "INV-2026-0017", Linked: 4},
	{Kind: "payments", Count: 13, Needs: []string{"customers", "invoices"}},
	{Kind: "quotes", Count: 5, Needs: []string{"customers", "tax_rates"}, Linked: 3},
	{Kind: "subscriptions", Count: 9, Needs: []string{"customers"}},
	{Kind: "products", Count: 6},
	{Kind: "tax_rates", Count: 3},
	{Kind: "projects", Count: 5, Needs: []string{"customers", "invoices"}},
	{Kind: "custom_fields", Count: 8},
	{Kind: "credit_notes", Count: 3, Needs: []string{"customers", "tax_rates", "invoices"}},
	{Kind: "refunds", Count: 2, Needs: []string{"invoices", "payments"}},
	{Kind: "time_entries", Count: 35, Needs: []string{"projects", "invoices"}},
}

func TestGet(t *testing.T) {
	l := newLab(t)
	counted := l.counted(t, Sample())
	o := l.get(t, counted.ID)
	if o.Import.ID != counted.ID || o.Import.Status != models.ImportCounted || o.Result != nil ||
		!reflect.DeepEqual(o.Found.Kinds, sampleFound) || len(o.Choices.Leave) != 0 || o.Refusal != "" ||
		o.Bound != nil || o.Progress != (Progress{}) {
		t.Fatalf("counted: %+v", o)
	}

	// While its run is this instance's, how far it has come is the one in
	// memory; otherwise the one the run last wrote.
	l.set(t, counted.ID, map[string]any{"phase": PhaseWriting, "done": 4, "total": 44})
	if got := l.get(t, counted.ID).Progress; got != (Progress{Phase: PhaseWriting, Done: 4, Total: 44}) {
		t.Errorf("as written, the progress is %+v", got)
	}
	l.svc.mark(counted.ID, Progress{Phase: PhaseWriting, Done: 30, Total: 44})
	if got := l.get(t, counted.ID).Progress; got != (Progress{Phase: PhaseWriting, Done: 30, Total: 44}) {
		t.Errorf("in memory, the progress is %+v", got)
	}
	l.svc.forget(counted.ID)
	l.set(t, counted.ID, map[string]any{"phase": "", "done": 0, "total": 0})

	if _, err := l.svc.DryRun(context.Background(), l.alex, counted.ID, Choices{Leave: []string{"payments"}}); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	o = l.get(t, counted.ID)
	if o.Import.Status != models.ImportReady || o.Result == nil || o.Result.Problems.Count() != 0 ||
		!reflect.DeepEqual(o.Choices.Leave, []string{"payments"}) || o.Bound != nil {
		t.Fatalf("ready: %+v", o)
	}

	// A dry run whose write took longer than SQLite is let hold every
	// other change is not imported from the page there.
	l.set(t, counted.ID, map[string]any{"dry_run_ms": 72_000})
	want := ""
	if db.SingleWriter(l.db) {
		want = "This file takes 1 minute 12 seconds to write, and BillCycle on SQLite holds every other change " +
			"meanwhile. Import it with the command, with BillCycle stopped, or move to PostgreSQL first."
	}
	got := ""
	if bound := l.get(t, counted.ID).Bound; bound != nil {
		got = bound.String()
	}
	if got != want {
		t.Errorf("bound %q, want %q", got, want)
	}

	t.Run("an import there is not", func(t *testing.T) {
		if _, err := l.svc.Get(context.Background(), 99); !isCode(err, apierr.CodeNotFound) {
			t.Errorf("err = %v", err)
		}
	})
}

// isCode says whether err refuses the client with code.
func isCode(err error, code apierr.Code) bool {
	e, ok := apierr.As(err)
	return ok && e.Code == code
}

func TestGetSaysWhyUndoIsNoLongerPossible(t *testing.T) {
	l := newLab(t)
	imp := l.imported(t)
	if o := l.get(t, imp.ID); o.Refusal != "" || o.Result == nil || !reflect.DeepEqual(o.Result.Brought, sampleBrought) {
		t.Fatalf("imported: %+v", o)
	}
	mustCreate(t, l.db, &models.Customer{Name: "Larkspur Books", Slug: "larkspur-books", UpdatedAt: testNow})
	if got := l.get(t, imp.ID).Refusal; got != "a customer has been added since" {
		t.Errorf("refusal %q", got)
	}
}

func TestGetFails(t *testing.T) {
	for _, tc := range []struct {
		name string
		// col is the column spoilt, as reading it back fails.
		col   string
		fault testsupport.Fault
	}{
		{"reading what was found", "found", testsupport.Fault{}},
		{"reading the choices", "choices", testsupport.Fault{}},
		{"reading the result", "result", testsupport.Fault{}},
		{"seeing whether it can be undone", "", testsupport.Fault{Op: testsupport.Query, Table: "import_rows"}},
		{"reading the import", "", testsupport.Fault{Op: testsupport.Query, Table: "imports"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			imp := l.imported(t)
			if tc.col != "" {
				l.set(t, imp.ID, map[string]any{tc.col: "{"})
				if _, err := l.svc.Get(context.Background(), imp.ID); err == nil || isCode(err, apierr.CodeNotFound) {
					t.Errorf("err = %v", err)
				}
				return
			}
			testsupport.Fail(t, l.db, tc.fault)
			if _, err := l.svc.Get(context.Background(), imp.ID); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("err = %v", err)
			}
		})
	}
}

// standing is where importing stands, which must be found.
func (l *lab) standing(t *testing.T) *Standing {
	t.Helper()
	st, err := l.svc.Current(context.Background(), models.ImportSourceFile)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// idOrZero is the ID of the import o shows, or 0 for none.
func idOrZero(o *One) uint64 {
	if o == nil {
		return 0
	}
	return o.Import.ID
}

// wantStanding fails the test unless st has the imports with the IDs given
// as its current import, its last dry run and its last import.
func wantStanding(t *testing.T, st *Standing, current, dryRun, last uint64) {
	t.Helper()
	if got := [3]uint64{idOrZero(st.Current), idOrZero(st.DryRun), idOrZero(st.Last)}; got != [3]uint64{current,
		dryRun, last} {
		t.Errorf("current, dry run and last are %v, want %v", got, [3]uint64{current, dryRun, last})
	}
}

func TestCurrent(t *testing.T) {
	l := newLab(t)
	wantStanding(t, l.standing(t), 0, 0, 0)

	first := l.staged(t, Sample())
	wantStanding(t, l.standing(t), first.ID, 0, 0)
	l.drain(context.Background())
	if _, err := l.svc.DryRun(context.Background(), l.alex, first.ID, Choices{}); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	wantStanding(t, l.standing(t), first.ID, first.ID, 0)

	// A dry run is shown while its result is kept, after its import was
	// given up for another upload too.
	second := l.staged(t, Sample())
	wantStanding(t, l.standing(t), second.ID, first.ID, 0)
	l.set(t, first.ID, map[string]any{"dry_run_at": testNow.Add(-StagedFor)})
	wantStanding(t, l.standing(t), second.ID, 0, 0)

	l.drain(context.Background())
	imp := l.want(t, second.ID, models.ImportCounted)
	if _, err := l.svc.DryRun(context.Background(), l.alex, imp.ID, Choices{}); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	ready := l.want(t, second.ID, models.ImportReady)
	if _, err := l.svc.Import(context.Background(), l.alex, ready.ID, ready.DryRunKey); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	st := l.standing(t)
	wantStanding(t, st, 0, second.ID, second.ID)
	if st.Last.Import.Status != models.ImportImported || st.Last.Refusal != "" {
		t.Errorf("last: %+v", st.Last)
	}

	if _, err := l.svc.Undo(context.Background(), l.alex, second.ID); err != nil {
		t.Fatal(err)
	}
	wantStanding(t, l.standing(t), 0, second.ID, second.ID)
	l.drain(context.Background())
	if st := l.standing(t); idOrZero(st.Last) != second.ID || st.Last.Import.Status != models.ImportUndone {
		t.Errorf("after the undo, last is %+v", st.Last)
	}

	// An upload after the undo is the import under way, and the undo is no
	// longer the last word.
	third := l.staged(t, Sample())
	wantStanding(t, l.standing(t), third.ID, second.ID, 0)
	if err := l.svc.Cancel(context.Background(), third.ID); err != nil {
		t.Fatal(err)
	}
	wantStanding(t, l.standing(t), 0, second.ID, 0)
}

// The last import's day is the day where the business is that the newest
// import still standing was imported on: one undone took its records back
// out, and one that was never imported brought none.
func TestLastImportedOn(t *testing.T) {
	at := func(s string) *time.Time {
		tm, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return &tm
	}
	type kept struct {
		status string
		at     *time.Time
	}
	tests := []struct {
		name    string
		imports []kept
		want    string
	}{
		{"none", nil, ""},
		{"one never imported", []kept{{models.ImportReady, nil}}, ""},
		{"one imported, on its day in New York", []kept{{models.ImportImported, at("2026-12-08T03:00:00Z")}},
			"2026-12-07"},
		{"one being undone", []kept{{models.ImportUndoing, at("2026-12-08T15:00:00Z")}}, "2026-12-08"},
		{"the later of two", []kept{
			{models.ImportImported, at("2026-12-08T15:00:00Z")}, {models.ImportImported, at("2026-11-02T15:00:00Z")},
		}, "2026-12-08"},
		{"one undone since", []kept{
			{models.ImportImported, at("2026-11-02T15:00:00Z")}, {models.ImportUndone, at("2026-12-08T15:00:00Z")},
		}, "2026-11-02"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLab(t)
			for i, k := range tt.imports {
				imp := models.Import{
					Source: models.ImportSourceFile, Status: k.status, FileName: "billcycle-import.zip",
					FileSHA256: fmt.Sprintf("%064d", i), StartedByID: 1, StartedBy: "Alex Rivera", ImportedAt: k.at,
					CreatedAt: testNow, UpdatedAt: testNow,
				}
				if err := l.db.Create(&imp).Error; err != nil {
					t.Fatal(err)
				}
			}
			got, err := l.svc.LastImportedOn(context.Background())
			if err != nil || got != tt.want {
				t.Errorf("LastImportedOn = %q, %v; want %q", got, err, tt.want)
			}
		})
	}

	t.Run("the sample, imported", func(t *testing.T) {
		l := newLab(t)
		l.imported(t)
		if got, err := l.svc.LastImportedOn(context.Background()); err != nil || got != "2026-12-08" {
			t.Errorf("LastImportedOn = %q, %v", got, err)
		}
	})

	t.Run("failing", func(t *testing.T) {
		l := newLab(t)
		testsupport.Fail(t, l.db, testsupport.Fault{Op: testsupport.Query, Table: "imports"})
		if _, err := l.svc.LastImportedOn(context.Background()); !errors.Is(err, testsupport.ErrInjected) {
			t.Errorf("err = %v", err)
		}
	})
}

func TestCurrentFails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fault testsupport.Fault
	}{
		{"finding the import under way", testsupport.Fault{Op: testsupport.Query, Table: "imports"}},
		{"finding the last dry run", testsupport.Fault{Op: testsupport.Query, Table: "imports", After: 1}},
		{"finding the last import", testsupport.Fault{Op: testsupport.Query, Table: "imports", After: 2}},
		{"seeing whether it can be undone", testsupport.Fault{Op: testsupport.Query, Table: "import_rows"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			l.imported(t)
			fault := tc.fault
			if fault.Table == "imports" {
				fault.After += staleReads(l.db)
			}
			testsupport.Fail(t, l.db, fault)
			if _, err := l.svc.Current(context.Background(), models.ImportSourceFile); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("err = %v", err)
			}
		})
	}
	t.Run("reading an import", func(t *testing.T) {
		l := newLab(t)
		imp := l.staged(t, Sample())
		l.set(t, imp.ID, map[string]any{"found": "{"})
		if _, err := l.svc.Current(context.Background(), models.ImportSourceFile); err == nil {
			t.Error("Current read a spoilt import")
		}
	})
	t.Run("marking a stopped run failed", func(t *testing.T) {
		l := newLab(t)
		imp := l.staged(t, Sample())
		l.set(t, imp.ID, map[string]any{"status": models.ImportDryRunning, "heartbeat_at": testNow.Add(-time.Hour)})
		testsupport.Fail(t, l.db, testsupport.Fault{Op: testsupport.Update, Table: "imports"})
		_, err := l.svc.Current(context.Background(), models.ImportSourceFile)
		// SQLite marks a stopped run failed as it starts, and never after.
		if db.SingleWriter(l.db) != (err == nil) || (err != nil && !errors.Is(err, testsupport.ErrInjected)) {
			t.Errorf("err = %v", err)
		}
	})
}
