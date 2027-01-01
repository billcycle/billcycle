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
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/staff"
)

// maxNote is the most a note can say, in characters, as its column keeps.
const maxNote = 500

// Input is time as the window sends it.
type Input struct {
	// Staff is whose time it is: nil for the one logging it, or for a change
	// whoever's it is already.
	Staff *uint64
	// WorkedOn is the day it was worked, as 2006-01-02, where the business
	// is: today or before.
	WorkedOn string
	// Project is what it was worked on, or nil for no project, and Task and
	// Milestone which of the project's tasks and, on a fixed price, which
	// of its milestones, each nil for none.
	Project, Task, Milestone *uint64
	// Minutes is how long, a minute to a day.
	Minutes int
	Note    string
	// Billable is asked only of time on a project billed by the hour; the
	// project says it of any other.
	Billable bool
}

// invalid is a refusal of what was typed in one field of the window.
func invalid(field, format string, args ...any) error {
	return apierr.Validation(format, args...).WithDetails(map[string]any{"field": field})
}

// note is a note as it is kept: trimmed, and no longer than a note can be.
func note(typed string) (string, error) {
	n := strings.TrimSpace(typed)
	if utf8.RuneCountInString(n) > maxNote {
		return "", invalid("note", "That note is too long: %d characters at most.", maxNote)
	}
	return n, nil
}

// check refuses what no time can be, before anything is read: a day that is
// not one, or not yet, and a length of no time or of more than a day.
func (s *Service) check(in Input) error {
	d, err := time.Parse(time.DateOnly, in.WorkedOn)
	if err != nil || d.Year() < 2000 {
		return invalid("worked_on", "Choose the day it was worked.")
	}
	if in.WorkedOn > s.Today() {
		return invalid("worked_on", "Time is logged once it is worked: choose today or a day before.")
	}
	switch {
	case in.Minutes < 1:
		return invalid("minutes", "Type how long it took: a minute at least.")
	case in.Minutes > models.MaxEntryMinutes:
		return invalid("minutes", "A day holds 24 hours at most.")
	}
	return nil
}

// Log logs time: who's, as in says, theirs unless who changes others' time,
// on the day, on the project and its task or milestone, or on none. A
// project marked done takes no more.
func (s *Service) Log(ctx context.Context, who Who, in Input) (*models.TimeEntry, error) {
	if err := s.check(in); err != nil {
		return nil, err
	}
	n, err := note(in.Note)
	if err != nil {
		return nil, err
	}
	var e *models.TimeEntry
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		whose, err := whose(ctx, tx, who, in.Staff, 0)
		if err != nil {
			return err
		}
		at, err := where(ctx, tx, in.Project, in.Task, in.Milestone, nil)
		if err != nil {
			return err
		}
		now := s.now()
		e = &models.TimeEntry{
			StaffID: whose.ID, ProjectID: in.Project, TaskID: in.Task, MilestoneID: in.Milestone,
			WorkedOn: in.WorkedOn, Minutes: in.Minutes, Note: n, Billable: billable(at, in.Billable),
			CreatedByID: who.ID, CreatedAt: now, UpdatedAt: now,
		}
		if err := tx.WithContext(ctx).Create(e).Error; err != nil {
			return fmt.Errorf("log the time: %w", err)
		}
		if err := s.record(ctx, tx, who, ActionLogged, e, whose, at, nil); err != nil {
			return err
		}
		return s.tell(ctx, tx, at)
	})
	if err != nil {
		return nil, err
	}
	return e, nil
}

// Change saves the window over the time with the ID: whoever's it is, or
// another's, its day, its project, task and milestone, how long, its note
// and whether it is billable. Time is changed by whoever logged it, or by
// somebody who changes others' time. It stays on a project marked done
// since, but none is moved onto one. Changed to what it is, nothing is
// written.
func (s *Service) Change(ctx context.Context, who Who, id uint64, in Input) (*models.TimeEntry, error) {
	if err := s.check(in); err != nil {
		return nil, err
	}
	n, err := note(in.Note)
	if err != nil {
		return nil, err
	}
	var e *models.TimeEntry
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		if e, err = find(ctx, tx, who, id, "Only Admins and Billing can change time somebody else logged."); err != nil {
			return err
		}
		before := *e
		whose, err := whose(ctx, tx, who, in.Staff, e.StaffID)
		if err != nil {
			return err
		}
		at, err := where(ctx, tx, in.Project, in.Task, in.Milestone, e.ProjectID)
		if err != nil {
			return err
		}
		e.StaffID, e.ProjectID, e.TaskID, e.MilestoneID = whose.ID, in.Project, in.Task, in.Milestone
		e.WorkedOn, e.Minutes, e.Note, e.Billable = in.WorkedOn, in.Minutes, n, billable(at, in.Billable)
		fields := changed(&before, e)
		if len(fields) == 0 {
			return nil
		}
		if err := invoiced(ctx, tx, &before, fields); err != nil {
			return err
		}
		now := s.now()
		e.UpdatedAt = now
		if err := tx.WithContext(ctx).Save(e).Error; err != nil {
			return fmt.Errorf("change the time: %w", err)
		}
		if err := s.record(ctx, tx, who, ActionChanged, e, whose, at, map[string]any{"fields": fields}); err != nil {
			return err
		}
		return s.tell(ctx, tx, at)
	})
	if err != nil {
		return nil, err
	}
	return e, nil
}

// Remove takes the time with the ID off the week: whoever logged it can,
// or somebody who changes others' time.
func (s *Service) Remove(ctx context.Context, who Who, id uint64) error {
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		e, err := find(ctx, tx, who, id, "Only Admins and Billing can remove time somebody else logged.")
		if err != nil {
			return err
		}
		if err := invoiced(ctx, tx, e, nil); err != nil {
			return err
		}
		var whose models.Staff
		if err := tx.WithContext(ctx).Select("id", "name").Where("id = ?", e.StaffID).Take(&whose).
			Error; err != nil {
			return fmt.Errorf("read whose time it is: %w", err)
		}
		var at *models.Project
		if e.ProjectID != nil {
			if at, err = project(ctx, tx, *e.ProjectID); err != nil {
				return err
			}
		}
		if err := tx.WithContext(ctx).Delete(e).Error; err != nil {
			return fmt.Errorf("remove the time: %w", err)
		}
		return s.record(ctx, tx, who, ActionRemoved, e, &whose, at, nil)
	})
}

// find is the time with the ID, locked for the transaction, which who may
// change or remove: their own, or anyone's when they change others' time.
// Anyone else is told whose (notTheirs).
func find(ctx context.Context, tx *gorm.DB, who Who, id uint64, notTheirs apierr.Phrase) (*models.TimeEntry, error) {
	var e models.TimeEntry
	if err := db.LockForUpdate(tx.WithContext(ctx)).Where("id = ?", id).Take(&e).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apierr.NotFound("There is no time %d.", id)
		}
		return nil, fmt.Errorf("read the time: %w", err)
	}
	if e.StaffID != who.ID && !who.Others {
		return nil, apierr.Forbidden("%s", notTheirs)
	}
	return &e, nil
}

// invoiced refuses, through tx, to change anything but the note of time on
// an invoice, fields being what would change, or with none to remove it:
// the invoice bills the time as it was. Time on a draft changes once its
// line is taken off the draft, which frees it (services/invoices); time
// invoiced stays as it was invoiced.
func invoiced(ctx context.Context, tx *gorm.DB, e *models.TimeEntry, fields []string) error {
	if e.InvoiceID == nil {
		return nil
	}
	other := slices.IndexFunc(fields, func(f string) bool { return f != "note" })
	if fields != nil && other < 0 {
		return nil
	}
	var inv models.Invoice
	if err := tx.WithContext(ctx).Select("id", "status").Where("id = ?", *e.InvoiceID).Take(&inv).
		Error; err != nil {
		return fmt.Errorf("read the invoice the time is on: %w", err)
	}
	draft := inv.Status == models.InvoiceDraft
	switch {
	case fields == nil && draft:
		return apierr.InUse("This time is on a draft invoice: take its line off the draft to remove it.")
	case fields == nil:
		return apierr.InUse("This time is invoiced, so it stays.")
	case draft:
		return invalid(fields[other], "This time is on a draft invoice, so only its note can change: take its "+
			"line off the draft to change the rest.")
	}
	return invalid(fields[other], "This time is invoiced, so only its note can change.")
}

// whose is the member of staff whose time it is: the one id names, or for
// nil, was, or who when there was nobody. Somebody else's time is logged
// only by who changes others' time, and only for somebody who logs time:
// was, whose it is already, stays whoever's it is whatever has changed for
// them since.
func whose(ctx context.Context, tx *gorm.DB, who Who, id *uint64, was uint64) (*models.Staff, error) {
	want := who.ID
	switch {
	case id != nil:
		want = *id
	case was != 0:
		want = was
	}
	if want != who.ID && want != was && !who.Others {
		return nil, apierr.Forbidden("Only Admins and Billing can log time for somebody else.")
	}
	var m models.Staff
	if err := tx.WithContext(ctx).Select("id", "name", "role", "disabled").Where("id = ?", want).Take(&m).
		Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, invalid("staff", "There is nobody on the team with the ID %d.", want)
		}
		return nil, fmt.Errorf("read whose time it is: %w", err)
	}
	if want != was && (m.Disabled || !slices.Contains(staff.RolePermissions(m.Role), staff.LogTime)) {
		return nil, invalid("staff", "%s does not log time.", m.Name)
	}
	return &m, nil
}

// where is the project with the ID, locked for the transaction, or nil for
// no project, once its task and milestone are found to be its own. A
// project marked done takes no new time; was is the project the time is on
// already, which it may stay on.
func where(ctx context.Context, tx *gorm.DB, projectID, taskID, milestoneID, was *uint64) (*models.Project, error) {
	if projectID == nil {
		switch {
		case taskID != nil:
			return nil, invalid("task", "Time on no project has no task.")
		case milestoneID != nil:
			return nil, invalid("milestone", "Time on no project has no milestone.")
		}
		return nil, nil
	}
	var p models.Project
	if err := db.LockForUpdate(tx.WithContext(ctx)).Where("id = ?", *projectID).Take(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, invalid("project", "There is no project %d.", *projectID)
		}
		return nil, fmt.Errorf("read the project: %w", err)
	}
	if p.Done() && (was == nil || *was != p.ID) {
		return nil, invalid("project", "%s is done: reopen it to log time on it.", p.Name)
	}
	if taskID != nil {
		var n int64
		if err := tx.WithContext(ctx).Model(&models.ProjectTask{}).Where("id = ? AND project_id = ?", *taskID, p.ID).
			Count(&n).Error; err != nil {
			return nil, fmt.Errorf("read the task: %w", err)
		}
		if n == 0 {
			return nil, invalid("task", "That task is not one of %s's.", p.Name)
		}
	}
	if milestoneID != nil {
		if p.Billing != models.ProjectFixed {
			return nil, invalid("milestone", "Only a fixed price's time is logged against a milestone.")
		}
		var n int64
		if err := tx.WithContext(ctx).Model(&models.ProjectMilestone{}).
			Where("id = ? AND project_id = ?", *milestoneID, p.ID).Count(&n).Error; err != nil {
			return nil, fmt.Errorf("read the milestone: %w", err)
		}
		if n == 0 {
			return nil, invalid("milestone", "That milestone is not one of %s's.", p.Name)
		}
	}
	return &p, nil
}

// project is the project with the ID, locked for the transaction.
func project(ctx context.Context, tx *gorm.DB, id uint64) (*models.Project, error) {
	var p models.Project
	if err := db.LockForUpdate(tx.WithContext(ctx)).Where("id = ?", id).Take(&p).Error; err != nil {
		return nil, fmt.Errorf("read the project: %w", err)
	}
	return &p, nil
}

// changed names what differs between the time before and after, for the
// trail.
func changed(before, after *models.TimeEntry) []string {
	var out []string
	add := func(field string, differ bool) {
		if differ {
			out = append(out, field)
		}
	}
	add("staff", before.StaffID != after.StaffID)
	add("worked_on", before.WorkedOn != after.WorkedOn)
	add("project", !same(before.ProjectID, after.ProjectID))
	add("task", !same(before.TaskID, after.TaskID))
	add("milestone", !same(before.MilestoneID, after.MilestoneID))
	add("minutes", before.Minutes != after.Minutes)
	add("note", before.Note != after.Note)
	add("billable", before.Billable != after.Billable)
	return out
}

// same reports whether two IDs are one, nil being none.
func same(a, b *uint64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

// record writes the trail's entry for e, whose time it is, on p or on no
// project: how long, on which day, and whose it is when it is somebody
// else's than who's, with more, which says what a change changed or that
// a timer was stopped.
func (s *Service) record(ctx context.Context, tx *gorm.DB, who Who, action string, e *models.TimeEntry,
	whose *models.Staff, p *models.Project, more map[string]any,
) error {
	details := map[string]any{"minutes": e.Minutes, "worked_on": e.WorkedOn}
	var about audit.Subject
	if p != nil {
		details["name"] = p.Name
		about = audit.Project(p.ID, p.CustomerID)
	}
	if whose.ID != who.ID {
		details["person"] = whose.Name
	}
	maps.Copy(details, more)
	return audit.Record(ctx, tx, s.now(), audit.Event{Actor: who.actor(), Action: action, Details: details,
		About: about})
}
