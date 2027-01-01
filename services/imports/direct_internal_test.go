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
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// direct imports the sample at once as Alex Rivera, or only does its dry
// run, telling each phase it reaches to seen.
func (l *lab) direct(t *testing.T, dry bool, seen *[]string) (*DirectRun, error) {
	t.Helper()
	return l.svc.RunDirect(context.Background(), Direct{
		Name: "/home/alex/billcycle-import.zip", Data: Sample(), By: l.alex, DryRun: dry,
		Progress: func(p Progress) {
			if seen != nil && (len(*seen) == 0 || (*seen)[len(*seen)-1] != p.Phase) {
				*seen = append(*seen, p.Phase)
			}
		},
	})
}

// A dry run made at once works the whole import out, as the page's does,
// and writes nothing at all, not even its import.
func TestADirectDryRun(t *testing.T) {
	l := newLab(t)
	var seen []string
	run, err := l.direct(t, true, &seen)
	if err != nil {
		t.Fatal(err)
	}
	if run.Import != 0 || run.Result.Problems.Count() != 0 || len(run.Result.Brought) != len(sampleBrought) ||
		len(run.Result.Open) != 1 || run.Result.Open[0].Outstanding != 923665 || len(run.Result.Warnings) == 0 {
		t.Errorf("came to %+v", run)
	}
	if want := []string{PhaseReading, PhaseChecking, PhaseWriting}; !slices.Equal(seen, want) {
		t.Errorf("told %v, want %v", seen, want)
	}
	if len(run.Found.Kinds) != len(sampleFound) || run.Found.Kinds[1].First != "INV-2025-0418" || run.Found.Kinds[1].Last != "INV-2026-0017" {
		t.Errorf("found %+v", run.Found)
	}
	for _, table := range []string{"imports", "import_rows", "customers", "invoices", "payments", "activity"} {
		if n := l.rows(t, table); n != 0 {
			t.Errorf("%d rows in %s", n, table)
		}
	}
}

// An import made at once is as its choices say, which it is kept with.
func TestADirectImportOfItsChoices(t *testing.T) {
	l := newLab(t)
	run, err := l.svc.RunDirect(context.Background(), Direct{
		Name: "billcycle-import.zip", Data: Sample(), By: l.alex, Choices: Choices{LeaveLinks: true},
	})
	if err != nil || run.Import == 0 {
		t.Fatalf("came to %+v (%v)", run, err)
	}
	if got := l.want(t, run.Import, models.ImportImported); got.Choices != `{"leave_links":true}` {
		t.Errorf("kept with the choices %s", got.Choices)
	}
	for _, table := range []string{"document_links", "earlier_links"} {
		if n := l.rows(t, table); n != 0 {
			t.Errorf("%d rows in %s", n, table)
		}
	}
	if n := l.rows(t, "invoices"); n != 20 {
		t.Errorf("%d invoices", n)
	}
}

// An import made at once is kept as the page keeps one, which Settings ›
// Data shows and can undo, and gives up an upload not yet imported.
func TestADirectImport(t *testing.T) {
	l := newLab(t)
	earlier := l.counted(t, Sample())
	run, err := l.direct(t, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if run.Import == 0 || run.Result.Problems.Count() != 0 || run.Took <= 0 {
		t.Fatalf("came to %+v", run)
	}
	got := l.want(t, run.Import, models.ImportImported)
	if got.FileName != "billcycle-import.zip" || got.ImportedBy != "Alex Rivera" || got.StartedBy != "Alex Rivera" ||
		got.RunningKey != nil || got.WrittenBy == "" || got.WrittenAt == nil || got.ByteCount != int64(len(Sample())) ||
		got.Found == "" || got.Result == "" || got.StagedUntil != nil || got.Phase != "" {
		t.Errorf("kept %+v", got)
	}
	if gone := l.want(t, earlier.ID, models.ImportCancelled); gone.StagedUntil != nil {
		t.Error("the earlier upload's file is kept")
	}
	if n := l.rows(t, "file_parts"); n != 0 {
		t.Errorf("%d parts of files kept", n)
	}
	if n := l.rows(t, "customers"); n != 8 {
		t.Errorf("%d customers", n)
	}
	var entry models.Activity
	if err := l.db.Where("action = ?", ActionImported).Take(&entry).Error; err != nil {
		t.Fatal(err)
	}
	one, err := l.svc.Get(context.Background(), run.Import)
	if err != nil || one.Refusal != "" || one.Result == nil || len(one.Result.Brought) != len(sampleBrought) {
		t.Fatalf("shown as %+v, %v", one, err)
	}
	if _, err := l.svc.Undo(context.Background(), l.alex, run.Import); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	l.want(t, run.Import, models.ImportUndone)
	if n := l.rows(t, "customers"); n != 0 {
		t.Errorf("%d customers after the undo", n)
	}
}

// What stops an import made at once is said, and nothing is written: a
// file that cannot be read, records that do not add up, and a BillCycle
// that holds records already.
func TestADirectImportWithProblems(t *testing.T) {
	broken := sample(t)
	broken.Invoices[0].Total = "1.00"
	for _, tc := range []struct {
		name string
		data []byte
		// before makes BillCycle hold a record first.
		before bool
		says   string
		found  bool
	}{
		{"a file that is no ZIP", []byte("not a zip"), false, "not a ZIP", false},
		{"records that do not add up", fileOf(t, broken), false, "total", true},
		{"a BillCycle that holds records", Sample(), true, "already holds customers", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			if tc.before {
				mustCreate(t, l.db, &models.Customer{Name: "Kept", Slug: "kept", UpdatedAt: testNow})
			}
			run, err := l.svc.RunDirect(context.Background(), Direct{Name: "x.zip", Data: tc.data, By: l.alex})
			if err != nil {
				t.Fatal(err)
			}
			if run.Import != 0 || run.Result.Problems.Count() == 0 ||
				!strings.Contains(run.Result.Problems.List[0].String(), tc.says) || (len(run.Found.Kinds) > 0) != tc.found {
				t.Errorf("came to %+v", run)
			}
			if n := l.rows(t, "imports"); n != 0 {
				t.Errorf("%d imports kept", n)
			}
		})
	}
}

// An import made at once waits for no run: it is refused while one is
// under way, whether that run was found first or began meanwhile.
func TestADirectImportBesideARun(t *testing.T) {
	t.Run("found", func(t *testing.T) {
		l := newLab(t)
		l.stopped(t)
		_, err := l.direct(t, false, nil)
		if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeConflict || !strings.Contains(e.Message, "An import is running") {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("begun meanwhile", func(t *testing.T) {
		l := newLab(t)
		testsupport.Fail(t, l.db, testsupport.Fault{Op: testsupport.Create, Table: "imports", Err: gorm.ErrDuplicatedKey})
		_, err := l.direct(t, false, nil)
		if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeConflict {
			t.Errorf("err = %v", err)
		}
	})
}

// An import made at once is kept though the server beside it changes, while
// it writes, a row that its transaction changes as the write ends: here the
// invoices' count, as numbering an invoice or raising the next number by
// hand does, which the import moves on from the numbers it brings. MariaDB
// with snapshot isolation on, as it is by default from 11.6.2, refuses that
// at REPEATABLE READ (db.WithTxReadCommitted). SQLite writes one
// transaction at a time, so there nothing else writes meanwhile.
func TestADirectImportBesideTheServer(t *testing.T) {
	l := newLab(t)
	mustCreate(t, l.db, &models.Counter{Kind: models.CounterInvoice, Year: testNow.Year(), Next: 1, UpdatedAt: testNow})
	moved := false
	// The hook goes on before the import starts, as GORM's callbacks must
	// not change while a statement runs through them.
	name := "test:the server moves a count"
	if err := l.db.Callback().Create().Before("gorm:create").Register(name, func(tx *gorm.DB) {
		if tx.Statement.Table != (models.Customer{}).TableName() || moved || db.SingleWriter(l.db) {
			return
		}
		moved = true
		// Through another connection than the import's, and kept at once.
		if err := l.db.Model(&models.Counter{}).Where("kind = ?", models.CounterInvoice).
			Update("updated_at", testNow.Add(time.Minute)).Error; err != nil {
			t.Errorf("move the count: %v", err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.db.Callback().Create().Remove(name) })

	run, err := l.direct(t, false, nil)
	if err != nil || run.Import == 0 {
		t.Fatalf("came to %+v (%v)", run, err)
	}
	l.want(t, run.Import, models.ImportImported)
	if want := !db.SingleWriter(l.db); moved != want {
		t.Errorf("the count moved meanwhile: %v, want %v", moved, want)
	}
}

func TestADirectImportThatFails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fault testsupport.Fault
	}{
		{"checking it", testsupport.Fault{Op: testsupport.Query, Table: "staff"}},
		{"seeing BillCycle is empty", testsupport.Fault{Op: testsupport.Query, Table: "customers"}},
		{"looking for a run", testsupport.Fault{Op: testsupport.Query, Table: "imports"}},
		{"giving up an upload", testsupport.Fault{Op: testsupport.Update, Table: "imports"}},
		{"keeping the import", testsupport.Fault{Op: testsupport.Create, Table: "imports"}},
		{"writing it", testsupport.Fault{Op: testsupport.Create, Table: "invoices"}},
		{"its entry", testsupport.Fault{Op: testsupport.Create, Table: "activity"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			l.staged(t, Sample())
			testsupport.Fail(t, l.db, tc.fault)
			if _, err := l.direct(t, false, nil); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("err = %v", err)
			}
		})
	}
	t.Run("reading it", func(t *testing.T) {
		file := sources[models.ImportSourceFile]
		sources[models.ImportSourceFile] = failing{}
		t.Cleanup(func() { sources[models.ImportSourceFile] = file })
		l := newLab(t)
		if _, err := l.direct(t, true, nil); !errors.Is(err, errUnread) {
			t.Errorf("err = %v", err)
		}
	})
}
