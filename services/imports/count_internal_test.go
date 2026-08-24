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

package imports

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// errUnread is what the failing source fails with.
var errUnread = errors.New("unread")

// failing is a source that cannot read anything, for a reason of
// BillCycle's own.
type failing struct{}

func (failing) Name() string { return "failing" }

func (failing) Read(context.Context, Staged, Choices) (*Batch, Problems, error) {
	return nil, Problems{}, errUnread
}

// fixed are settings that never change.
type fixed struct{ v settings.Values }

func (f fixed) Current() settings.Values { return f.v }

func TestCountPassesOnASourcesFailure(t *testing.T) {
	sources["failing"] = failing{}
	t.Cleanup(func() { delete(sources, "failing") })
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	svc := New(gdb, fixed{}, Uses{}, Options{Now: func() time.Time { return time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC) }},
		testsupport.Logger())
	imp, err := svc.Stage(context.Background(), audit.Staff(3, "Alex Rivera"), Upload{Name: "x.zip", Data: []byte("PK")})
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.Model(&models.Import{}).Where("id = ?", imp.ID).Update("source", "failing").Error; err != nil {
		t.Fatal(err)
	}
	if err := svc.Count(context.Background(), imp.ID); !errors.Is(err, errUnread) {
		t.Errorf("err = %v, want the source's", err)
	}
}

// The page lists every kind a file can hold, each once, or a kind would be
// read and never shown.
func TestEveryKindIsShown(t *testing.T) {
	kinds, listed := importfile.Kinds(), slices.Clone(shown)
	slices.Sort(kinds)
	slices.Sort(listed)
	if !slices.Equal(kinds, listed) {
		t.Errorf("shown lists %v, and a file holds %v", shown, importfile.Kinds())
	}
}
