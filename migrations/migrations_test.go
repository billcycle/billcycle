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

package migrations_test

import (
	"testing"

	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/testsupport"
)

// TestUpDownUp runs every migration forward, all the way back, and forward
// again. A Rollback that does not undo its Migrate fails here rather than on
// the day somebody needs it.
func TestUpDownUp(t *testing.T) {
	gdb := testsupport.OpenDB(t)

	// OpenDB hands back an empty database on every engine, so before anything
	// runs every table the code expects is missing. Rolling everything back
	// must return to exactly that, so a Rollback that leaves even one table
	// behind fails here.
	empty := migrations.MissingTables(gdb)

	if err := migrations.Run(gdb); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := migrations.Verify(gdb); err != nil {
		t.Fatalf("verify after migrate: %v", err)
	}
	if pending, err := migrations.Pending(gdb); err != nil || len(pending) != 0 {
		t.Fatalf("pending after migrate = %v, %v", pending, err)
	}

	for range migrations.All() {
		if err := migrations.Rollback(gdb); err != nil {
			t.Fatalf("rollback: %v", err)
		}
	}
	if missing := migrations.MissingTables(gdb); len(missing) != len(empty) {
		t.Fatalf("after rolling everything back %d of %d tables are gone; the rest are still there",
			len(missing), len(empty))
	}

	if err := migrations.Run(gdb); err != nil {
		t.Fatalf("migrate again: %v", err)
	}
	if err := migrations.Verify(gdb); err != nil {
		t.Fatalf("verify after re-migrate: %v", err)
	}
}
