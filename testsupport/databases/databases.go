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

// Package databases hands each test a database of its own, on the engine the
// suite is run on.
//
// It stands apart from testsupport, which has the tables made as the server
// makes them, because the migrations' own tests need a database too, and
// could not import a package that imports theirs.
package databases

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
	"gorm.io/gorm/schema"

	"github.com/billcycle/billcycle/db"
)

// Dialect environment variables. The suite runs on SQLite by default, which
// needs nothing installed, and CI re-runs it against each of the other engines
// by setting these. A test that needs an engine whose DSN is not configured
// skips rather than fails, so `go test ./...` works on a laptop with no Docker.
//
// The DSN is of somebody who may make databases, and names one that is there
// already: the tests' own are made beside it.
const (
	EnvDialect     = "TEST_DIALECT"
	EnvPostgresDSN = "TEST_POSTGRES_DSN"
	EnvMySQLDSN    = "TEST_MYSQL_DSN"
)

// WithTables returns a database that has the tables makeTables makes, and no
// rows in them.
//
// To make every table takes far longer than most tests do, so it is done
// once and not for each test: on SQLite the file it comes to is copied, and
// on the other engines a database goes from one test to the next, emptied.
// That holds for the one makeTables there is, which is testsupport's.
func WithTables(t testing.TB, makeTables func(*gorm.DB) error) *gorm.DB {
	t.Helper()
	srv := chosen(t)
	if srv == nil {
		file := filepath.Join(t.TempDir(), "test.db")
		if err := os.WriteFile(file, sqliteWithTables(t, makeTables), 0o600); err != nil {
			t.Fatalf("write the test database: %v", err)
		}
		return open(t, sqlite(file))
	}
	one := srv.take(t)
	gdb := one.withTables(t, makeTables)
	one.empty(t, gdb)
	return gdb
}

// Empty returns a database with nothing in it, for a test of the tables
// themselves, or of what happens without them.
func Empty(t testing.TB) *gorm.DB {
	t.Helper()
	srv := chosen(t)
	if srv == nil {
		return open(t, sqlite(filepath.Join(t.TempDir(), "test.db")))
	}
	// Beside the one with tables that the test holds, and gone with the test:
	// whatever this one makes would otherwise be handed on.
	return srv.take(t).bare(t)
}

// open returns a handle configured exactly as production is, which is closed
// when the test ends.
//
// "Exactly" is the point. A test running against a handle with different
// settings — no error translation, implicit transactions, a different naming
// strategy — tests something the server never does, and the differences it
// misses are the ones that matter.
func open(t testing.TB, dialector gorm.Dialector) *gorm.DB {
	t.Helper()
	gdb, err := gorm.Open(dialector, &gorm.Config{
		// Silent by default: a passing test should print nothing. Raise it by
		// hand when a query is what you are trying to see.
		Logger:                 gormlogger.Default.LogMode(gormlogger.Silent),
		TranslateError:         true,
		SkipDefaultTransaction: true,
		NamingStrategy:         schema.NamingStrategy{SingularTable: false},
		NowFunc:                db.Now,
	})
	if err != nil {
		t.Fatalf("open the test database: %v", err)
	}
	pool := poolOf(t, gdb)
	t.Cleanup(func() { _ = pool.Close() })
	return gdb
}

// sqlite is a database in the file named.
//
// A file in the test's own temporary directory rather than :memory:. An
// in-memory database is per-connection unless shared, and the pool opens more
// than one, so half the queries would run against an empty database. Each
// transaction begins holding the write lock, as the server's do (see config's
// DSN for why), so that the tests meet the locking it meets. Nothing waits
// for the disk: what a test writes need not survive a power cut.
func sqlite(file string) gorm.Dialector {
	return db.OpenSQLite(file +
		"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)" +
		"&_pragma=synchronous(OFF)&_txlock=immediate")
}

// made is the file of an SQLite database with every table, once a test of
// this package has asked for one.
var made struct {
	sync.Once
	file []byte
	err  error
}

func sqliteWithTables(t testing.TB, makeTables func(*gorm.DB) error) []byte {
	t.Helper()
	made.Do(func() { made.file, made.err = makeSQLite(makeTables) })
	if made.err != nil {
		t.Fatalf("make the test database's tables: %v", made.err)
	}
	return made.file
}

func makeSQLite(makeTables func(*gorm.DB) error) ([]byte, error) {
	dir, err := os.MkdirTemp("", "billcycle-test")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	file := filepath.Join(dir, "test.db")
	gdb, err := gorm.Open(sqlite(file), &gorm.Config{Logger: gormlogger.Discard})
	if err != nil {
		return nil, err
	}
	pool, err := gdb.DB()
	if err != nil {
		return nil, err
	}
	if err := makeTables(gdb); err != nil {
		_ = pool.Close()
		return nil, err
	}
	// Closing it puts what is still in the write-ahead log into the file.
	if err := pool.Close(); err != nil {
		return nil, fmt.Errorf("close it: %w", err)
	}
	return os.ReadFile(file) //nolint:gosec // The file was made a few lines above.
}
