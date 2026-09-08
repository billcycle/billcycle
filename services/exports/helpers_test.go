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

package exports_test

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/exports"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// now is the tests' clock: the afternoon of Dec 8, 2026, in New York.
var now = time.Date(2026, 12, 8, 20, 0, 0, 0, time.UTC)

// rules are the business's settings as the service reads them.
type rules struct{ v settings.Values }

func (r *rules) Current() settings.Values { return r.v }

// business is a business in Vermont, with BillCycle's settings as a new
// install has them otherwise.
func business() *rules {
	v := settings.FromConfig(config.Config{})
	v.General.BusinessName = "Northwind IT"
	v.General.TimeZone = "America/New_York"
	return &rules{v: v}
}

// world is a service over a database of its own.
type world struct {
	db    *gorm.DB
	svc   *exports.Service
	rules *rules
}

// newWorld is a world whose files are kept in parts of partSize, or of
// models.FilePartSize when it is 0.
func newWorld(t *testing.T, partSize int) *world {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	w := &world{db: gdb, rules: business()}
	w.svc = exports.New(gdb, w.rules, nil, exports.Options{
		Now: func() time.Time { return now }, Beat: 10 * time.Millisecond, PartSize: partSize,
	}, testsupport.Logger())
	return w
}

// alex is the Admin the tests export as.
var alex = audit.Staff(3, "Alex Rivera")

// ctx is the tests' context, which never ends.
var ctx = context.Background()

// wantCode fails the test unless err is an apierr.Error with code.
func wantCode(t *testing.T, err error, code apierr.Code) *apierr.Error {
	t.Helper()
	e, ok := apierr.As(err)
	if !ok || e.Code != code {
		t.Fatalf("err = %v, want %s", err, code)
	}
	return e
}

// running runs the service's maker until the test ends.
func (w *world) running(t *testing.T) {
	t.Helper()
	ctx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.svc.Run(ctx)
	}()
	t.Cleanup(func() {
		stop()
		<-done
	})
}

// waitFor waits until the export with id is no longer being made, and is
// it as it then stands.
func (w *world) waitFor(t *testing.T, id uint64) *models.Export {
	t.Helper()
	deadline := time.Now().Add(time.Minute)
	for {
		e, err := w.svc.One(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if e.Status != models.ExportMaking {
			return e
		}
		if time.Now().After(deadline) {
			t.Fatalf("export %d is still being made after a minute: %d of %d", id, e.Done, e.Total)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// download is the file of the export with id, whole, read as a download
// reads it.
func (w *world) download(t *testing.T, id uint64) []byte {
	t.Helper()
	f, err := exports.OpenFile(ctx, w.svc, id)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(f.Body)
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(data)) != f.Size {
		t.Fatalf("read %d bytes of a file of %d", len(data), f.Size)
	}
	return data
}

// members are the names of what the ZIP data holds, in its order.
func members(t *testing.T, data []byte) []string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(z.File))
	for _, f := range z.File {
		out = append(out, f.Name)
	}
	return out
}

// parts are the part numbers kept for the export with id.
func (w *world) parts(t *testing.T, id uint64) []int {
	t.Helper()
	var nos []int
	if err := w.db.Model(&models.FilePart{}).Where("owner_kind = ? AND owner_id = ?", models.FilePartExport, id).
		Order("part_no").Pluck("part_no", &nos).Error; err != nil {
		t.Fatal(err)
	}
	return nos
}
