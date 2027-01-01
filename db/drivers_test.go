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

package db_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
)

// secret stands for a value a statement carried: what a customer typed, or a
// provider's event as it came.
const secret = "pi_3Lsecret_written_by_a_customer"

// Each engine's error is translated without the value the statement gave,
// which its message or its detail would carry into the log, while it still
// names the key, constraint or column that refused it and keeps its code;
// and the sentinels the callers ask for are kept, as is every error that
// quotes no value, word for word, which a retry reads.
func TestDriverErrorsLeaveValuesOut(t *testing.T) {
	translate := func(d gorm.Dialector) func(error) error {
		return d.(gorm.ErrorTranslator).Translate
	}
	onMySQL, onPostgres := translate(db.OpenMySQL("")), translate(db.OpenPostgres(""))
	other := errors.New("connection refused")
	for _, tt := range []struct {
		name      string
		translate func(error) error
		err       error
		// said is what the error says, whole; sentinel what it is too.
		said     string
		sentinel error
	}{
		{
			"a duplicate on MySQL", onMySQL,
			&mysql.MySQLError{Number: 1062, Message: "Duplicate entry '" + secret + "' for key 'widgets.idx_widgets_name'"},
			"duplicated key not allowed: widgets.idx_widgets_name", gorm.ErrDuplicatedKey,
		},
		{
			"a duplicate on MySQL whose value names a key", onMySQL,
			&mysql.MySQLError{Number: 1062, Message: "Duplicate entry '" + secret + "' for key 'evil' for key 'idx_widgets_name'"},
			"duplicated key not allowed: idx_widgets_name", gorm.ErrDuplicatedKey,
		},
		{
			"a duplicate on MySQL that names no key", onMySQL,
			&mysql.MySQLError{Number: 1062, Message: "Duplicate entry '" + secret + "'"},
			"duplicated key not allowed", gorm.ErrDuplicatedKey,
		},
		{
			"a duplicate under MySQL's other number for one", onMySQL,
			&mysql.MySQLError{Number: 1586, Message: "Duplicate entry '" + secret + "' for key 'evil' for key 'idx_widgets_name'"},
			"Error 1586: Duplicate entry '…' for key 'idx_widgets_name'", &mysql.MySQLError{Number: 1586},
		},
		{
			"a duplicate under MySQL's other number naming no key", onMySQL,
			&mysql.MySQLError{Number: 1586, Message: "Duplicate entry '" + secret + "'"},
			"Error 1586: Duplicate entry '…'", &mysql.MySQLError{Number: 1586},
		},
		{
			"a foreign key on MySQL, adding a row", onMySQL,
			&mysql.MySQLError{Number: 1452, SQLState: [5]byte{'2', '3', '0', '0', '0'},
				Message: "Cannot add or update a child row: a foreign key constraint fails (`billcycle`.`parts`, " +
					"CONSTRAINT `fk_parts_widget` FOREIGN KEY (`widget_id`) REFERENCES `widgets` (`id`))"},
			"violates foreign key constraint: Error 1452 (23000): Cannot add or update a child row: a foreign key " +
				"constraint fails (`billcycle`.`parts`, CONSTRAINT `fk_parts_widget` FOREIGN KEY (`widget_id`) " +
				"REFERENCES `widgets` (`id`))", gorm.ErrForeignKeyViolated,
		},
		{
			"a foreign key on MySQL, deleting a row", onMySQL,
			&mysql.MySQLError{Number: 1451,
				Message: "Cannot delete or update a parent row: a foreign key constraint fails (`billcycle`.`parts`, " +
					"CONSTRAINT `fk_parts_widget` FOREIGN KEY (`widget_id`) REFERENCES `widgets` (`id`))"},
			"violates foreign key constraint: Error 1451: Cannot delete or update a parent row: a foreign key " +
				"constraint fails (`billcycle`.`parts`, CONSTRAINT `fk_parts_widget` FOREIGN KEY (`widget_id`) " +
				"REFERENCES `widgets` (`id`))", &mysql.MySQLError{Number: 1451},
		},
		{
			"a cascade duplicating a key in a table it names on MySQL", onMySQL,
			&mysql.MySQLError{Number: 1761, Message: "Foreign key constraint for table 'widgets', record '" + secret +
				"' would lead to a duplicate entry in table 'parts', key 'idx_parts_name'"},
			"Error 1761: Foreign key constraint for table 'widgets', record '…' would lead to a duplicate entry in " +
				"table 'parts', key 'idx_parts_name'", &mysql.MySQLError{Number: 1761},
		},
		{
			"a cascade duplicating a key in a child table on MySQL", onMySQL,
			&mysql.MySQLError{Number: 1762, Message: "Foreign key constraint for table 'widgets', record '" + secret +
				"' would lead to a duplicate entry' would lead to a duplicate entry in a child table"},
			"Error 1762: Foreign key constraint for table 'widgets', record '…' would lead to a duplicate entry in a " +
				"child table", &mysql.MySQLError{Number: 1762},
		},
		{
			"a cascade duplicating a key, in other words, on MySQL", onMySQL,
			&mysql.MySQLError{Number: 1762, Message: "Fremdschlüssel für 'widgets', Datensatz '" + secret + "'"},
			"Error 1762: Fremdschlüssel für '…'", &mysql.MySQLError{Number: 1762},
		},
		{
			"a statement MySQL cannot read, its values in it", onMySQL,
			&mysql.MySQLError{Number: 1064, SQLState: [5]byte{'4', '2', '0', '0', '0'},
				Message: "You have an error in your SQL syntax; check the manual that corresponds to your MariaDB server " +
					"version for the right syntax to use near 'WHEN name = '" + secret + "' LIMIT 1' at line 1"},
			"Error 1064 (42000): You have an error in your SQL syntax; check the manual that corresponds to your MariaDB " +
				"server version for the right syntax to use near '…' at line 1", &mysql.MySQLError{Number: 1064},
		},
		{
			"a sum out of its type's range on MySQL", onMySQL,
			&mysql.MySQLError{Number: 1690,
				Message: "BIGINT UNSIGNED value is out of range in '(`billcycle`.`widgets`.`stock` - " + secret + ")'"},
			"Error 1690: BIGINT UNSIGNED value is out of range in '…'", &mysql.MySQLError{Number: 1690},
		},
		{
			"a sum out of range, in words that quote nothing, on MySQL", onMySQL,
			&mysql.MySQLError{Number: 1690, Message: "BIGINT UNSIGNED value is out of range"},
			"Error 1690: BIGINT UNSIGNED value is out of range", &mysql.MySQLError{Number: 1690},
		},
		{
			"a value MariaDB could not convert", onMySQL,
			&mysql.MySQLError{Number: 1918, Message: "Encountered illegal value '" + secret + "' when converting to DECIMAL"},
			"Error 1918: Encountered illegal value '…' when converting to DECIMAL", &mysql.MySQLError{Number: 1918},
		},
		{
			"a value of the wrong type for a column on MySQL", onMySQL,
			&mysql.MySQLError{Number: 1366, Message: "Incorrect integer value: '" + secret + "' for column 'amount' at row 1"},
			"Error 1366: Incorrect integer value: '…' for column 'amount' at row 1", &mysql.MySQLError{Number: 1366},
		},
		{
			"a value of the wrong type on MySQL", onMySQL,
			&mysql.MySQLError{Number: 1292, Message: "Truncated incorrect DOUBLE value: '" + secret + "'"},
			"Error 1292: Truncated incorrect DOUBLE value: '…'", &mysql.MySQLError{Number: 1292},
		},
		{
			"a value naming a column of its own on MySQL", onMySQL,
			&mysql.MySQLError{Number: 1292, Message: "Truncated incorrect DOUBLE value: '" + secret + " for column 'evil'"},
			"Error 1292: Truncated incorrect DOUBLE value: '…'", &mysql.MySQLError{Number: 1292},
		},
		{
			"a deadlock on MySQL, as it was", onMySQL,
			&mysql.MySQLError{Number: 1213, Message: "Deadlock found when trying to get lock; try restarting transaction"},
			"Error 1213: Deadlock found when trying to get lock; try restarting transaction", &mysql.MySQLError{Number: 1213},
		},
		{"no MySQL error, as it was", onMySQL, other, "connection refused", other},
		{
			"a duplicate on PostgreSQL", onPostgres,
			&pgconn.PgError{Severity: "ERROR", Code: "23505", ConstraintName: "idx_widgets_name",
				Message: `duplicate key value violates unique constraint "idx_widgets_name"`,
				Detail:  "Key (name)=(" + secret + ") already exists."},
			"duplicated key not allowed: idx_widgets_name", gorm.ErrDuplicatedKey,
		},
		{
			"a foreign key on PostgreSQL", onPostgres,
			&pgconn.PgError{Severity: "ERROR", Code: "23503", ConstraintName: "fk_parts_widget",
				Message: `insert or update on table "parts" violates foreign key constraint "fk_parts_widget"`,
				Detail:  `Key (widget_id)=(` + secret + `) is not present in table "widgets".`},
			`violates foreign key constraint: ERROR: insert or update on table "parts" violates foreign key constraint ` +
				`"fk_parts_widget" (SQLSTATE 23503)`, gorm.ErrForeignKeyViolated,
		},
		{
			"a check on PostgreSQL", onPostgres,
			&pgconn.PgError{Severity: "ERROR", Code: "23514", Message: `new row violates check constraint "positive"`,
				Detail: "Failing row contains (1, " + secret + ")."},
			`violates check constraint: ERROR: new row violates check constraint "positive" (SQLSTATE 23514)`,
			gorm.ErrCheckConstraintViolated,
		},
		{
			"a column that is not there on PostgreSQL", onPostgres,
			&pgconn.PgError{Severity: "ERROR", Code: "42703", Message: `column "nope" does not exist`},
			`invalid field: ERROR: column "nope" does not exist (SQLSTATE 42703)`, gorm.ErrInvalidField,
		},
		{
			"a value of the wrong type on PostgreSQL", onPostgres,
			&pgconn.PgError{Severity: "ERROR", Code: "22P02",
				Message: `invalid input syntax for type integer: "` + secret + `"`},
			`ERROR: invalid input syntax for type integer: "…" (SQLSTATE 22P02)`, nil,
		},
		{
			"a value out of range, quoting itself, on PostgreSQL", onPostgres,
			&pgconn.PgError{Severity: "ERROR", Code: "22003",
				Message: `value "` + secret + `"" is out of range for type integer`},
			`ERROR: value "…" is out of range for type integer (SQLSTATE 22003)`, nil,
		},
		{
			"bytes it could not read on PostgreSQL", onPostgres,
			&pgconn.PgError{Severity: "ERROR", Code: "22021", Message: `invalid byte sequence for encoding "UTF8": 0x00`},
			`ERROR: invalid byte sequence for encoding "…" (SQLSTATE 22021)`, nil,
		},
		{
			"a transaction to try again on PostgreSQL, as it was", onPostgres,
			&pgconn.PgError{Severity: "ERROR", Code: "40001",
				Message: "could not serialize access due to concurrent update", Detail: secret},
			"ERROR: could not serialize access due to concurrent update (SQLSTATE 40001)", nil,
		},
		{
			"a value the driver could not encode for PostgreSQL", onPostgres,
			fmt.Errorf("failed to encode args[2]: %w", fmt.Errorf("unable to encode %#v into binary format for int8 (OID 20): %w",
				secret, fmt.Errorf("cannot convert %v to int64", secret))),
			"a value the statement gave could not be encoded for its parameter", nil,
		},
		{
			"a value the driver could not encode, sent as text, for PostgreSQL", onPostgres,
			fmt.Errorf("unable to encode %#v into text format for unknown type (OID 0): cannot find encode plan", secret),
			"a value the statement gave could not be encoded for its parameter", nil,
		},
		{"no PostgreSQL error, as it was", onPostgres, other, "connection refused", other},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.translate(tt.err)
			if got.Error() != tt.said {
				t.Errorf("said %q, want %q", got, tt.said)
			}
			if tt.sentinel != nil && !errors.Is(got, tt.sentinel) {
				t.Errorf("%v is not %v", got, tt.sentinel)
			}
			if pg := (*pgconn.PgError)(nil); errors.As(got, &pg) && (pg.Detail != "" || strings.Contains(pg.Message, secret)) {
				t.Errorf("PostgreSQL's error is kept with the value: %+v", pg)
			}
		})
	}
}

// A duplicate key on the engine the suite runs on names its key, as the
// engine names it, and never the value that met it.
func TestADuplicateNamesItsKeyAndNotItsValue(t *testing.T) {
	gdb := setup(t)
	if err := gdb.Create(&widget{Name: secret}).Error; err != nil {
		t.Fatalf("first insert: %v", err)
	}
	err := gdb.Create(&widget{Name: secret}).Error
	if !db.IsDuplicateKey(err) {
		t.Fatalf("a duplicate = %v on %s, want a duplicate key", err, db.Name(gdb))
	}
	if strings.Contains(err.Error(), secret) || !strings.Contains(err.Error(), "widgets") {
		t.Errorf("a duplicate on %s says %q: want the key named, and the value left out", db.Name(gdb), err)
	}
}
