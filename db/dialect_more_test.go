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
	"context"
	"slices"
	"testing"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
)

func TestOrILike(t *testing.T) {
	gdb := setup(t)

	for _, name := range []string{"Debian-13-x86_64", "Rocky-9-x86_64", "unrelated"} {
		if err := gdb.Create(&widget{Name: name}).Error; err != nil {
			t.Fatalf("insert %s: %v", name, err)
		}
	}

	var got []widget
	q := db.ILike(gdb.Model(&widget{}), "name", "debian%")
	q = db.OrILike(q, "name", "rocky%")
	if err := q.Find(&got).Error; err != nil {
		t.Fatalf("OrILike: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("matched %d rows on %s, want 2", len(got), db.Name(gdb))
	}
}

func TestLockForShare(t *testing.T) {
	gdb := setup(t)
	if err := gdb.Create(&widget{Name: "shared"}).Error; err != nil {
		t.Fatalf("insert: %v", err)
	}

	// Must be accepted where it applies and a no-op where it does not: SQLite
	// has no row locks and would reject the clause.
	err := gdb.Transaction(func(tx *gorm.DB) error {
		var w widget
		return db.LockForShare(tx).First(&w, "name = ?", "shared").Error
	})
	if err != nil {
		t.Fatalf("LockForShare on %s: %v", db.Name(gdb), err)
	}
}

func TestNullsLastDescending(t *testing.T) {
	gdb := setup(t)

	one, two := 1, 2
	for _, w := range []widget{{Name: "a"}, {Name: "b", Slot: &one}, {Name: "c", Slot: &two}} {
		if err := gdb.Create(&w).Error; err != nil {
			t.Fatalf("insert: %v", err)
		}
	}

	var got []widget
	if err := db.NullsLast(gdb.Model(&widget{}), "slot", true).Find(&got).Error; err != nil {
		t.Fatalf("NullsLast desc: %v", err)
	}
	if got[0].Slot == nil || *got[0].Slot != 2 {
		t.Fatalf("first row = %+v, want slot 2", got[0])
	}
	if got[2].Slot != nil {
		t.Fatalf("NULL did not sort last on %s", db.Name(gdb))
	}
}

func TestIsForeignKeyViolation(t *testing.T) {
	if db.IsForeignKeyViolation(nil) {
		t.Error("IsForeignKeyViolation(nil) = true")
	}
	if db.IsForeignKeyViolation(gorm.ErrRecordNotFound) {
		t.Error("a not-found was reported as a foreign-key violation")
	}
	if !db.IsForeignKeyViolation(gorm.ErrForeignKeyViolated) {
		t.Error("the sentinel was not recognised")
	}
}

// part belongs to a widget, by a foreign key, so that a part of no widget can
// be tried.
type part struct {
	ID       uint64  `gorm:"column:id;primaryKey;autoIncrement"`
	WidgetID uint64  `gorm:"column:widget_id;not null"`
	Widget   *widget `gorm:"foreignKey:WidgetID"`
}

func (part) TableName() string { return "parts" }

// A row that points at one that is not there is a foreign-key violation on
// every engine. Each driver says so in its own error, and SQLite's is the one
// this package translates itself (sqliteDialector.Translate).
func TestAForeignKeyViolationIsRecognised(t *testing.T) {
	gdb := setup(t)
	if err := gdb.AutoMigrate(&part{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	err := gdb.Create(&part{WidgetID: 404}).Error
	if !db.IsForeignKeyViolation(err) {
		t.Fatalf("a part of no widget = %v on %s, want a foreign-key violation", err, db.Name(gdb))
	}
	if db.IsDuplicateKey(err) {
		t.Fatalf("a foreign-key violation was taken for a duplicate key: %v", err)
	}

	// Any other constraint is left as the engine said it, to be reported as
	// the error it is rather than as a conflict the client caused.
	err = gdb.Exec("INSERT INTO parts (widget_id) VALUES (NULL)").Error
	if err == nil || db.IsForeignKeyViolation(err) || db.IsDuplicateKey(err) {
		t.Fatalf("a part with no widget at all = %v on %s, want an error that is neither", err, db.Name(gdb))
	}
}

func TestIsDuplicateKeySentinel(t *testing.T) {
	if db.IsDuplicateKey(nil) {
		t.Error("IsDuplicateKey(nil) = true")
	}
	if !db.IsDuplicateKey(gorm.ErrDuplicatedKey) {
		t.Error("the sentinel was not recognised")
	}
}

// A context marked as the caller's of a statement that answers a duplicate
// key itself says so, and so does every context made from it: GORM's
// statements are run with one. A context never marked does not.
func TestExpectDuplicate(t *testing.T) {
	type other struct{}
	marked := db.ExpectDuplicate(t.Context())
	for _, tt := range []struct {
		name string
		ctx  context.Context
		want bool
	}{
		{"never marked", t.Context(), false},
		{"marked", marked, true},
		{"made from a marked one", context.WithValue(marked, other{}, 1), true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := db.DuplicateExpected(tt.ctx); got != tt.want {
				t.Errorf("DuplicateExpected = %v, want %v", got, tt.want)
			}
		})
	}
}

// A search ignores case, narrows the query it is added to rather than widening
// it, and finds what was typed as typed: the wildcards in it are characters.
func TestSearch(t *testing.T) {
	gdb := setup(t)

	slot := 1
	for _, w := range []widget{
		{Name: "Debian-13-x86_64", Slot: &slot},
		{Name: "debian-12-arm64"},
		{Name: "Rocky 50% off"},
		{Name: "Rocky 500 off"},
		{Name: "net_30"},
		{Name: "net-30"},
		{Name: "a!b"},
	} {
		if err := gdb.Create(&w).Error; err != nil {
			t.Fatalf("insert %s: %v", w.Name, err)
		}
	}

	tests := []struct {
		name  string
		query func(*gorm.DB) *gorm.DB
		want  []string
	}{
		{"whatever its case", func(q *gorm.DB) *gorm.DB { return db.Search(q, "DEBIAN", "name") },
			[]string{"Debian-13-x86_64", "debian-12-arm64"}},
		// Two columns, so that an OR left ungrouped would find the row
		// without a slot as well.
		{"within the query's own conditions", func(q *gorm.DB) *gorm.DB {
			return db.Search(q.Where("slot IS NOT NULL"), "debian", "name", "name")
		}, []string{"Debian-13-x86_64"}},
		{"a percent sign", func(q *gorm.DB) *gorm.DB { return db.Search(q, "50%", "name") },
			[]string{"Rocky 50% off"}},
		{"an underscore", func(q *gorm.DB) *gorm.DB { return db.Search(q, "net_30", "name") },
			[]string{"net_30"}},
		{"the escape character", func(q *gorm.DB) *gorm.DB { return db.Search(q, "a!b", "name") },
			[]string{"a!b"}},
		{"nothing typed", func(q *gorm.DB) *gorm.DB { return db.Search(q.Where("slot IS NOT NULL"), "", "name") },
			[]string{"Debian-13-x86_64"}},
		{"a start, whatever its case", func(q *gorm.DB) *gorm.DB { return db.Prefix(q, "name", "ROCKY 50") },
			[]string{"Rocky 50% off", "Rocky 500 off"}},
		{"a start with a percent sign", func(q *gorm.DB) *gorm.DB { return db.Prefix(q, "name", "Rocky 50%") },
			[]string{"Rocky 50% off"}},
		{"a start with an underscore", func(q *gorm.DB) *gorm.DB { return db.Prefix(q, "name", "net_") },
			[]string{"net_30"}},
		{"not a start", func(q *gorm.DB) *gorm.DB { return db.Prefix(q, "name", "13") }, nil},
		{"no start typed", func(q *gorm.DB) *gorm.DB { return db.Prefix(q.Where("slot IS NOT NULL"), "name", "") },
			[]string{"Debian-13-x86_64"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []widget
			if err := tt.query(gdb.Model(&widget{})).Order("name").Find(&got).Error; err != nil {
				t.Fatalf("search on %s: %v", db.Name(gdb), err)
			}
			names := make([]string, 0, len(got))
			for _, w := range got {
				names = append(names, w.Name)
			}
			slices.Sort(names)
			want := slices.Sorted(slices.Values(tt.want))
			if !slices.Equal(names, want) {
				t.Fatalf("found %q on %s, want %q", names, db.Name(gdb), want)
			}
		})
	}
}
