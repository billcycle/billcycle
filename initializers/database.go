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
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
	"gorm.io/gorm/schema"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/db"
)

// InitDatabase opens the configured database, waits for it to accept
// connections, and returns a handle ready for migrations.
func InitDatabase(ctx context.Context, cfg config.Config, log *slog.Logger) (*gorm.DB, error) {
	dialector, err := dialectorFor(cfg.Database)
	if err != nil {
		return nil, err
	}
	gormCfg := &gorm.Config{
		Logger: newGormLogger(log, cfg.Database.SlowQueryThreshold, gormlogger.Warn),

		// Without this, a duplicate key is a different concrete error type on
		// every engine and db.IsDuplicateKey cannot exist. It is what makes the
		// four-engine promise cost one package rather than every caller.
		TranslateError: true,

		// GORM otherwise wraps every single Create and Update in its own
		// transaction. BillCycle writes in explicit transactions where it needs
		// them — see db.WithTx — and the implicit ones are pure overhead,
		// which on SQLite means taking the database-wide write lock for a
		// one-row insert.
		SkipDefaultTransaction: true,

		// Plural table names. Several of the words this schema needs are
		// reserved in at least one supported engine — "user" in PostgreSQL,
		// "system" and "key" elsewhere — and the plural form sidesteps that
		// without every model needing quoting rules.
		NamingStrategy: schema.NamingStrategy{SingularTable: false},

		// PrepareStmt stays off. With it GORM keeps every statement prepared, to
		// run it again; but in a transaction database/sql prepares such a
		// statement anew each time it runs, and closes none of them before the
		// transaction ends. An import of a business's years held gigabytes of
		// them on SQLite, and on MySQL and MariaDB it met
		// max_prepared_stmt_count, 16,382 unless raised, which every program on
		// the server shares. Little is lost: SQLite is no trip away,
		// PostgreSQL's driver keeps the few it runs most for each connection
		// itself, and MySQL's is given each statement whole (db.OpenMySQL).

		// Whether the database is there is asked by the loop below, which can be
		// cancelled and gives up after five seconds. GORM's own asking, as it opens,
		// can do neither, so a host that drops packets held each attempt for as long
		// as the system takes to give up on a connection, and a Ctrl-C with it.
		DisableAutomaticPing: true,

		// UTC everywhere, so a server moved between hosts does not start
		// writing timestamps in a different zone from the ones already stored,
		// and SQLite's text comparisons of them hold (db.Now).
		NowFunc: db.Now,
	}

	if cfg.Database.Driver == config.DriverSQLite {
		if err := ensureSQLiteDir(cfg.Database.Name); err != nil {
			return nil, err
		}
	}

	log.Info("connecting to database",
		"driver", cfg.Database.Driver,
		"dsn", cfg.Database.Redacted(),
	)

	var gdb *gorm.DB
	attempts := cfg.Database.ConnectRetries + 1
	for attempt := 1; attempt <= attempts; attempt++ {
		gdb, err = gorm.Open(dialector, gormCfg)
		if err == nil {
			pool, poolErr := gdb.DB()
			if poolErr != nil {
				return nil, fmt.Errorf("obtain connection pool: %w", poolErr)
			}
			configurePool(pool, cfg.Database)

			pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err = pool.PingContext(pingCtx)
			cancel()
			if err == nil {
				log.Info("database ready", "driver", cfg.Database.Driver)
				return gdb, nil
			}
			// Each attempt opens a pool of its own, so this one is done with.
			_ = pool.Close()
		}

		// SQLite fails for local reasons — a bad path, a read-only directory —
		// and none of them get better by waiting. Retrying would turn an
		// immediate, fixable error into a ten-second pause before the same
		// message.
		if cfg.Database.Driver == config.DriverSQLite {
			return nil, sqliteOpenError(cfg.Database.Name, err)
		}

		if attempt < attempts {
			log.Warn("database not ready, retrying",
				"attempt", attempt,
				"of", attempts,
				"backoff", cfg.Database.ConnectBackoff.String(),
				"error", err,
			)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(cfg.Database.ConnectBackoff):
			}
		}
	}

	return nil, fmt.Errorf("connect to %s after %d attempts: %w", cfg.Database.Driver, attempts, err)
}

func dialectorFor(d config.DatabaseConfig) (gorm.Dialector, error) {
	dsn := d.DSN()
	// Each engine's dialector is db's, whose errors carry none of a
	// statement's values (db/drivers.go).
	switch d.Driver {
	case config.DriverPostgres:
		return db.OpenPostgres(dsn), nil
	case config.DriverMySQL:
		return db.OpenMySQL(dsn), nil
	case config.DriverSQLite:
		// GORM's driver, on the pure Go engine: see db.OpenSQLite for why.
		return db.OpenSQLite(dsn), nil
	default:
		return nil, fmt.Errorf("unsupported database driver %q", d.Driver)
	}
}

func configurePool(pool *sql.DB, d config.DatabaseConfig) {
	maxOpen := d.MaxOpenConns

	// SQLite allows one writer at a time regardless of how many connections are
	// open, so a large pool buys nothing and costs file descriptors. Capping it
	// also keeps the number of connections that can be sitting in busy_timeout
	// small enough to reason about.
	if d.Driver == config.DriverSQLite && maxOpen > 8 {
		maxOpen = 8
	}

	pool.SetMaxOpenConns(maxOpen)
	pool.SetMaxIdleConns(min(d.MaxIdleConns, maxOpen))
	pool.SetConnMaxLifetime(d.ConnMaxLifetime)
	pool.SetConnMaxIdleTime(d.ConnMaxIdleTime)
}

// ensureSQLiteDir creates the directory holding the database file.
//
// SQLite will not create a missing directory and reports the failure as
// "unable to open database file", which says nothing about the path being
// wrong. Creating it here means the common case — a fresh container with a
// volume mounted at /data — just works.
func ensureSQLiteDir(path string) error {
	dir := filepath.Dir(path)
	if dir == "." || dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create database directory %s: %w", dir, err)
	}
	return nil
}

// sqliteOpenError rewrites SQLite's open failures into something actionable.
//
// SQLite reports a read-only directory, a missing parent and a full disk with
// the same unhelpful text, and the driver has been known to surface a failed
// allocation as "out of memory" — which sends anyone reading it looking in
// entirely the wrong place.
func sqliteOpenError(path string, err error) error {
	if err == nil {
		return nil
	}
	abs, absErr := filepath.Abs(path)
	if absErr != nil {
		abs = path
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "unable to open"), strings.Contains(msg, "out of memory"):
		return fmt.Errorf("open SQLite database at %s: %w "+
			"(check the directory exists and is writable by the user running billcycle)", abs, err)
	case strings.Contains(msg, "readonly"), strings.Contains(msg, "read-only"):
		return fmt.Errorf("SQLite database at %s is read-only: %w", abs, err)
	}
	return fmt.Errorf("open SQLite database at %s: %w", abs, err)
}
