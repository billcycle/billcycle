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
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/db"
)

// The time written to the database is in UTC, and its text carries no
// monotonic reading: SQLite stores the text, and compares texts.
func TestNow(t *testing.T) {
	now := db.Now()
	if now.Location() != time.UTC {
		t.Fatalf("Now is in %v, want UTC", now.Location())
	}
	if s := now.String(); strings.Contains(s, "m=") {
		t.Fatalf("Now writes as %q, with a monotonic reading", s)
	}
}
