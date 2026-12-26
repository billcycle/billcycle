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
	"fmt"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/testsupport"
)

// keyed is a table with a unique column, for a duplicate key.
type keyed struct {
	ID   uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	Name string `gorm:"column:name;size:50;uniqueIndex"`
}

func (keyed) TableName() string { return "keyed" }

// Failures records the statements that fail, saying of each duplicate key
// whether its caller said to expect it, passes by what succeeds and a record
// not found, and writes nothing. The logger it took the place of is back when
// the test ends.
func TestFailures(t *testing.T) {
	gdb := testsupport.EmptyDB(t)
	if err := gdb.AutoMigrate(&keyed{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	was := gdb.Logger
	var failed func() []testsupport.Failure
	t.Run("recorded", func(t *testing.T) {
		failed = testsupport.Failures(t, gdb)
		quiet := gdb.Logger.LogMode(0)
		quiet.Info(t.Context(), "nothing")
		quiet.Warn(t.Context(), "nothing")
		quiet.Error(t.Context(), "nothing")
		if err := gdb.Create(&keyed{Name: "one"}).Error; err != nil {
			t.Fatalf("a row: %v", err)
		}
		if err := gdb.Take(&keyed{}, "name = ?", "two").Error; !db.IsNotFound(err) {
			t.Fatalf("one not there = %v", err)
		}
		_ = gdb.WithContext(db.ExpectDuplicate(t.Context())).Create(&keyed{Name: "one"}).Error
		_ = gdb.Create(&keyed{Name: "one"}).Error
		got := failed()
		if len(got) != 2 || !got[0].Expected || got[1].Expected || !db.IsDuplicateKey(got[0].Err) ||
			!db.IsDuplicateKey(got[1].Err) || !strings.Contains(got[0].SQL, "keyed") {
			t.Errorf("Failures = %+v; want the two duplicates, the first expected", got)
		}
	})
	if gdb.Logger != was {
		t.Error("the logger was not given back")
	}
	if err := gdb.Create(&keyed{Name: "one"}).Error; !db.IsDuplicateKey(err) || len(failed()) != 2 {
		t.Errorf("after the test, a duplicate = %v, and %d recorded", err, len(failed()))
	}
}

// errorf stands in for the test given to Answered, keeping what Errorf was
// told rather than failing the test, so that a test can see Answered fail.
type errorf struct {
	testing.TB
	said []string
}

func (e *errorf) Helper() {}

func (e *errorf) Errorf(format string, args ...any) {
	e.said = append(e.said, fmt.Sprintf(format, args...))
}

// Answered passes a duplicate key expected, with any other failure beside
// it, and fails one nothing expected, or none at all.
func TestAnswered(t *testing.T) {
	expected := testsupport.Failure{SQL: "INSERT one", Err: gorm.ErrDuplicatedKey, Expected: true}
	other := testsupport.Failure{SQL: "INSERT two", Err: errors.New("deadlock found")}
	for _, tt := range []struct {
		name   string
		failed []testsupport.Failure
		said   string
	}{
		{"expected", []testsupport.Failure{other, expected}, ""},
		{"not expected", []testsupport.Failure{expected, {SQL: "INSERT three", Err: gorm.ErrDuplicatedKey}},
			"a duplicate key nothing said to expect, which the log calls an error: INSERT three"},
		{"none", []testsupport.Failure{other}, "no duplicate key was met, among 1 statements that failed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tb := &errorf{TB: t}
			testsupport.Answered(tb, tt.failed)
			if said := strings.Join(tb.said, "; "); said != tt.said {
				t.Errorf("Answered said %q, want %q", said, tt.said)
			}
		})
	}
}
