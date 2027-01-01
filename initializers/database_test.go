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

package initializers_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/initializers"
)

func TestInitDatabaseSQLite(t *testing.T) {
	dir := t.TempDir()

	cfg := config.Config{
		App: config.AppConfig{Env: config.EnvDevelopment, Version: "test", LogFormat: "text"},
		Database: config.DatabaseConfig{
			Driver: config.DriverSQLite,
			Name:   filepath.Join(dir, "billcycle.db"),

			MaxOpenConns: 25, // must be capped to 8 for SQLite
			MaxIdleConns: 5,
		},
	}

	gdb, err := initializers.InitDatabase(t.Context(), cfg, testLogger())
	if err != nil {
		t.Fatalf("InitDatabase = %v", err)
	}
	pool, err := gdb.DB()
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(func() { _ = pool.Close() })

	if err := pool.PingContext(t.Context()); err != nil {
		t.Fatalf("ping: %v", err)
	}
	// One writer at a time regardless of pool size, so a large pool buys
	// nothing and costs file descriptors.
	if got := pool.Stats().MaxOpenConnections; got != 8 {
		t.Errorf("MaxOpenConnections = %d, want the SQLite cap of 8", got)
	}
	// Nothing is prepared ahead: a transaction would hold every statement it
	// had run until its end, which a large import's memory cannot.
	if _, itself := gdb.ConnPool.(*sql.DB); !itself {
		t.Errorf("statements go through %T, want the pool itself", gdb.ConnPool)
	}
}

// A fresh container with a volume mounted at /data must just work. SQLite will
// not create a missing directory and reports the failure as "unable to open
// database file", which says nothing about the path being wrong.
func TestInitDatabaseCreatesSQLiteDirectory(t *testing.T) {
	nested := filepath.Join(t.TempDir(), "does", "not", "exist", "billcycle.db")

	cfg := config.Config{
		App: config.AppConfig{Env: config.EnvDevelopment, LogFormat: "text"},
		Database: config.DatabaseConfig{
			Driver: config.DriverSQLite, Name: nested, MaxOpenConns: 4, MaxIdleConns: 2,
		},
	}

	gdb, err := initializers.InitDatabase(t.Context(), cfg, testLogger())
	if err != nil {
		t.Fatalf("InitDatabase = %v", err)
	}
	if pool, err := gdb.DB(); err == nil {
		t.Cleanup(func() { _ = pool.Close() })
	}
	if _, err := os.Stat(filepath.Dir(nested)); err != nil {
		t.Fatalf("the parent directory was not created: %v", err)
	}
}

// A directory that cannot be made, because a file stands where it would go,
// is reported as that, before SQLite is asked to open anything in it.
func TestInitDatabaseSaysWhenItCannotMakeTheDirectory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "data")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		App:      config.AppConfig{LogFormat: "text"},
		Database: config.DatabaseConfig{Driver: config.DriverSQLite, Name: filepath.Join(file, "billcycle", "billcycle.db"), MaxOpenConns: 1},
	}
	_, err := initializers.InitDatabase(t.Context(), cfg, testLogger())
	if err == nil || !strings.Contains(err.Error(), "create database directory "+filepath.Join(file, "billcycle")) {
		t.Fatalf("InitDatabase = %v, want the directory it could not make named", err)
	}
}

func TestInitDatabaseRejectsUnknownDriver(t *testing.T) {
	cfg := config.Config{
		App:      config.AppConfig{LogFormat: "text"},
		Database: config.DatabaseConfig{Driver: "oracle", MaxOpenConns: 1},
	}

	_, err := initializers.InitDatabase(t.Context(), cfg, testLogger())
	if err == nil {
		t.Fatal("InitDatabase accepted an unknown driver")
	}
	if !strings.Contains(err.Error(), "oracle") {
		t.Errorf("error should name the driver: %v", err)
	}
}

// SQLite fails for local reasons and none of them get better by waiting, so it
// must not sit through the retry schedule before reporting, and it says where
// to look rather than SQLite's own "unable to open database file".
//
// Each case gets as far as opening the file. A path whose directory cannot be
// made fails before that, in ensureSQLiteDir, which an earlier version of
// this test did, passing whether or not the open was retried.
func TestInitDatabaseDoesNotRetrySQLite(t *testing.T) {
	tests := []struct {
		name string
		path func(t *testing.T) string
	}{
		// Works as root too, which a directory's permissions do not stop.
		{"a directory where the file should be", func(t *testing.T) string { return t.TempDir() }},
		{"a directory it cannot write to", func(t *testing.T) string {
			if os.Geteuid() == 0 {
				t.Skip("running as root; a read-only directory is not read-only")
			}
			dir := t.TempDir()
			if err := os.Chmod(dir, 0o500); err != nil {
				t.Skipf("cannot make the directory read-only: %v", err)
			}
			t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
			return filepath.Join(dir, "billcycle.db")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := tt.path(t)
			cfg := config.Config{
				App: config.AppConfig{LogFormat: "text"},
				Database: config.DatabaseConfig{
					Driver:         config.DriverSQLite,
					Name:           path,
					MaxOpenConns:   1,
					ConnectRetries: 20,
					ConnectBackoff: time.Minute,
				},
			}
			// Bounded, so that a retry is a failure here rather than a test
			// that sits for twenty minutes.
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()

			_, err := initializers.InitDatabase(ctx, cfg, testLogger())
			if err == nil {
				t.Fatalf("InitDatabase opened %s", path)
			}
			if errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("InitDatabase retried SQLite: %v", err)
			}
			if !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "check the directory exists and is writable") {
				t.Fatalf("InitDatabase = %v, want the path and what to check", err)
			}
		})
	}
}

// DB_NAME is a bare file name by default, which is opened in the working
// directory, with no directory to make for it.
func TestInitDatabaseOpensABareFileNameWhereItRuns(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	cfg := config.Config{
		App:      config.AppConfig{LogFormat: "text"},
		Database: config.DatabaseConfig{Driver: config.DriverSQLite, Name: "billcycle.db", MaxOpenConns: 1},
	}
	gdb, err := initializers.InitDatabase(t.Context(), cfg, testLogger())
	if err != nil {
		t.Fatalf("InitDatabase = %v", err)
	}
	if pool, err := gdb.DB(); err == nil {
		t.Cleanup(func() { _ = pool.Close() })
	}
	if _, err := os.Stat(filepath.Join(dir, "billcycle.db")); err != nil {
		t.Fatalf("the database is not in the working directory: %v", err)
	}
}

// nothingThere is a database server that is not there: port 1 on this
// machine, which nothing listens on, so that a connection is refused at once.
func nothingThere(driver string, retries int, backoff time.Duration) config.Config {
	return config.Config{
		App: config.AppConfig{LogFormat: "text"},
		Database: config.DatabaseConfig{
			Driver: driver, Host: "127.0.0.1", Port: "1", Name: "billcycle", User: "billcycle", Password: dbPassword,
			MaxOpenConns: 2, MaxIdleConns: 1, ConnectRetries: retries, ConnectBackoff: backoff,
		},
	}
}

// dbPassword is the database's password, which nothing written to the log
// may hold.
const dbPassword = "tidal-basin-47"

// In compose and Kubernetes the server routinely starts before its database
// accepts connections, so it waits, saying so, and gives up after the
// attempts it was given, naming them, rather than for ever.
func TestInitDatabaseGivesUpOnADatabaseThatIsNotThere(t *testing.T) {
	for _, driver := range []string{config.DriverPostgres, config.DriverMySQL} {
		t.Run(driver, func(t *testing.T) {
			var logged bytes.Buffer
			log := slog.New(slog.NewTextHandler(&logged, nil))

			_, err := initializers.InitDatabase(t.Context(), nothingThere(driver, 2, time.Millisecond), log)
			if err == nil || !strings.Contains(err.Error(), "connect to "+driver+" after 3 attempts") {
				t.Fatalf("InitDatabase = %v, want it to give up after 3 attempts", err)
			}
			if n := strings.Count(logged.String(), "database not ready, retrying"); n != 2 {
				t.Fatalf("said it was retrying %d times, want 2:\n%s", n, logged.String())
			}
			// The lines written while the server waits are the ones pasted
			// into an issue about it, so none may carry the password.
			if strings.Contains(logged.String(), dbPassword) {
				t.Fatalf("the log carries the password:\n%s", logged.String())
			}
		})
	}
}

// A Ctrl-C while the server waits for a database that will never come up ends
// the wait at once, instead of sitting through the remaining retries.
func TestInitDatabaseStopsWaitingWhenTheContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	start := time.Now()
	_, err := initializers.InitDatabase(ctx, nothingThere(config.DriverPostgres, 100, time.Minute), testLogger())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("InitDatabase with the context ended = %v, want the cancellation", err)
	}
	if took := time.Since(start); took > 30*time.Second {
		t.Fatalf("InitDatabase took %v to stop", took)
	}
}

// testLogger discards output: a passing test should print nothing, and these
// exercise paths that deliberately log warnings.
func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// loggedValue is a throwaway table with a unique column, for statements
// whose values must never reach the log.
type loggedValue struct {
	ID   uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	Name string `gorm:"column:name;size:100;uniqueIndex"`
}

func (loggedValue) TableName() string { return "logged_values" }

// What the server logs of its statements holds none of their values, which
// are what a customer typed or a provider's event as it came: a slow one, a
// Scan among them, which GORM runs under a logger of its own, one that
// failed, and a duplicate key nothing said to expect, which names its key.
func TestInitDatabaseLogsNoValues(t *testing.T) {
	cfg := config.Config{
		App: config.AppConfig{Env: config.EnvDevelopment, Version: "test", LogFormat: "json"},
		Database: config.DatabaseConfig{
			Driver: config.DriverSQLite, Name: filepath.Join(t.TempDir(), "billcycle.db"),
			MaxOpenConns: 4, MaxIdleConns: 2, SlowQueryThreshold: time.Nanosecond,
		},
	}
	var buf bytes.Buffer
	gdb, err := initializers.InitDatabase(t.Context(), cfg, slog.New(slog.NewJSONHandler(&buf, nil)))
	if err != nil {
		t.Fatalf("InitDatabase = %v", err)
	}
	pool, err := gdb.DB()
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	if err := gdb.AutoMigrate(&loggedValue{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	secret := "pi_3Lsecret_written_by_a_customer"
	if err := gdb.Create(&loggedValue{Name: secret}).Error; err != nil {
		t.Fatalf("insert: %v", err)
	}
	for _, tt := range []struct {
		name string
		run  func() error
		// level is the line's; says what else it says.
		level, says string
	}{
		{"a slow Scan", func() error {
			var out []loggedValue
			return gdb.Table("logged_values").Where("name = ?", secret).Scan(&out).Error
		}, "WARN", "logged_values"},
		{"a Scan that failed", func() error {
			var out []loggedValue
			if err := gdb.Table("no_such_table").Where("name = ?", secret).Scan(&out).Error; err == nil {
				return errors.New("a Scan of no table went through")
			}
			return nil
		}, "ERROR", "no_such_table"},
		{"a duplicate key", func() error {
			err := gdb.Create(&loggedValue{Name: secret}).Error
			if err == nil {
				return errors.New("a duplicate key went in")
			}
			if !errors.Is(err, gorm.ErrDuplicatedKey) {
				return fmt.Errorf("a duplicate: %w", err)
			}
			return nil
		}, "ERROR", "logged_values.name"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			buf.Reset()
			if err := tt.run(); err != nil {
				t.Fatal(err)
			}
			line := buf.String()
			if !strings.Contains(line, `"level":"`+tt.level+`"`) || !strings.Contains(line, tt.says) {
				t.Errorf("logged %s; want a %s line that says %s", line, tt.level, tt.says)
			}
			if strings.Contains(line, secret) {
				t.Errorf("the log holds the statement's value: %s", line)
			}
		})
	}
	if _, vars := gormlogger.RecorderParamsFilter(t.Context(), "SELECT ?", secret); vars != nil {
		t.Errorf("GORM's filter for a Scan's statements keeps their values: %v", vars)
	}
}
