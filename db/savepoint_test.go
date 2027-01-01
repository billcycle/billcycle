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

package db_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/testsupport"
)

// names are the widgets gdb holds, by name, in the order written.
func names(t *testing.T, gdb *gorm.DB) []string {
	t.Helper()
	var out []string
	if err := gdb.Model(&widget{}).Order("id").Pluck("name", &out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// What was written after a savepoint is taken back by rolling back to it,
// and what was written before it, and after the roll back, is committed.
func TestSavePoints(t *testing.T) {
	gdb := setup(t)
	if err := db.WithTx(t.Context(), gdb, 0, func(tx *gorm.DB) error {
		if err := tx.Create(&widget{Name: "before"}).Error; err != nil {
			return err
		}
		if err := db.SavePoint(tx, "mark"); err != nil {
			return err
		}
		if err := tx.Create(&widget{Name: "taken back"}).Error; err != nil {
			return err
		}
		// A statement that fails, as PostgreSQL then refuses every other until
		// the roll back.
		if err := tx.Create(&widget{Name: "before"}).Error; !db.IsDuplicateKey(err) {
			t.Errorf("the second widget called before: %v, want a duplicate", err)
		}
		if err := db.RollbackTo(tx, "mark"); err != nil {
			return err
		}
		return tx.Create(&widget{Name: "after"}).Error
	}); err != nil {
		t.Fatal(err)
	}
	if got := names(t, gdb); !slices.Equal(got, []string{"before", "after"}) {
		t.Errorf("widgets %v, want before and after", got)
	}
}

// A savepoint, or a roll back to one, that the database refuses says so,
// on every engine.
func TestSavePointsThatFail(t *testing.T) {
	cases := []struct {
		name, sql string
	}{
		{"the savepoint", "SAVEPOINT mark"},
		{"the roll back", "ROLLBACK TO SAVEPOINT mark"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gdb := setup(t)
			testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Raw, SQL: c.sql})
			err := db.WithTx(t.Context(), gdb, 0, func(tx *gorm.DB) error {
				if err := db.SavePoint(tx, "mark"); err != nil {
					return err
				}
				return db.RollbackTo(tx, "mark")
			})
			if !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("err = %v, want the injected failure", err)
			}
		})
	}
}

// prepared is how many statements tx's connection has had the server
// prepare. Only MySQL and MariaDB count them, so it is always none on the
// others.
func prepared(t *testing.T, tx *gorm.DB) (n int64) {
	t.Helper()
	if tx.Name() != "mysql" {
		return 0
	}
	var name string
	if err := tx.Raw("SHOW SESSION STATUS LIKE 'Com_stmt_prepare'").Row().Scan(&name, &n); err != nil {
		t.Fatal(err)
	}
	return n
}

// However many statements a transaction runs, none is left prepared. MySQL
// and MariaDB hold so many for the whole server, and refuse everyone's once
// there are more, which a large import in one transaction reached.
func TestATransactionLeavesNothingPrepared(t *testing.T) {
	gdb := setup(t)
	if err := db.WithTx(t.Context(), gdb, 0, func(tx *gorm.DB) error {
		before := prepared(t, tx)
		for i := range 20 {
			if err := tx.Create(&widget{Name: fmt.Sprintf("widget %d", i)}).Error; err != nil {
				return err
			}
		}
		if n := prepared(t, tx) - before; n != 0 {
			t.Errorf("20 widgets had %d statements prepared, want none", n)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
