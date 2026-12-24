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

// Package testsupport builds the things a test needs that are awkward to
// construct inline — chiefly a real database.
//
// It is a normal package rather than a _test one, because several test packages
// share it and Go will not let a _test package be imported.
package testsupport

import (
	"log/slog"
	"testing"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/testsupport/databases"
)

// The environment variables that choose the engine the suite is run on, and
// say where it is.
const (
	EnvDialect     = databases.EnvDialect
	EnvPostgresDSN = databases.EnvPostgresDSN
	EnvMySQLDSN    = databases.EnvMySQLDSN
)

// OpenDB returns a database with every table as the server makes it, and no
// rows, which nothing but this test has until it ends.
func OpenDB(t testing.TB) *gorm.DB {
	t.Helper()
	return databases.WithTables(t, migrations.Run)
}

// EmptyDB returns a database with nothing in it, for a test that makes tables
// of its own, or wants none.
func EmptyDB(t testing.TB) *gorm.DB {
	t.Helper()
	return databases.Empty(t)
}

// Logger returns a logger that discards everything, for constructing components
// that require one in a test that is not asserting on output.
func Logger() *slog.Logger {
	return slog.New(slog.NewTextHandler(discard{}, nil))
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }
