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
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// MariaDB is the engine Describe names MariaDB, which Name reports as MySQL.
const MariaDB = "mariadb"

// Engine is the database server as it describes itself.
type Engine struct {
	// Name is postgres, mysql, mariadb or sqlite.
	Name string
	// Version is its version number alone, such as 17.2, 8.4.3 or 11.4.2.
	// SQLite's is the library's, which is built into the binary.
	Version string
}

// Describe asks the database which engine and version it is, for Settings ›
// Server. MariaDB is told from MySQL by the version it gives, which says so:
// the two speak one protocol, and nothing else here tells them apart.
func Describe(ctx context.Context, gdb *gorm.DB) (Engine, error) {
	name := Name(gdb)
	query := "SELECT VERSION()"
	switch name {
	case SQLite:
		query = "SELECT sqlite_version()"
	case Postgres:
		query = "SHOW server_version"
	}
	var said string
	if err := gdb.WithContext(ctx).Raw(query).Scan(&said).Error; err != nil {
		return Engine{}, fmt.Errorf("ask the database its version: %w", err)
	}
	if name == MySQL && strings.Contains(strings.ToLower(said), MariaDB) {
		name = MariaDB
	}
	return Engine{Name: name, Version: versionNumber(said)}, nil
}

// versionNumber is the number a version starts with: 17.2 of PostgreSQL's
// "17.2 (Debian 17.2-1.pgdg120+1)", and 11.4.2 of "11.4.2-MariaDB-ubu2404".
// The rest says how the server was built, which nobody reading the page
// needs.
func versionNumber(said string) string {
	said = strings.TrimSpace(said)
	end := strings.IndexFunc(said, func(r rune) bool { return r != '.' && (r < '0' || r > '9') })
	if end > 0 {
		return said[:end]
	}
	return said
}
