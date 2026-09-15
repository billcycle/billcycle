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

package timekeeping

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
)

// TimerInput is a timer as Start timer sends it: what it is on, its note,
// and whether it is billable, which only a project billed by the hour asks.
type TimerInput struct {
	Project, Task, Milestone *uint64
	Note                     string
	Billable                 bool
}

// Running is a timer running, as the Time page shows it: whose it is, and
// what it is on.
type Running struct {
	Timer models.Timer
	Staff models.Staff
	On
}

// Timers are the timers running, the longest running first.
func (s *Service) Timers(ctx context.Context) ([]Running, error) {
	var timers []models.Timer
	if err := s.db.WithContext(ctx).Order("started_at").Order("id").Find(&timers).Error; err != nil {
		return nil, fmt.Errorf("read the timers running: %w", err)
	}
	want := newIDs()
	for _, t := range timers {
		want.add(t.StaffID, t.ProjectID, t.TaskID, t.MilestoneID)
	}
	n, err := s.names(ctx, want)
	if err != nil {
		return nil, err
	}
	out := make([]Running, 0, len(timers))
	for _, t := range timers {
		out = append(out, Running{Timer: t, Staff: n.staff[t.StaffID], On: n.on(t.ProjectID, t.TaskID, t.MilestoneID)})
	}
	return out, nil
}

// Start starts who's timer, on the project and its task or milestone, or on
// none. Each member of staff has one timer, kept on the server, so it runs
// on whichever page or device they look from; a second is refused until the
// first is stopped. A project marked done takes no new time.
func (s *Service) Start(ctx context.Context, who Who, in TimerInput) (*models.Timer, error) {
	n, err := note(in.Note)
	if err != nil {
		return nil, err
	}
	var t *models.Timer
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		at, err := where(ctx, tx, in.Project, in.Task, in.Milestone, nil)
		if err != nil {
			return err
		}
		var running int64
		if err := tx.WithContext(ctx).Model(&models.Timer{}).Where("staff_id = ?", who.ID).Count(&running).
			Error; err != nil {
			return fmt.Errorf("look for a timer running: %w", err)
		}
		if running > 0 {
			return apierr.Conflict("Your timer is running already: stop it to start another.")
		}
		t = &models.Timer{
			StaffID: who.ID, ProjectID: in.Project, TaskID: in.Task, MilestoneID: in.Milestone, Note: n,
			Billable: billable(at, in.Billable), StartedAt: s.now(),
		}
		// Started twice at once, the second meets the first in the index
		// that keeps one a person.
		if err := tx.WithContext(db.ExpectDuplicate(ctx)).Create(t).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return apierr.Conflict("Your timer is running already: stop it to start another.")
			}
			return fmt.Errorf("start the timer: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

// Stop stops the timer with the ID and logs its time, on the day it was
// started where the business is: to the nearest minute, a minute at least
// and a day at most, on what it was on, billable as its project says now. A
// project marked done since it was started still takes it. A timer is
// stopped by whoever's it is, or by somebody who changes others' time.
func (s *Service) Stop(ctx context.Context, who Who, id uint64) (*models.TimeEntry, error) {
	var e *models.TimeEntry
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var t models.Timer
		if err := db.LockForUpdate(tx.WithContext(ctx)).Where("id = ?", id).Take(&t).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apierr.NotFound("There is no timer %d running.", id)
			}
			return fmt.Errorf("read the timer: %w", err)
		}
		if t.StaffID != who.ID && !who.Others {
			return apierr.Forbidden("Only Admins and Billing can stop somebody else's timer.")
		}
		var whose models.Staff
		if err := tx.WithContext(ctx).Select("id", "name").Where("id = ?", t.StaffID).Take(&whose).
			Error; err != nil {
			return fmt.Errorf("read whose timer it is: %w", err)
		}
		var at *models.Project
		if t.ProjectID != nil {
			var err error
			if at, err = project(ctx, tx, *t.ProjectID); err != nil {
				return err
			}
		}
		now := s.now()
		e = &models.TimeEntry{
			StaffID: t.StaffID, ProjectID: t.ProjectID, TaskID: t.TaskID, MilestoneID: t.MilestoneID,
			WorkedOn: s.local(t.StartedAt), Minutes: t.Minutes(now), Note: t.Note, Billable: billable(at, t.Billable),
			CreatedByID: who.ID, CreatedAt: now, UpdatedAt: now,
		}
		if err := tx.WithContext(ctx).Delete(&t).Error; err != nil {
			return fmt.Errorf("stop the timer: %w", err)
		}
		if err := tx.WithContext(ctx).Create(e).Error; err != nil {
			return fmt.Errorf("log the timer's time: %w", err)
		}
		if err := s.record(ctx, tx, who, ActionLogged, e, &whose, at, map[string]any{"timer": true}); err != nil {
			return err
		}
		return s.tell(ctx, tx, at)
	})
	if err != nil {
		return nil, err
	}
	return e, nil
}
