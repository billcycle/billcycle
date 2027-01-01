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
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/testsupport"
)

// The suite runs against one engine at a time, so what this package says to
// the other three is otherwise checked only on the runs against them. What it
// says is decided here, without the engine: which SQL a helper writes, which
// question Describe asks and what it makes of the answer. So those are checked
// on every run, against handles that never reach a server.

// answering stands in for an engine the suite is not running on: a
// database/sql driver whose every query is answered with one row holding
// said, and which keeps what it was asked.
type answering struct {
	said  string
	asked []string
}

func (a *answering) Open(string) (driver.Conn, error)             { return a, nil }
func (a *answering) Connect(context.Context) (driver.Conn, error) { return a, nil }
func (a *answering) Driver() driver.Driver                        { return a }
func (a *answering) Prepare(string) (driver.Stmt, error)          { return nil, errors.New("unprepared") }
func (a *answering) Close() error                                 { return nil }
func (a *answering) Begin() (driver.Tx, error)                    { return nil, errors.New("no transactions") }

func (a *answering) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	a.asked = append(a.asked, query)
	return &answer{said: a.said}, nil
}

// answer is the one row answering gives.
type answer struct {
	said string
	read bool
}

func (*answer) Columns() []string { return []string{"answer"} }
func (*answer) Close() error      { return nil }

func (r *answer) Next(dest []driver.Value) error {
	if r.read {
		return io.EOF
	}
	r.read, dest[0] = true, r.said
	return nil
}

// elsewhere is a handle on the engine named, PostgreSQL or MySQL, as GORM
// opens it over answering, which answers every query with said.
func elsewhere(t *testing.T, name, said string) (*gorm.DB, *answering) {
	t.Helper()
	a := &answering{said: said}
	pool := sql.OpenDB(a)
	t.Cleanup(func() { _ = pool.Close() })
	dialector := map[string]gorm.Dialector{
		db.Postgres: postgres.New(postgres.Config{Conn: pool}),
		// Describe asks the version itself; GORM is told not to as it opens.
		db.MySQL: mysql.New(mysql.Config{Conn: pool, SkipInitializeWithVersion: true}),
	}[name]
	gdb, err := gorm.Open(dialector, &gorm.Config{})
	if err != nil {
		t.Fatalf("open a handle on %s: %v", name, err)
	}
	return gdb, a
}

// MariaDB is told from MySQL by the version it gives, which nothing else
// tells apart, and each engine is asked in its own words.
func TestDescribeTellsTheEnginesApart(t *testing.T) {
	tests := []struct {
		name    string
		dialect string
		said    string
		asked   string
		want    db.Engine
	}{
		{"PostgreSQL", db.Postgres, "17.2 (Debian 17.2-1.pgdg120+1)", "SHOW server_version",
			db.Engine{Name: db.Postgres, Version: "17.2"}},
		{"MySQL", db.MySQL, "8.4.3", "SELECT VERSION()", db.Engine{Name: db.MySQL, Version: "8.4.3"}},
		{"MariaDB", db.MySQL, "11.4.2-MariaDB-ubu2404", "SELECT VERSION()", db.Engine{Name: db.MariaDB, Version: "11.4.2"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, server := elsewhere(t, tt.dialect, tt.said)
			got, err := db.Describe(t.Context(), gdb)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Describe = %+v, want %+v", got, tt.want)
			}
			if len(server.asked) != 1 || server.asked[0] != tt.asked {
				t.Errorf("asked %q, want %q alone", server.asked, tt.asked)
			}
		})
	}
}

// A database that will not say what it is is an error saying what was being
// asked, for Settings › Server to show.
func TestDescribeSaysWhenItCannotAsk(t *testing.T) {
	gdb := setup(t)
	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Row})
	_, err := db.Describe(t.Context(), gdb)
	if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "ask the database its version") {
		t.Fatalf("Describe with a database that does not answer = %v", err)
	}
}

// Each helper asks for what it is given in the words of the engine in front
// of it, and SQLite is asked for no lock at all.
func TestEachEngineIsAskedInItsOwnWords(t *testing.T) {
	// A file of its own, whichever engine the suite runs on: only the SQL is
	// built, and nothing is sent.
	sqlite, err := gorm.Open(db.OpenSQLite(filepath.Join(t.TempDir(), "words.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if pool, err := sqlite.DB(); err == nil {
		t.Cleanup(func() { _ = pool.Close() })
	}
	pg, _ := elsewhere(t, db.Postgres, "")
	my, _ := elsewhere(t, db.MySQL, "")
	handles := map[string]*gorm.DB{db.Postgres: pg, db.MySQL: my, db.SQLite: sqlite}

	// ToSQL writes the values into the SQL as each dialector shows them, and
	// SQLite's shows text in double quotes. What is sent binds them instead.
	tests := []struct {
		name  string
		query func(*gorm.DB) *gorm.DB
		want  map[string]string
	}{
		{"a lock for an update", db.LockForUpdate, map[string]string{
			db.Postgres: `SELECT * FROM "widgets" FOR UPDATE`,
			db.MySQL:    "SELECT * FROM `widgets` FOR UPDATE",
			db.SQLite:   "SELECT * FROM `widgets`",
		}},
		{"a lock to share", db.LockForShare, map[string]string{
			db.Postgres: `SELECT * FROM "widgets" FOR SHARE`,
			db.MySQL:    "SELECT * FROM `widgets` FOR SHARE",
			db.SQLite:   "SELECT * FROM `widgets`",
		}},
		{"a match whatever its case", func(q *gorm.DB) *gorm.DB {
			return db.OrILike(db.ILike(q, "name", "debian%"), "name", "rocky%")
		}, map[string]string{
			db.Postgres: `SELECT * FROM "widgets" WHERE name ILIKE 'debian%' OR name ILIKE 'rocky%'`,
			db.MySQL:    "SELECT * FROM `widgets` WHERE name LIKE 'debian%' OR name LIKE 'rocky%'",
			db.SQLite:   "SELECT * FROM `widgets` WHERE name LIKE \"debian%\" OR name LIKE \"rocky%\"",
		}},
		{"a search", func(q *gorm.DB) *gorm.DB { return db.Search(q, "50%", "name") }, map[string]string{
			db.Postgres: `SELECT * FROM "widgets" WHERE name ILIKE '%50!%%' ESCAPE '!'`,
			db.MySQL:    "SELECT * FROM `widgets` WHERE name LIKE '%50!%%' ESCAPE '!'",
			db.SQLite:   "SELECT * FROM `widgets` WHERE name LIKE \"%50!%%\" ESCAPE '!'",
		}},
		{"NULLs last", func(q *gorm.DB) *gorm.DB { return db.NullsLast(q, "slot", true) }, map[string]string{
			db.Postgres: `SELECT * FROM "widgets" ORDER BY slot DESC NULLS LAST`,
			db.MySQL:    "SELECT * FROM `widgets` ORDER BY slot IS NULL,slot DESC",
			db.SQLite:   "SELECT * FROM `widgets` ORDER BY slot IS NULL,slot DESC",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for name, gdb := range handles {
				got := gdb.ToSQL(func(tx *gorm.DB) *gorm.DB { return tt.query(tx.Model(&widget{})).Find(&[]widget{}) })
				if got != tt.want[name] {
					t.Errorf("%s is sent %s\nwant %s", name, got, tt.want[name])
				}
			}
		})
	}
}
