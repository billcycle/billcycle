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

package testsupport_test

import (
	"errors"
	"fmt"
	"testing"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/testsupport"
)

// note and tag are two tables, so that a fault on one can be seen to leave the
// other alone.
type note struct {
	ID   uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	Body string `gorm:"column:body;size:50"`
}

func (note) TableName() string { return "notes" }

type tag struct {
	ID   uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	Name string `gorm:"column:name;size:50"`
}

func (tag) TableName() string { return "tags" }

// notes opens a database with a note and a tag in it.
func notes(t *testing.T) *gorm.DB {
	t.Helper()
	gdb := testsupport.EmptyDB(t)
	if err := gdb.AutoMigrate(&note{}, &tag{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := gdb.Create(&note{Body: "first"}).Error; err != nil {
		t.Fatalf("add a note: %v", err)
	}
	if err := gdb.Create(&tag{Name: "first"}).Error; err != nil {
		t.Fatalf("add a tag: %v", err)
	}
	return gdb
}

func TestFailStopsEachKindOfStatement(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		// run is the statement the fault is for; other is the same kind of
		// statement elsewhere, which it must leave alone.
		run, other func(*gorm.DB) error
	}{
		{
			name:  "create",
			fault: testsupport.Fault{Op: testsupport.Create, Table: "notes"},
			run:   func(gdb *gorm.DB) error { return gdb.Create(&note{Body: "second"}).Error },
			other: func(gdb *gorm.DB) error { return gdb.Create(&tag{Name: "second"}).Error },
		},
		{
			name:  "query",
			fault: testsupport.Fault{Op: testsupport.Query, Table: "notes"},
			run:   func(gdb *gorm.DB) error { var n note; return gdb.First(&n).Error },
			other: func(gdb *gorm.DB) error { var g tag; return gdb.First(&g).Error },
		},
		{
			name:  "count",
			fault: testsupport.Fault{Op: testsupport.Query, Table: "notes"},
			run:   func(gdb *gorm.DB) error { var n int64; return gdb.Model(&note{}).Count(&n).Error },
			other: func(gdb *gorm.DB) error { var n int64; return gdb.Model(&tag{}).Count(&n).Error },
		},
		{
			name:  "update",
			fault: testsupport.Fault{Op: testsupport.Update, Table: "notes"},
			run:   func(gdb *gorm.DB) error { return gdb.Model(&note{ID: 1}).Update("body", "changed").Error },
			other: func(gdb *gorm.DB) error { return gdb.Model(&tag{ID: 1}).Update("name", "changed").Error },
		},
		{
			name:  "delete",
			fault: testsupport.Fault{Op: testsupport.Delete, Table: "notes"},
			run:   func(gdb *gorm.DB) error { return gdb.Delete(&note{ID: 1}).Error },
			other: func(gdb *gorm.DB) error { return gdb.Delete(&tag{ID: 1}).Error },
		},
		{
			name:  "raw select",
			fault: testsupport.Fault{Op: testsupport.Row, SQL: "FROM notes"},
			run: func(gdb *gorm.DB) error {
				var bodies []string
				return gdb.Raw("SELECT body FROM notes").Scan(&bodies).Error
			},
			other: func(gdb *gorm.DB) error {
				var names []string
				return gdb.Raw("SELECT name FROM tags").Scan(&names).Error
			},
		},
		{
			name:  "exec",
			fault: testsupport.Fault{Op: testsupport.Raw, SQL: "UPDATE notes"},
			run:   func(gdb *gorm.DB) error { return gdb.Exec("UPDATE notes SET body = ?", "changed").Error },
			other: func(gdb *gorm.DB) error { return gdb.Exec("UPDATE tags SET name = ?", "changed").Error },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb := notes(t)
			testsupport.Fail(t, gdb, tt.fault)
			if err := tt.run(gdb); !errors.Is(err, testsupport.ErrInjected) {
				t.Fatalf("the statement it is for = %v, want the injected failure", err)
			}
			if err := tt.other(gdb); err != nil {
				t.Fatalf("a statement it is not for = %v, want it left alone", err)
			}
		})
	}
}

// A function that reads a table more than once is failed at the read that
// matters, so the branches before it run as they would.
func TestFailLetsTheFirstStatementsThrough(t *testing.T) {
	gdb := notes(t)
	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: "notes", After: 2})
	for i, want := range []error{nil, nil, testsupport.ErrInjected, testsupport.ErrInjected} {
		var n note
		if err := gdb.First(&n).Error; !errors.Is(err, want) {
			t.Fatalf("read %d = %v, want %v", i+1, err, want)
		}
	}
}

// A subquery is part of the statement it is in, so a fault on its table
// leaves the statement alone and fails the next read of that table, as a
// database that refused it would.
func TestFailLeavesSubqueriesAlone(t *testing.T) {
	gdb := notes(t)
	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: "tags"})
	var got []note
	if err := gdb.Where("id IN (?)", gdb.Model(&tag{}).Select("id")).Find(&got).Error; err != nil {
		t.Fatalf("read the notes of a tag's number = %v, want them read", err)
	}
	if len(got) != 1 {
		t.Errorf("read %d notes of a tag's number, want 1", len(got))
	}
	var tg tag
	if err := gdb.First(&tg).Error; !errors.Is(err, testsupport.ErrInjected) {
		t.Errorf("read a tag = %v, want %v", err, testsupport.ErrInjected)
	}
}

// A fault given an error fails with it, so that a test can stand for what a
// database says in a moment no test can time, such as a row with the same
// key saved at once by someone else.
func TestFailFailsWithTheErrorGiven(t *testing.T) {
	gdb := notes(t)
	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Create, Table: "notes", Err: gorm.ErrDuplicatedKey})
	err := gdb.Create(&note{Body: "second"}).Error
	if !errors.Is(err, gorm.ErrDuplicatedKey) || errors.Is(err, testsupport.ErrInjected) {
		t.Fatalf("create = %v, want the error given", err)
	}
}

// The hook goes when the test that added it ends, so a test's fault never
// reaches the next test's statements, whichever database they share.
func TestFailEndsWithItsTest(t *testing.T) {
	gdb := notes(t)
	t.Run("failing", func(t *testing.T) {
		testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Create})
		if err := gdb.Create(&note{Body: "second"}).Error; !errors.Is(err, testsupport.ErrInjected) {
			t.Fatalf("create while the fault holds = %v, want the injected failure", err)
		}
	})
	if err := gdb.Create(&note{Body: "third"}).Error; err != nil {
		t.Fatalf("create once that test has ended = %v, want it to work", err)
	}
}

// fatal stands in for the test given to Fail, keeping what Fatalf was told
// rather than ending the test, so that a test can see Fail refuse.
type fatal struct {
	testing.TB
	said string
}

func (f *fatal) Helper() {}

func (f *fatal) Fatalf(format string, args ...any) { f.said = fmt.Sprintf(format, args...) }

func TestFailRefuses(t *testing.T) {
	t.Run("a kind of statement there is not", func(t *testing.T) {
		tb := &fatal{TB: t}
		testsupport.Fail(tb, notes(t), testsupport.Fault{Op: "merge"})
		want := `testsupport.Fail: no statements are "merge" (want create, query, update, delete, row or raw)`
		if tb.said != want {
			t.Fatalf("Fail said %q, want %q", tb.said, want)
		}
	})

	// A chain GORM cannot put in order refuses every hook after it. Fail says
	// so, rather than leave a test to pass with no fault in it.
	t.Run("a chain GORM cannot order", func(t *testing.T) {
		gdb := notes(t)
		_ = gdb.Callback().Create().Before("gorm:before_create").After("gorm:after_create").
			Register("impossible", func(*gorm.DB) {})
		tb := &fatal{TB: t}
		testsupport.Fail(tb, gdb, testsupport.Fault{Op: testsupport.Create})
		if tb.said == "" {
			t.Fatal("Fail said nothing of a chain it could not hook")
		}
	})
}
