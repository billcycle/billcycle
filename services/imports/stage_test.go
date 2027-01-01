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

package imports_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports"
	"github.com/billcycle/billcycle/testsupport"
)

// stage uploads data as name, failing the test if it cannot.
func (w *world) stage(t *testing.T, name string, data []byte) *models.Import {
	t.Helper()
	imp, err := w.svc.Stage(ctx, alex, imports.Upload{Name: name, Data: data})
	if err != nil {
		t.Fatal(err)
	}
	return imp
}

// imp is the import with id as it is kept.
func (w *world) imp(t *testing.T, id uint64) models.Import {
	t.Helper()
	var imp models.Import
	if err := w.db.First(&imp, id).Error; err != nil {
		t.Fatal(err)
	}
	return imp
}

// parts is how many parts are kept of the file of the import with id.
func (w *world) parts(t *testing.T, id uint64) int64 {
	t.Helper()
	var n int64
	if err := w.db.Model(&models.FilePart{}).Where("owner_kind = ? AND owner_id = ?", models.FilePartImport, id).
		Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// set changes the import with id as a test needs it, past the service.
func (w *world) set(t *testing.T, id uint64, cols map[string]any) {
	t.Helper()
	if err := w.db.Model(&models.Import{}).Where("id = ?", id).Updates(cols).Error; err != nil {
		t.Fatal(err)
	}
}

func TestStageKeepsTheFileInParts(t *testing.T) {
	w := newWorld(t)
	for _, tc := range []struct {
		name  string
		size  int
		parts int64
	}{
		{"an empty file is one empty part", 0, 1},
		{"a small file is one part", 10, 1},
		{"a file of one part's size is one part", models.FilePartSize, 1},
		{"a larger file is split", 2*models.FilePartSize + 10, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := bytes.Repeat([]byte{'z'}, tc.size)
			imp := w.stage(t, "billcycle-import.zip", data)
			if got := w.parts(t, imp.ID); got != tc.parts {
				t.Errorf("parts = %d, want %d", got, tc.parts)
			}
			file, err := w.svc.File(ctx, imp.ID)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(file, data) {
				t.Errorf("the file comes back as %d bytes, want %d", len(file), len(data))
			}
			kept := w.imp(t, imp.ID)
			if kept.ByteCount != int64(tc.size) {
				t.Errorf("byte count = %d, want %d", kept.ByteCount, tc.size)
			}
		})
	}
}

func TestStageKeepsWhoUploadedWhat(t *testing.T) {
	w := newWorld(t)
	imp := w.stage(t, "billcycle-import.zip", []byte("PK"))
	got := w.imp(t, imp.ID)
	until := now.Add(imports.StagedFor)
	if got.Source != models.ImportSourceFile || got.Status != models.ImportCounting ||
		got.FileName != "billcycle-import.zip" || got.StartedBy != "Alex Rivera" || got.StartedByID != 3 ||
		got.StagedUntil == nil || !got.StagedUntil.Equal(until) || !got.CreatedAt.Equal(now) {
		t.Errorf("kept %+v", got)
	}
	if sum := sha256.Sum256([]byte("PK")); got.FileSHA256 != hex.EncodeToString(sum[:]) {
		t.Errorf("sha256 = %q", got.FileSHA256)
	}
}

func TestStageNamesTheFile(t *testing.T) {
	w := newWorld(t)
	long := strings.Repeat("a", 300)
	for _, tc := range []struct{ name, want string }{
		{"billcycle-import.zip", "billcycle-import.zip"},
		{`C:\Users\alex\Downloads\export.zip`, "export.zip"},
		{"/home/alex/export.zip", "export.zip"},
		{"  spaced.zip  ", "spaced.zip"},
		{"", "import.zip"},
		{"/", "import.zip"},
		{".", "import.zip"},
		{long, long[:255]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := w.stage(t, tc.name, []byte("PK")).FileName; got != tc.want {
				t.Errorf("file name = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestStageGivesUpTheEarlierImport(t *testing.T) {
	w := newWorld(t)
	first := w.stage(t, "first.zip", []byte("first"))
	w.set(t, first.ID, map[string]any{"status": models.ImportReady})
	done := w.stage(t, "done.zip", []byte("done"))
	w.set(t, done.ID, map[string]any{"status": models.ImportImported})
	second := w.stage(t, "second.zip", []byte("second"))

	got := w.imp(t, first.ID)
	if got.Status != models.ImportCancelled || got.StagedUntil != nil || got.RunningKey != nil {
		t.Errorf("the earlier import is %s, staged until %v", got.Status, got.StagedUntil)
	}
	if n := w.parts(t, first.ID); n != 0 {
		t.Errorf("the earlier import's file keeps %d parts", n)
	}
	_, err := w.svc.File(ctx, first.ID)
	wantCode(t, err, apierr.CodeNotFound)
	if got := w.imp(t, done.ID); got.Status != models.ImportImported {
		t.Errorf("an import done is %s, want it let be", got.Status)
	}
	if got := w.imp(t, second.ID); got.Status != models.ImportCounting {
		t.Errorf("the new import is %s", got.Status)
	}
}

func TestStageRefuses(t *testing.T) {
	for _, tc := range []struct {
		name string
		// make puts in place what Stage refuses.
		make func(t *testing.T, w *world)
		want string
	}{
		{"a customer", func(t *testing.T, w *world) {
			mustCreate(t, w, &models.Customer{Name: "Harbor & Pine Dental", Slug: "harbor-pine-dental", UpdatedAt: now})
		}, "already holds"},
		{"a product", func(t *testing.T, w *world) {
			mustCreate(t, w, &models.Product{Name: "Website care", Slug: "website-care", UpdatedAt: now})
		}, "already holds"},
		{"an invoice", func(t *testing.T, w *world) { mustCreate(t, w, &models.Invoice{CustomerID: 1, UpdatedAt: now}) }, "already holds"},
		{"a payment", func(t *testing.T, w *world) { mustCreate(t, w, &models.Payment{CustomerID: 1, UpdatedAt: now}) }, "already holds"},
		{"a dry run", func(t *testing.T, w *world) {
			imp := w.stage(t, "running.zip", []byte("PK"))
			w.set(t, imp.ID, map[string]any{"status": models.ImportDryRunning})
		}, "is running"},
		{"an import writing", func(t *testing.T, w *world) {
			imp := w.stage(t, "running.zip", []byte("PK"))
			w.set(t, imp.ID, map[string]any{"status": models.ImportImporting})
		}, "is running"},
		{"an undo writing", func(t *testing.T, w *world) {
			imp := w.stage(t, "running.zip", []byte("PK"))
			w.set(t, imp.ID, map[string]any{"status": models.ImportUndoing})
		}, "is running"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			tc.make(t, w)
			_, err := w.svc.Stage(ctx, alex, imports.Upload{Name: "billcycle-import.zip", Data: []byte("PK")})
			wantCode(t, err, apierr.CodeConflict)
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

// mustCreate writes row past every service, failing the test if it cannot.
func mustCreate(t *testing.T, w *world, row any) {
	t.Helper()
	if err := w.db.Create(row).Error; err != nil {
		t.Fatal(err)
	}
}

func TestStageFails(t *testing.T) {
	for _, tc := range []struct {
		name string
		// earlier uploads a file first, for the statements that give it up.
		earlier bool
		fault   testsupport.Fault
	}{
		{"looking for records", false, testsupport.Fault{Op: testsupport.Query, Table: "customers"}},
		{"looking for a run", false, testsupport.Fault{Op: testsupport.Query, Table: "imports"}},
		{"finding the earlier", false, testsupport.Fault{Op: testsupport.Query, Table: "imports", After: 1}},
		{"giving it up", true, testsupport.Fault{Op: testsupport.Update, Table: "imports"}},
		{"deleting its file", true, testsupport.Fault{Op: testsupport.Delete, Table: "file_parts"}},
		{"keeping the import", false, testsupport.Fault{Op: testsupport.Create, Table: "imports"}},
		{"keeping the file", false, testsupport.Fault{Op: testsupport.Create, Table: "file_parts"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			if tc.earlier {
				w.stage(t, "earlier.zip", []byte("PK"))
			}
			// Elsewhere than on SQLite, staging first looks for runs
			// stopped with their server, by one read of the imports.
			fault := tc.fault
			if fault.Op == testsupport.Query && fault.Table == "imports" && !db.SingleWriter(w.db) {
				fault.After++
			}
			testsupport.Fail(t, w.db, fault)
			_, err := w.svc.Stage(ctx, alex, imports.Upload{Name: "billcycle-import.zip", Data: []byte("PK")})
			wantInjected(t, err)
		})
	}
}

func TestFile(t *testing.T) {
	w := newWorld(t)
	_, err := w.svc.File(ctx, 99)
	wantCode(t, err, apierr.CodeNotFound)

	imp := w.stage(t, "billcycle-import.zip", []byte("PK"))
	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "file_parts"})
	_, err = w.svc.File(ctx, imp.ID)
	wantInjected(t, err)
}

// keep writes an import past the service, with a file of one part when
// staged, as a test needs it.
func (w *world) keep(t *testing.T, imp models.Import, staged bool) uint64 {
	t.Helper()
	imp.Source, imp.FileName, imp.StartedBy, imp.CreatedAt, imp.UpdatedAt = models.ImportSourceFile, "x.zip", "Alex Rivera",
		now, now
	mustCreate(t, w, &imp)
	if staged {
		mustCreate(t, w, &models.FilePart{OwnerKind: models.FilePartImport, OwnerID: imp.ID, Data: []byte("PK")})
	}
	return imp.ID
}

func TestSweep(t *testing.T) {
	w := newWorld(t)
	past, later := now.Add(-time.Hour), now.Add(time.Hour)
	// A dry run older than the files are kept, and one not.
	old, recent := now.Add(-imports.StagedFor-time.Hour), now.Add(-time.Hour)
	result := `{"clean":true}`
	waiting := w.keep(t, models.Import{
		Status: models.ImportReady, StagedUntil: &past, DryRunAt: &old, Result: result, DryRunKey: "k1",
	}, true)
	writing := w.keep(t, models.Import{Status: models.ImportImporting, StagedUntil: &past}, true)
	// An import done that kept its file by some mistake keeps the dry run
	// its page shows.
	imported := w.keep(t, models.Import{
		Status: models.ImportImported, StagedUntil: &past, DryRunAt: &old, Result: result, DryRunKey: "k3",
	}, true)
	given := w.keep(t, models.Import{
		Status: models.ImportCancelled, DryRunAt: &recent, Result: result, DryRunKey: "k2",
	}, false)
	counting := w.keep(t, models.Import{Status: models.ImportCounting, StagedUntil: &later}, true)

	if err := w.svc.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name        string
		id          uint64
		status      string
		staged      bool
		parts       int64
		result, key string
	}{
		{"waiting on its file", waiting, models.ImportCancelled, false, 0, "", ""},
		{"writing", writing, models.ImportImporting, true, 1, "", ""},
		{"imported", imported, models.ImportImported, false, 0, result, "k3"},
		{"given up lately", given, models.ImportCancelled, false, 0, result, "k2"},
		{"counting", counting, models.ImportCounting, true, 1, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := w.imp(t, tc.id)
			if got.Status != tc.status || (got.StagedUntil != nil) != tc.staged || got.Result != tc.result ||
				got.DryRunKey != tc.key {
				t.Errorf("got %s, staged until %v, result %q, key %q", got.Status, got.StagedUntil, got.Result,
					got.DryRunKey)
			}
			if n := w.parts(t, tc.id); n != tc.parts {
				t.Errorf("parts = %d, want %d", n, tc.parts)
			}
		})
	}
	// Once swept, there is nothing left to sweep.
	if err := w.svc.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestSweepFails(t *testing.T) {
	for _, tc := range []struct {
		name string
		// due makes a file kept too long, for the statements that delete it,
		// and old a dry run kept as long, for those that forget it.
		due, old bool
		fault    testsupport.Fault
	}{
		{"finding the files", false, false, testsupport.Fault{Op: testsupport.Query, Table: "imports"}},
		{"giving up their imports", true, false, testsupport.Fault{Op: testsupport.Update, Table: "imports"}},
		{"forgetting the files", true, false, testsupport.Fault{Op: testsupport.Update, Table: "imports", After: 1}},
		{"deleting the files", true, false, testsupport.Fault{Op: testsupport.Delete, Table: "file_parts"}},
		{"finding the dry runs", false, true, testsupport.Fault{Op: testsupport.Query, Table: "imports", After: 1}},
		{"forgetting the dry runs", false, true, testsupport.Fault{Op: testsupport.Update, Table: "imports"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			until := now.Add(time.Hour)
			if tc.due {
				until = now.Add(-time.Hour)
			}
			imp := models.Import{Status: models.ImportReady, StagedUntil: &until}
			if tc.old {
				at := now.Add(-imports.StagedFor - time.Hour)
				imp.DryRunAt, imp.Result = &at, `{"clean":true}`
			}
			w.keep(t, imp, true)
			testsupport.Fail(t, w.db, tc.fault)
			wantInjected(t, w.svc.Sweep(ctx))
		})
	}
}

func TestTheServiceTellsTheTimeByItself(t *testing.T) {
	w := newWorld(t)
	svc := imports.New(w.db, w.rules, imports.Uses{}, imports.Options{}, testsupport.Logger())
	before := time.Now().Add(-time.Second)
	imp, err := svc.Stage(ctx, alex, imports.Upload{Name: "billcycle-import.zip", Data: []byte("PK")})
	if err != nil {
		t.Fatal(err)
	}
	if imp.CreatedAt.Before(before) {
		t.Errorf("staged at %v, before %v", imp.CreatedAt, before)
	}
}

func TestStageReadsTheSourcesItHas(t *testing.T) {
	w := newWorld(t)
	imp, err := w.svc.Stage(ctx, alex, imports.Upload{
		Source: models.ImportSourceFile, Name: "billcycle-import.zip", Data: []byte("PK"),
	})
	if err != nil || imp.Source != models.ImportSourceFile {
		t.Fatalf("staged %+v (%v)", imp, err)
	}
	_, err = w.svc.Stage(ctx, alex, imports.Upload{Source: "spreadsheet", Name: "customers.csv", Data: []byte("name")})
	wantCode(t, err, apierr.CodeValidation)
}
