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

package db

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
)

// sqliteWriteMu serialises write transactions on SQLite.
//
// SQLite allows one writer at a time for the whole database. Two goroutines
// starting write transactions concurrently do not deadlock — the second gets
// SQLITE_BUSY — but with busy_timeout set they each sit for ten seconds first,
// which turns a fast conflict into a slow one and makes a burst of concurrent
// writes look like the server has hung. Taking the lock in-process means the
// second waits on a mutex instead, and the retry loop below only ever has to
// deal with genuine cross-process contention.
//
// It is process-wide rather than per-handle because it is standing in for a
// lock on a file, and two handles opened on the same file are the same
// database.
var sqliteWriteMu sync.Mutex

// DefaultRetries is how many times a transaction that met a transient conflict
// (a deadlock, a lock wait timeout, SQLite busy) is retried beyond the first
// attempt. Three is enough for a handful of requests contending for the same
// rows, and few enough that a real fault surfaces within a second.
const DefaultRetries = 3

// WithTx runs fn inside a transaction, retrying transient conflicts.
//
// retries is the number of attempts beyond the first. Zero means run once.
func WithTx(ctx context.Context, gdb *gorm.DB, retries int, fn func(tx *gorm.DB) error) error {
	if IsSQLite(gdb) {
		sqliteWriteMu.Lock()
		defer sqliteWriteMu.Unlock()
	}

	var err error
	for attempt := 0; attempt <= retries; attempt++ {
		if attempt > 0 {
			// Exponential backoff with jitter. The jitter is the part that
			// matters: without it, two goroutines that collided will back off
			// for exactly the same interval and collide again.
			base := time.Duration(1<<uint(attempt-1)) * 10 * time.Millisecond
			// math/rand rather than crypto/rand, deliberately. This decides how
			// long to wait before retrying a database conflict; it is not a
			// secret, is never exposed, and predicting it gains an attacker
			// nothing. crypto/rand would cost a syscall per retry to defend
			// against nobody.
			jitter := time.Duration(rand.Int64N(int64(base) + 1)) //nolint:gosec // backoff jitter, not a secret
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(base + jitter):
			}
		}

		err = gdb.WithContext(ctx).Transaction(fn)
		if err == nil {
			return nil
		}
		if !isRetryable(err) {
			return err
		}
		// A cancelled context will not become retryable by waiting.
		if ctx.Err() != nil {
			return errors.Join(err, ctx.Err())
		}
	}
	return fmt.Errorf("transaction failed after %d attempts: %w", retries+1, err)
}

// ErrBusy is TryWrite's answer when it did not run its write, because the
// database was busy writing.
var ErrBusy = errors.New("db: the database is busy writing")

// TryWrite runs fn, a write that can wait for a later request, unless the
// database is busy writing: on SQLite, while a transaction of WithTx holds
// the write, it returns ErrBusy at once rather than run fn. On the other
// engines it always runs fn, which waits only for the rows it writes.
//
// It is for the writes a request makes on the way, as noting a session's
// use, which would otherwise wait out SQLite's busy timeout behind a long
// write, such as an import's, and then fail the request that made them. fn
// writes through the handle it is given, and must not start a transaction
// of WithTx, which would wait for the lock fn holds.
func TryWrite(gdb *gorm.DB, fn func(gdb *gorm.DB) error) error {
	if IsSQLite(gdb) {
		if !sqliteWriteMu.TryLock() {
			return ErrBusy
		}
		defer sqliteWriteMu.Unlock()
	}
	return fn(gdb)
}

// isRetryable reports whether an error is a transient conflict rather than a
// problem with the statement.
//
// This is string matching, which is unpleasant, and it is unavoidable: GORM's
// TranslateError covers not-found, duplicate key and foreign keys, but there is
// no portable sentinel for serialisation failures or lock timeouts, and each
// driver reports them its own way. Matching is deliberately narrow — anything
// not recognised is treated as fatal, so a real bug surfaces immediately
// instead of being retried into a timeout.
func isRetryable(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	switch {
	// PostgreSQL: 40001 serialization_failure, 40P01 deadlock_detected.
	case strings.Contains(msg, "could not serialize access"),
		strings.Contains(msg, "deadlock detected"),
		strings.Contains(msg, "sqlstate 40001"),
		strings.Contains(msg, "sqlstate 40p01"):
		return true
	// MySQL and MariaDB: 1213 deadlock, 1205 lock wait timeout.
	case strings.Contains(msg, "deadlock found"),
		strings.Contains(msg, "lock wait timeout exceeded"):
		return true
	// SQLite: contention that outlived busy_timeout.
	case strings.Contains(msg, "database is locked"),
		strings.Contains(msg, "database table is locked"):
		return true
	}
	return false
}
