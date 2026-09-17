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

package config

import (
	"strings"
	"testing"
)

// An empty variable reads as unset, and DB_HOST and DB_NAME have defaults, so these
// are checked on the struct rather than through the environment: what they guard
// against is a Config built in code.
func TestDatabaseValidateRequiresWhatHasADefault(t *testing.T) {
	tests := []struct {
		name string
		d    DatabaseConfig
		want string
	}{
		{"postgres with no host", DatabaseConfig{Driver: DriverPostgres, Name: "app", User: "u", MaxOpenConns: 2}, "DB_HOST"},
		{"mysql with no database", DatabaseConfig{Driver: DriverMySQL, Host: "db", User: "u", MaxOpenConns: 2}, "DB_NAME"},
		{"sqlite with no file", DatabaseConfig{Driver: DriverSQLite, MaxOpenConns: 1}, "DB_NAME"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.d.validate(); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("validate() = %v, want an error naming %s", err, tt.want)
			}
		})
	}
}

func TestNormalizeDriver(t *testing.T) {
	for in, want := range map[string]string{
		"mariadb": DriverMySQL, "PostgreSQL": DriverPostgres, "sqlite3": DriverSQLite, " pg ": DriverPostgres,
	} {
		if got := normalizeDriver(in); got != want {
			t.Errorf("normalizeDriver(%q) = %q, want %q", in, got, want)
		}
	}
}

// The server logs the redacted DSN on every start, and that line is the one most
// likely to be pasted into an issue, so it must never be able to carry a credential.
func TestRedactedNeverCarriesThePassword(t *testing.T) {
	for _, driver := range []string{DriverPostgres, DriverMySQL} {
		t.Run(driver, func(t *testing.T) {
			d := DatabaseConfig{Driver: driver, Host: "db", Name: "app", User: "u", Password: "s3cret"}
			if strings.Contains(d.Redacted(), "s3cret") {
				t.Fatalf("Redacted() leaked the password: %s", d.Redacted())
			}
			if !strings.Contains(d.DSN(), "s3cret") {
				t.Fatalf("DSN() must carry the password: %s", d.DSN())
			}
		})
	}
}

// With no DB_PORT, each engine is found on its own usual port.
func TestDSNDefaultsTheEnginesPort(t *testing.T) {
	for driver, want := range map[string]string{DriverPostgres: "db:5432", DriverMySQL: "tcp(db:3306)"} {
		d := DatabaseConfig{Driver: driver, Host: "db", Name: "app", User: "u"}
		if !strings.Contains(d.DSN(), want) {
			t.Errorf("%s DSN = %q, want it to reach %s", driver, d.DSN(), want)
		}
	}
}

// Where says where the database is for anyone who may see settings, so it
// names neither the user nor the password.
func TestWhereTheDatabaseIs(t *testing.T) {
	tests := []struct {
		name string
		d    DatabaseConfig
		want string
	}{
		{"sqlite", DatabaseConfig{Driver: DriverSQLite, Name: "billcycle.db"}, "billcycle.db"},
		{"mysql, on its own port", DatabaseConfig{Driver: DriverMySQL, Host: "10.0.4.12", Name: "billcycle"}, "10.0.4.12:3306/billcycle"},
		{"postgres, on its own port", DatabaseConfig{Driver: DriverPostgres, Host: "db", Name: "app"}, "db:5432/app"},
		{"a port of its own", DatabaseConfig{Driver: DriverPostgres, Host: "db", Port: "6432", Name: "app"}, "db:6432/app"},
		{"an IPv6 host", DatabaseConfig{Driver: DriverMySQL, Host: "::1", Name: "app"}, "[::1]:3306/app"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.d.User, tt.d.Password = "billing", "s3cret"
			if got := tt.d.Where(); got != tt.want {
				t.Fatalf("Where() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPostgresDSNEscapesThePassword(t *testing.T) {
	// The characters that break a keyword/value DSN. The URL form is used so
	// that these survive without escaping rules nobody remembers.
	d := DatabaseConfig{Driver: DriverPostgres, Host: "db", Name: "app", User: "u", Password: "p@ss w'ord:/?#[]"}
	dsn := d.DSN()
	if !strings.HasPrefix(dsn, "postgres://") {
		t.Fatalf("expected a URL DSN, got %q", dsn)
	}
	if strings.Contains(dsn, "p@ss w'ord") {
		t.Fatalf("the password was not percent-encoded: %q", dsn)
	}
}

func TestSQLiteDSNPragmas(t *testing.T) {
	dsn := DatabaseConfig{Driver: DriverSQLite, Name: "billcycle.db"}.DSN()
	// Each of these is load-bearing, and losing one is silent: without
	// foreign_keys SQLite ignores every constraint in the schema, without
	// busy_timeout concurrent writes fail instead of waiting, and without
	// _txlock=immediate a transaction that reads before it writes, as an
	// import's does, fails now and then for a write made beside it.
	for _, want := range []string{
		"busy_timeout", "journal_mode(WAL)", "foreign_keys(1)", "synchronous(NORMAL)", "_txlock=immediate",
	} {
		if !strings.Contains(dsn, want) {
			t.Errorf("the SQLite DSN is missing %s: %s", want, dsn)
		}
	}
}
