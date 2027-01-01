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

package testsupport_test

import (
	"errors"
	"testing"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/testsupport"
)

// A write held keeps SQLite's other writes from starting until it is let
// go, once or again.
func TestHoldWrite(t *testing.T) {
	gdb := testsupport.EmptyDB(t)
	release := testsupport.HoldWrite(t, gdb)
	if err := db.TryWrite(gdb, func(*gorm.DB) error { return nil }); db.IsSQLite(gdb) != errors.Is(err, db.ErrBusy) {
		t.Fatalf("TryWrite while held = %v", err)
	}
	release()
	release()
	if err := db.TryWrite(gdb, func(*gorm.DB) error { return nil }); err != nil {
		t.Fatalf("TryWrite once let go = %v", err)
	}
}
