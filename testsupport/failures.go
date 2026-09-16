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

package testsupport

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/billcycle/billcycle/db"
)

// Failure is a statement that failed, as GORM's logger was told of it: its
// SQL, its error, and whether the code that ran it said it answers a
// duplicate key itself (db.ExpectDuplicate), which the server's logger does
// not count as an error.
type Failure struct {
	SQL      string
	Err      error
	Expected bool
}

// Failures records each statement run through gdb that fails, but for a
// record not found, until the test ends, and returns what it has recorded so
// far. It is how a test shows that a duplicate key the code meets on purpose
// is one it said to expect, and so writes no error line in the server's log.
//
// It takes the place of gdb's logger, which every statement begun through
// gdb from then on is given, so it must be called before any goroutine runs
// statements through gdb.
func Failures(t testing.TB, gdb *gorm.DB) func() []Failure {
	t.Helper()
	rec := &failures{}
	was := gdb.Logger
	gdb.Logger = rec
	t.Cleanup(func() { gdb.Logger = was })
	return rec.all
}

// Answered fails t unless failed holds a duplicate key, and every duplicate
// key in it is one its caller said to expect (db.ExpectDuplicate), so that
// the server's log calls none of them an error. Any other failure is left to
// the test: one a database may meet by the way, as a deadlock it retries, is
// no concern of this.
func Answered(t testing.TB, failed []Failure) {
	t.Helper()
	met := false
	for _, f := range failed {
		if !db.IsDuplicateKey(f.Err) {
			continue
		}
		met = true
		if !f.Expected {
			t.Errorf("a duplicate key nothing said to expect, which the log calls an error: %s", f.SQL)
		}
	}
	if !met {
		t.Errorf("no duplicate key was met, among %d statements that failed", len(failed))
	}
}

// failures is the logger Failures puts on a handle. It writes nothing.
type failures struct {
	mu   sync.Mutex
	seen []Failure
}

func (f *failures) LogMode(gormlogger.LogLevel) gormlogger.Interface { return f }

func (f *failures) Info(context.Context, string, ...any) {}

func (f *failures) Warn(context.Context, string, ...any) {}

func (f *failures) Error(context.Context, string, ...any) {}

func (f *failures) Trace(ctx context.Context, _ time.Time, fc func() (string, int64), err error) {
	if err == nil || errors.Is(err, gorm.ErrRecordNotFound) {
		return
	}
	sql, _ := fc()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen = append(f.seen, Failure{SQL: sql, Err: err, Expected: db.DuplicateExpected(ctx)})
}

func (f *failures) all() []Failure {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Failure(nil), f.seen...)
}
