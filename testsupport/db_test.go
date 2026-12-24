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
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// entry adds a line to the activity and returns the number it was given.
func entry(t *testing.T, gdb *gorm.DB) uint64 {
	t.Helper()
	line := models.Activity{OccurredAt: db.Now(), ActorKind: models.ActorSystem, Action: "settings.changed"}
	if err := gdb.Create(&line).Error; err != nil {
		t.Fatalf("add a line to the activity: %v", err)
	}
	return line.ID
}

// asNew fails the test unless the database has every table as the server
// makes it, and no rows but the record of the migrations.
func asNew(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	if err := migrations.Verify(gdb); err != nil {
		t.Fatalf("the tables: %v", err)
	}
	tables, err := gdb.Migrator().GetTables()
	if err != nil {
		t.Fatalf("list the tables: %v", err)
	}
	for _, table := range tables {
		if table == "schema_migrations" || strings.HasPrefix(table, "sqlite_") {
			continue
		}
		var rows int64
		if err := gdb.Table(table).Count(&rows).Error; err != nil || rows != 0 {
			t.Errorf("%s has %d rows (%v), want none", table, rows, err)
		}
	}
}

// Each test has a database of its own, with every table and no rows. Sharing
// one would make a test's result depend on which others ran first, which is
// the failure that is hardest to reproduce and easiest to introduce.
func TestOpenDBIsTheTestsAlone(t *testing.T) {
	first, second := testsupport.OpenDB(t), testsupport.OpenDB(t)
	asNew(t, first)
	entry(t, first)
	asNew(t, second)
}

// What a test leaves behind is not there for the next: not its rows, not the
// numbers they were given, and not what it did to the tables, which may be
// the same ones.
func TestOpenDBBeginsAnew(t *testing.T) {
	var first uint64
	for _, tt := range []struct {
		name  string
		leave func(*testing.T, *gorm.DB)
	}{
		{"rows", func(t *testing.T, gdb *gorm.DB) { entry(t, gdb) }},
		{"a table less", func(t *testing.T, gdb *gorm.DB) {
			if err := gdb.Migrator().DropTable(&models.JobRun{}); err != nil {
				t.Fatal(err)
			}
		}},
		{"an index less", func(t *testing.T, gdb *gorm.DB) {
			if err := gdb.Migrator().DropIndex(&models.Activity{}, "idx_activity_action"); err != nil {
				t.Fatal(err)
			}
		}},
		{"a closed handle", func(t *testing.T, gdb *gorm.DB) {
			pool, err := gdb.DB()
			if err == nil {
				err = pool.Close()
			}
			if err != nil {
				t.Fatal(err)
			}
		}},
		{"nothing", func(*testing.T, *gorm.DB) {}},
	} {
		t.Run("before one that leaves "+tt.name, func(t *testing.T) {
			gdb := testsupport.OpenDB(t)
			asNew(t, gdb)
			if !gdb.Migrator().HasIndex(&models.Activity{}, "idx_activity_action") {
				t.Error("the index an earlier test dropped is not there")
			}
			if number := entry(t, gdb); first == 0 {
				first = number
			} else if number != first {
				t.Errorf("the first row has number %d, and %d in the first test", number, first)
			}
			tt.leave(t, gdb)
		})
	}
}

type row struct {
	ID   uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	Name string `gorm:"column:name;size:50"`
}

func (row) TableName() string { return "rows" }

// An empty one has no tables, and what is made in it is neither in another of
// the test's nor in the next test's.
func TestEmptyDB(t *testing.T) {
	for _, name := range []string{"first", "second"} {
		t.Run(name, func(t *testing.T) {
			gdb, other := testsupport.EmptyDB(t), testsupport.EmptyDB(t)
			if tables, err := gdb.Migrator().GetTables(); err != nil || len(tables) != 0 {
				t.Fatalf("it has the tables %q (%v)", tables, err)
			}
			if err := gdb.AutoMigrate(&row{}); err != nil {
				t.Fatalf("make a table: %v", err)
			}
			if err := gdb.Create(&row{Name: "x"}).Error; err != nil {
				t.Fatalf("insert: %v", err)
			}
			if other.Migrator().HasTable(&row{}) {
				t.Error("the table is in the other one too")
			}
		})
	}
}

func TestLoggerDiscards(t *testing.T) {
	// Constructing components in a test that is not asserting on output must
	// not print anything.
	testsupport.Logger().Info("this must not appear in the test output")
}
