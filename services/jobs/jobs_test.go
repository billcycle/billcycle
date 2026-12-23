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

package jobs_test

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/testsupport"
)

func openDB(t *testing.T) *gorm.DB {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	return gdb
}

// clock is a time the test moves, in whole seconds, which every engine keeps
// as given.
type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

func lastRun(t *testing.T, r *jobs.Runs, name string) models.JobRun {
	t.Helper()
	all, err := r.All(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	run, ok := all[name]
	if !ok {
		t.Fatalf("no run recorded for %s: %v", name, all)
	}
	return run
}

func TestARunEndsTroubleOnlyByGettingPastIt(t *testing.T) {
	gdb := openDB(t)
	start := time.Date(2026, 12, 7, 9, 40, 0, 0, time.UTC)
	c := &clock{at: start}
	r := jobs.New(gdb, jobs.Options{Now: c.now}, testsupport.Logger())
	at := func(minutes int) time.Time { return start.Add(time.Duration(minutes) * time.Minute) }

	steps := []struct {
		name    string
		minute  int
		run     func()
		since   *time.Time
		problem string
	}{
		{"nothing to do", 0, func() { r.Idle(t.Context(), jobs.Mail) }, nil, ""},
		{"the server is down", 1, func() { r.Failed(t.Context(), jobs.Mail, errors.New("dial tcp: connection refused")) },
			new(at(1)), "dial tcp: connection refused"},
		{"nothing due between tries", 2, func() { r.Idle(t.Context(), jobs.Mail) },
			new(at(1)), "dial tcp: connection refused"},
		{"still down at the next try", 6, func() { r.Failed(t.Context(), jobs.Mail, errors.New("i/o timeout")) },
			new(at(1)), "i/o timeout"},
		{"the server takes it", 11, func() { r.Done(t.Context(), jobs.Mail) }, nil, ""},
	}
	for _, s := range steps {
		t.Run(s.name, func(t *testing.T) {
			c.at = at(s.minute)
			s.run()
			got := lastRun(t, r, jobs.Mail)
			if !got.LastRunAt.Equal(at(s.minute)) {
				t.Errorf("last run %v, want %v", got.LastRunAt, at(s.minute))
			}
			switch {
			case s.since == nil && got.FailingSince != nil:
				t.Errorf("failing since %v, want not failing", got.FailingSince)
			case s.since != nil && (got.FailingSince == nil || !got.FailingSince.Equal(*s.since)):
				t.Errorf("failing since %v, want %v", got.FailingSince, *s.since)
			}
			if got.Problem != s.problem {
				t.Errorf("problem %q, want %q", got.Problem, s.problem)
			}
		})
	}
}

// A worker that counts what it does keeps the count of its last run that did
// its work, which ends any trouble as Done does; a run that meets trouble
// keeps the count of the one before. Last reads the worker's run, and says
// when there is none.
func TestACountedRun(t *testing.T) {
	gdb := openDB(t)
	c := &clock{at: time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)}
	r := jobs.New(gdb, jobs.Options{Now: c.now}, testsupport.Logger())
	if _, ok, err := r.Last(t.Context(), jobs.Reminders); ok || err != nil {
		t.Fatalf("Last before any run = %v, %v; want none", ok, err)
	}

	r.Failed(t.Context(), jobs.Reminders, errors.New("database is locked"))
	c.at = c.at.Add(time.Minute)
	r.Counted(t.Context(), jobs.Reminders, 3)
	got, ok, err := r.Last(t.Context(), jobs.Reminders)
	if err != nil || !ok || got.LastCount != 3 || got.FailingSince != nil || got.Problem != "" || !got.LastRunAt.Equal(c.at) {
		t.Fatalf("Last after a counted run = %+v, %v, %v", got, ok, err)
	}
	c.at = c.at.Add(24 * time.Hour)
	r.Failed(t.Context(), jobs.Reminders, errors.New("database is locked"))
	if got := lastRun(t, r, jobs.Reminders); got.LastCount != 3 || got.FailingSince == nil {
		t.Errorf("after trouble %+v, want the count before kept, and the trouble", got)
	}
	c.at = c.at.Add(time.Minute)
	r.Counted(t.Context(), jobs.Reminders, 0)
	if got := lastRun(t, r, jobs.Reminders); got.LastCount != 0 || got.FailingSince != nil {
		t.Errorf("after a run with nothing to count %+v", got)
	}

	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: "job_runs"})
	if _, _, err := r.Last(t.Context(), jobs.Reminders); !errors.Is(err, testsupport.ErrInjected) ||
		!strings.Contains(err.Error(), "reminders worker's last run") {
		t.Errorf("Last that cannot read = %v", err)
	}
}

// A worker that runs once a day keeps the day whose work is done, with how
// many things it did, and is out of trouble then. A run that fails does no
// day's, one that looks takes none back, and neither does one through an
// earlier day.
func TestADaysRun(t *testing.T) {
	c := &clock{at: time.Date(2026, 12, 8, 7, 0, 30, 0, time.UTC)}
	runs := jobs.New(openDB(t), jobs.Options{Now: c.now}, testsupport.Logger())
	ctx := t.Context()
	last := func() models.JobRun {
		t.Helper()
		r, _, err := runs.Last(ctx, jobs.Reminders)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if last().Did("2026-12-08") {
		t.Fatal("a day is done before any run")
	}
	runs.Failed(ctx, jobs.Reminders, errors.New("the database went away"))
	if r := last(); r.DoneThrough != "" || r.Did("2026-12-08") {
		t.Fatalf("a run that failed did %q", r.DoneThrough)
	}
	c.at = c.at.Add(time.Minute)
	runs.Went(ctx, jobs.Reminders, "2026-12-08", 3)
	r := last()
	if r.DoneThrough != "2026-12-08" || r.LastCount != 3 || r.FailingSince != nil || r.Problem != "" ||
		!r.LastRunAt.Equal(c.at) {
		t.Fatalf("the day's run recorded %+v", r)
	}
	if !r.Did("2026-12-07") || !r.Did("2026-12-08") || r.Did("2026-12-09") {
		t.Errorf("days done: the 7th %t, the 8th %t, the 9th %t", r.Did("2026-12-07"), r.Did("2026-12-08"), r.Did("2026-12-09"))
	}
	runs.Went(ctx, jobs.Reminders, "2026-12-07", 1)
	if r := last(); r.DoneThrough != "2026-12-08" || r.LastCount != 1 {
		t.Errorf("a run through an earlier day recorded %+v", r)
	}
	runs.Failed(ctx, jobs.Reminders, errors.New("the database went away"))
	if r := last(); r.DoneThrough != "2026-12-08" || r.Did("2026-12-08") {
		t.Errorf("a run that failed after it recorded %+v", r)
	}
	runs.Went(ctx, jobs.Reminders, "2026-12-09", 0)
	if r := last(); !r.Did("2026-12-09") {
		t.Errorf("the next day's run recorded %+v", r)
	}
}

func TestAnotherInstanceRecordsOverTheSameRow(t *testing.T) {
	gdb := openDB(t)
	c := &clock{at: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	first := jobs.New(gdb, jobs.Options{Now: c.now}, testsupport.Logger())
	first.Failed(t.Context(), jobs.Cleanup, errors.New("database is locked"))

	// A second instance has not made the row itself, and finds it made.
	c.at = c.at.Add(time.Hour)
	second := jobs.New(gdb, jobs.Options{Now: c.now}, testsupport.Logger())
	second.Done(t.Context(), jobs.Cleanup)

	all, err := second.All(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got, ok := all[jobs.Cleanup]
	if len(all) != 1 || !ok || !got.LastRunAt.Equal(c.at) || got.FailingSince != nil || got.Problem != "" {
		t.Fatalf("runs = %+v, want one clean-up run at %v, not failing", all, c.at)
	}
}

func TestAProblemIsKeptToAThousandBytesOfWholeCharacters(t *testing.T) {
	gdb := openDB(t)
	r := jobs.New(gdb, jobs.Options{}, testsupport.Logger())
	// The 1000th byte is the first of "é"'s two, which is not cut in half.
	r.Failed(t.Context(), jobs.Mail, errors.New(strings.Repeat("a", 999)+"é and more"))
	if got := lastRun(t, r, jobs.Mail).Problem; got != strings.Repeat("a", 999) {
		t.Fatalf("problem kept as %d bytes ending %q, want the 999 a's", len(got), got[max(0, len(got)-3):])
	}
}

// logTo is a logger writing to b, as text, for a test to read what was logged.
func logTo(b *bytes.Buffer) *slog.Logger { return slog.New(slog.NewTextHandler(b, nil)) }

// A run that cannot be recorded is logged, and the work goes on: the page then
// shows the last run that was.
func TestARunThatCannotBeRecordedIsLogged(t *testing.T) {
	gdb := openDB(t)
	var logged bytes.Buffer
	c := &clock{at: time.Date(2026, 12, 7, 11, 0, 0, 0, time.UTC)}
	r := jobs.New(gdb, jobs.Options{Now: c.now}, logTo(&logged))
	r.Done(t.Context(), jobs.Cleanup)

	c.at = c.at.Add(time.Hour)
	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Update, Table: "job_runs"})
	r.Failed(t.Context(), jobs.Cleanup, errors.New("database is locked"))

	for _, want := range []string{"level=WARN", `msg="could not record a worker's run; Settings › Server shows the one before it"`,
		"component=jobs", "worker=cleanup", `error="` + testsupport.ErrInjected.Error() + `"`} {
		if !strings.Contains(logged.String(), want) {
			t.Fatalf("logged %q, want %s in it", logged.String(), want)
		}
	}
	got := lastRun(t, r, jobs.Cleanup)
	if !got.LastRunAt.Equal(c.at.Add(-time.Hour)) || got.FailingSince != nil || got.Problem != "" {
		t.Fatalf("run %+v, want the clean run before", got)
	}
}

// A worker's row that cannot be made is tried again at its next run, rather
// than taken as made: otherwise every run after would update a row that is
// not there, and Settings › Server would never show the worker.
func TestARowThatCannotBeMadeIsMadeAtTheNextRun(t *testing.T) {
	gdb := openDB(t)
	var logged bytes.Buffer
	c := &clock{at: time.Date(2026, 12, 7, 11, 0, 0, 0, time.UTC)}
	r := jobs.New(gdb, jobs.Options{Now: c.now}, logTo(&logged))

	t.Run("the database refuses the row", func(t *testing.T) {
		testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Create, Table: "job_runs"})
		r.Idle(t.Context(), jobs.Mail)
	})
	if want := "make the row for the mail worker: " + testsupport.ErrInjected.Error(); !strings.Contains(logged.String(), want) {
		t.Fatalf("logged %q, want %q in it", logged.String(), want)
	}
	if all, err := r.All(t.Context()); err != nil || len(all) != 0 {
		t.Fatalf("runs %v (%v), want none", all, err)
	}

	c.at = c.at.Add(10 * time.Second)
	r.Idle(t.Context(), jobs.Mail)
	if got := lastRun(t, r, jobs.Mail); !got.LastRunAt.Equal(c.at) {
		t.Fatalf("run %+v, want one at %v", got, c.at)
	}
}
