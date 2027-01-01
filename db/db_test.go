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
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/testsupport"
)

// widget is a throwaway model. The db package is about engine behaviour, not
// about BillCycle's schema, so it must not depend on models — which would make
// this test fail for reasons that have nothing to do with what it checks.
type widget struct {
	ID   uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	Name string `gorm:"column:name;size:100;uniqueIndex"`
	Slot *int   `gorm:"column:slot"`
}

func (widget) TableName() string { return "widgets" }

func setup(t *testing.T) *gorm.DB {
	t.Helper()
	gdb := testsupport.EmptyDB(t)
	if err := gdb.AutoMigrate(&widget{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return gdb
}

func TestName(t *testing.T) {
	gdb := setup(t)
	name := db.Name(gdb)

	switch name {
	case db.SQLite, db.MySQL, db.Postgres:
	default:
		t.Fatalf("Name() = %q, want one of sqlite, mysql, postgres", name)
	}

	// Exactly one predicate must be true, on every engine.
	got := 0
	for _, is := range []bool{db.IsSQLite(gdb), db.IsMySQL(gdb), db.IsPostgres(gdb)} {
		if is {
			got++
		}
	}
	if got != 1 {
		t.Fatalf("%d dialect predicates were true for %q, want exactly 1", got, name)
	}
	if db.SingleWriter(gdb) != db.IsSQLite(gdb) {
		t.Fatalf("SingleWriter() = %v on %q", db.SingleWriter(gdb), name)
	}
}

// Describe names the engine the tests run on, MariaDB apart from MySQL, and
// a version that is a number.
func TestDescribe(t *testing.T) {
	gdb := setup(t)
	engine, err := db.Describe(t.Context(), gdb)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"": db.SQLite, "sqlite": db.SQLite, "postgres": db.Postgres, "mysql": db.MySQL,
		"mariadb": db.MariaDB}[os.Getenv(testsupport.EnvDialect)]
	if engine.Name != want {
		t.Fatalf("engine %q, want %q", engine.Name, want)
	}
	if !regexp.MustCompile(`^[0-9]+(\.[0-9]+)+$`).MatchString(engine.Version) {
		t.Fatalf("version %q is not a number", engine.Version)
	}
}

func TestIsNotFound(t *testing.T) {
	gdb := setup(t)

	var w widget
	err := gdb.First(&w, 99999).Error
	if !db.IsNotFound(err) {
		t.Fatalf("IsNotFound(%v) = false, want true", err)
	}
	if db.IsNotFound(nil) {
		t.Error("IsNotFound(nil) = true, want false")
	}
	if db.IsNotFound(errors.New("something else")) {
		t.Error("IsNotFound of an unrelated error = true, want false")
	}
}

// TestIsDuplicateKey is the reason gorm.Config.TranslateError is set. Without
// it this is a different concrete type on every engine and the API cannot tell
// a conflict from a server error.
func TestIsDuplicateKey(t *testing.T) {
	gdb := setup(t)

	if err := gdb.Create(&widget{Name: "same"}).Error; err != nil {
		t.Fatalf("first insert: %v", err)
	}
	err := gdb.Create(&widget{Name: "same"}).Error
	if err == nil {
		t.Fatal("second insert of a duplicate name succeeded; the unique index is not in effect")
	}
	if !db.IsDuplicateKey(err) {
		t.Fatalf("IsDuplicateKey(%v) = false on %s, want true", err, db.Name(gdb))
	}
}

func TestILikeIsCaseInsensitive(t *testing.T) {
	gdb := setup(t)

	if err := gdb.Create(&widget{Name: "Website care"}).Error; err != nil {
		t.Fatalf("insert: %v", err)
	}

	// Lower-cased pattern against a mixed-case value. This is the query that
	// silently returns nothing on PostgreSQL if a caller writes LIKE by hand.
	var found []widget
	if err := db.ILike(gdb, "name", "website%").Find(&found).Error; err != nil {
		t.Fatalf("ILike: %v", err)
	}
	if len(found) != 1 {
		t.Fatalf("ILike matched %d rows on %s, want 1", len(found), db.Name(gdb))
	}
}

// TestNullsLast is the difference the engines disagree on by default:
// PostgreSQL sorts NULLs last ascending, MySQL and SQLite sort them first.
// Without this helper a list ordered by an optional column pages differently
// depending on where it is deployed.
func TestNullsLast(t *testing.T) {
	gdb := setup(t)

	two := 2
	one := 1
	for _, w := range []widget{
		{Name: "null-slot"},
		{Name: "slot-two", Slot: &two},
		{Name: "slot-one", Slot: &one},
	} {
		if err := gdb.Create(&w).Error; err != nil {
			t.Fatalf("insert %s: %v", w.Name, err)
		}
	}

	var got []widget
	if err := db.NullsLast(gdb.Model(&widget{}), "slot", false).Find(&got).Error; err != nil {
		t.Fatalf("NullsLast: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d rows, want 3", len(got))
	}
	if got[2].Slot != nil {
		t.Fatalf("on %s the NULL slot sorted to position %d, want last", db.Name(gdb), indexOfNull(got))
	}
	if got[0].Slot == nil || *got[0].Slot != 1 {
		t.Fatalf("first row = %+v, want slot 1", got[0])
	}
}

func indexOfNull(ws []widget) int {
	for i, w := range ws {
		if w.Slot == nil {
			return i
		}
	}
	return -1
}

// TestLockForUpdate checks that the clause is accepted where it applies and is
// a no-op where it does not. SQLite has no row locks and does not need them —
// a write transaction takes the whole database — so the helper must not emit
// SQL the engine will reject.
func TestLockForUpdate(t *testing.T) {
	gdb := setup(t)
	if err := gdb.Create(&widget{Name: "locked"}).Error; err != nil {
		t.Fatalf("insert: %v", err)
	}

	err := gdb.Transaction(func(tx *gorm.DB) error {
		var w widget
		return db.LockForUpdate(tx).First(&w, "name = ?", "locked").Error
	})
	if err != nil {
		t.Fatalf("LockForUpdate on %s: %v", db.Name(gdb), err)
	}
}

// withTx is WithTx or WithTxReadCommitted, which keep and roll back alike.
type withTx func(ctx context.Context, gdb *gorm.DB, retries int, fn func(tx *gorm.DB) error) error

func TestWithTxCommitsAndRollsBack(t *testing.T) {
	for _, tt := range []struct {
		name string
		run  withTx
	}{
		{"WithTx", db.WithTx},
		{"WithTxReadCommitted", db.WithTxReadCommitted},
	} {
		t.Run(tt.name, func(t *testing.T) {
			gdb := setup(t)
			ctx := t.Context()

			if err := tt.run(ctx, gdb, 0, func(tx *gorm.DB) error {
				return tx.Create(&widget{Name: "committed"}).Error
			}); err != nil {
				t.Fatalf("%s: %v", tt.name, err)
			}

			sentinel := errors.New("roll this back")
			err := tt.run(ctx, gdb, 0, func(tx *gorm.DB) error {
				if err := tx.Create(&widget{Name: "rolled-back"}).Error; err != nil {
					return err
				}
				return sentinel
			})
			if !errors.Is(err, sentinel) {
				t.Fatalf("%s returned %v, want the sentinel unwrapped", tt.name, err)
			}

			var count int64
			gdb.Model(&widget{}).Where("name = ?", "rolled-back").Count(&count)
			if count != 0 {
				t.Fatalf("the failed transaction left %d rows behind", count)
			}

			gdb.Model(&widget{}).Where("name = ?", "committed").Count(&count)
			if count != 1 {
				t.Fatalf("the successful transaction committed %d rows, want 1", count)
			}
		})
	}
}

// A transaction that reads, and then writes, is not refused for a write
// another connection makes outside any transaction meanwhile, as a worker
// does when it records its run while an import's transaction, which is
// never tried again, reads before it writes. SQLite would refuse it at its
// first write, at once, had it begun deferred and the other write landed
// between its read and its write; begun holding the write lock, it makes
// the other write wait until it ends. The other engines lock the rows each
// writes, which are not the same. The other write is given until the
// transaction would write to land, which on SQLite it never does: it waits.
func TestATransactionWritesAfterAWriteBesideIt(t *testing.T) {
	for _, tt := range []struct {
		name string
		run  withTx
	}{
		{"WithTx", db.WithTx},
		{"WithTxReadCommitted", db.WithTxReadCommitted},
	} {
		t.Run(tt.name, func(t *testing.T) {
			gdb := setup(t)
			ctx := t.Context()
			if err := gdb.Create(&widget{Name: "before"}).Error; err != nil {
				t.Fatal(err)
			}
			beside := make(chan error, 1)
			err := tt.run(ctx, gdb, 0, func(tx *gorm.DB) error {
				var n int64
				if err := tx.Model(&widget{}).Count(&n).Error; err != nil {
					return fmt.Errorf("read first: %w", err)
				}
				go func() { beside <- gdb.Create(&widget{Name: "beside"}).Error }()
				select {
				case err := <-beside:
					beside <- err
				case <-time.After(300 * time.Millisecond):
				}
				return tx.Create(&widget{Name: "inside"}).Error
			})
			if err != nil {
				t.Fatalf("%s = %v, want the transaction kept", tt.name, err)
			}
			if err := <-beside; err != nil {
				t.Fatalf("the write beside the transaction: %v", err)
			}
			var n int64
			if err := gdb.Model(&widget{}).Count(&n).Error; err != nil {
				t.Fatal(err)
			}
			if n != 3 {
				t.Errorf("%d rows after both writes, want 3", n)
			}
		})
	}
}

// A transaction changes a row another connection changed after the
// transaction first read it, as an import changes its own row as it ends,
// which its run's heartbeat changes meanwhile. At READ COMMITTED the
// transaction sees the other change, and makes its own on top. MySQL and
// MariaDB read at REPEATABLE READ otherwise, where MariaDB with
// innodb_snapshot_isolation on, as it is by default since 11.6.2, refuses
// the change, and WithTx tries the transaction again as a conflict: it is
// turned on here for the transaction's connection, as an older MariaDB has
// it off. SQLite writes one transaction at a time, and the other change, a
// write that can wait (TryWrite), is not made there.
func TestARowChangedSinceTheTransactionRead(t *testing.T) {
	for _, tt := range []struct {
		name          string
		run           withTx
		retries       int
		readCommitted bool
	}{
		{"WithTx", db.WithTx, 0, false},
		{"WithTx, tried again", db.WithTx, 1, false},
		{"WithTxReadCommitted", db.WithTxReadCommitted, 0, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			gdb := setup(t)
			ctx := t.Context()
			zero := 0
			if err := gdb.Create(&widget{Name: "row", Slot: &zero}).Error; err != nil {
				t.Fatal(err)
			}
			engine, err := db.Describe(ctx, gdb)
			if err != nil {
				t.Fatal(err)
			}
			mariadb := engine.Name == db.MariaDB

			attempts, seen := 0, -1
			err = gdb.Connection(func(conn *gorm.DB) error {
				if mariadb {
					if err := conn.Exec("SET SESSION innodb_snapshot_isolation = ON").Error; err != nil {
						return err
					}
				}
				return tt.run(ctx, conn, tt.retries, func(tx *gorm.DB) error {
					attempts++
					var w widget
					if err := tx.Take(&w, "name = ?", "row").Error; err != nil {
						return err
					}
					if attempts == 1 {
						err := db.TryWrite(gdb, func(gdb *gorm.DB) error {
							return gdb.Model(&widget{}).Where("name = ?", "row").Update("slot", 1).Error
						})
						if err != nil && !errors.Is(err, db.ErrBusy) {
							return fmt.Errorf("the other change: %w", err)
						}
					}
					if err := tx.Take(&w, "name = ?", "row").Error; err != nil {
						return err
					}
					seen = *w.Slot
					return tx.Model(&widget{}).Where("name = ?", "row").Update("slot", gorm.Expr("slot + 10")).Error
				})
			})

			other := 1
			if db.SingleWriter(gdb) {
				other = 0
			}
			want := other + 10
			switch refused := mariadb && !tt.readCommitted; {
			case refused && tt.retries == 0:
				if attempts != 1 || err == nil || !strings.Contains(err.Error(), "Record has changed since last read") {
					t.Fatalf("%s = %v after %d attempts, want the change refused", tt.name, err, attempts)
				}
				want = other
			case refused:
				if err != nil || attempts != 2 {
					t.Fatalf("%s = %v after %d attempts, want success on the second", tt.name, err, attempts)
				}
			default:
				if err != nil || attempts != 1 {
					t.Fatalf("%s = %v after %d attempts, want success on the first", tt.name, err, attempts)
				}
			}
			if tt.readCommitted && seen != other {
				t.Errorf("the transaction read %d, want what the other change left, %d", seen, other)
			}
			var w widget
			if err := gdb.Take(&w, "name = ?", "row").Error; err != nil {
				t.Fatal(err)
			}
			if *w.Slot != want {
				t.Errorf("the row holds %d, want %d", *w.Slot, want)
			}
		})
	}
}

// A non-retryable error must be returned immediately, not retried into a delay.
// The retry classifier is deliberately narrow for this reason: anything it does
// not recognise is fatal, so a real bug surfaces at once.
func TestWithTxDoesNotRetryFatalErrors(t *testing.T) {
	gdb := setup(t)

	attempts := 0
	sentinel := errors.New("not retryable")
	err := db.WithTx(t.Context(), gdb, 5, func(*gorm.DB) error {
		attempts++
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("WithTx = %v, want the sentinel", err)
	}
	if attempts != 1 {
		t.Fatalf("fn ran %d times, want 1", attempts)
	}
}

// errConflict is a transient conflict as PostgreSQL words one, which WithTx
// tries again whichever engine the suite runs on: it is told by its words.
var errConflict = errors.New("ERROR: deadlock detected (SQLSTATE 40P01)")

// A transient conflict is tried again, and only the attempt that succeeds is
// kept: what the one before it wrote went with its rollback.
func TestWithTxRetriesATransientConflict(t *testing.T) {
	gdb := setup(t)

	attempts := 0
	err := db.WithTx(t.Context(), gdb, 2, func(tx *gorm.DB) error {
		attempts++
		if err := tx.Create(&widget{Name: fmt.Sprintf("attempt %d", attempts)}).Error; err != nil {
			return err
		}
		if attempts == 1 {
			return errConflict
		}
		return nil
	})
	if err != nil || attempts != 2 {
		t.Fatalf("WithTx = %v after %d attempts, want success on the second", err, attempts)
	}
	var names []string
	if err := gdb.Model(&widget{}).Order("name").Pluck("name", &names).Error; err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(names, []string{"attempt 2"}) {
		t.Fatalf("the table holds %q, want only the attempt that succeeded", names)
	}
}

// A conflict that outlasts the retries is returned, saying how many attempts
// were made, rather than retried for ever.
func TestWithTxGivesUpAfterItsRetries(t *testing.T) {
	gdb := setup(t)

	attempts := 0
	err := db.WithTx(t.Context(), gdb, 2, func(*gorm.DB) error {
		attempts++
		return errConflict
	})
	if attempts != 3 {
		t.Fatalf("fn ran %d times, want the first attempt and 2 retries", attempts)
	}
	if !errors.Is(err, errConflict) || !strings.Contains(err.Error(), "after 3 attempts") {
		t.Fatalf("WithTx = %v, want the conflict, after 3 attempts", err)
	}
}

// A context that ends is not waited out: a request that has gone does not
// need its transaction retried, whether it ended during an attempt or while
// WithTx waited to make the next.
func TestWithTxStopsRetryingWhenTheContextEnds(t *testing.T) {
	t.Run("during an attempt", func(t *testing.T) {
		gdb := setup(t)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		attempts := 0
		err := db.WithTx(ctx, gdb, 3, func(*gorm.DB) error {
			attempts++
			cancel()
			return errConflict
		})
		// Both, so whoever reads the error sees the conflict that ended the
		// attempt as well as why there was no other.
		if attempts != 1 || !errors.Is(err, errConflict) || !errors.Is(err, context.Canceled) {
			t.Fatalf("WithTx = %v after %d attempts, want the conflict and the cancellation after 1", err, attempts)
		}
	})

	t.Run("while it waits to retry", func(t *testing.T) {
		gdb := setup(t)
		going, cancel := context.WithCancel(t.Context())
		defer cancel()
		ctx := &endsOnceSeen{Context: going, cancel: cancel}

		// The attempt over, WithTx looks whether the context has ended,
		// finds it going and waits. It ends then, however slowly the
		// machine runs, where a timer could fire after the wait.
		attempts := 0
		err := db.WithTx(ctx, gdb, 3, func(*gorm.DB) error {
			attempts++
			ctx.armed.Store(true)
			return errConflict
		})
		if attempts != 1 || !errors.Is(err, context.Canceled) || errors.Is(err, errConflict) {
			t.Fatalf("WithTx = %v after %d attempts, want the cancellation alone after 1", err, attempts)
		}
	})
}

// endsOnceSeen is a context that, once armed, ends just after it is asked
// whether it has: the moment between WithTx's look at it and the wait that
// follows, which a test cannot reach from outside.
type endsOnceSeen struct {
	context.Context
	cancel context.CancelFunc
	armed  atomic.Bool
}

func (c *endsOnceSeen) Err() error {
	err := c.Context.Err()
	if c.armed.Load() {
		c.cancel()
	}
	return err
}

func TestWithTxHonoursContextCancellation(t *testing.T) {
	gdb := setup(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := db.WithTx(ctx, gdb, 2, func(*gorm.DB) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "context canceled") {
		t.Fatalf("WithTx with a cancelled context = %v, want a cancellation error", err)
	}
}

// A write that can wait is not tried while SQLite is writing, which it
// would wait out the busy timeout for; anywhere else it is.
func TestTryWrite(t *testing.T) {
	gdb := setup(t)
	write := func(name string) error {
		return db.TryWrite(gdb, func(gdb *gorm.DB) error { return gdb.Create(&widget{Name: name}).Error })
	}
	release := testsupport.HoldWrite(t, gdb)
	err := write("while busy")
	release()
	if db.IsSQLite(gdb) != errors.Is(err, db.ErrBusy) || (err != nil && !errors.Is(err, db.ErrBusy)) {
		t.Fatalf("TryWrite while a transaction writes = %v", err)
	}
	if err := write("after"); err != nil {
		t.Fatalf("TryWrite = %v", err)
	}
	sentinel := errors.New("the write's own")
	if err := db.TryWrite(gdb, func(*gorm.DB) error { return sentinel }); !errors.Is(err, sentinel) {
		t.Fatalf("TryWrite = %v, want the write's own error", err)
	}
	var names []string
	gdb.Model(&widget{}).Order("id").Pluck("name", &names)
	want := []string{"while busy", "after"}
	if db.IsSQLite(gdb) {
		want = want[1:]
	}
	if !slices.Equal(names, want) {
		t.Fatalf("written %v, want %v", names, want)
	}
}

// A snapshot reads the database as it stood when it first read, whatever
// other transactions commit meanwhile, as an export of everything reads
// every table: a row committed beside it is not seen inside it, and is
// once it ends. It returns what fn returns.
func TestWithSnapshotReadsOneMoment(t *testing.T) {
	gdb := setup(t)
	ctx := t.Context()
	if err := gdb.Create(&widget{Name: "before"}).Error; err != nil {
		t.Fatal(err)
	}
	count := func(q *gorm.DB) int64 {
		var n int64
		if err := q.Model(&widget{}).Count(&n).Error; err != nil {
			t.Fatal(err)
		}
		return n
	}
	var first, again int64
	err := db.WithSnapshot(ctx, gdb, func(tx *gorm.DB) error {
		first = count(tx)
		if err := db.WithTx(ctx, gdb, 0, func(other *gorm.DB) error {
			return other.Create(&widget{Name: "beside"}).Error
		}); err != nil {
			return fmt.Errorf("write beside the snapshot: %w", err)
		}
		again = count(tx)
		return nil
	})
	if err != nil {
		t.Fatalf("WithSnapshot = %v", err)
	}
	if first != 1 || again != 1 {
		t.Errorf("the snapshot counted %d, then %d: want 1 both times", first, again)
	}
	if n := count(gdb); n != 2 {
		t.Errorf("after the snapshot, %d rows: want 2", n)
	}
	sentinel := errors.New("fn's own")
	if err := db.WithSnapshot(ctx, gdb, func(*gorm.DB) error { return sentinel }); !errors.Is(err, sentinel) {
		t.Errorf("WithSnapshot = %v, want fn's own error", err)
	}
}
