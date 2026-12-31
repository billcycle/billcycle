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

package databases

import (
	"context"
	"database/sql"
	"fmt"
	"hash/fnv"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
)

// The databases on a server are shared by every test of every package, and by
// every checkout that runs its tests there. A test takes one that nobody has,
// empties it, and gives it back when it ends, so that the packages run side by
// side. A run finds those the last one left.

// dialect is what PostgreSQL and MySQL say differently. MariaDB says all of it
// as MySQL does.
type dialect struct {
	// lock takes the lock of a name, or says at once that somebody has it. It
	// ends with the connection that took it, and so with the tests, however
	// they end.
	lock, unlock string
	// all names the tests' databases.
	all string
	// drop is a database's end, whoever still has a connection to it.
	drop string
	// shape sums up what a database is made of: its columns, its indexes and
	// its triggers. It is another one once a test has changed any of them.
	shape string
	// numbered names the tables that have given a row a number, and would go
	// on from it once the row is gone.
	numbered string
	// before and after are what is said around the emptying of a database.
	before, after string
}

var dialects = map[string]dialect{
	"postgres": {
		lock:   "SELECT pg_try_advisory_lock(hashtextextended('%s', 0))",
		unlock: "SELECT pg_advisory_unlock(hashtextextended('%s', 0))",
		all:    `SELECT datname FROM pg_database WHERE datname LIKE 'billcycle\_test\_%'`,
		drop:   "DROP DATABASE IF EXISTS %s WITH (FORCE)",
		// PostgreSQL keeps the columns of an index as it does a table's.
		shape: `SELECT concat_ws('/',
			(SELECT sum(hashtext(concat_ws(' ', c.relname, a.attname, a.atttypid, a.atttypmod, a.attnotnull)))
				FROM pg_attribute a JOIN pg_class c ON c.oid = a.attrelid
				WHERE c.relnamespace = current_schema()::regnamespace AND a.attnum > 0 AND NOT a.attisdropped),
			(SELECT count(*) FROM pg_constraint WHERE connamespace = current_schema()::regnamespace),
			(SELECT count(*) FROM pg_trigger WHERE NOT tgisinternal))`,
		numbered: `SELECT t.relname FROM pg_sequence s
			JOIN pg_depend d ON d.objid = s.seqrelid AND d.classid = 'pg_class'::regclass AND d.deptype IN ('a', 'i')
			JOIN pg_class t ON t.oid = d.refobjid
			WHERE pg_sequence_last_value(s.seqrelid) IS NOT NULL`,
	},
	"mysql": {
		lock:   "SELECT GET_LOCK('%s', 0)",
		unlock: "SELECT RELEASE_LOCK('%s')",
		all:    `SELECT schema_name FROM information_schema.schemata WHERE schema_name LIKE 'billcycle\_test\_%'`,
		drop:   "DROP DATABASE IF EXISTS %s",
		// Asked for by their own schema, triggers would have MariaDB open the
		// tables of every database there is. A node of a cluster cuts that off
		// as a deadlock when another test makes or drops one of them.
		shape: `SELECT CONCAT_WS('/',
			(SELECT SUM(CRC32(CONCAT_WS(' ', table_name, column_name, column_type, is_nullable)))
				FROM information_schema.columns WHERE table_schema = DATABASE()),
			(SELECT SUM(CRC32(CONCAT_WS(' ', table_name, index_name, column_name, seq_in_index)))
				FROM information_schema.statistics WHERE table_schema = DATABASE()),
			(SELECT COUNT(*) FROM information_schema.triggers WHERE event_object_schema = DATABASE()))`,
		numbered: `SELECT table_name FROM information_schema.tables
			WHERE table_schema = DATABASE() AND auto_increment > 1`,
		// A table is emptied whatever its rows are needed for. MySQL would say
		// what it knew of the numbers a day ago, unless it is told to look:
		// MariaDB always does, and takes that part for a comment.
		before: "SET FOREIGN_KEY_CHECKS = 0 /*!80000 , information_schema_stats_expiry = 0 */",
		after:  "SET FOREIGN_KEY_CHECKS = 1 /*!80000 , information_schema_stats_expiry = DEFAULT */",
	},
}

const (
	// most is how many databases there are. Past the number of packages that
	// run at once, a server is no quicker with more of them. Whoever wants
	// another waits for one to come back.
	most = 32
	// patience is how long that takes at most. Two tests that each have one
	// and want a second could otherwise wait for each other for good.
	patience = 10 * time.Second
	// connections is how many a test's handle opens at most, as the server's
	// does (DB_MAX_OPEN_CONNS), so that many packages at once do not use up
	// what the engine allows.
	connections = 25
	// withoutTables ends the name of a database that has none, which is there
	// only while a test holds the one called the same but for this.
	withoutTables = "_bare"
)

// server is an engine that serves many databases, and what the tests of this
// package have of them.
type server struct {
	dialect
	// prefix begins the names of the databases with the tables this code makes.
	prefix string
	// on is the database called name there.
	on func(name string) gorm.Dialector
	// admin is for what is done to databases from outside them.
	admin *sql.DB

	// taking has one test at a time look for a database nobody has.
	taking sync.Mutex

	// mu guards what follows, for tests that run at once.
	mu sync.Mutex
	// locks is the one connection that holds them all: to the engine, the
	// tests of a package are one.
	locks *sql.Conn
	held  map[int]bool
	// shapes is what each database was made of when this package first had it.
	shapes map[int]string
	// last is the number given back last, whose tables the engine still has
	// at hand, so it is the first to look at.
	last int
}

var (
	serving     *server
	servingOnce sync.Once
)

// chosen is the server the tests are run on, or nil for SQLite, which is a
// file and not a server.
func chosen(t testing.TB) *server {
	t.Helper()
	name, variable := os.Getenv(EnvDialect), ""
	switch name {
	case "", "sqlite":
		return nil
	case "postgres":
		variable = EnvPostgresDSN
	case "mysql", "mariadb":
		variable = EnvMySQLDSN
	default:
		t.Fatalf("unknown %s=%q (want sqlite, postgres, mysql or mariadb)", EnvDialect, name)
	}
	dsn := os.Getenv(variable)
	if dsn == "" {
		t.Skipf("%s=%s but %s is unset", EnvDialect, name, variable)
	}
	servingOnce.Do(func() { serving = connect(t, name, dsn) })
	if serving == nil {
		t.Fatalf("no test database: %s could not be reached for an earlier test", name)
	}
	return serving
}

func connect(t testing.TB, name, dsn string) *server {
	t.Helper()
	srv := &server{dialect: dialects["mysql"], prefix: prefix(t), held: map[int]bool{}, shapes: map[int]string{}}
	var admin gorm.Dialector
	if name == "postgres" {
		at, err := url.Parse(dsn)
		if err != nil || at.Scheme == "" {
			t.Fatalf("%s is not a postgres:// address", EnvPostgresDSN)
		}
		srv.dialect, admin = dialects["postgres"], db.OpenPostgres(dsn)
		srv.on = func(name string) gorm.Dialector {
			one := *at
			one.Path = "/" + name
			return db.OpenPostgres(one.String())
		}
	} else {
		at, err := mysql.ParseDSN(dsn)
		if err != nil {
			t.Fatalf("%s: %v", EnvMySQLDSN, err)
		}
		admin = db.OpenMySQL(dsn)
		srv.on = func(name string) gorm.Dialector {
			one := at.Clone()
			one.DBName = name
			return db.OpenMySQL(one.FormatDSN())
		}
	}
	gdb, err := gorm.Open(admin, &gorm.Config{})
	if err == nil {
		srv.admin, err = gdb.DB()
	}
	if err == nil {
		srv.locks, err = srv.admin.Conn(context.Background())
	}
	if err != nil {
		t.Fatalf("reach %s, which make up starts: %v", name, err)
	}
	return srv
}

// prefix is another one as soon as anything is in the code that makes the
// tables, so that a run never meets those of an earlier or a later version,
// nor one checkout another's.
func prefix(t testing.TB) string {
	t.Helper()
	_, here, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(here), "..", "..")
	sum, read := fnv.New32a(), 0
	for _, part := range []string{"db", "migrations", "models"} {
		files, err := filepath.Glob(filepath.Join(root, part, "*.go"))
		if err != nil {
			t.Fatalf("find the code that makes the tables: %v", err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			code, err := os.ReadFile(file) //nolint:gosec // The repository's own code, found above.
			if err != nil {
				t.Fatalf("read the code that makes the tables: %v", err)
			}
			_, _ = sum.Write(code)
			read++
		}
	}
	if read == 0 {
		t.Fatalf("the code that makes the tables is not in %s", root)
	}
	return fmt.Sprintf("billcycle_test_%08x_", sum.Sum32())
}

// shared is a database on a server, which one test has at a time.
type shared struct {
	*server

	name   string
	number int
}

// take returns a database nobody has, which is the test's until it ends.
func (srv *server) take(t testing.TB) *shared {
	t.Helper()
	srv.taking.Lock()
	defer srv.taking.Unlock()
	for since := time.Now(); ; time.Sleep(50 * time.Millisecond) {
		for i := range most {
			if one := srv.hold(t, (srv.last+i)%most); one != nil {
				return one
			}
		}
		for n := most; time.Since(since) > patience; n++ {
			if one := srv.hold(t, n); one != nil {
				return one
			}
		}
	}
}

// hold has the engine keep the database with this number for the test, unless
// somebody has it.
func (srv *server) hold(t testing.TB, number int) *shared {
	t.Helper()
	srv.mu.Lock()
	defer srv.mu.Unlock()
	one := &shared{server: srv, number: number, name: fmt.Sprintf("%s%d", srv.prefix, number)}
	// The engine would give this package's tests one that another of them
	// has, as it asks over the same connection.
	if srv.held[number] || !srv.locked(t, srv.lock, one.name) {
		return nil
	}
	srv.held[number] = true
	t.Cleanup(func() {
		srv.mu.Lock()
		defer srv.mu.Unlock()
		srv.locked(t, srv.unlock, one.name)
		delete(srv.held, number)
		srv.last = number
	})
	return one
}

// locked says what came of a statement about the lock of a name.
func (srv *server) locked(t testing.TB, statement, name string) bool {
	t.Helper()
	var done sql.NullBool
	if err := srv.locks.QueryRowContext(context.Background(), fmt.Sprintf(statement, name)).Scan(&done); err != nil {
		t.Fatalf("take the test database %s, or give it back: %v", name, err)
	}
	return done.Bool
}

// withTables opens it with its tables, which it has from an earlier test
// unless this is the first to have it. When the test ends it is looked at
// again: one that the test has made something else of is thrown away rather
// than handed on.
func (one *shared) withTables(t testing.TB, makeTables func(*gorm.DB) error) *gorm.DB {
	t.Helper()
	there := slices.Contains(one.names(t), one.name)
	if !there {
		one.create(t, one.name)
	}
	gdb := open(t, one.on(one.name))
	t.Cleanup(func() {
		pool := poolOf(t, gdb)
		is := one.shapeNow(t, pool)
		// MySQL drops no database whose tables somebody is still using.
		_ = pool.Close()
		if is != one.shapeThen() {
			one.run(t, fmt.Sprintf(one.drop, one.name))
		}
	})
	if !there || one.shapeThen() == "" {
		err := makeTables(gdb)
		if err != nil && there {
			// A run that was stopped on the way has left it half made.
			one.create(t, one.name)
			gdb = open(t, one.on(one.name))
			err = makeTables(gdb)
		}
		if err != nil {
			t.Fatalf("make the test database's tables: %v", err)
		}
		one.remember(one.shapeNow(t, poolOf(t, gdb)))
	}
	limit(t, gdb)
	return gdb
}

// shapeThen is what it was made of when this package first had it, or nothing
// if it has not.
func (one *shared) shapeThen() string {
	one.mu.Lock()
	defer one.mu.Unlock()
	return one.shapes[one.number]
}

func (one *shared) remember(shape string) {
	one.mu.Lock()
	defer one.mu.Unlock()
	one.shapes[one.number] = shape
}

// shapeNow asks over the connections the test had, pool, and over one of its
// own only where that fails: a test may have closed them, to see what comes of
// that, or still be using all it may have. One more for every test would be
// thousands in a minute, and Docker on a Mac has ports for some ten thousand.
func (one *shared) shapeNow(t testing.TB, pool *sql.DB) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	var is string
	if err := pool.QueryRowContext(ctx, one.shape).Scan(&is); err == nil {
		return is
	}
	gdb, err := gorm.Open(one.on(one.name), &gorm.Config{})
	if err != nil {
		t.Fatalf("look at the test database again: %v", err)
	}
	own := poolOf(t, gdb)
	defer func() { _ = own.Close() }()
	if err := own.QueryRowContext(context.Background(), one.shape).Scan(&is); err != nil {
		t.Fatalf("read what the test database is made of: %v", err)
	}
	return is
}

// poolOf is the connections behind a handle.
func poolOf(t testing.TB, gdb *gorm.DB) *sql.DB {
	t.Helper()
	pool, err := gdb.DB()
	if err != nil {
		t.Fatalf("obtain the test database's connections: %v", err)
	}
	return pool
}

// bare makes the database without tables beside it, which ends with the test.
func (one *shared) bare(t testing.TB) *gorm.DB {
	t.Helper()
	name := one.name + withoutTables
	one.create(t, name)
	t.Cleanup(func() { one.run(t, fmt.Sprintf(one.drop, name)) })
	gdb := open(t, one.on(name))
	limit(t, gdb)
	return gdb
}

func limit(t testing.TB, gdb *gorm.DB) {
	t.Helper()
	poolOf(t, gdb).SetMaxOpenConns(connections)
}

// create makes a database anew, with nothing in it. Where there are as many as
// there may be, one of other code, whose tables were others, makes room for it.
func (one *shared) create(t testing.TB, name string) {
	t.Helper()
	if all := one.names(t); len(all) >= most {
		one.dropOne(t, slices.DeleteFunc(all, func(name string) bool { return strings.HasPrefix(name, one.prefix) }))
	}
	one.run(t, fmt.Sprintf(one.drop, name))
	one.run(t, "CREATE DATABASE "+name)
}

// dropOne drops the first of those named that nobody has.
func (srv *server) dropOne(t testing.TB, names []string) {
	t.Helper()
	srv.mu.Lock()
	defer srv.mu.Unlock()
	for _, name := range names {
		its := strings.TrimSuffix(name, withoutTables)
		if srv.locked(t, srv.lock, its) {
			srv.run(t, fmt.Sprintf(srv.drop, name))
			srv.locked(t, srv.unlock, its)
			return
		}
	}
}

// names is every database of the tests', of this code and of other.
func (srv *server) names(t testing.TB) []string {
	t.Helper()
	rows, err := srv.admin.QueryContext(context.Background(), srv.all)
	if err != nil {
		t.Fatalf("read which test databases there are: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("read which test databases there are: %v", err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read which test databases there are: %v", err)
	}
	return names
}

func (srv *server) run(t testing.TB, statement string) {
	t.Helper()
	if _, err := srv.admin.ExecContext(context.Background(), statement); err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}

// empty removes every row but the record of the migrations, and has the
// numbers begin again.
func (one *shared) empty(t testing.TB, gdb *gorm.DB) {
	t.Helper()
	// One connection for all of it: what is switched off is so for the
	// connection that says so.
	err := gdb.Connection(func(tx *gorm.DB) error {
		tables, err := tx.Migrator().GetTables()
		if err != nil {
			return err
		}
		if one.before == "" {
			return one.clear(tx, tables)
		}
		if err := tx.Exec(one.before).Error; err != nil {
			return err
		}
		if err := one.clear(tx, tables); err != nil {
			return err
		}
		return tx.Exec(one.after).Error
	})
	if err != nil {
		t.Fatalf("empty the test database: %v", err)
	}
}

// clear empties those of the tables that have been used. Most tests use a few
// of them, and to ask which takes far less time than to empty them all.
func (one *shared) clear(tx *gorm.DB, tables []string) error {
	var asked []string
	for _, table := range tables {
		if table != "schema_migrations" {
			asked = append(asked, fmt.Sprintf("(SELECT '%[1]s' AS used FROM %[1]s LIMIT 1)", table))
		}
	}
	var full, numbered []string
	if err := tx.Raw(strings.Join(asked, " UNION ALL ")).Scan(&full).Error; err != nil {
		return err
	}
	if err := tx.Raw(one.numbered).Scan(&numbered).Error; err != nil {
		return err
	}
	// Those that have given no number have their rows deleted, which takes less
	// time than to truncate them: that makes a table anew.
	full = slices.DeleteFunc(full, func(table string) bool { return slices.Contains(numbered, table) })
	if len(full)+len(numbered) > 0 && tx.Name() == "postgres" {
		return tx.Exec("TRUNCATE " + strings.Join(append(full, numbered...), ", ") + " RESTART IDENTITY CASCADE").Error
	}
	for _, table := range numbered {
		if err := tx.Exec("TRUNCATE " + table).Error; err != nil {
			return err
		}
	}
	for _, table := range full {
		if err := tx.Exec("DELETE FROM " + table).Error; err != nil {
			return err
		}
	}
	return nil
}
