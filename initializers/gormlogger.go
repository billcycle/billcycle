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
	"errors"
	"log/slog"
	"sync"
	"time"

	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/billcycle/billcycle/db"
)

// gormSlog adapts GORM's logger interface onto slog, so database output is the
// same shape as everything else this process writes.
//
// GORM's own logger writes preformatted lines to an io.Writer. Left alone it
// produces unstructured text in the middle of a JSON log stream, which is
// exactly the output nothing can parse and everyone has to read by eye.
type gormSlog struct {
	log      *slog.Logger
	level    gormlogger.LogLevel
	slowerFn time.Duration
}

// newGormLogger returns a GORM logger that writes through log. Making one
// sets GORM's filter for a Scan's statements too (dropScannedValues), so
// that no statement this logger is given holds values, whichever way GORM
// ran it.
func newGormLogger(log *slog.Logger, slowThreshold time.Duration, level gormlogger.LogLevel) gormlogger.Interface {
	dropScannedValues()
	return &gormSlog{
		log:      log.With("component", "gorm"),
		level:    level,
		slowerFn: slowThreshold,
	}
}

// scanFilter sets GORM's filter for a Scan's statements once
// (dropScannedValues).
var scanFilter sync.Once

// dropScannedValues sets the filter GORM gives the statements a Scan runs to
// drop their values, before the first statement, as the logger's own does
// for every other statement (gormSlog.ParamsFilter), for the same reasons.
// GORM runs a Scan under a logger of its own, which writes the values into
// the SQL it then gives this server's logger, whatever that logger's filter
// says: its filter is this package variable of GORM's, which keeps them
// unless told otherwise. It configures the library, which has no setting of
// a handle's for it; it holds nothing of BillCycle's, and it is set once,
// the same for every handle.
func dropScannedValues() {
	scanFilter.Do(func() { gormlogger.RecorderParamsFilter = (&gormSlog{}).ParamsFilter })
}

func (g *gormSlog) LogMode(level gormlogger.LogLevel) gormlogger.Interface {
	clone := *g
	clone.level = level
	return &clone
}

func (g *gormSlog) Info(ctx context.Context, msg string, args ...any) {
	if g.level >= gormlogger.Info {
		g.log.InfoContext(ctx, msg, "args", args)
	}
}

func (g *gormSlog) Warn(ctx context.Context, msg string, args ...any) {
	if g.level >= gormlogger.Warn {
		g.log.WarnContext(ctx, msg, "args", args)
	}
}

func (g *gormSlog) Error(ctx context.Context, msg string, args ...any) {
	if g.level >= gormlogger.Error {
		g.log.ErrorContext(ctx, msg, "args", args)
	}
}

// ParamsFilter drops a statement's values from what GORM gives the logger
// of it, which leaves their placeholders in its SQL, so that no line written
// here ever holds them. The values are what a customer typed, a provider's
// event as it came, with its client secret and the payer's address, or a
// password's hash; and a log is read by more people, and kept for longer,
// than the database it came from. A statement is logged by its SQL alone.
// GORM asks this of any logger that has it (gorm.ParamsFilter).
func (g *gormSlog) ParamsFilter(_ context.Context, sql string, _ ...any) (string, []any) {
	return sql, nil
}

// Trace is called once per statement with its timing and error.
func (g *gormSlog) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	if g.level <= gormlogger.Silent {
		return
	}

	elapsed := time.Since(begin)
	sql, rows := fc()

	switch {
	// ErrRecordNotFound is excluded because it is not an error condition here:
	// every "does this already exist?" check produces one, and logging them at
	// error level fills the log with the successful path of ordinary requests.
	// A duplicate key its statement's caller said to expect is excluded for
	// the same reason (answered).
	case err != nil && !errors.Is(err, gorm.ErrRecordNotFound) && !answered(ctx, err) &&
		g.level >= gormlogger.Error:
		g.log.ErrorContext(ctx, "query failed",
			"error", err,
			"duration_ms", elapsed.Milliseconds(),
			"rows", rows,
			"sql", sql,
		)

	case g.slowerFn > 0 && elapsed > g.slowerFn && g.level >= gormlogger.Warn:
		g.log.WarnContext(ctx, "slow query",
			"duration_ms", elapsed.Milliseconds(),
			"threshold_ms", g.slowerFn.Milliseconds(),
			"rows", rows,
			"sql", sql,
		)

	case g.level >= gormlogger.Info:
		g.log.DebugContext(ctx, "query",
			"duration_ms", elapsed.Milliseconds(),
			"rows", rows,
			"sql", sql,
		)
	}
}

// answered reports whether err is a duplicate key that the caller of the
// statement meeting it said it answers itself (db.ExpectDuplicate): a
// provider's event kept already, sent again, or a claim another holds.
func answered(ctx context.Context, err error) bool {
	return db.IsDuplicateKey(err) && db.DuplicateExpected(ctx)
}
