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
	"fmt"
	"slices"
	"sort"
	"strings"

	"gorm.io/gorm"
)

// expectedTables is every table the running code needs.
//
// Assembled from the same lists the migrations create, so a table added to a
// migration is checked for without being written down twice — two lists that
// have to agree eventually do not.
func expectedTables() []any {
	// Append each later migration's table list here as it is added, e.g.
	//	tables = append(tables, accountTables()...)
	tables := baselineTables()
	return tables
}

// expectedColumns is every column of every table the running code needs, as
// its model declares them.
//
// Every column, not only those a later migration adds: until the first
// release the baseline is the whole schema and changes with it, and a
// database it made before a column was added to a model is recorded as up to
// date without that column. A column a model declares is one some query
// reads, so each is checked. Asked once, at startup, a few hundred questions
// of the database's own catalogue cost little beside a server that starts and
// then fails a query.
func expectedColumns(gdb *gorm.DB) map[any][]string { return columnsOf(gdb, expectedTables()) }

// columnsOf is each model's columns, as it declares them. What is not a model
// GORM can read has none here, and is left to the table check, which names it
// by its type.
func columnsOf(gdb *gorm.DB, models []any) map[any][]string {
	columns := map[any][]string{}
	for _, model := range models {
		stmt := &gorm.Statement{DB: gdb}
		if err := stmt.Parse(model); err != nil {
			continue
		}
		columns[model] = slices.Clone(stmt.Schema.DBNames)
	}
	return columns
}

// MissingTables returns the names of tables the code expects and the database
// does not have.
func MissingTables(gdb *gorm.DB) []string {
	var missing []string
	for _, table := range expectedTables() {
		if !gdb.Migrator().HasTable(table) {
			missing = append(missing, tableNameOf(gdb, table))
		}
	}
	return missing
}

// MissingColumns returns table.column names the code expects and the database
// does not have.
//
// Reported separately from tables because the two failures read differently: a
// missing table is a migration that never ran, a missing column is a database
// made by an earlier baseline, or a migration that ran against a model it no
// longer matches.
func MissingColumns(gdb *gorm.DB) []string { return missingColumns(gdb, expectedColumns(gdb)) }

// missingColumns is MissingColumns of the columns given, by model, each by
// its field's name or its column's. It takes them so that the check can be
// tested with tables of the test's own.
func missingColumns(gdb *gorm.DB, expected map[any][]string) []string {
	var missing []string
	for model, fields := range expected {
		if !gdb.Migrator().HasTable(model) {
			// Already reported as a missing table, and every column in it
			// would otherwise be reported a second time.
			continue
		}
		for _, field := range fields {
			if !gdb.Migrator().HasColumn(model, field) {
				missing = append(missing, tableNameOf(gdb, model)+"."+columnNameOf(gdb, model, field))
			}
		}
	}
	sort.Strings(missing)
	return missing
}

// Verify fails when the schema is not the one the running code was built for.
//
// The migration record says what has been applied, not what it created. A
// database carried across a change to a migration that had already run there is
// therefore recorded as up to date while missing whatever the new version of
// that migration would have made — and nothing notices, because every migration
// is marked done and the connection itself is fine.
//
// What that looks like without this check is the worst version of the failure:
// the server starts, reports itself healthy, and then answers one request in
// three with a 500 from a query against a table that was never created. The
// interface fills with errors that describe the symptom on every page and the
// cause on none of them. One refusal at startup, naming the tables, is a better
// answer than a working server that cannot serve half its API.
func Verify(gdb *gorm.DB) error { return refusal(MissingTables(gdb), MissingColumns(gdb)) }

// refusal is Verify's answer to the tables and columns missing: nil when
// nothing is.
func refusal(tables, columns []string) error {
	var parts []string
	if len(tables) > 0 {
		parts = append(parts, fmt.Sprintf("%d table(s): %s", len(tables), strings.Join(tables, ", ")))
	}
	if len(columns) > 0 {
		parts = append(parts, fmt.Sprintf("%d column(s): %s", len(columns), strings.Join(columns, ", ")))
	}
	if len(parts) == 0 {
		return nil
	}

	return fmt.Errorf(
		"the database is missing what this version needs — %s.\n"+
			"Every migration is recorded as applied, so this database was built by a "+
			"different version of BillCycle than the one running. Start the version that "+
			"created it, or recreate the database if it holds nothing worth keeping",
		strings.Join(parts, "; "))
}

// tableNameOf returns the table name GORM would use for a model.
//
// Reported rather than the Go type, because the name is what somebody will look
// for in the database and what an engine's own error will have called it.
func tableNameOf(gdb *gorm.DB, model any) string {
	stmt := &gorm.Statement{DB: gdb}
	if err := stmt.Parse(model); err != nil {
		return fmt.Sprintf("%T", model)
	}
	return stmt.Schema.Table
}

// columnNameOf returns the column a model's field is stored in.
//
// A field may be named by its Go name, which Migrator.HasColumn takes as well
// as the column's; what somebody reading the error needs is the column name,
// which the tag may have changed.
func columnNameOf(gdb *gorm.DB, model any, field string) string {
	stmt := &gorm.Statement{DB: gdb}
	if err := stmt.Parse(model); err != nil {
		return field
	}
	if f := stmt.Schema.LookUpField(field); f != nil {
		return f.DBName
	}
	return field
}
