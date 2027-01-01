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

package migrations

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// engine stands in for PostgreSQL or MySQL, which the suite may not be
// running on: a database/sql driver that answers each statement by the first
// of its rules whose text is part of it, and keeps every statement it was
// sent, in order. Whether a lock holds is for the suite on each engine to
// find; this is what BillCycle sends, and what it does with each answer —
// some of which, a lock timing out after two minutes, no engine is made to
// give in a test.
type engine struct {
	rules []rule

	mu   sync.Mutex
	sent []string
}

// rule answers a statement with sql in it with one row of one value, nil
// being NULL, or with err.
type rule struct {
	sql   string
	value driver.Value
	err   error
}

func (e *engine) Open(string) (driver.Conn, error)             { return e, nil }
func (e *engine) Connect(context.Context) (driver.Conn, error) { return e, nil }
func (e *engine) Driver() driver.Driver                        { return e }
func (e *engine) Prepare(string) (driver.Stmt, error)          { return nil, errors.New("unprepared") }
func (e *engine) Close() error                                 { return nil }
func (e *engine) Begin() (driver.Tx, error)                    { return nil, errors.New("no transactions") }

// answer keeps query and finds the rule for it; a statement no rule is for
// is answered with NULL.
func (e *engine) answer(query string) rule {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.sent = append(e.sent, query)
	for _, r := range e.rules {
		if strings.Contains(query, r.sql) {
			return r
		}
	}
	return rule{}
}

func (e *engine) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	if r := e.answer(query); r.err != nil {
		return nil, r.err
	}
	return driver.RowsAffected(0), nil
}

func (e *engine) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	r := e.answer(query)
	if r.err != nil {
		return nil, r.err
	}
	return &row{value: r.value}, nil
}

// statements is what the engine has been sent so far.
func (e *engine) statements() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.sent)
}

// row is the one row an engine answers a query with.
type row struct {
	value driver.Value
	read  bool
}

func (*row) Columns() []string { return []string{"answer"} }
func (*row) Close() error      { return nil }

func (r *row) Next(dest []driver.Value) error {
	if r.read {
		return io.EOF
	}
	r.read, dest[0] = true, r.value
	return nil
}

// over is a handle on the engine named, postgres or mysql, as GORM opens one
// over the pool given.
func over(t *testing.T, name string, pool gorm.ConnPool) *gorm.DB {
	t.Helper()
	dialector := map[string]gorm.Dialector{
		"postgres": postgres.New(postgres.Config{Conn: pool}),
		"mysql":    mysql.New(mysql.Config{Conn: pool, SkipInitializeWithVersion: true}),
	}[name]
	gdb, err := gorm.Open(dialector, &gorm.Config{Logger: gormlogger.Discard})
	if err != nil {
		t.Fatalf("open a handle on %s: %v", name, err)
	}
	return gdb
}

// on is a handle on the engine named, answering by the rules given.
func on(t *testing.T, name string, rules ...rule) (*gorm.DB, *engine) {
	t.Helper()
	e := &engine{rules: rules}
	pool := sql.OpenDB(e)
	t.Cleanup(func() { _ = pool.Close() })
	return over(t, name, pool), e
}

// mysqlHas answers what GORM asks MySQL to learn whether a table is there.
func mysqlHas(tables int64) []rule {
	return []rule{{sql: "SELECT DATABASE()", value: "billcycle"}, {sql: "information_schema.tables", value: tables}}
}

// Each engine is locked in its own words, and the migrations run while the
// lock is held: it is taken first, and given back after, whether they
// succeed or fail.
func TestEachEngineTakesItsOwnMigrationLock(t *testing.T) {
	failed := errors.New("the migration failed")
	tests := []struct {
		engine        string
		granted       []rule
		lock, release string
	}{
		{"postgres", nil, "SELECT pg_advisory_lock($1)", "SELECT pg_advisory_unlock($1)"},
		{"mysql", []rule{{sql: "GET_LOCK", value: int64(1)}}, "SELECT GET_LOCK(?, ?)", "SELECT RELEASE_LOCK(?)"},
	}
	for _, tt := range tests {
		for _, outcome := range []error{nil, failed} {
			t.Run(tt.engine+" "+map[bool]string{true: "succeeding", false: "failing"}[outcome == nil], func(t *testing.T) {
				gdb, server := on(t, tt.engine, tt.granted...)
				var held []string
				err := withLock(gdb, func() error {
					held = server.statements()
					return outcome
				})
				if !errors.Is(err, outcome) || (outcome == nil && err != nil) {
					t.Fatalf("withLock = %v, want %v", err, outcome)
				}
				if !slices.Equal(held, []string{tt.lock}) {
					t.Errorf("sent before the migrations ran: %q, want the lock alone", held)
				}
				if sent := server.statements(); !slices.Equal(sent, []string{tt.lock, tt.release}) {
					t.Errorf("sent: %q, want the lock taken and given back", sent)
				}
			})
		}
	}
}

// A lock that cannot be taken runs nothing, and says why.
func TestAMigrationLockThatCannotBeTaken(t *testing.T) {
	refused := errors.New("canceling statement due to statement timeout")
	for _, tt := range []struct{ engine, lock string }{
		{"postgres", "pg_advisory_lock"},
		{"mysql", "GET_LOCK"},
	} {
		t.Run(tt.engine, func(t *testing.T) {
			gdb, server := on(t, tt.engine, rule{sql: tt.lock, err: refused})
			ran := false
			err := withLock(gdb, func() error { ran = true; return nil })
			if !errors.Is(err, refused) || !strings.Contains(err.Error(), "acquire the migration lock") {
				t.Fatalf("withLock = %v, want the refusal", err)
			}
			if ran {
				t.Error("the migrations ran without the lock")
			}
			if sent := server.statements(); len(sent) != 1 {
				t.Errorf("sent %q, want the lock alone, and nothing given back that was not taken", sent)
			}
		})
	}
}

// MySQL's lock gives up after two minutes, and that is not failure in
// itself: usually another server held it, and has just migrated. So what is
// still pending is asked, and only migrations still to do are a failure.
// NULL, which GET_LOCK answers on an error, is taken as the same.
func TestAMySQLLockThatTimesOut(t *testing.T) {
	unread := errors.New("Table 'billcycle.schema_migrations' doesn't exist")
	tests := []struct {
		name    string
		granted driver.Value
		rules   []rule
		says    string
	}{
		{"with every migration made meanwhile", int64(0),
			append(mysqlHas(1), rule{sql: "schema_migrations", value: "0001_baseline"}), ""},
		{"with a migration still to do", int64(0), mysqlHas(0),
			"migration lock timed out after 2m0s with 1 migration(s) still pending: [0001_baseline]"},
		{"answered with NULL", nil, mysqlHas(0), "with 1 migration(s) still pending"},
		{"with what is pending unknown", int64(0),
			append(mysqlHas(1), rule{sql: "schema_migrations", err: unread}),
			"migration lock timed out after 2m0s and the pending set could not be read: read schema_migrations: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rules := append([]rule{{sql: "GET_LOCK", value: tt.granted}}, tt.rules...)
			gdb, server := on(t, "mysql", rules...)
			ran := false
			err := withLock(gdb, func() error { ran = true; return nil })
			switch {
			case tt.says == "" && err != nil:
				t.Fatalf("withLock = %v, want nothing to do", err)
			case tt.says != "" && (err == nil || !strings.Contains(err.Error(), tt.says)):
				t.Fatalf("withLock = %v, want it to say %q", err, tt.says)
			}
			if ran {
				t.Error("the migrations ran without the lock")
			}
			if slices.ContainsFunc(server.statements(), func(s string) bool { return strings.Contains(s, "RELEASE_LOCK") }) {
				t.Error("a lock never granted was given back")
			}
		})
	}
}

// pool is a connection pool of somebody else's making, a tracing wrapper
// say: GORM takes one, but it holds no connection that can be kept apart.
type pool struct{ gorm.ConnPool }

// The lock is held by a connection kept apart from the pool, so a handle
// whose pool cannot keep one apart runs nothing, and says what it needed.
func TestAMigrationLockNeedsAConnectionKeptApart(t *testing.T) {
	for _, name := range []string{"postgres", "mysql"} {
		t.Run(name, func(t *testing.T) {
			db := sql.OpenDB(&engine{})
			t.Cleanup(func() { _ = db.Close() })
			gdb := over(t, name, pool{db})

			ran := false
			err := withLock(gdb, func() error { ran = true; return nil })
			if !errors.Is(err, gorm.ErrInvalidDB) || !strings.Contains(err.Error(), "obtain connection pool") {
				t.Fatalf("withLock = %v, want it refused for want of a connection pool", err)
			}
			if ran {
				t.Error("the migrations ran without the lock")
			}
		})
	}
}

// On MySQL and MariaDB every table is made with its character set pinned,
// rather than whatever the server was configured with: utf8mb3, which older
// installations default to, cannot keep anything outside the basic plane.
func TestTheBaselinePinsMySQLsTableOptions(t *testing.T) {
	gdb, server := on(t, "mysql", mysqlHas(0)...)
	if err := m0001Baseline().Migrate(gdb); err != nil {
		t.Fatal(err)
	}
	var made int
	for _, s := range server.statements() {
		if !strings.HasPrefix(s, "CREATE TABLE") {
			continue
		}
		made++
		if !strings.HasSuffix(s, ")ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci") {
			t.Errorf("a table made without the options: %s", s)
		}
	}
	if made != len(baselineTables()) {
		t.Errorf("%d tables made, want %d", made, len(baselineTables()))
	}
}
