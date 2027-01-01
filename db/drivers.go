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
	"errors"
	"fmt"
	"strings"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// What a database says when it refuses a statement is logged, by GORM's
// logger and by whatever returns the error on, and the engines write the
// statement's values into some of it: MySQL and MariaDB the value a unique
// key refused ("Duplicate entry '…' for key …"), a value of the wrong type
// or out of range, and the record a cascade would duplicate; PostgreSQL a
// value of the wrong type in its message, and the row a constraint refused
// in its detail, which an error that keeps the driver's own type carries
// along. PostgreSQL's driver also refuses, before the statement is sent, a
// value it cannot encode for its parameter, and prints that value whole.
// Those values are what a customer typed, or a provider's event as it
// came, and a log is read by more people, and kept for longer, than the
// database it came from.
//
// So each engine's dialector translates its driver's errors here, as GORM
// asks it to with gorm.Config.TranslateError, into errors that say which
// key, constraint or column refused the statement, and its code, without
// the value: a duplicate key names its key (duplicateKey), PostgreSQL's
// error keeps its fields that name things and drops those that hold a row,
// a message that quotes a value has it left out, and a value the driver
// could not encode is a fixed error (errNotEncoded). What GORM's own
// translators make of the rest is kept: the sentinels db.IsDuplicateKey and
// db.IsForeignKeyViolation ask for, and every other error as the engine
// said it, which a retry reads (isRetryable).

// OpenPostgres returns the dialector for a PostgreSQL database, whose
// errors carry none of a statement's values (postgresDialector.Translate).
func OpenPostgres(dsn string) gorm.Dialector {
	return postgresDialector{postgres.Open(dsn).(*postgres.Dialector)}
}

// OpenMySQL returns the dialector for a MySQL or MariaDB database, whose
// errors carry none of a statement's values (mysqlDialector.Translate).
//
// Each statement goes to the server whole, its values written into it and
// escaped by the driver (InterpolateParams). Left to itself, the driver
// prepares every statement that has values, runs it and closes it: two trips
// to the server where one does, and for as long as it is open, one of the
// prepared statements the server keeps a limit on for every program that
// uses it.
//
// A DSN that does not read is left as it is, for opening it to say why.
func OpenMySQL(dsn string) gorm.Dialector {
	d := gormmysql.Open(dsn).(*gormmysql.Dialector)
	if d.DSNConfig != nil {
		d.DSNConfig.InterpolateParams = true
		d.DSN = d.DSNConfig.FormatDSN()
	}
	return mysqlDialector{d}
}

// postgresDialector is GORM's PostgreSQL driver, with errors translated
// without the values they would carry.
type postgresDialector struct {
	*postgres.Dialector
}

// mysqlDialector is GORM's MySQL driver, which MariaDB shares, with errors
// translated without the values they would carry.
type mysqlDialector struct {
	*gormmysql.Dialector
}

// duplicateKey is a write a unique key refused, named by the key as the
// engine names it, and never by the value it refused. It is the sentinel
// db.IsDuplicateKey asks for.
type duplicateKey struct{ key string }

func (e duplicateKey) Error() string {
	if e.key == "" {
		return gorm.ErrDuplicatedKey.Error()
	}
	return gorm.ErrDuplicatedKey.Error() + ": " + e.key
}

func (duplicateKey) Unwrap() error { return gorm.ErrDuplicatedKey }

// errNotEncoded is what PostgreSQL's driver says of a value it could not
// encode for its parameter, said without the value, which its own error
// prints whole. It is the driver's error, not the database's, so it carries
// no code.
var errNotEncoded = errors.New("a value the statement gave could not be encoded for its parameter")

// Translate turns PostgreSQL's error into one with its code, its message and
// the names it gives, and none of the row it refused, which only its detail,
// its hint and its context hold. A message of the data exceptions' class
// (22), which quotes the value it could not take, has it left out. The
// driver's own refusal of a value it cannot encode, "unable to encode
// <value> into …" and "failed to encode args[n]: …", is errNotEncoded.
func (postgresDialector) Translate(err error) error {
	var e *pgconn.PgError
	if !errors.As(err, &e) {
		if text := err.Error(); strings.Contains(text, "unable to encode") || strings.Contains(text, "failed to encode") {
			return errNotEncoded
		}
		return err
	}
	if e.Code == "23505" {
		return duplicateKey{key: e.ConstraintName}
	}
	kept := &pgconn.PgError{
		Severity: e.Severity, SeverityUnlocalized: e.SeverityUnlocalized, Code: e.Code, Message: e.Message,
		SchemaName: e.SchemaName, TableName: e.TableName, ColumnName: e.ColumnName, DataTypeName: e.DataTypeName,
		ConstraintName: e.ConstraintName,
	}
	if strings.HasPrefix(e.Code, "22") {
		kept.Message = withoutValue(e.Message, '"')
	}
	switch e.Code {
	case "23503":
		return fmt.Errorf("%w: %w", gorm.ErrForeignKeyViolated, kept)
	case "23514":
		return fmt.Errorf("%w: %w", gorm.ErrCheckConstraintViolated, kept)
	case "42703":
		return fmt.Errorf("%w: %w", gorm.ErrInvalidField, kept)
	}
	return kept
}

// mysqlValueErrors are MySQL's and MariaDB's errors whose message quotes a
// value the statement gave: a statement neither can read (1064), quoted from
// where the reading stopped, its values with it, as each goes to the server
// whole (OpenMySQL); a value of the wrong type, a date that is none,
// characters its column cannot hold, a sum out of its type's range (1690),
// which MySQL quotes with the value in it, and a value MariaDB found it
// could not convert (1918).
var mysqlValueErrors = map[uint16]bool{
	1064: true, 1292: true, 1300: true, 1366: true, 1367: true, 1411: true, 1525: true, 1690: true, 1918: true,
}

// Translate turns MySQL's and MariaDB's error into one without the value it
// quotes: a duplicate key named by its key alone, and a value refused named
// by its column, when the message names one. A foreign key is GORM's
// sentinel, as GORM's own translator makes it, around the engine's error,
// whose message names the constraint and quotes no value.
func (mysqlDialector) Translate(err error) error {
	var e *mysql.MySQLError
	if !errors.As(err, &e) {
		return err
	}
	switch {
	case e.Number == 1062:
		// "Duplicate entry '<value>' for key '<key>'": the key is the last
		// thing quoted, so a value that holds the same words cannot pass for
		// it.
		key := ""
		if at := strings.LastIndex(e.Message, " for key '"); at >= 0 {
			key = strings.TrimSuffix(e.Message[at+len(" for key '"):], "'")
		}
		return duplicateKey{key: key}
	case e.Number == 1586:
		// The other number MySQL gives a duplicate entry, in 1062's words.
		// GORM's own translator never made it the sentinel, and no caller
		// answers it, so it stays the engine's error, with its key and
		// without the entry.
		said := withoutValue(e.Message, '\'')
		if at := strings.LastIndex(e.Message, " for key '"); at >= 0 {
			said = withoutValue(e.Message[:at], '\'') + e.Message[at:]
		}
		return &mysql.MySQLError{Number: e.Number, SQLState: e.SQLState, Message: said}
	case e.Number == 1451 || e.Number == 1452:
		return fmt.Errorf("%w: %w", gorm.ErrForeignKeyViolated, e)
	case e.Number == 1761 || e.Number == 1762:
		return &mysql.MySQLError{Number: e.Number, SQLState: e.SQLState, Message: withoutRecord(e.Message)}
	case mysqlValueErrors[e.Number]:
		return &mysql.MySQLError{Number: e.Number, SQLState: e.SQLState, Message: withoutValue(e.Message, '\'')}
	}
	return err
}

// withoutValue is msg, a database's message, with the value it quotes
// written as an ellipsis: everything from its first quote to its last, so
// that a value holding quotes of its own is left out whole. A message that
// names the column after the value, as MySQL's does for a row ("… for
// column 'amount' at row 1"), keeps the column; and the bytes PostgreSQL
// quotes after the encoding it could not read them in are values too.
func withoutValue(msg string, quote byte) string {
	first := strings.IndexByte(msg, quote)
	if first < 0 {
		return msg
	}
	rest := ""
	if last := strings.LastIndexByte(msg, quote); last > first {
		rest = msg[last+1:]
	}
	if at := strings.LastIndex(msg, " for column '"); at > first && endsAtRow(msg) {
		rest = msg[at:]
	}
	if strings.HasPrefix(rest, ": 0x") {
		rest = ""
	}
	return msg[:first] + string(quote) + "…" + string(quote) + rest
}

// withoutRecord is msg, MySQL's message for a foreign key whose cascade
// would duplicate a key (1761, 1762), with the record it quotes left out and
// the tables and the key it names kept: "Foreign key constraint for table
// '<table>', record '<record>' would lead to a duplicate entry in …". The
// record is all from the first ", record '" to the last "' would lead to",
// so a record that holds the same words cannot pass for the rest. A message
// in other words has all it quotes left out (withoutValue).
func withoutRecord(msg string) string {
	from := strings.Index(msg, ", record '")
	to := strings.LastIndex(msg, "' would lead to")
	if from < 0 || to < from+len(", record '") {
		return withoutValue(msg, '\'')
	}
	return msg[:from+len(", record '")] + "…" + msg[to:]
}

// endsAtRow reports whether msg ends as MySQL's message for a row's value
// does, " at row 1": one that ends otherwise names no column after its
// value, whatever the value says.
func endsAtRow(msg string) bool {
	at := strings.LastIndex(msg, " at row ")
	if at < 0 || at+len(" at row ") == len(msg) {
		return false
	}
	return strings.Trim(msg[at+len(" at row "):], "0123456789") == ""
}
