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
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/db"
)

func TestColumns(t *testing.T) {
	gdb := setup(t)
	found, err := db.Columns(gdb)
	if err != nil {
		t.Fatal(err)
	}
	stmt := gdb.Model(&widget{}).Statement
	if err := stmt.Parse(&widget{}); err != nil {
		t.Fatal(err)
	}
	want := slices.Sorted(slices.Values(stmt.Schema.DBNames))
	if got := slices.Sorted(maps.Keys(found[stmt.Schema.Table])); !slices.Equal(got, want) {
		t.Errorf("the widgets' columns are %q, want %q", got, want)
	}
	if found["gadgets"] != nil {
		t.Error("a table that is not there has columns")
	}

	pool, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Columns(gdb); err == nil || !strings.Contains(err.Error(), "read the database's tables") {
		t.Errorf("a closed database: %v, want that the tables could not be read", err)
	}
}
