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

package exports

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// clock is the internal tests' clock: the afternoon of Dec 8, 2026, in New
// York.
var clock = time.Date(2026, 12, 8, 20, 0, 0, 0, time.UTC)

type values struct{ v settings.Values }

func (r values) Current() settings.Values { return r.v }

// service is a service over a database of its own, in New York, its files
// in parts of size.
func service(t *testing.T, size int) *Service {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	v := settings.FromConfig(config.Config{})
	v.General.TimeZone = "America/New_York"
	return New(gdb, values{v}, Sources{}, Options{
		Now: func() time.Time { return clock }, Beat: 5 * time.Millisecond, PartSize: size,
	}, testsupport.Logger())
}

// keep keeps e, as it is given.
func keep(t *testing.T, s *Service, e models.Export) models.Export {
	t.Helper()
	if e.CreatedAt.IsZero() {
		e.CreatedAt, e.UpdatedAt = clock, clock
	}
	if e.Kind == "" {
		e.Kind = models.ExportEverything
	}
	if err := s.db.Create(&e).Error; err != nil {
		t.Fatal(err)
	}
	return e
}

// reread is the export with id as its row has it.
func reread(t *testing.T, s *Service, id uint64) models.Export {
	t.Helper()
	var e models.Export
	if err := s.db.Take(&e, id).Error; err != nil {
		t.Fatal(err)
	}
	return e
}

// partsOf counts the parts kept for the export with id.
func partsOf(t *testing.T, s *Service, id uint64) int64 {
	t.Helper()
	var n int64
	if err := s.db.Model(&models.FilePart{}).Where("owner_kind = ? AND owner_id = ?", models.FilePartExport, id).
		Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// A file written part by part comes back whole, however the writes fall
// across the parts: here two parts of 4 MiB and a third, with its size and
// hash.
func TestAFileOfManyPartsReadsBackWhole(t *testing.T) {
	s := service(t, 0)
	data := make([]byte, 2*models.FilePartSize+12345)
	for i := range data {
		data[i] = byte(i*7 + i/251)
	}
	p := newParts(t.Context(), s.db, 41, s.partSize)
	for rest, n := data, 1; len(rest) > 0; n = n*3 + 1 {
		take := min(n, len(rest))
		if w, err := p.Write(rest[:take]); err != nil || w != take {
			t.Fatalf("Write = %d, %v", w, err)
		}
		rest = rest[take:]
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	size, sum := p.written()
	want := sha256.Sum256(data)
	if size != int64(len(data)) || sum != hex.EncodeToString(want[:]) {
		t.Fatalf("written %d bytes hashed %s", size, sum)
	}
	if n := partsOf(t, s, 41); n != 3 {
		t.Fatalf("%d parts, want 3", n)
	}
	got, err := io.ReadAll(&partsReader{ctx: t.Context(), db: s.db, id: 41, size: size})
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("read back %d bytes (%v), want the %d written", len(got), err, len(data))
	}
	if err := s.deleteParts(t.Context(), 41); err != nil {
		t.Fatal(err)
	}
	if n := partsOf(t, s, 41); n != 0 {
		t.Fatalf("%d parts left after deleting them", n)
	}
}

// A file whose part has gone as it is read, or cannot be read, ends with
// an error rather than short; and a part that cannot be written, or
// deleted, says which.
func TestPartsThatFail(t *testing.T) {
	s := service(t, 8)
	p := newParts(t.Context(), s.db, 7, s.partSize)
	if _, err := p.Write([]byte("0123456789abcdef")); err != nil {
		t.Fatal(err)
	}
	if err := s.db.Where("part_no = ?", 1).Delete(&models.FilePart{}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(&partsReader{ctx: t.Context(), db: s.db, id: 7, size: 16}); !errors.Is(err, errPartGone) {
		t.Errorf("read with a part gone = %v", err)
	}
	if err := s.db.Model(&models.FilePart{}).Where("part_no = ?", 0).Update("data", []byte{}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(&partsReader{ctx: t.Context(), db: s.db, id: 7, size: 16}); !errors.Is(err, errPartGone) {
		t.Errorf("read of an empty part = %v", err)
	}

	testsupport.Fail(t, s.db, testsupport.Fault{Op: testsupport.Query, Table: "file_parts"})
	if _, err := io.ReadAll(&partsReader{ctx: t.Context(), db: s.db, id: 7, size: 16}); !errors.Is(err,
		testsupport.ErrInjected) {
		t.Errorf("read that fails = %v", err)
	}
	if err := s.deleteParts(t.Context(), 7); !errors.Is(err, testsupport.ErrInjected) {
		t.Errorf("delete that cannot look = %v", err)
	}
}

// A file whose first part is gone, or cannot be read, is found so as it is
// opened, before anything of it is sent.
func TestAFileFoundGoneAsItIsOpened(t *testing.T) {
	s := service(t, 0)
	later := clock.Add(time.Hour)
	e := keep(t, s, models.Export{Status: models.ExportMade, StartedBy: "Sam Ortiz", ExpiresAt: &later, ByteCount: 2})
	if _, err := s.file(t.Context(), &e); !errors.Is(err, errPartGone) {
		t.Errorf("file with its first part gone = %v", err)
	}
	testsupport.Fail(t, s.db, testsupport.Fault{Op: testsupport.Query, Table: "file_parts"})
	if _, err := s.file(t.Context(), &e); !errors.Is(err, testsupport.ErrInjected) {
		t.Errorf("file that cannot be read = %v", err)
	}
}

// A part that cannot be written, or deleted, says which.
func TestPartsThatCannotBeWritten(t *testing.T) {
	s := service(t, 4)
	if err := (&parts{ctx: t.Context(), db: s.db, id: 9, size: 4, sum: sha256.New()}).Close(); err != nil {
		t.Fatalf("closing nothing written = %v", err)
	}
	p := newParts(t.Context(), s.db, 9, s.partSize)
	if _, err := p.Write([]byte("abcd")); err != nil {
		t.Fatal(err)
	}
	testsupport.Fail(t, s.db, testsupport.Fault{Op: testsupport.Create, Table: "file_parts"})
	if _, err := p.Write([]byte("efghij")); !errors.Is(err, testsupport.ErrInjected) {
		t.Errorf("Write = %v", err)
	}
	testsupport.Fail(t, s.db, testsupport.Fault{Op: testsupport.Delete, Table: "file_parts"})
	if err := s.deleteParts(t.Context(), 9); !errors.Is(err, testsupport.ErrInjected) {
		t.Errorf("deleteParts = %v", err)
	}
}

// What a making came to is kept: made, or failed with why, its file
// deleted; one stopped by the server says so; one found stopped meanwhile
// keeps nothing but its failure.
func TestSettle(t *testing.T) {
	for _, tt := range []struct {
		name    string
		status  string
		failure error
		halt    bool
		want    string
		problem string
		parts   int64
	}{
		{"made", models.ExportMaking, nil, false, models.ExportMade, "", 1},
		{"failed", models.ExportMaking, errors.New("broken"), false, models.ExportFailed, string(failed), 0},
		{"stopped", models.ExportMaking, context.Canceled, true, models.ExportFailed, string(stopped), 0},
		{"found stopped meanwhile", models.ExportFailed, nil, false, models.ExportFailed, "Stopped.", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := service(t, 0)
			e := keep(t, s, models.Export{Status: tt.status, StartedBy: "Alex Rivera", StartedByID: 3,
				Problem: map[bool]string{true: "Stopped."}[tt.status == models.ExportFailed]})
			p := newParts(t.Context(), s.db, e.ID, s.partSize)
			if _, err := p.Write([]byte("PK")); err != nil {
				t.Fatal(err)
			}
			if err := p.Close(); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			if tt.halt {
				cancel()
			}
			defer cancel()
			n, sum := p.written()
			s.settle(ctx, &e, made{bytes: n, sum: sum}, time.Second, tt.failure)
			got := reread(t, s, e.ID)
			if got.Status != tt.want || got.Problem != tt.problem {
				t.Errorf("settled as %s %q", got.Status, got.Problem)
			}
			if n := partsOf(t, s, e.ID); n != tt.parts {
				t.Errorf("%d parts kept, want %d", n, tt.parts)
			}
		})
	}
}

// A making whose trail entry cannot be written fails, as does one whose
// failure cannot be kept, which is logged.
func TestSettleThatCannotKeep(t *testing.T) {
	s := service(t, 0)
	e := keep(t, s, models.Export{Status: models.ExportMaking, StartedBy: "Alex Rivera"})
	testsupport.Fail(t, s.db, testsupport.Fault{Op: testsupport.Create, Table: "activity"})
	s.settle(t.Context(), &e, made{}, time.Second, nil)
	if got := reread(t, s, e.ID); got.Status != models.ExportFailed || got.Problem != string(failed) {
		t.Errorf("settled as %s %q", got.Status, got.Problem)
	}
	other := keep(t, s, models.Export{Status: models.ExportMaking, StartedBy: "Alex Rivera"})
	testsupport.Fail(t, s.db, testsupport.Fault{Op: testsupport.Update, Table: "exports"})
	testsupport.Fail(t, s.db, testsupport.Fault{Op: testsupport.Query, Table: "file_parts"})
	s.settle(t.Context(), &other, made{}, time.Second, errors.New("broken"))
	if got := reread(t, s, other.ID); got.Status != models.ExportMaking {
		t.Errorf("settled as %s, though nothing could be kept", got.Status)
	}
}

// A making whose export cannot be changed to made keeps no trail entry, as
// that goes with the change; when its failure cannot be kept either, both
// are logged, and it is left being made for failStale to find stopped,
// with what was kept of its file deleted all the same.
func TestSettleThatCannotKeepItMade(t *testing.T) {
	s := service(t, 0)
	var logged bytes.Buffer
	s.log = slog.New(slog.NewTextHandler(&logged, nil))
	e := keep(t, s, models.Export{Status: models.ExportMaking, StartedBy: "Alex Rivera", StartedByID: 3})
	p := newParts(t.Context(), s.db, e.ID, s.partSize)
	if _, err := p.Write([]byte("PK")); err != nil {
		t.Fatal(err)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	n, sum := p.written()
	testsupport.Fail(t, s.db, testsupport.Fault{Op: testsupport.Update, Table: "exports"})
	s.settle(t.Context(), &e, made{bytes: n, sum: sum}, time.Second, nil)
	if got := reread(t, s, e.ID); got.Status != models.ExportMaking || got.Problem != "" {
		t.Errorf("settled as %s %q, though nothing could be kept", got.Status, got.Problem)
	}
	if n := partsOf(t, s, e.ID); n != 0 {
		t.Errorf("%d parts kept", n)
	}
	var entries int64
	if err := s.db.Model(&models.Activity{}).Where("action = ?", ActionExported).Count(&entries).Error; err != nil {
		t.Fatal(err)
	}
	if entries != 0 {
		t.Errorf("%d trail entries kept", entries)
	}
	for _, says := range []string{
		`msg="could not keep an export as made"`, "keep the export as made: " + testsupport.ErrInjected.Error(),
		`msg="could not mark an export failed"`,
	} {
		if !strings.Contains(logged.String(), says) {
			t.Errorf("the log does not say %q:\n%s", says, logged.String())
		}
	}
}

// A making that stopped with its server, or that could not record how it
// ended, is marked failed, saying it may have been either, with its file
// deleted: elsewhere than on SQLite, one whose heartbeat has gone unheard
// for longer than stale; on SQLite, which is one server's, one asked for
// longer than stale ago that this instance is neither making nor about to
// make, and, as the server starts, every one asked for before it started.
// A request on SQLite leaves the file to the sweep.
func TestStoppedMakingsFail(t *testing.T) {
	s := service(t, 0)
	onSQLite := func(yes, no string) string {
		if db.SingleWriter(s.db) {
			return yes
		}
		return no
	}
	old := clock.Add(-stale - time.Second)
	recent := clock.Add(-time.Second)
	before := clock.Add(-time.Hour)
	making := func(heard, asked time.Time) models.Export {
		return keep(t, s, models.Export{
			Status: models.ExportMaking, StartedBy: "Sam Ortiz", HeartbeatAt: &heard, CreatedAt: asked, UpdatedAt: asked,
		})
	}
	gone, alive, asked := making(old, before), making(recent, before), making(recent, clock)
	begun, waiting := making(recent, before), making(recent, before)
	s.enqueue(begun.ID)
	s.enqueue(waiting.ID)
	if id, ok := s.next(); !ok || id != begun.ID {
		t.Fatalf("next = %d, %t", id, ok)
	}
	p := newParts(t.Context(), s.db, gone.ID, s.partSize)
	if _, err := p.Write([]byte("PK")); err != nil {
		t.Fatal(err)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	want := []struct {
		name string
		e    models.Export
		want string
	}{
		{"unheard", gone, models.ExportFailed},
		{"heard", alive, onSQLite(models.ExportFailed, models.ExportMaking)},
		{"just asked", asked, models.ExportMaking},
		{"begun here", begun, models.ExportMaking},
		{"waiting here", waiting, models.ExportMaking},
	}
	look := func(when string) {
		t.Helper()
		for _, tt := range want {
			got := reread(t, s, tt.e.ID)
			if got.Status != tt.want || (tt.want == models.ExportFailed && got.Problem != string(lost)) {
				t.Errorf("%s, the export %s is %s %q, want %s", when, tt.name, got.Status, got.Problem, tt.want)
			}
		}
	}
	if err := s.failStale(t.Context()); err != nil {
		t.Fatal(err)
	}
	look("as asked")
	left := int64(0)
	if db.SingleWriter(s.db) {
		left = 1
	}
	if n := partsOf(t, s, gone.ID); n != left {
		t.Errorf("%d parts left of the stopped export as asked, want %d", n, left)
	}
	s.startUp(t.Context())
	look("as the server starts")
	if err := s.Sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := partsOf(t, s, gone.ID); n != 0 {
		t.Errorf("%d parts left of the stopped export once swept", n)
	}
	// A making that ended without keeping what it came to, as not even its
	// failure could be written, is no longer this instance's, and the sweep
	// finds it.
	s.forget(begun.ID)
	if err := s.Sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := reread(t, s, begun.ID); got.Status != onSQLite(models.ExportFailed, models.ExportMaking) {
		t.Errorf("a making that ended is %s", got.Status)
	}
}

// A request that finds SQLite busy writing, as it is while an import
// writes, marks nothing, rather than wait, and the next marks what it
// finds; elsewhere, where a write waits only for the rows it writes, it
// marks at once.
func TestStoppedMakingsWhileSQLiteWrites(t *testing.T) {
	s := service(t, 0)
	before := clock.Add(-time.Hour)
	gone := keep(t, s, models.Export{
		Status: models.ExportMaking, StartedBy: "Sam Ortiz", HeartbeatAt: &before, CreatedAt: before, UpdatedAt: before,
	})
	release := testsupport.HoldWrite(t, s.db)
	err := s.failStale(t.Context())
	release()
	if err != nil {
		t.Fatal(err)
	}
	want := models.ExportFailed
	if db.SingleWriter(s.db) {
		want = models.ExportMaking
	}
	if got := reread(t, s, gone.ID); got.Status != want {
		t.Errorf("while the database wrote, marked %s, want %s", got.Status, want)
	}
	if err := s.failStale(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := reread(t, s, gone.ID); got.Status != models.ExportFailed {
		t.Errorf("once it was done, marked %s", got.Status)
	}
}

// Looking for the stopped makings that cannot look, or cannot mark them,
// waiting or not, or cannot find them again, says so; and the server
// starting logs it.
func TestFailMakingThatFails(t *testing.T) {
	for _, tt := range []struct {
		name  string
		op    testsupport.Op
		table string
		after int
		wait  bool
	}{
		{"look", testsupport.Query, "exports", 0, true},
		{"mark", testsupport.Update, "exports", 0, true},
		{"mark as asked", testsupport.Update, "exports", 0, false},
		{"find again", testsupport.Query, "exports", 1, true},
		{"delete", testsupport.Query, "file_parts", 0, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := service(t, 0)
			keep(t, s, models.Export{Status: models.ExportMaking, StartedBy: "Sam Ortiz"})
			testsupport.Fail(t, s.db, testsupport.Fault{Op: tt.op, Table: tt.table, After: tt.after})
			if err := s.failMaking(t.Context(), nil, nil, nil, tt.wait); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("failMaking = %v", err)
			}
			s.startUp(t.Context())
		})
	}
}

// The heartbeat says how far a making has come every beat, from another
// connection, on every engine but SQLite, where it says nothing.
func TestHeartbeat(t *testing.T) {
	s := service(t, 0)
	e := keep(t, s, models.Export{Status: models.ExportMaking, StartedBy: "Alex Rivera"})
	s.mark(e.ID, Progress{Done: 3, Total: 7})
	stop := s.heartbeat(t.Context(), e.ID)
	deadline := time.Now().Add(10 * time.Second)
	for !db.SingleWriter(s.db) {
		got := reread(t, s, e.ID)
		if got.Done == 3 && got.Total == 7 && got.HeartbeatAt != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the heartbeat never said how far: %+v", got)
		}
		time.Sleep(5 * time.Millisecond)
	}
	stop()
	if got := reread(t, s, e.ID); db.SingleWriter(s.db) && (got.Done != 0 || got.HeartbeatAt != nil) {
		t.Errorf("on SQLite the heartbeat wrote %+v", got)
	}
}

// A heartbeat that cannot be written is logged, and the making goes on.
func TestHeartbeatThatFails(t *testing.T) {
	s := service(t, 0)
	if db.SingleWriter(s.db) {
		t.Skip("SQLite has no heartbeat")
	}
	e := keep(t, s, models.Export{Status: models.ExportMaking, StartedBy: "Alex Rivera"})
	testsupport.Fail(t, s.db, testsupport.Fault{Op: testsupport.Update, Table: "exports"})
	stop := s.heartbeat(t.Context(), e.ID)
	time.Sleep(30 * time.Millisecond)
	stop()
}

// The view of an export being made here is how far it has come, from
// memory; and a file is refused while it is being made, once it failed and
// once its day is over.
func TestViewAndFile(t *testing.T) {
	s := service(t, 0)
	making := keep(t, s, models.Export{Status: models.ExportMaking, StartedBy: "Alex Rivera"})
	s.mark(making.ID, Progress{Done: 5, Total: 9})
	got, err := s.One(t.Context(), making.ID)
	if err != nil || got.Done != 5 || got.Total != 9 {
		t.Fatalf("One = %+v, %v", got, err)
	}
	s.forget(making.ID)
	past := clock.Add(-time.Minute)
	for _, tt := range []struct {
		name string
		e    models.Export
		want string
	}{
		{"making", making, "This export is still being made. Download it once it is made."},
		{"failed", models.Export{Status: models.ExportFailed}, "This export could not be made. Start another."},
		{"expired", models.Export{Status: models.ExportMade, ExpiresAt: &past},
			"This export has expired, and its file is deleted. Start another."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.file(t.Context(), &tt.e)
			e, ok := apierr.As(err)
			if !ok || e.Code != apierr.CodeConflict || e.Message != tt.want {
				t.Errorf("file = %v", err)
			}
		})
	}
}

// Listing and finding exports whose stopped fellows cannot be looked for,
// or that cannot be read, say so.
func TestListAndOneThatFail(t *testing.T) {
	list := func(ctx context.Context, s *Service, _ uint64) error {
		_, err := s.List(ctx)
		return err
	}
	one := func(ctx context.Context, s *Service, id uint64) error {
		_, err := s.One(ctx, id)
		return err
	}
	for _, tt := range []struct {
		name  string
		call  func(context.Context, *Service, uint64) error
		after int
	}{
		{"list, looking for the stopped", list, 0},
		{"list, reading those being made", list, 1},
		{"list, reading the rest", list, 2},
		{"one, looking for the stopped", one, 0},
		{"one, reading it", one, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := service(t, 0)
			e := keep(t, s, models.Export{Status: models.ExportMade, StartedBy: "Alex Rivera"})
			testsupport.Fail(t, s.db, testsupport.Fault{Op: testsupport.Query, Table: "exports", After: tt.after})
			if err := tt.call(t.Context(), s, e.ID); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("= %v", err)
			}
		})
	}
}

// Asking for an export whose stopped fellows cannot be looked for, or
// whose fellows being made cannot be looked for, before it is kept or
// after, or that cannot be kept, says so.
func TestAskingThatFails(t *testing.T) {
	for _, tt := range []struct {
		name  string
		op    testsupport.Op
		table string
		after int
	}{
		{"look for the stopped", testsupport.Query, "exports", 0},
		{"look", testsupport.Query, "exports", 1},
		{"keep", testsupport.Create, "exports", 0},
		{"look again", testsupport.Query, "exports", 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := service(t, 0)
			testsupport.Fail(t, s.db, testsupport.Fault{Op: tt.op, Table: tt.table, After: tt.after})
			if _, err := s.Everything(t.Context(), staffActor(), utils.English); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("Everything = %v", err)
			}
		})
	}
}

// A making whose row cannot be read, or that is no longer being made, is
// let be; one of a kind there is not fails; one whose file cannot be ended
// fails.
func TestBuildThatCannotGoOn(t *testing.T) {
	s := service(t, 0)
	s.build(t.Context(), 404)
	done := keep(t, s, models.Export{Status: models.ExportMade, StartedBy: "Alex Rivera"})
	s.build(t.Context(), done.ID)
	if got := reread(t, s, done.ID); got.Status != models.ExportMade {
		t.Errorf("an export made was made again: %s", got.Status)
	}
	odd := keep(t, s, models.Export{Kind: "odd", Status: models.ExportMaking, StartedBy: "Alex Rivera"})
	s.build(t.Context(), odd.ID)
	if got := reread(t, s, odd.ID); got.Status != models.ExportFailed {
		t.Errorf("an export of a kind there is not is %s", got.Status)
	}
	if _, err := s.write(t.Context(), &models.Export{ID: 77, Kind: models.ExportEverything}); err != nil {
		t.Fatal(err)
	}
	broken := keep(t, s, models.Export{Status: models.ExportMaking, StartedBy: "Alex Rivera"})
	testsupport.Fail(t, s.db, testsupport.Fault{Op: testsupport.Create, Table: "file_parts"})
	s.build(t.Context(), broken.ID)
	if got := reread(t, s, broken.ID); got.Status != models.ExportFailed {
		t.Errorf("an export whose file could not be kept is %s", got.Status)
	}
}

// A maker that fails fails the export, and a ZIP whose end cannot be
// written does too: its last part, kept as the file is closed, or, with
// parts smaller than what the ZIP writes as it ends, a part kept as it
// ends.
func TestWriteThatFails(t *testing.T) {
	s := service(t, 0)
	e := models.Export{ID: 5, Kind: "broken"}
	sentinel := errors.New("broken")
	broken := func(context.Context, *models.Export, *zip.Writer, *meter) error { return sentinel }
	if _, err := s.writeWith(t.Context(), &e, broken); !errors.Is(err, sentinel) {
		t.Errorf("write = %v", err)
	}
	half := func(_ context.Context, _ *models.Export, z *zip.Writer, _ *meter) error {
		_, err := z.Create("a")
		return err
	}
	for _, tt := range []struct {
		name string
		size int
		says string
	}{
		{"the last part", 0, "keep part 0 of the export: "},
		{"a part as the ZIP ends", 64, "end the export's file: keep part 0 of the export: "},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := service(t, tt.size)
			testsupport.Fail(t, s.db, testsupport.Fault{Op: testsupport.Create, Table: "file_parts"})
			_, err := s.writeWith(t.Context(), &e, half)
			if !errors.Is(err, testsupport.ErrInjected) || !strings.HasPrefix(err.Error(), tt.says) {
				t.Errorf("write = %v", err)
			}
		})
	}
}

// staffActor is somebody asking for an export.
func staffActor() audit.Actor { return audit.Staff(3, "Alex Rivera") }

// The sweep marks expired an export made more than a day ago, which stays
// listed so, and deletes its file once a download begun within the day has
// had its time to end; it deletes what is left of a failed one's; and one
// made within the day keeps its file.
func TestSweep(t *testing.T) {
	s := service(t, 0)
	gone, past, later := clock.Add(-DownloadTime), clock.Add(-time.Minute), clock.Add(time.Hour)
	file := func(id uint64) {
		p := newParts(t.Context(), s.db, id, s.partSize)
		if _, err := p.Write([]byte("PK")); err != nil {
			t.Fatal(err)
		}
		if err := p.Close(); err != nil {
			t.Fatal(err)
		}
	}
	old := keep(t, s, models.Export{Status: models.ExportMade, StartedBy: "Sam Ortiz", ExpiresAt: &gone})
	ending := keep(t, s, models.Export{Status: models.ExportMade, StartedBy: "Sam Ortiz", ExpiresAt: &past})
	kept := keep(t, s, models.Export{Status: models.ExportMade, StartedBy: "Sam Ortiz", ExpiresAt: &later})
	broken := keep(t, s, models.Export{Status: models.ExportFailed, StartedBy: "Sam Ortiz"})
	for _, id := range []uint64{old.ID, ending.ID, kept.ID, broken.ID} {
		file(id)
	}
	if err := s.Sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		e      models.Export
		status string
		parts  int64
	}{
		{old, models.ExportExpired, 0},
		{ending, models.ExportExpired, 1},
		{kept, models.ExportMade, 1},
		{broken, models.ExportFailed, 0},
	} {
		if got := reread(t, s, tt.e.ID); got.Status != tt.status || partsOf(t, s, tt.e.ID) != tt.parts {
			t.Errorf("export %d is %s with %d parts, want %s with %d", tt.e.ID, got.Status, partsOf(t, s, tt.e.ID),
				tt.status, tt.parts)
		}
	}
	if err := s.Sweep(t.Context()); err != nil {
		t.Fatalf("a second sweep = %v", err)
	}
}

// A sweep that cannot look, mark or delete says so.
func TestSweepThatFails(t *testing.T) {
	for _, tt := range []struct {
		name  string
		op    testsupport.Op
		table string
		after int
	}{
		{"stale", testsupport.Query, "exports", 0},
		{"find", testsupport.Query, "exports", 1},
		{"mark", testsupport.Update, "exports", 0},
		{"left", testsupport.Query, "file_parts", 0},
		{"delete", testsupport.Delete, "file_parts", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := service(t, 0)
			past := clock.Add(-DownloadTime)
			e := keep(t, s, models.Export{Status: models.ExportMade, StartedBy: "Sam Ortiz", ExpiresAt: &past})
			p := newParts(t.Context(), s.db, e.ID, s.partSize)
			if _, err := p.Write([]byte("PK")); err != nil {
				t.Fatal(err)
			}
			if err := p.Close(); err != nil {
				t.Fatal(err)
			}
			// The sweep looks for stopped makings first.
			testsupport.Fail(t, s.db, testsupport.Fault{Op: tt.op, Table: tt.table, After: tt.after})
			if err := s.Sweep(t.Context()); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("Sweep = %v", err)
			}
		})
	}
}

// Left to itself, the service keeps parts of 4 MiB, says a heartbeat
// every two seconds, and keeps the time in UTC; a time zone it does not
// know is UTC.
func TestDefaults(t *testing.T) {
	v := settings.FromConfig(config.Config{})
	v.General.TimeZone = "Nowhere/Atlantis"
	s := New(testsupport.OpenDB(t), values{v}, Sources{}, Options{}, testsupport.Logger())
	if s.partSize != models.FilePartSize || s.beat != beat || s.zone() != time.UTC {
		t.Errorf("parts of %d, beat %v, zone %v", s.partSize, s.beat, s.zone())
	}
	if d := time.Since(s.now()); d < 0 || d > time.Minute {
		t.Errorf("the clock says %v", s.now())
	}
}

// A download whose file's first part is gone, or cannot be read, or that
// the trail cannot record, or the export cannot count, is refused, saying
// why, and is neither in the trail nor counted.
func TestDownloadThatFails(t *testing.T) {
	for _, tt := range []struct {
		name  string
		kept  bool
		fault *testsupport.Fault
		want  error
	}{
		{"the first part gone", false, nil, errPartGone},
		{"the first part unread", true, &testsupport.Fault{Op: testsupport.Query, Table: "file_parts"},
			testsupport.ErrInjected},
		{"the trail", true, &testsupport.Fault{Op: testsupport.Create, Table: "activity"}, testsupport.ErrInjected},
		{"the count", true, &testsupport.Fault{Op: testsupport.Update, Table: "exports"}, testsupport.ErrInjected},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := service(t, 0)
			later := clock.Add(time.Hour)
			e := keep(t, s, models.Export{
				Status: models.ExportMade, StartedBy: "Sam Ortiz", ExpiresAt: &later, ByteCount: 2,
			})
			if tt.kept {
				p := newParts(t.Context(), s.db, e.ID, s.partSize)
				if _, err := p.Write([]byte("PK")); err != nil {
					t.Fatal(err)
				}
				if err := p.Close(); err != nil {
					t.Fatal(err)
				}
			}
			if tt.fault != nil {
				testsupport.Fail(t, s.db, *tt.fault)
			}
			if _, err := s.Download(t.Context(), audit.Staff(3, "Alex Rivera"), e.ID); !errors.Is(err, tt.want) {
				t.Errorf("Download = %v", err)
			}
			var said int64
			if err := s.db.Model(&models.Activity{}).Where("action = ?", ActionDownloaded).Count(&said).
				Error; err != nil {
				t.Fatal(err)
			}
			if got := reread(t, s, e.ID); said != 0 || got.Downloads != 0 {
				t.Errorf("%d in the trail, counted %d", said, got.Downloads)
			}
		})
	}
}
