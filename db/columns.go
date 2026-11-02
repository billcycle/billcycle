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
	"fmt"

	"gorm.io/gorm"
)

// Columns is the columns of every table there is, by the table's name, read
// at once. The migrator asks for one column at a time, and a whole schema
// asked for so takes a second and more of a server's time.
func Columns(gdb *gorm.DB) (map[string]map[string]bool, error) {
	query := "SELECT table_name AS t, column_name AS c FROM information_schema.columns WHERE table_schema = DATABASE()"
	switch Name(gdb) {
	case SQLite:
		query = "SELECT m.name AS t, p.name AS c FROM sqlite_master m JOIN pragma_table_info(m.name) p WHERE m.type = 'table'"
	case Postgres:
		query = "SELECT table_name AS t, column_name AS c FROM information_schema.columns WHERE table_schema = CURRENT_SCHEMA()"
	}
	var found []struct{ T, C string }
	if err := gdb.Raw(query).Scan(&found).Error; err != nil {
		return nil, fmt.Errorf("read the database's tables: %w", err)
	}
	out := map[string]map[string]bool{}
	for _, f := range found {
		if out[f.T] == nil {
			out[f.T] = map[string]bool{}
		}
		out[f.T][f.C] = true
	}
	return out, nil
}
