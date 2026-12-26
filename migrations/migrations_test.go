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

package migrations_test

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// migrated is a database with every migration applied.
func migrated(t *testing.T) *gorm.DB {
	t.Helper()
	gdb := testsupport.EmptyDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return gdb
}

// pending is what Pending says, failing the test if it cannot say.
func pending(t *testing.T, gdb *gorm.DB) []string {
	t.Helper()
	ids, err := migrations.Pending(gdb)
	if err != nil {
		t.Fatalf("pending: %v", err)
	}
	return ids
}

// TestUpDownUp runs every migration forward, all the way back, and forward
// again. A Rollback that does not undo its Migrate fails here rather than on
// the day somebody needs it.
func TestUpDownUp(t *testing.T) {
	gdb := testsupport.EmptyDB(t)

	// OpenDB hands back an empty database on every engine, so before anything
	// runs every table the code expects is missing. Rolling everything back
	// must return to exactly that, so a Rollback that leaves even one table
	// behind fails here.
	empty, _ := missing(t, gdb)

	if err := migrations.Run(gdb); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := migrations.Verify(gdb); err != nil {
		t.Fatalf("verify after migrate: %v", err)
	}
	if pending, err := migrations.Pending(gdb); err != nil || len(pending) != 0 {
		t.Fatalf("pending after migrate = %v, %v", pending, err)
	}

	for range migrations.All() {
		if err := migrations.Rollback(gdb); err != nil {
			t.Fatalf("rollback: %v", err)
		}
	}
	if gone, _ := missing(t, gdb); len(gone) != len(empty) {
		t.Fatalf("after rolling everything back %d of %d tables are gone; the rest are still there",
			len(gone), len(empty))
	}

	if err := migrations.Run(gdb); err != nil {
		t.Fatalf("migrate again: %v", err)
	}
	if err := migrations.Verify(gdb); err != nil {
		t.Fatalf("verify after re-migrate: %v", err)
	}
}

// A migration that fails is an error saying so, and is not recorded as
// applied, so the next start tries it again; and trying it again works, on
// the engines that roll its DDL back and on the ones that leave what it got
// as far as making.
func TestAMigrationThatFailsIsTriedAgain(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		// The fifth of its tables, so that four were made before it.
		{"a table it cannot make", testsupport.Fault{Op: testsupport.Raw, SQL: "password_resets"}, "*models.PasswordReset"},
		{"its record that cannot be written", testsupport.Fault{Op: testsupport.Create, Table: "schema_migrations"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb := testsupport.EmptyDB(t)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, gdb, tt.fault)
				err := migrations.Run(gdb)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "apply migrations") ||
					!strings.Contains(err.Error(), tt.says) {
					t.Fatalf("Run = %v, want the failure, saying the migrations were not applied %s", err, tt.says)
				}
				if ids := pending(t, gdb); !slices.Equal(ids, []string{"0001_baseline"}) {
					t.Fatalf("pending after the failure = %q, want the baseline still", ids)
				}
			})
			if err := migrations.Run(gdb); err != nil {
				t.Fatalf("Run again = %v", err)
			}
			if err := migrations.Verify(gdb); err != nil {
				t.Fatalf("verify after running again: %v", err)
			}
		})
	}
}

// A baseline left part made, as one on MySQL or MariaDB can be, whose DDL is
// not rolled back, is finished rather than refused over a table that is
// already there.
func TestRunFinishesABaselineLeftPartMade(t *testing.T) {
	gdb := testsupport.EmptyDB(t)
	if err := gdb.Migrator().CreateTable(&models.Setting{}); err != nil {
		t.Fatal(err)
	}
	if err := migrations.Run(gdb); err != nil {
		t.Fatalf("Run with a table already made = %v", err)
	}
	if err := migrations.Verify(gdb); err != nil {
		t.Fatalf("verify: %v", err)
	}
}

// A rollback that fails leaves the migration applied and its tables where
// they were, rather than recorded as undone with its tables half gone.
func TestARollbackThatFailsChangesNothing(t *testing.T) {
	gdb := migrated(t)
	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Raw, SQL: "DROP TABLE"})
	err := migrations.Rollback(gdb)
	if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "roll back the last migration") ||
		!strings.Contains(err.Error(), "*models.Export") {
		t.Fatalf("Rollback = %v, want the failure, naming the last table, the first dropped", err)
	}
	if ids := pending(t, gdb); len(ids) != 0 {
		t.Fatalf("pending after the failed rollback = %q, want nothing", ids)
	}
	if err := migrations.Verify(gdb); err != nil {
		t.Fatalf("verify after the failed rollback: %v", err)
	}
}

// A rollback finishes when one of its tables is gone already, rather than
// stopping at it with the rest still there.
func TestRollbackFinishesWithATableGoneAlready(t *testing.T) {
	gdb := migrated(t)
	if err := gdb.Migrator().DropTable(&models.JobRun{}); err != nil {
		t.Fatal(err)
	}
	if err := migrations.Rollback(gdb); err != nil {
		t.Fatalf("Rollback = %v", err)
	}
	gone, _ := missing(t, gdb)
	if all, _ := missing(t, testsupport.EmptyDB(t)); len(gone) != len(all) {
		t.Fatalf("after the rollback %q are gone; the rest are still there", gone)
	}
}

// A database migrated by an earlier version has only the later migrations
// pending, and one whose record cannot be read says so rather than taking
// every migration for pending or none.
func TestPendingReadsTheRecord(t *testing.T) {
	t.Run("a migration the record lacks", func(t *testing.T) {
		gdb := migrated(t)
		if err := gdb.Exec("DELETE FROM schema_migrations").Error; err != nil {
			t.Fatal(err)
		}
		if ids := pending(t, gdb); !slices.Equal(ids, []string{"0001_baseline"}) {
			t.Fatalf("pending = %q, want the migration the record lacks", ids)
		}
	})

	t.Run("a record that cannot be read", func(t *testing.T) {
		gdb := migrated(t)
		testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: "schema_migrations"})
		if ids, err := migrations.Pending(gdb); !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "read schema_migrations") {
			t.Fatalf("Pending = %q, %v, want the failure, naming the record", ids, err)
		}
	})
}

// missing is what gdb lacks of what the code expects.
func missing(t *testing.T, gdb *gorm.DB) (tables, columns []string) {
	t.Helper()
	tables, columns, err := migrations.Missing(gdb)
	if err != nil {
		t.Fatal(err)
	}
	return tables, columns
}

// A database that cannot say what it holds is not told it lacks it all.
func TestVerifySaysWhenItCannotLook(t *testing.T) {
	gdb := migrated(t)
	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Row})
	if err := migrations.Verify(gdb); err == nil || !strings.Contains(err.Error(), "read the database's tables") {
		t.Fatalf("Verify = %v, want that the tables could not be read", err)
	}
}

// A database with none of the tables the code needs is refused, naming every
// one, which is what a server started against it is told before it serves a
// request.
func TestVerifyNamesTheMissingTables(t *testing.T) {
	err := migrations.Verify(testsupport.EmptyDB(t))
	if err == nil {
		t.Fatal("Verify passed a database with no tables")
	}
	for _, says := range []string{"settings", "staff_sessions", "job_runs", "different version of BillCycle"} {
		if !strings.Contains(err.Error(), says) {
			t.Errorf("Verify = %q, which does not say %q", err, says)
		}
	}
	// It counts the tables it names, which are every table there is, however
	// many that comes to.
	m := regexp.MustCompile(`(\d+) table\(s\): ([^.]+)\.`).FindStringSubmatch(err.Error())
	if m == nil || m[1] != strconv.Itoa(len(strings.Split(m[2], ", "))) || !strings.Contains(m[2], "support_codes") {
		t.Errorf("Verify = %q, which does not count the tables it names", err)
	}
}

// A database made by an earlier baseline, which lacks a column a model has
// gained since, is recorded as up to date all the same; it is refused,
// naming the column, rather than started to fail the first query that reads
// it.
func TestVerifyNamesAColumnTheBaselineGainedSince(t *testing.T) {
	gdb := migrated(t)
	if err := gdb.Migrator().DropColumn(&models.Person{}, "SignedInAt"); err != nil {
		t.Fatal(err)
	}
	if _, got := missing(t, gdb); !slices.Equal(got, []string{"people.signed_in_at"}) {
		t.Fatalf("missing columns = %q, want people.signed_in_at alone", got)
	}
	err := migrations.Verify(gdb)
	if err == nil || !strings.Contains(err.Error(), "1 column(s): people.signed_in_at") ||
		!strings.Contains(err.Error(), "recreate the database") {
		t.Fatalf("Verify = %v, want the column named, and the way out", err)
	}
}

// What a customer's contact kept of the portal on the customer is now their
// person's and their place's: the baseline makes none of those columns, and
// Verify asks for none of them, so a database that dropped them is healthy.
func TestTheCustomersPortalColumnsAreGone(t *testing.T) {
	gdb := migrated(t)
	for _, column := range []string{
		"portal_password_hash", "portal_password_at", "portal_failed_sign_ins", "portal_failed_at",
		"portal_locked_until", "portal_visited_at", "portal_invited_at", "quotes_off", "receipts_off",
	} {
		if gdb.Migrator().HasColumn(&models.Customer{}, column) {
			t.Errorf("customers.%s is made", column)
		}
	}
	if !gdb.Migrator().HasColumn(&models.Customer{}, "reminders_off") {
		t.Error("customers.reminders_off, staff's switch for the whole customer, is not made")
	}
	if err := migrations.Verify(gdb); err != nil {
		t.Fatalf("Verify = %v", err)
	}
}

// A database made before people had tables of their own is refused, naming
// the two tables and the column each session and each sign-in link gained,
// which say who is signed in and whom a link signs in.
func TestVerifyNamesWhatPeopleNeed(t *testing.T) {
	gdb := migrated(t)
	for _, table := range []any{&models.Person{}, &models.Membership{}} {
		if err := gdb.Migrator().DropTable(table); err != nil {
			t.Fatal(err)
		}
	}
	for _, model := range []any{&models.PortalSession{}, &models.SignInLink{}} {
		if err := gdb.Migrator().DropColumn(model, "PersonID"); err != nil {
			t.Fatal(err)
		}
	}
	tables, columns := missing(t, gdb)
	if !slices.Equal(tables, []string{"customer_people", "people"}) {
		t.Errorf("missing tables = %q, want customer_people and people", tables)
	}
	if !slices.Equal(columns, []string{"portal_sessions.person_id", "sign_in_links.person_id"}) {
		t.Errorf("missing columns = %q, want each session's and each link's person", columns)
	}
	if err := migrations.Verify(gdb); err == nil || !strings.Contains(err.Error(), "2 table(s)") ||
		!strings.Contains(err.Error(), "2 column(s)") {
		t.Fatalf("Verify = %v, want the two tables and the two columns named", err)
	}
}
