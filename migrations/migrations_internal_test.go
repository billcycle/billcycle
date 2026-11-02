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
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/testsupport"
)

// ledger is a table that gains a column after it was first made, which is
// what expectedColumns is for: ledgerBefore is the table as it was first
// made, and Memo is the column added since, kept under a name of its own.
type ledger struct {
	ID   uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	Memo string `gorm:"column:memo_text;size:100"`
}

func (ledger) TableName() string { return "ledgers" }

type ledgerBefore struct {
	ID uint64 `gorm:"column:id;primaryKey;autoIncrement"`
}

func (ledgerBefore) TableName() string { return "ledgers" }

// journal is a table nothing has made.
type journal struct {
	ID   uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	Note string `gorm:"column:note;size:100"`
}

func (journal) TableName() string { return "journals" }

// The check for a column added since its table was made is tried here with
// columns of the test's own, so that what it finds does not depend on the
// models. A column added since its table was made is reported by the names somebody would look for in the database; the
// columns of a table that is not there are not, as the table is reported
// already.
func TestVerifyFindsAColumnAddedSince(t *testing.T) {
	gdb := testsupport.OpenDB(t)
	if err := Run(gdb); err != nil {
		t.Fatal(err)
	}
	if err := gdb.Migrator().CreateTable(&ledgerBefore{}); err != nil {
		t.Fatal(err)
	}
	expected := map[any][]string{&ledger{}: {"ID", "Memo"}, &journal{}: {"Note"}}

	tables, columns, err := missing(gdb, expected)
	if err != nil || !slices.Equal(tables, []string{"journals"}) || !slices.Equal(columns, []string{"ledgers.memo_text"}) {
		t.Fatalf("missing = %q and %q, %v, want the table journals and ledgers.memo_text alone", tables, columns, err)
	}
	err = refusal(nil, columns)
	if err == nil || !strings.Contains(err.Error(), "1 column(s): ledgers.memo_text.") || strings.Contains(err.Error(), "table(s)") {
		t.Fatalf("the refusal = %v, want the column named and no table", err)
	}

	// Once the column is there, there is nothing to say.
	if err := gdb.Migrator().AddColumn(&ledger{}, "Memo"); err != nil {
		t.Fatal(err)
	}
	if _, columns, err := missing(gdb, expected); err != nil || len(columns) != 0 {
		t.Fatalf("missing columns with the column added = %q, %v", columns, err)
	}
	if err := refusal(nil, nil); err != nil {
		t.Fatalf("the refusal of nothing missing = %v", err)
	}
}

// Tables and columns missing together are told in one refusal, tables first.
func TestARefusalOfTablesAndColumns(t *testing.T) {
	err := refusal([]string{"journals"}, []string{"ledgers.memo_text"})
	if err == nil || !strings.Contains(err.Error(), "needs — 1 table(s): journals; 1 column(s): ledgers.memo_text.") {
		t.Fatalf("the refusal = %v", err)
	}
}

// A refusal names what it can of a model GORM cannot read, its Go type and
// the field as it was given, rather than nothing; and a field the model does
// not have is named as given too.
func TestNamesForTheRefusal(t *testing.T) {
	gdb := testsupport.OpenDB(t)
	tests := []struct {
		name, got, want string
	}{
		{"the table of a model", tableNameOf(gdb, &ledger{}), "ledgers"},
		{"the table of what is not a model", tableNameOf(gdb, 42), "int"},
		{"a column under a name of its own", columnNameOf(gdb, &ledger{}, "Memo"), "memo_text"},
		{"a field the model does not have", columnNameOf(gdb, &ledger{}, "Nickname"), "Nickname"},
		{"a field of what is not a model", columnNameOf(gdb, 42, "Memo"), "Memo"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Fatalf("named %q, want %q", tt.got, tt.want)
			}
		})
	}
}

// Each model's columns are the ones it declares, by their names in the
// database; what is not a model has none.
func TestTheColumnsOfEachModel(t *testing.T) {
	gdb := testsupport.OpenDB(t)
	l := &ledger{}
	got := columnsOf(gdb, []any{l, 42})
	if len(got) != 1 || !slices.Equal(got[l], []string{"id", "memo_text"}) {
		t.Fatalf("columns = %v, want the ledger's id and memo_text alone", got)
	}
}

// Every model that declares a table is made by the baseline. One left out
// would be made nowhere, and Verify, which looks for what the baseline makes,
// would not miss it: the first query to read it would fail instead.
func TestTheBaselineMakesEveryModel(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "models", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	var declared []string
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Name.Name != "TableName" {
				continue
			}
			receiver := fn.Recv.List[0].Type
			if star, ok := receiver.(*ast.StarExpr); ok {
				receiver = star.X
			}
			if ident, ok := receiver.(*ast.Ident); ok {
				declared = append(declared, ident.Name)
			}
		}
	}
	var made []string
	for _, model := range baselineTables() {
		made = append(made, reflect.TypeOf(model).Elem().Name())
	}
	slices.Sort(declared)
	slices.Sort(made)
	if len(declared) == 0 || !slices.Equal(declared, made) {
		t.Fatalf("the models that declare a table are %q, and the baseline makes %q", declared, made)
	}
}

// Only the engines whose DDL can be rolled back run their migrations in a
// transaction: on MySQL and MariaDB one would look atomic and not be.
func TestWhichEnginesMigrateInATransaction(t *testing.T) {
	tests := []struct {
		dialector gorm.Dialector
		want      bool
	}{
		{postgres.New(postgres.Config{}), true},
		{db.OpenSQLite(""), true},
		{mysql.New(mysql.Config{}), false},
	}
	for _, tt := range tests {
		t.Run(tt.dialector.Name(), func(t *testing.T) {
			// Only the dialect is asked, so the handle is never opened.
			gdb := &gorm.DB{Config: &gorm.Config{Dialector: tt.dialector}}
			if got := supportsTransactionalDDL(gdb); got != tt.want {
				t.Errorf("supportsTransactionalDDL = %v, want %v", got, tt.want)
			}
			if got := options(gdb).UseTransaction; got != tt.want {
				t.Errorf("the migrations run in a transaction: %v, want %v", got, tt.want)
			}
		})
	}
}

// The migration lock is held by a connection of its own, kept out of the pool
// until it is given back, and a pool that cannot give one says what it was
// wanted for.
func TestConnHoldsAConnectionApart(t *testing.T) {
	gdb := testsupport.OpenDB(t)
	pool, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}

	c, err := conn(t.Context(), gdb)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.PingContext(t.Context()); err != nil {
		t.Fatalf("the connection does not answer: %v", err)
	}
	if inUse := pool.Stats().InUse; inUse != 1 {
		t.Fatalf("%d connections in use while it is held, want 1", inUse)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if inUse := pool.Stats().InUse; inUse != 0 {
		t.Fatalf("%d connections in use once it is given back, want none", inUse)
	}

	_ = pool.Close()
	if _, err := conn(t.Context(), gdb); err == nil || !strings.Contains(err.Error(), "reserve a connection for the migration lock") {
		t.Fatalf("conn on a closed pool = %v", err)
	}
}
