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

package projects_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/projects"
	"github.com/billcycle/billcycle/testsupport"
)

// newYork is a time on a day where the business is.
func newYork(t *testing.T, day string, hour, minute int) time.Time {
	t.Helper()
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	d, err := time.ParseInLocation(time.DateOnly, day, ny)
	if err != nil {
		t.Fatal(err)
	}
	return d.Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
}

// lastRun is how the milestones' run last went, and false when it has not
// been recorded.
func (w *world) lastRun(t *testing.T) (models.JobRun, bool) {
	t.Helper()
	r, ok, err := w.jobs.Last(t.Context(), jobs.Milestones)
	if err != nil {
		t.Fatal(err)
	}
	return r, ok
}

// lookAt makes a look of the milestones' worker at the time given.
func (w *world) lookAt(t *testing.T, at time.Time) {
	t.Helper()
	w.clock = at
	w.svc.LookForMilestones(t.Context())
}

// The run drafts each dated milestone on its day, from six where the
// business is, as BillCycle, and records the pass; before six only those of
// a day gone by. It drafts each once: a milestone whose draft was deleted
// waits for staff, and a server down for weeks drafts what fell due while it
// was.
func TestTheMilestonesRun(t *testing.T) {
	w := newWorld(t)
	p, ms := w.dashboard(t)
	w.lookAt(t, newYork(t, "2026-12-15", 5, 59))
	if got := w.statuses(t, p.ID); !slices.Equal(got, []string{"scheduled", "scheduled", "pending"}) {
		t.Fatalf("before six %q", got)
	}
	if _, ok := w.lastRun(t); ok {
		t.Fatal("a pass that drafted nothing before six was recorded")
	}

	w.lookAt(t, newYork(t, "2026-12-15", 6, 0))
	if got := w.statuses(t, p.ID); !slices.Equal(got, []string{"drafted", "scheduled", "pending"}) {
		t.Fatalf("at six %q", got)
	}
	if r, ok := w.lastRun(t); !ok || r.LastCount != 1 || r.FailingSince != nil {
		t.Fatalf("the pass recorded %+v", r)
	}
	one := w.get(t, p.ID)
	if len(one.Invoices) != 1 || one.Invoices[0].CreatedBy != "BillCycle" {
		t.Fatalf("drafted %+v", one.Invoices)
	}
	e := w.entries(t)
	if last := e[len(e)-1]; last.ActorKind != models.ActorSystem || !strings.Contains(last.Details, `"milestone":"Design"`) {
		t.Errorf("recorded %+v", last)
	}

	w.lookAt(t, newYork(t, "2026-12-15", 6, 1))
	if r, _ := w.lastRun(t); !r.LastRunAt.Equal(newYork(t, "2026-12-15", 6, 0)) {
		t.Errorf("a later pass that drafted nothing was recorded at %v", r.LastRunAt)
	}
	if err := w.invoices.Delete(t.Context(), w.as("sam"), one.Invoices[0].ID); err != nil {
		t.Fatal(err)
	}
	w.lookAt(t, newYork(t, "2026-12-15", 9, 0))
	w.lookAt(t, newYork(t, "2026-12-16", 6, 0))
	if got := w.statuses(t, p.ID); !slices.Equal(got, []string{"scheduled", "scheduled", "pending"}) {
		t.Fatalf("once its draft was deleted %q", got)
	}

	w.lookAt(t, newYork(t, "2027-01-20", 9, 0))
	if got := w.statuses(t, p.ID); !slices.Equal(got, []string{"scheduled", "drafted", "pending"}) {
		t.Fatalf("after weeks down %q", got)
	}
	if _, err := w.svc.InvoiceMilestone(t.Context(), w.as("sam"), p.ID, ms[0].ID); err != nil {
		t.Fatalf("by hand, once the run passed it by: %v", err)
	}
}

// At the time Settings › Server sets, a milestone is drafted on its day, and
// once, whatever happens to that time since: moved to later that day, the run
// does not go through the day again; moved to before a look that caught up
// the day before, it goes through its own all the same.
func TestTheMilestonesRunAtTheTimeSet(t *testing.T) {
	w := newWorld(t)
	p, ms := w.dashboard(t)
	due := func(id uint64, day string) {
		t.Helper()
		if err := w.db.Model(&models.ProjectMilestone{}).Where("id = ?", id).Update("due_on", day).Error; err != nil {
			t.Fatal(err)
		}
	}
	due(ms[1].ID, "2026-12-17")
	set := func(at string) { w.rules.v.Server.MilestonesAt = at }

	set("00:00")
	w.lookAt(t, newYork(t, "2026-12-14", 23, 59))
	if got := w.statuses(t, p.ID); !slices.Equal(got, []string{"scheduled", "scheduled", "pending"}) {
		t.Fatalf("the day before %q", got)
	}
	w.lookAt(t, newYork(t, "2026-12-15", 0, 0))
	if got := w.statuses(t, p.ID); !slices.Equal(got, []string{"drafted", "scheduled", "pending"}) {
		t.Fatalf("as the day began %q", got)
	}
	if r, _ := w.lastRun(t); r.DoneThrough != "2026-12-15" || r.LastCount != 1 {
		t.Fatalf("the pass recorded %+v", r)
	}

	if err := w.invoices.Delete(t.Context(), w.as("sam"), w.get(t, p.ID).Invoices[0].ID); err != nil {
		t.Fatal(err)
	}
	set("18:30")
	w.lookAt(t, newYork(t, "2026-12-15", 9, 0))
	w.lookAt(t, newYork(t, "2026-12-15", 18, 30))
	if got := w.statuses(t, p.ID); !slices.Equal(got, []string{"scheduled", "scheduled", "pending"}) {
		t.Fatalf("its time moved to later that day %q", got)
	}

	// Down on the 16th, the server catches it up at three in the morning of
	// the 17th; then the time is moved to two.
	due(ms[0].ID, "2026-12-16")
	w.lookAt(t, newYork(t, "2026-12-17", 3, 0))
	if got := w.statuses(t, p.ID); !slices.Equal(got, []string{"drafted", "scheduled", "pending"}) {
		t.Fatalf("caught up %q", got)
	}
	set("02:00")
	w.lookAt(t, newYork(t, "2026-12-17", 3, 1))
	if got := w.statuses(t, p.ID); !slices.Equal(got, []string{"drafted", "drafted", "pending"}) {
		t.Fatalf("its time moved to before the look that caught up %q", got)
	}
}

// The day is the business's: at three in the morning in New York the run
// drafts nothing of the day it is already in London.
func TestTheMilestonesRunGoesByTheBusinessesDay(t *testing.T) {
	w := newWorld(t)
	p, _ := w.dashboard(t)
	w.lookAt(t, time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC))
	if got := w.statuses(t, p.ID); !slices.Equal(got, []string{"scheduled", "scheduled", "pending"}) {
		t.Fatalf("drafted %q", got)
	}
}

// A milestone the run cannot draft, its customer archived, is left for staff
// without trouble; the pass is recorded as it went.
func TestTheMilestonesRunLeavesWhatItCannotDraft(t *testing.T) {
	w := newWorld(t)
	p, _ := w.dashboard(t)
	if err := w.db.Model(&models.Customer{}).Where("id = ?", *p.CustomerID).Update("archived_at", now).
		Error; err != nil {
		t.Fatal(err)
	}
	w.lookAt(t, newYork(t, "2026-12-15", 6, 0))
	if got := w.statuses(t, p.ID); !slices.Equal(got, []string{"scheduled", "scheduled", "pending"}) {
		t.Fatalf("drafted %q", got)
	}
	if r, ok := w.lastRun(t); !ok || r.FailingSince != nil || r.LastCount != 0 {
		t.Errorf("recorded %+v", r)
	}
}

// Trouble is recorded, and the days of the pass that met it are gone
// through again once the run is past it; without knowing how the run last
// went, nothing is drafted, and a stopped worker records nothing.
func TestTheMilestonesRunInTrouble(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"finding them", testsupport.Fault{Op: testsupport.Query, Table: "project_milestones"},
			"find the milestones due"},
		{"drafting one", testsupport.Fault{Op: testsupport.Create, Table: "invoices"}, "draft milestone"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			p, _ := w.dashboard(t)
			w.lookAt(t, newYork(t, "2026-12-14", 6, 0))
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				w.lookAt(t, newYork(t, "2026-12-15", 6, 0))
			})
			r, _ := w.lastRun(t)
			if r.FailingSince == nil || !strings.Contains(r.Problem, tt.says) {
				t.Fatalf("recorded %+v", r)
			}
			w.lookAt(t, newYork(t, "2026-12-15", 6, 1))
			if got := w.statuses(t, p.ID); !slices.Equal(got, []string{"drafted", "scheduled", "pending"}) {
				t.Fatalf("once past the trouble %q", got)
			}
			if r, _ := w.lastRun(t); r.FailingSince != nil || r.LastCount != 1 {
				t.Errorf("recorded once past it %+v", r)
			}
		})
	}

	t.Run("since its first pass", func(t *testing.T) {
		w := newWorld(t)
		p, _ := w.dashboard(t)
		t.Run("failing", func(t *testing.T) {
			testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "project_milestones"})
			w.lookAt(t, newYork(t, "2026-12-15", 6, 0))
		})
		// The server was down until the 17th.
		w.lookAt(t, newYork(t, "2026-12-17", 9, 0))
		if got := w.statuses(t, p.ID); !slices.Equal(got, []string{"drafted", "scheduled", "pending"}) {
			t.Fatalf("once past the trouble %q", got)
		}
	})

	t.Run("not knowing how it last went", func(t *testing.T) {
		w := newWorld(t)
		p, _ := w.dashboard(t)
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "job_runs"})
		w.lookAt(t, newYork(t, "2026-12-15", 6, 0))
		if got := w.statuses(t, p.ID); !slices.Equal(got, []string{"scheduled", "scheduled", "pending"}) {
			t.Fatalf("drafted %q", got)
		}
	})

	t.Run("stopped", func(t *testing.T) {
		w := newWorld(t)
		p, _ := w.dashboard(t)
		w.clock = newYork(t, "2026-12-15", 6, 0)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		w.svc.RunMilestones(ctx)
		if got := w.statuses(t, p.ID); !slices.Equal(got, []string{"scheduled", "scheduled", "pending"}) {
			t.Fatalf("drafted %q", got)
		}
		if _, ok := w.lastRun(t); ok {
			t.Fatal("a stopped look was recorded")
		}

		// Stopped as it looks, between reading how the run last went and
		// drafting.
		ctx, cancel = context.WithCancel(t.Context())
		defer cancel()
		svc := projects.New(w.db, w.rules, projects.Options{
			Now: func() time.Time { return w.clock }, Invoices: w.invoices, Runs: stopping{Runs: w.jobs, stop: cancel},
		}, testsupport.Logger())
		svc.LookForMilestones(ctx)
		if got := w.statuses(t, p.ID); !slices.Equal(got, []string{"scheduled", "scheduled", "pending"}) {
			t.Fatalf("drafted %q", got)
		}
		if _, ok := w.lastRun(t); ok {
			t.Fatal("a look stopped as it went was recorded")
		}
	})
}

// imported says the day of the last import, as imports.Service does, or
// what went wrong reading it; stop, when set, stops the worker as it is
// read.
type imported struct {
	on   string
	err  error
	stop context.CancelFunc
}

func (i imported) LastImportedOn(context.Context) (string, error) {
	if i.stop != nil {
		i.stop()
	}
	return i.on, i.err
}

// afterAnImport is the world's service, its run asking imports for the
// day of the last import.
func (w *world) afterAnImport(imports projects.Imports) *projects.Service {
	return projects.New(w.db, w.rules, projects.Options{
		Now: func() time.Time { return w.clock }, Invoices: w.invoices, Runs: w.jobs, Imports: imports,
	}, testsupport.Logger())
}

// An import's milestones were billed where they came from until the day of
// the import: once the run last went on December 14, with the server down
// since, it drafts none dated before the last import's day, and drafts one
// dated on or after that day on its day. A day before the run last went
// changes nothing.
func TestTheMilestonesRunAfterAnImport(t *testing.T) {
	tests := []struct {
		name string
		on   string
		at   time.Time
		want []string
	}{
		{"before the import's day", "2026-12-20", newYork(t, "2026-12-21", 9, 0),
			[]string{"scheduled", "scheduled", "pending"}},
		{"on its day after it", "2026-12-20", newYork(t, "2027-01-15", 6, 0),
			[]string{"scheduled", "drafted", "pending"}},
		{"on the import's day", "2026-12-15", newYork(t, "2026-12-21", 9, 0),
			[]string{"drafted", "scheduled", "pending"}},
		{"an import before the run last went", "2026-11-02", newYork(t, "2026-12-21", 9, 0),
			[]string{"drafted", "scheduled", "pending"}},
		{"no import", "", newYork(t, "2026-12-21", 9, 0), []string{"drafted", "scheduled", "pending"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			p, _ := w.dashboard(t)
			w.lookAt(t, newYork(t, "2026-12-14", 6, 0))
			w.svc = w.afterAnImport(imported{on: tt.on})
			w.lookAt(t, tt.at)
			if got := w.statuses(t, p.ID); !slices.Equal(got, tt.want) {
				t.Errorf("drafted %q, want %q", got, tt.want)
			}
		})
	}

	// Without the import's day nothing is drafted, and nothing recorded; nor
	// by a worker stopped as it reads it.
	for _, tt := range []struct {
		name string
		stop bool
	}{{"not knowing the import's day", false}, {"stopped", true}} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			p, _ := w.dashboard(t)
			w.lookAt(t, newYork(t, "2026-12-14", 6, 0))
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			reads := imported{err: errors.New("the database is not answering")}
			if tt.stop {
				reads = imported{err: context.Canceled, stop: cancel}
			}
			w.clock = newYork(t, "2026-12-21", 9, 0)
			w.afterAnImport(reads).LookForMilestones(ctx)
			if got := w.statuses(t, p.ID); !slices.Equal(got, []string{"scheduled", "scheduled", "pending"}) {
				t.Fatalf("drafted %q", got)
			}
			if r, _ := w.lastRun(t); !r.LastRunAt.Equal(newYork(t, "2026-12-14", 6, 0)) || r.FailingSince != nil {
				t.Errorf("recorded %+v", r)
			}
		})
	}
}

// stopping is a record of runs that stops the worker as it is read.
type stopping struct {
	projects.Runs
	stop context.CancelFunc
}

func (s stopping) Last(ctx context.Context, name string) (models.JobRun, bool, error) {
	s.stop()
	return models.JobRun{}, false, nil
}
