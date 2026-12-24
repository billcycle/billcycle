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

package initializers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/testsupport"
)

func captureLogger(level slog.Level) (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: level})), &buf
}

func decodeLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, raw := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if raw == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			t.Fatalf("not JSON: %q", raw)
		}
		out = append(out, m)
	}
	return out
}

// GORM's own logger writes preformatted lines to an io.Writer. Left alone it
// produces unstructured text in the middle of a JSON log stream, which is
// exactly the output nothing can parse.
func TestGormLoggerWritesStructuredJSON(t *testing.T) {
	log, buf := captureLogger(slog.LevelDebug)
	g := newGormLogger(log, time.Second, gormlogger.Error)

	g.Trace(t.Context(), time.Now().Add(-5*time.Millisecond),
		func() (string, int64) { return "SELECT 1", 1 }, errors.New("syntax error"))

	got := decodeLines(t, buf)
	if len(got) != 1 {
		t.Fatalf("got %d lines, want 1:\n%s", len(got), buf)
	}
	if got[0]["msg"] != "query failed" || got[0]["level"] != "ERROR" {
		t.Fatalf("line = %v", got[0])
	}
	if got[0]["sql"] != "SELECT 1" {
		t.Errorf("sql = %v", got[0]["sql"])
	}
	if got[0]["component"] != "gorm" {
		t.Errorf("component = %v, want gorm", got[0]["component"])
	}
}

// Every "does this already exist?" check produces a not-found, and logging them
// at error level fills the log with the successful path of ordinary requests.
func TestGormLoggerIgnoresRecordNotFound(t *testing.T) {
	log, buf := captureLogger(slog.LevelDebug)
	g := newGormLogger(log, time.Second, gormlogger.Error)

	g.Trace(t.Context(), time.Now(), func() (string, int64) { return "SELECT 1", 0 }, gorm.ErrRecordNotFound)

	for _, l := range decodeLines(t, buf) {
		if l["level"] == "ERROR" {
			t.Fatalf("ErrRecordNotFound was logged as an error: %v", l)
		}
	}
}

// A duplicate key is not an error when the caller of the statement that met
// it said to expect one: it is how an event sent again is found kept already.
// Any other error is one all the same, and so is a duplicate key nothing said
// to expect.
func TestGormLoggerPassesByAnsweredDuplicates(t *testing.T) {
	for _, tt := range []struct {
		name   string
		marked bool
		err    error
		failed bool
	}{
		{"expected", true, gorm.ErrDuplicatedKey, false},
		{"expected, and wrapped", true, fmt.Errorf("keep: %w", gorm.ErrDuplicatedKey), false},
		{"not expected", false, gorm.ErrDuplicatedKey, true},
		{"another error where one was expected", true, errors.New("syntax error"), true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			log, buf := captureLogger(slog.LevelDebug)
			g := newGormLogger(log, time.Second, gormlogger.Warn)
			ctx := t.Context()
			if tt.marked {
				ctx = db.ExpectDuplicate(ctx)
			}
			g.Trace(ctx, time.Now(), func() (string, int64) { return "INSERT INTO x (a) VALUES (?)", 0 }, tt.err)
			got := decodeLines(t, buf)
			if failed := len(got) == 1 && got[0]["level"] == "ERROR"; failed != tt.failed || len(got) > 1 {
				t.Errorf("lines = %v; want an error line %v", got, tt.failed)
			}
		})
	}
}

// GORM gives the logger a statement without its values, as ParamsFilter asks.
func TestGormLoggerDropsAStatementsValues(t *testing.T) {
	log, _ := captureLogger(slog.LevelDebug)
	g, ok := newGormLogger(log, time.Second, gormlogger.Warn).(gorm.ParamsFilter)
	if !ok {
		t.Fatal("the logger has no ParamsFilter, so GORM writes every value into its SQL")
	}
	sql, vars := g.ParamsFilter(t.Context(), "INSERT INTO x (a, b) VALUES (?, ?)", "pi_secret", 42)
	if sql != "INSERT INTO x (a, b) VALUES (?, ?)" || vars != nil {
		t.Errorf("ParamsFilter = %q, %v; want the SQL alone", sql, vars)
	}
}

// pair is a throwaway table with a unique column, for a duplicate key met on
// each engine.
type pair struct {
	ID   uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	Name string `gorm:"column:name;size:100;uniqueIndex"`
}

func (pair) TableName() string { return "logged_pairs" }

// On a database, a statement that fails is logged by its SQL alone, never
// its values, as these are a provider's event or what a customer typed; and
// a duplicate key its caller expects is not logged at all.
func TestGormLoggerOnADatabase(t *testing.T) {
	gdb := testsupport.EmptyDB(t)
	if err := gdb.AutoMigrate(&pair{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	log, buf := captureLogger(slog.LevelDebug)
	gdb.Logger = newGormLogger(log, time.Minute, gormlogger.Warn)
	secret := "pi_3Lsecret_written_by_a_customer"
	if err := gdb.Create(&pair{Name: secret}).Error; err != nil {
		t.Fatalf("first: %v", err)
	}
	if err := gdb.WithContext(db.ExpectDuplicate(t.Context())).Create(&pair{Name: secret}).Error; !db.IsDuplicateKey(err) {
		t.Fatalf("an expected duplicate = %v", err)
	}
	if buf.Len() != 0 {
		t.Fatalf("an expected duplicate was logged: %s", buf)
	}
	if err := gdb.WithContext(t.Context()).Create(&pair{Name: secret}).Error; !db.IsDuplicateKey(err) {
		t.Fatalf("a duplicate = %v", err)
	}
	got := decodeLines(t, buf)
	if len(got) != 1 || got[0]["level"] != "ERROR" || !strings.Contains(fmt.Sprint(got[0]["sql"]), "logged_pairs") {
		t.Fatalf("lines = %v; want the duplicate nothing expected as an error", got)
	}
	if strings.Contains(buf.String(), secret) {
		t.Errorf("the line holds the statement's value: %s", buf)
	}
}

// A Scan's statement, which GORM runs under a logger of its own, holds no
// values either, once this logger is made, whether it is slow or fails.
func TestGormLoggerOnAScan(t *testing.T) {
	gdb := testsupport.EmptyDB(t)
	if err := gdb.AutoMigrate(&pair{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	secret := "pi_3Lsecret_written_by_a_customer"
	for _, tt := range []struct {
		name  string
		slow  time.Duration
		table string
		// level is the line's.
		level string
	}{
		{"slow", time.Nanosecond, "logged_pairs", "WARN"},
		{"failing", time.Minute, "no_such_table", "ERROR"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			log, buf := captureLogger(slog.LevelDebug)
			gdb.Logger = newGormLogger(log, tt.slow, gormlogger.Warn)
			var out []pair
			_ = gdb.Table(tt.table).Where("name = ?", secret).Scan(&out).Error
			got := decodeLines(t, buf)
			if len(got) != 1 || got[0]["level"] != tt.level || !strings.Contains(fmt.Sprint(got[0]["sql"]), tt.table) {
				t.Fatalf("lines = %v; want a %s line naming %s", got, tt.level, tt.table)
			}
			if strings.Contains(buf.String(), secret) {
				t.Errorf("the line holds the statement's value: %s", buf)
			}
		})
	}
}

// failWith is the context key under which a test hands the driver's error
// a statement is to fail with.
type failWith struct{}

// Each engine's driver errors, as MySQL, MariaDB and PostgreSQL return them,
// reach the log without the statement's value, however they travel: GORM's
// translation and its logger's line, a Scan under GORM's own logger, a
// service's wrap of the error, and the line a request or the event worker
// writes of it. Each still names what refused the statement, a duplicate is
// still one, and a duplicate its caller expects writes no line.
//
// The engines need not be running: a SQLite handle is given each engine's
// dialector, which translates as that engine's does, and a callback hands
// GORM the driver's error where the engine's would come.
func TestGormLoggerLeavesDriversValuesOut(t *testing.T) {
	const secret = "dana+tok_SECRET_4242@harbor.example"
	onMySQL := db.OpenMySQL("u:p@tcp(127.0.0.1:1)/billcycle")
	onPostgres := db.OpenPostgres("host=127.0.0.1 port=1 user=u dbname=billcycle")
	state := [5]byte{'2', '3', '0', '0', '0'}
	for _, tt := range []struct {
		name string
		d    gorm.Dialector
		err  error
		// names is what the lines must still say; dup whether the error is a
		// duplicate key.
		names string
		dup   bool
	}{
		{"a duplicate on MySQL", onMySQL, &mysql.MySQLError{Number: 1062, SQLState: state,
			Message: "Duplicate entry '" + secret + "' for key 'customers.idx_customers_email'"},
			"customers.idx_customers_email", true},
		{"a duplicate on MariaDB", onMySQL, &mysql.MySQLError{Number: 1062,
			Message: "Duplicate entry '" + secret + "-1' for key 'idx_people_email'"}, "idx_people_email", true},
		{"a duplicate whose value names a key", onMySQL, &mysql.MySQLError{Number: 1062,
			Message: "Duplicate entry 'x' for key 'fake' " + secret + "' for key 'idx_real'"}, "idx_real", true},
		{"a duplicate under MySQL's other number", onMySQL, &mysql.MySQLError{Number: 1586, SQLState: state,
			Message: "Duplicate entry '" + secret + "' for key 'idx_customers_email'"}, "idx_customers_email", false},
		{"a value of the wrong type on MySQL", onMySQL, &mysql.MySQLError{Number: 1366,
			Message: "Incorrect integer value: '" + secret + "' for column 'amount' at row 1"}, "amount", false},
		{"a date that is none on MySQL", onMySQL, &mysql.MySQLError{Number: 1292,
			Message: "Incorrect datetime value: '" + secret + "' for column 'paid_at' at row 1"}, "paid_at", false},
		{"a child row on MySQL", onMySQL, &mysql.MySQLError{Number: 1452, SQLState: state,
			Message: "Cannot add or update a child row: a foreign key constraint fails (`billcycle`.`payments`, " +
				"CONSTRAINT `fk_payments_customer` FOREIGN KEY (`customer_id`) REFERENCES `customers` (`id`))"},
			"fk_payments_customer", false},
		{"a parent row on MySQL", onMySQL, &mysql.MySQLError{Number: 1451, SQLState: state,
			Message: "Cannot delete or update a parent row: a foreign key constraint fails (`billcycle`.`refunds`, " +
				"CONSTRAINT `fk_refunds_payment` FOREIGN KEY (`payment_id`) REFERENCES `payments` (`id`))"},
			"fk_refunds_payment", false},
		{"a cascade duplicating a key on MySQL", onMySQL, &mysql.MySQLError{Number: 1761,
			Message: "Foreign key constraint for table 'customers', record '" + secret +
				"' would lead to a duplicate entry in table 'people', key 'idx_people_email'"}, "idx_people_email", false},
		{"a cascade duplicating a child's key on MySQL", onMySQL, &mysql.MySQLError{Number: 1762,
			Message: "Foreign key constraint for table 'customers', record '" + secret +
				"' would lead to a duplicate entry in a child table"}, "child table", false},
		{"a sum out of range on MySQL", onMySQL, &mysql.MySQLError{Number: 1690,
			Message: "BIGINT UNSIGNED value is out of range in '(`billcycle`.`t`.`n` - " + secret + ")'"},
			"out of range", false},
		{"a value MariaDB could not convert", onMySQL, &mysql.MySQLError{Number: 1918,
			Message: "Encountered illegal value '" + secret + "' when converting to DECIMAL"}, "DECIMAL", false},
		{"a duplicate on PostgreSQL", onPostgres, &pgconn.PgError{Severity: "ERROR", Code: "23505",
			Message: `duplicate key value violates unique constraint "idx_customers_email"`,
			Detail:  "Key (email)=(" + secret + ") already exists.", ConstraintName: "idx_customers_email",
			TableName: "customers", SchemaName: "public"}, "idx_customers_email", true},
		{"a foreign key on PostgreSQL", onPostgres, &pgconn.PgError{Severity: "ERROR", Code: "23503",
			Message:        `insert or update on table "payments" violates foreign key constraint "fk_payments_customer"`,
			Detail:         "Key (customer_id)=(" + secret + ") is not present in table \"customers\".",
			ConstraintName: "fk_payments_customer"}, "fk_payments_customer", false},
		{"a null on PostgreSQL", onPostgres, &pgconn.PgError{Severity: "ERROR", Code: "23502",
			Message: `null value in column "number" of relation "payments" violates not-null constraint`,
			Detail:  "Failing row contains (7, null, " + secret + ").", ColumnName: "number"}, "number", false},
		{"a check on PostgreSQL", onPostgres, &pgconn.PgError{Severity: "ERROR", Code: "23514",
			Message: `new row for relation "payments" violates check constraint "chk_amount"`,
			Detail:  "Failing row contains (7, " + secret + ").", ConstraintName: "chk_amount"}, "chk_amount", false},
		{"a value of the wrong type on PostgreSQL", onPostgres, &pgconn.PgError{Severity: "ERROR", Code: "22P02",
			Message: `invalid input syntax for type bigint: "` + secret + `"`}, "bigint", false},
		{"a value out of range on PostgreSQL", onPostgres, &pgconn.PgError{Severity: "ERROR", Code: "22003",
			Message: `value "` + secret + `" is out of range for type integer`}, "integer", false},
		{"a deadlock on PostgreSQL", onPostgres, &pgconn.PgError{Severity: "ERROR", Code: "40P01",
			Message: "deadlock detected",
			Detail:  "Process 1 waits for ShareLock on transaction 2; blocked by process 3. " + secret}, "deadlock", false},
		{"a value PostgreSQL's driver could not encode", onPostgres, fmt.Errorf("failed to encode args[0]: %w",
			fmt.Errorf("unable to encode %#v into binary format for int8 (OID 20): cannot find encode plan", secret)),
			"could not be encoded", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			gdb := testsupport.EmptyDB(t)
			if err := gdb.AutoMigrate(&pair{}); err != nil {
				t.Fatalf("migrate: %v", err)
			}
			gdb.Config.Dialector = tt.d
			fail := func(tx *gorm.DB) {
				if err, ok := tx.Statement.Context.Value(failWith{}).(error); ok {
					_ = tx.AddError(err)
				}
			}
			chains := gdb.Callback()
			for _, err := range []error{
				chains.Raw().Before("gorm:raw").Register("test:fail", fail),
				chains.Row().Before("gorm:row").Register("test:fail", fail),
			} {
				if err != nil {
					t.Fatal(err)
				}
			}
			log, buf := captureLogger(slog.LevelDebug)
			gdb.Logger = newGormLogger(log, time.Minute, gormlogger.Warn)
			ctx := context.WithValue(t.Context(), failWith{}, tt.err)

			execErr := gdb.WithContext(ctx).Exec("INSERT INTO logged_pairs (name) VALUES (?)", secret).Error
			var rows []pair
			scanErr := gdb.WithContext(ctx).Table("logged_pairs").Where("name = ?", secret).Scan(&rows).Error
			log.Error("request failed", "error", fmt.Errorf("record the refund: %w", execErr), "status", 500)
			log.Error("payment event failed", "error", fmt.Errorf("apply the event: %w", scanErr))
			expectedErr := gdb.WithContext(db.ExpectDuplicate(ctx)).
				Exec("INSERT INTO logged_pairs (name) VALUES (?)", secret).Error

			out := buf.String()
			if strings.Contains(out, "SECRET_4242") || strings.Contains(execErr.Error(), "SECRET_4242") {
				t.Errorf("a value reached the log:\n%s", out)
			}
			if !strings.Contains(out, tt.names) {
				t.Errorf("the lines do not say %q:\n%s", tt.names, out)
			}
			if db.IsDuplicateKey(execErr) != tt.dup || db.IsDuplicateKey(expectedErr) != tt.dup {
				t.Errorf("a duplicate key: %v, %v; want %v", execErr, expectedErr, tt.dup)
			}
			// The insert and the Scan each write a line, and the insert whose
			// caller expects a duplicate writes one only when it met something
			// else.
			want := 3
			if tt.dup {
				want = 2
			}
			if n := strings.Count(out, `"msg":"query failed"`); n != want {
				t.Errorf("%d lines of a query that failed, want %d:\n%s", n, want, out)
			}
		})
	}
}

func TestGormLoggerWarnsOnSlowQueries(t *testing.T) {
	log, buf := captureLogger(slog.LevelDebug)
	g := newGormLogger(log, 10*time.Millisecond, gormlogger.Warn)

	g.Trace(t.Context(), time.Now().Add(-50*time.Millisecond),
		func() (string, int64) { return "SELECT slow", 1 }, nil)

	got := decodeLines(t, buf)
	if len(got) != 1 || got[0]["msg"] != "slow query" {
		t.Fatalf("lines = %v", got)
	}
	if got[0]["level"] != "WARN" {
		t.Errorf("level = %v, want WARN", got[0]["level"])
	}
	if got[0]["threshold_ms"] != float64(10) {
		t.Errorf("threshold_ms = %v, want 10", got[0]["threshold_ms"])
	}
}

func TestGormLoggerFastQueriesAreDebug(t *testing.T) {
	log, buf := captureLogger(slog.LevelDebug)
	g := newGormLogger(log, time.Second, gormlogger.Info)

	g.Trace(t.Context(), time.Now(), func() (string, int64) { return "SELECT fast", 1 }, nil)

	got := decodeLines(t, buf)
	if len(got) != 1 || got[0]["level"] != "DEBUG" {
		t.Fatalf("lines = %v, want a single DEBUG line", got)
	}
}

func TestGormLoggerSilentEmitsNothing(t *testing.T) {
	log, buf := captureLogger(slog.LevelDebug)
	g := newGormLogger(log, time.Nanosecond, gormlogger.Silent)

	g.Trace(t.Context(), time.Now().Add(-time.Second),
		func() (string, int64) { return "SELECT 1", 1 }, errors.New("boom"))

	if buf.Len() != 0 {
		t.Fatalf("silent logger wrote: %s", buf)
	}
}

func TestGormLoggerLogModeIsACopy(t *testing.T) {
	log, _ := captureLogger(slog.LevelDebug)
	g := newGormLogger(log, time.Second, gormlogger.Silent)

	loud := g.LogMode(gormlogger.Info)
	if loud == g {
		t.Fatal("LogMode returned the same instance; changing one handle would change every other")
	}
}

func TestGormLoggerInfoWarnError(t *testing.T) {
	log, buf := captureLogger(slog.LevelDebug)
	g := newGormLogger(log, time.Second, gormlogger.Info)

	g.Info(t.Context(), "info message")
	g.Warn(t.Context(), "warn message")
	g.Error(t.Context(), "error message")

	got := decodeLines(t, buf)
	if len(got) != 3 {
		t.Fatalf("got %d lines, want 3:\n%s", len(got), buf)
	}
	for i, wantLevel := range []string{"INFO", "WARN", "ERROR"} {
		if got[i]["level"] != wantLevel {
			t.Errorf("line %d level = %v, want %v", i, got[i]["level"], wantLevel)
		}
	}
}

// SQLite reports a read-only directory, a missing parent and a full disk with
// the same unhelpful text, and has been known to surface a failed allocation as
// "out of memory" — which sends anyone reading it looking in the wrong place.
func TestSQLiteOpenErrorIsActionable(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"unable to open", errors.New("unable to open database file"), "writable"},
		{"out of memory", errors.New("out of memory"), "writable"},
		{"read-only", errors.New("attempt to write a readonly database"), "read-only"},
		{"other", errors.New("something else"), "open SQLite database"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := sqliteOpenError("/data/billcycle.db", tc.err)
			if err == nil {
				t.Fatal("want an error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want it to mention %q", err, tc.want)
			}
			// The path is the single most useful thing to report, and the
			// original message never contains it.
			if !strings.Contains(err.Error(), "/data/billcycle.db") {
				t.Errorf("error does not name the path: %q", err)
			}
			if !errors.Is(err, tc.err) {
				t.Error("the original error was not wrapped")
			}
		})
	}

	if sqliteOpenError("/x", nil) != nil {
		t.Error("sqliteOpenError(nil) should be nil")
	}
}

// A relative path is reported in full, from the working directory; and when
// that is gone, deleted from under the server, as it was given, rather than
// not at all.
func TestSQLiteOpenErrorNamesARelativePath(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	err := sqliteOpenError("billcycle.db", errors.New("unable to open database file"))
	if want := filepath.Join(dir, "billcycle.db"); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want it to name %s", err, want)
	}

	if err := os.Remove(dir); err != nil {
		t.Skipf("cannot remove the working directory: %v", err)
	}
	if _, err := filepath.Abs("billcycle.db"); err == nil {
		t.Skip("this system still finds a working directory that has been removed")
	}
	err = sqliteOpenError("billcycle.db", errors.New("unable to open database file"))
	if err == nil || !strings.Contains(err.Error(), "open SQLite database at billcycle.db:") {
		t.Fatalf("error = %v, want it to name billcycle.db as given", err)
	}
}
