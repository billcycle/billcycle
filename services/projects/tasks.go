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
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
)

// TaskInput is a change to a task: a new name, ticked off or not. A part
// left nil stays as it is.
type TaskInput struct {
	Name *string
	Done *bool
}

// AddTask adds a task to the project with the ID, after its others. The
// trail is not told: a task is what there is to do, and the time logged
// against it is the record of the work.
func (s *Service) AddTask(ctx context.Context, projectID uint64, name string) (*models.ProjectTask, error) {
	n, err := text("name", name, "A task needs a name.")
	if err != nil {
		return nil, err
	}
	task := &models.ProjectTask{ProjectID: projectID, Name: n}
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		// The project is locked, so that two tasks added at once are given
		// places of their own.
		if _, err := find(ctx, tx, projectID, true); err != nil {
			return err
		}
		var last struct {
			N      int64
			LastNo int
		}
		if err := tx.WithContext(ctx).Model(&models.ProjectTask{}).
			Select("COUNT(*) AS n, COALESCE(MAX(sort_no), 0) AS last_no").Where("project_id = ?", projectID).
			Scan(&last).Error; err != nil {
			return fmt.Errorf("count the project's tasks: %w", err)
		}
		if last.N >= maxTasks {
			return invalid("name", "The project has %d tasks, which is as many as one can have.", maxTasks)
		}
		task.SortNo, task.CreatedAt = last.LastNo+1, s.now()
		if err := tx.WithContext(ctx).Create(task).Error; err != nil {
			return fmt.Errorf("add the task: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return task, nil
}

// ChangeTask renames the task with the ID on the project with the ID, or
// ticks it off, or not. Changed to what it is, nothing is written.
func (s *Service) ChangeTask(ctx context.Context, projectID, taskID uint64, in TaskInput) (*models.ProjectTask,
	error,
) {
	var name string
	if in.Name != nil {
		var err error
		if name, err = text("name", *in.Name, "A task needs a name."); err != nil {
			return nil, err
		}
	}
	var task *models.ProjectTask
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var err error
		if task, err = findTask(ctx, tx, projectID, taskID); err != nil {
			return err
		}
		before := *task
		if in.Name != nil {
			task.Name = name
		}
		if in.Done != nil && *in.Done != task.Done {
			task.Done, task.DoneAt = *in.Done, nil
			if *in.Done {
				now := s.now()
				task.DoneAt = &now
			}
		}
		if task.Name == before.Name && task.Done == before.Done {
			return nil
		}
		if err := tx.WithContext(ctx).Model(task).Select("name", "done", "done_at").Updates(task).Error; err != nil {
			return fmt.Errorf("change the task: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return task, nil
}

// RemoveTask takes the task with the ID off the project with the ID. A task
// with time logged on it, or a timer running on it, stays, so that the time
// says what it was for: it is ticked off instead.
func (s *Service) RemoveTask(ctx context.Context, projectID, taskID uint64) error {
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		task, err := findTask(ctx, tx, projectID, taskID)
		if err != nil {
			return err
		}
		for _, on := range []struct {
			rows  any
			doing string
		}{{&models.TimeEntry{}, "look for time logged on the task"}, {&models.Timer{}, "look for a timer on the task"}} {
			var n int64
			if err := tx.WithContext(ctx).Model(on.rows).Where("task_id = ?", taskID).Count(&n).Error; err != nil {
				return fmt.Errorf("%s: %w", on.doing, err)
			}
			if n > 0 {
				return apierr.InUse("Time is logged on %s, so it stays: tick it off instead.", task.Name)
			}
		}
		if err := tx.WithContext(ctx).Delete(task).Error; err != nil {
			return fmt.Errorf("remove the task: %w", err)
		}
		return nil
	})
}

// findTask is the task with the ID on the project with the ID, locked for the
// transaction. A task of another project is none of this one's.
func findTask(ctx context.Context, tx *gorm.DB, projectID, taskID uint64) (*models.ProjectTask, error) {
	var task models.ProjectTask
	if err := db.LockForUpdate(tx.WithContext(ctx)).Where("id = ? AND project_id = ?", taskID, projectID).
		Take(&task).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apierr.NotFound("There is no task %d on project %d.", taskID, projectID)
		}
		return nil, fmt.Errorf("read the task: %w", err)
	}
	return &task, nil
}

// addTasks adds a task for each of names to the project with the ID, in
// their order: the lines of the quote it starts from.
func addTasks(ctx context.Context, tx *gorm.DB, projectID uint64, names []string, now time.Time) error {
	if len(names) == 0 {
		return nil
	}
	tasks := make([]models.ProjectTask, 0, len(names))
	for i, n := range names {
		tasks = append(tasks, models.ProjectTask{ProjectID: projectID, Name: n, SortNo: i + 1, CreatedAt: now})
	}
	if err := tx.WithContext(ctx).Create(&tasks).Error; err != nil {
		return fmt.Errorf("add the quote's lines as tasks: %w", err)
	}
	return nil
}
