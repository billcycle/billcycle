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

package projects

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/jobs"
)

const (
	// RunHour is the hour the day's dated milestones are drafted, where the
	// business is: with the subscriptions' runs, so that the morning's
	// drafts are waiting for whoever sends them when the day starts.
	RunHour = 6
	// RunEvery is how often the worker looks for milestones to draft: the
	// day's at the run hour, give or take this, and those of the days a
	// server was down as soon as it is back.
	RunEvery = time.Minute
	// RunDaily is how often the run is recorded, at the run hour, as
	// Settings › Server lists the worker and says when it is late.
	RunDaily = 24 * time.Hour
)

// Runs records how each pass of the milestones' run went (services/jobs),
// and says how the last went, whose day the next pass starts after.
type Runs interface {
	Counted(ctx context.Context, name string, n int)
	Failed(ctx context.Context, name string, problem error)
	Last(ctx context.Context, name string) (models.JobRun, bool, error)
}

// Imports says the day the last import still standing was imported on,
// where the business is, or "" when there is none (imports.Service): the
// run drafts no milestone dated before it.
type Imports interface {
	LastImportedOn(ctx context.Context) (string, error)
}

// RunMilestones drafts the invoice of each fixed price's milestone as its
// day comes, until ctx ends: from the run hour each day, every milestone
// dated that day, and those dated on the days since the run last went, a
// day the server was down, but none dated before the day of the last
// import. A milestone is drafted on its day once: one whose draft is
// deleted, or whose day is moved to one the run has been through, is
// staff's to invoice now, as is one that waits for something to happen.
// Each pass that drafts one is recorded, and so is the first at the run
// hour whatever it drafted, so that the next pass knows the days it went
// through.
func (s *Service) RunMilestones(ctx context.Context) {
	tick := time.NewTicker(RunEvery)
	defer tick.Stop()
	for {
		s.lookForMilestones(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// lookForMilestones drafts the milestones whose days have come since the
// run last went, and records the pass.
func (s *Service) lookForMilestones(ctx context.Context) {
	now := s.now().In(s.zone())
	through := runDay(now)
	last, ok, err := s.runs.Last(ctx, jobs.Milestones)
	if err != nil {
		// Without the last pass there is no knowing which days were drafted:
		// nothing is drafted twice for want of a read.
		if ctx.Err() == nil {
			s.log.Error("could not read the milestones' last run; trying again in a minute", "error", err)
		}
		return
	}
	after := dayBefore(through)
	if ok {
		after = ranThrough(last, s.zone())
	}
	// An import brings milestones whose days the system it came from had
	// to bill them, so the run drafts none dated before the import's day,
	// whatever days it missed before then, with the server down or the run
	// failing.
	if s.imports != nil {
		on, err := s.imports.LastImportedOn(ctx)
		if err != nil {
			// Without that day, a milestone imported might be drafted:
			// nothing is drafted for want of a read.
			if ctx.Err() == nil {
				s.log.Error("could not read the last import's day; trying again in a minute", "error", err)
			}
			return
		}
		if on != "" {
			after = max(after, dayBefore(on))
		}
	}
	made, err := s.DraftMilestonesDue(ctx, after, through)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		s.log.Error("could not draft a milestone's invoice; trying again in a minute", "error", err)
		s.runs.Failed(ctx, jobs.Milestones, err)
		return
	}
	if made > 0 || (now.Hour() >= RunHour && (!ok || last.LastRunAt.Before(runHourOn(now)))) {
		s.runs.Counted(ctx, jobs.Milestones, made)
	}
}

// runDay is the last day whose milestones are due at t, where the business
// is: t's own from the run hour, and the day before until then.
func runDay(t time.Time) string {
	if t.Hour() < RunHour {
		t = t.AddDate(0, 0, -1)
	}
	return t.Format(time.DateOnly)
}

// runHourOn is the run hour on t's day, where t is.
func runHourOn(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), RunHour, 0, 0, 0, t.Location())
}

// dayBefore is the day before day (2006-01-02).
func dayBefore(day string) string {
	t, _ := time.Parse(time.DateOnly, day)
	return t.AddDate(0, 0, -1).Format(time.DateOnly)
}

// ranThrough is the last day the run drafted the milestones of, as its last
// pass, recorded in zone, says: that pass's day. A pass that failed may have
// left a milestone of its day undrafted, so while the run is failing it is
// the day before the first that failed, and the passes after go through
// that day again: what was drafted then is on its invoice, and is passed by.
func ranThrough(last models.JobRun, zone *time.Location) string {
	if last.FailingSince != nil {
		return dayBefore(runDay(last.FailingSince.In(zone)))
	}
	return runDay(last.LastRunAt.In(zone))
}

// DraftMilestonesDue drafts, as BillCycle, the invoice of each fixed
// price's milestone dated after the day after and on or before through
// (2006-01-02), on no invoice yet, the earliest first, and says how many it
// drafted. Nobody is emailed: staff send the drafts. Each is drafted in a
// transaction of its own, so that one that cannot be stops no other; one
// refused, its customer archived or now paying in another currency, or
// invoiced by hand meanwhile, is left for staff, and the pass reports the
// first trouble it met with the database.
func (s *Service) DraftMilestonesDue(ctx context.Context, after, through string) (int, error) {
	var due []models.ProjectMilestone
	if err := s.db.WithContext(ctx).Model(&models.ProjectMilestone{}).
		Joins("JOIN projects ON projects.id = project_milestones.project_id").
		Where("projects.billing = ? AND project_milestones.invoice_id IS NULL", models.ProjectFixed).
		Where("project_milestones.due_on > ? AND project_milestones.due_on <= ?", after, through).
		Select("project_milestones.id", "project_milestones.project_id").
		Order("project_milestones.due_on").Order("project_milestones.id").Find(&due).Error; err != nil {
		return 0, fmt.Errorf("find the milestones due: %w", err)
	}
	made := 0
	var trouble error
	for _, m := range due {
		err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
			_, err := s.draftMilestone(ctx, tx, audit.System, m.ProjectID, m.ID)
			return err
		})
		var refused *apierr.Error
		switch {
		case errors.As(err, &refused):
			s.log.Warn("left a milestone for staff to invoice", "project", m.ProjectID, "milestone", m.ID,
				"why", refused.Message)
		case err != nil:
			s.log.Error("could not draft a milestone's invoice", "milestone", m.ID, "error", err)
			trouble = cmp.Or(trouble, fmt.Errorf("draft milestone %d: %w", m.ID, err))
		default:
			made++
		}
	}
	if made > 0 {
		s.log.Info("milestones drafted", "invoices", made, "through", through)
	}
	return made, trouble
}
