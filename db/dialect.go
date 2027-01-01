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

// Package db is the only place in this codebase that branches on the database
// engine.
//
// BillCycle promises the same behaviour on PostgreSQL, MySQL, MariaDB and SQLite.
// That promise is only keepable if the differences between them live in one
// package: scattered `if dialect == "postgres"` checks are individually
// reasonable and collectively impossible to audit, and the one that was missed
// is always found by a user rather than by a test.
//
// So: callers ask this package for what they want — a row lock, a
// case-insensitive match, deterministic ordering of NULLs — and it decides how
// to say that on the engine in front of it, including deciding that the answer
// is "do nothing".
package db

import (
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Dialect names as GORM reports them.
const (
	Postgres = "postgres"
	MySQL    = "mysql"
	SQLite   = "sqlite"
)

// Name returns the dialect of the handle: "postgres", "mysql" or "sqlite".
//
// MariaDB reports as "mysql". That is correct for every use here — it speaks the
// same protocol and the same SQL — but it does mean this cannot be used to tell
// the two apart if a genuine MariaDB-only difference ever turns up.
func Name(gdb *gorm.DB) string { return gdb.Dialector.Name() }

// IsPostgres reports whether the handle is PostgreSQL.
func IsPostgres(gdb *gorm.DB) bool { return Name(gdb) == Postgres }

// IsMySQL reports whether the handle is MySQL or MariaDB.
func IsMySQL(gdb *gorm.DB) bool { return Name(gdb) == MySQL }

// IsSQLite reports whether the handle is SQLite.
func IsSQLite(gdb *gorm.DB) bool { return Name(gdb) == SQLite }

// SingleWriter reports whether the handle's database writes one
// transaction at a time and belongs to one server: SQLite. A long write
// there holds every other, so work that writes long keeps how far it has
// come in memory rather than in the database; and anything left marked as
// running when the server starts was left by this server, as it stopped.
func SingleWriter(gdb *gorm.DB) bool { return IsSQLite(gdb) }

// LockForUpdate adds SELECT ... FOR UPDATE, and is a no-op on SQLite.
//
// SQLite has no row locks and does not need them: a write transaction takes the
// whole database, so the exclusion the caller is asking for already holds. It is
// a no-op rather than an error because the alternative is every caller writing
// the same engine check, which is the thing this package exists to prevent.
func LockForUpdate(gdb *gorm.DB) *gorm.DB {
	if IsSQLite(gdb) {
		return gdb
	}
	return gdb.Clauses(clause.Locking{Strength: "UPDATE"})
}

// LockForShare adds SELECT ... FOR SHARE, and is a no-op on SQLite.
func LockForShare(gdb *gorm.DB) *gorm.DB {
	if IsSQLite(gdb) {
		return gdb
	}
	return gdb.Clauses(clause.Locking{Strength: "SHARE"})
}

// ILike adds a case-insensitive LIKE condition on one column.
//
// PostgreSQL has ILIKE. MySQL's default collations are already case-insensitive,
// so LIKE is enough. SQLite's LIKE is case-insensitive for ASCII, which covers
// every identifier this service searches on — names, slugs, hostnames — so it
// is also enough, and LOWER() would only defeat any index.
func ILike(gdb *gorm.DB, column, pattern string) *gorm.DB {
	if IsPostgres(gdb) {
		return gdb.Where(column+" ILIKE ?", pattern)
	}
	return gdb.Where(column+" LIKE ?", pattern)
}

// OrILike is ILike as an OR condition, for building a search across columns.
func OrILike(gdb *gorm.DB, column, pattern string) *gorm.DB {
	if IsPostgres(gdb) {
		return gdb.Or(column+" ILIKE ?", pattern)
	}
	return gdb.Or(column+" LIKE ?", pattern)
}

// Search narrows the query to rows where any of the columns contains text, as
// typed, whatever its case.
//
// The columns are ORed inside one group, so that a search narrows whatever the
// query already holds rather than widening it: "status = ? AND subject LIKE ?
// OR to_address LIKE ?" would find every row with the address, whatever its
// status.
//
// The text is matched literally. A search for "50%" or "net_30" is for those
// characters, not a pattern, so the wildcards in it are escaped. The escape
// character is "!" rather than the backslash, which MySQL also reads as an
// escape inside a string literal and PostgreSQL does not: a character that
// means nothing to any engine's literals keeps the pattern the same on all
// four. Case follows ILike's reasoning.
func Search(gdb *gorm.DB, text string, columns ...string) *gorm.DB {
	if text == "" || len(columns) == 0 {
		return gdb
	}
	op := " LIKE ? ESCAPE '!'"
	if IsPostgres(gdb) {
		op = " ILIKE ? ESCAPE '!'"
	}
	pattern := "%" + likeEscaper.Replace(text) + "%"
	// A statement of its own, so the group holds only the search: one built
	// on gdb would carry the query's conditions into the parentheses too.
	group := gdb.Session(&gorm.Session{NewDB: true})
	for _, c := range columns {
		group = group.Or(c+op, pattern)
	}
	return gdb.Where(group)
}

// Prefix narrows the query to rows whose column starts with text, matched as
// Search matches it: literally, whatever its case. A search ranks these before
// the rest of what it finds: somebody typing "harb" is after Harbor & Pine
// before Pine Harbor.
func Prefix(gdb *gorm.DB, column, text string) *gorm.DB {
	if text == "" {
		return gdb
	}
	op := " LIKE ? ESCAPE '!'"
	if IsPostgres(gdb) {
		op = " ILIKE ? ESCAPE '!'"
	}
	return gdb.Where(column+op, likeEscaper.Replace(text)+"%")
}

// likeEscaper escapes LIKE's wildcards, and its own escape character, so that
// text matches as typed.
var likeEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

// NullsLast orders by a column with NULLs sorted last on every engine.
//
// The engines disagree by default: PostgreSQL treats NULL as larger than any
// value, so it sorts last ascending and first descending, while MySQL and SQLite
// treat it as smaller and do the opposite. Without this, a list ordered by an
// optional column pages differently depending on where it is deployed, which is
// exactly the kind of difference that is never noticed until a user reports it.
func NullsLast(gdb *gorm.DB, column string, desc bool) *gorm.DB {
	if IsPostgres(gdb) {
		// One ORDER BY term, and only this one: a plain "column DESC" ahead of
		// it would decide the order by itself, NULLs first.
		return gdb.Order(orderDirection(column, desc) + " NULLS LAST")
	}
	// MySQL and SQLite have no NULLS LAST, but both treat a boolean expression
	// as 0/1, so ordering by "col IS NULL" first pushes NULLs to the end.
	return gdb.Order(column + " IS NULL").Order(orderDirection(column, desc))
}

func orderDirection(column string, desc bool) string {
	if desc {
		return column + " DESC"
	}
	return column + " ASC"
}
