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
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"gorm.io/gorm"
)

// ErrInjected is the error a statement made to fail by Fail returns, so that a
// test can tell the failure it caused from one it did not:
// errors.Is(err, testsupport.ErrInjected).
var ErrInjected = errors.New("testsupport: injected failure")

// Op is the kind of statement a Fault fails, named for the GORM callback chain
// that runs it. The chain is what decides, not the SQL: Count runs the query
// chain, and a raw SELECT read with Scan runs the row chain.
type Op string

// The chains a Fault can stop.
const (
	// Create is Create, and the insert Save makes of a new row.
	Create Op = "create"
	// Query is First, Take, Last, Find, Count and Pluck.
	Query Op = "query"
	// Update is Update, Updates, UpdateColumn(s), and the update Save makes of
	// a row it has already.
	Update Op = "update"
	// Delete is Delete.
	Delete Op = "delete"
	// Row is Row, Rows, and Scan of a raw SELECT.
	Row Op = "row"
	// Raw is Exec.
	Raw Op = "raw"
)

// Fault describes the statements Fail makes fail.
type Fault struct {
	Op Op
	// Table is the table the statement is on. Empty matches every table, as it
	// must for a raw statement, which names none GORM knows of.
	Table string
	// SQL, when set, must appear in the statement's SQL. Only Row and Raw
	// statements have their SQL this early: GORM writes the others' in the very
	// step the fault stops.
	SQL string
	// After is how many matching statements succeed before the first that
	// fails, for a function that reads a table once before the read meant to
	// fail.
	After int
	// Err is what the statement fails with; nil is ErrInjected. A test gives
	// gorm.ErrDuplicatedKey to stand for a row someone else saved at the same
	// moment, which no test can time.
	Err error
}

// hooks numbers each hook Fail adds, because GORM refuses a second callback of
// the same name on one chain and a test may add several.
var hooks atomic.Int64

// Fail makes the statements f describes fail, with f.Err or ErrInjected,
// until the test ends.
//
// It is how a test reaches the error branches between a function's first
// statement and its last, which a closed database cannot: closing it fails the
// first statement, and every branch after it stays unreached.
//
// The hook goes on gdb's callback chain just before the step that sends the
// statement, and sets the statement's error there, so that the code under test
// sees what it would see from a database that refused: tx.Error, from the call
// it made. The chain belongs to gdb's own configuration, which OpenDB makes for
// one test alone, and the hook is taken off again when the test ends.
func Fail(t testing.TB, gdb *gorm.DB, f Fault) {
	t.Helper()
	var (
		mu   sync.Mutex
		seen int
	)
	fail := f.Err
	if fail == nil {
		fail = ErrInjected
	}
	hook := func(tx *gorm.DB) {
		// A subquery is part of the statement around it, not a statement of
		// its own. GORM writes one given as a value by running its chain
		// without the database, a dry run, and a fault set there would leave
		// the statement around it with nothing in its parentheses: an error
		// on the engines that refuse "IN ()", and no rows on SQLite, which
		// reads it, rather than the failure the test asked for.
		if tx.DryRun {
			return
		}
		if f.Table != "" && tx.Statement.Table != f.Table {
			return
		}
		if f.SQL != "" && !strings.Contains(tx.Statement.SQL.String(), f.SQL) {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		seen++
		if seen > f.After {
			_ = tx.AddError(fail)
		}
	}

	name := fmt.Sprintf("testsupport:fail:%d", hooks.Add(1))
	chains := gdb.Callback()
	var (
		err    error
		remove func(string) error
	)
	switch f.Op {
	case Create:
		err, remove = chains.Create().Before("gorm:create").Register(name, hook), chains.Create().Remove
	case Query:
		err, remove = chains.Query().Before("gorm:query").Register(name, hook), chains.Query().Remove
	case Update:
		err, remove = chains.Update().Before("gorm:update").Register(name, hook), chains.Update().Remove
	case Delete:
		err, remove = chains.Delete().Before("gorm:delete").Register(name, hook), chains.Delete().Remove
	case Row:
		err, remove = chains.Row().Before("gorm:row").Register(name, hook), chains.Row().Remove
	case Raw:
		err, remove = chains.Raw().Before("gorm:raw").Register(name, hook), chains.Raw().Remove
	default:
		t.Fatalf("testsupport.Fail: no statements are %q (want create, query, update, delete, row or raw)", f.Op)
		return
	}
	if err != nil {
		t.Fatalf("testsupport.Fail: hook the %s statements: %v", f.Op, err)
		return
	}
	t.Cleanup(func() { _ = remove(name) })
}
