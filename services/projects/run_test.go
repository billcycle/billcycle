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

// stopping is a record of runs that stops the worker as it is read.
type stopping struct {
	projects.Runs
	stop context.CancelFunc
}

func (s stopping) Last(ctx context.Context, name string) (models.JobRun, bool, error) {
	s.stop()
	return models.JobRun{}, false, nil
}
