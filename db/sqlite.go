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
	"strings"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	puresqlite "modernc.org/sqlite"
	sqlitecodes "modernc.org/sqlite/lib"
)

// sqliteDriverName is what modernc.org/sqlite registers itself as.
const sqliteDriverName = "sqlite"

// sqliteDialector is GORM's own SQLite driver, on the pure Go engine.
//
// GORM's driver talks to whatever database/sql driver it is told to, and left alone
// it picks mattn/go-sqlite3, which needs cgo: built with CGO_ENABLED=0 it compiles
// to a stub that fails at startup. The released binaries and the scratch image are
// built that way, because that is what lets them cross-compile and be static, so it
// is pointed at modernc.org/sqlite instead.
//
// Translate is the one thing that has to be said here. GORM's driver reads the
// fields of mattn's error type to recognise a duplicate key, and this engine's error
// has none of those.
type sqliteDialector struct {
	*sqlite.Dialector
}

// OpenSQLite returns the dialector for a database file.
func OpenSQLite(dsn string) gorm.Dialector {
	return sqliteDialector{&sqlite.Dialector{DriverName: sqliteDriverName, DSN: dsn}}
}

// Translate turns this engine's constraint errors into GORM's, which is what lets a
// caller ask whether a write conflicted without knowing which engine it is on. A
// duplicate key names the columns SQLite names, which is all it says of it: SQLite
// quotes no value in its messages (drivers.go).
func (sqliteDialector) Translate(err error) error {
	var e *puresqlite.Error
	if !errors.As(err, &e) {
		return err
	}
	switch e.Code() {
	case sqlitecodes.SQLITE_CONSTRAINT_UNIQUE, sqlitecodes.SQLITE_CONSTRAINT_PRIMARYKEY:
		return duplicateKey{key: sqliteKey(e.Error())}
	case sqlitecodes.SQLITE_CONSTRAINT_FOREIGNKEY:
		return gorm.ErrForeignKeyViolated
	default:
		return err
	}
}

// sqliteKey is what SQLite's message for a unique key it refused names of
// it, "UNIQUE constraint failed: widgets.name (2067)": the columns, without
// the code after them; "" when it names none.
func sqliteKey(msg string) string {
	at := strings.LastIndex(msg, "constraint failed: ")
	if at < 0 {
		return ""
	}
	key := msg[at+len("constraint failed: "):]
	if end := strings.LastIndex(key, " ("); end >= 0 {
		key = key[:end]
	}
	return key
}
