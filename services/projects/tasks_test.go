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
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/projects"
)

// A task is added after the project's others, renamed, ticked off and
// back, and removed, none of it on the trail.
func TestATasksLife(t *testing.T) {
	w := newWorld(t)
	p := w.add(t, w.hourly(w.customer(t, "Kestrel Law")))
	survey, err := w.svc.AddTask(t.Context(), p.ID, "  Survey   new office ")
	if err != nil {
		t.Fatal(err)
	}
	cabling, err := w.svc.AddTask(t.Context(), p.ID, "Cabling plan")
	if err != nil {
		t.Fatal(err)
	}
	if survey.Name != "Survey new office" || survey.SortNo != 1 || cabling.SortNo != 2 || survey.Done {
		t.Errorf("added %+v and %+v, want them first and second, to do", survey, cabling)
	}

	w.clock = now.Add(time.Hour)
	got, err := w.svc.ChangeTask(t.Context(), p.ID, cabling.ID, projects.TaskInput{
		Name: ptr("Cabling plan and order"), Done: ptr(true),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Cabling plan and order" || !got.Done || got.DoneAt == nil || !got.DoneAt.Equal(w.clock) {
		t.Errorf("changed to %+v, want it renamed and done now", got)
	}
	if got, err = w.svc.ChangeTask(t.Context(), p.ID, cabling.ID, projects.TaskInput{Done: ptr(true)}); err != nil ||
		!got.DoneAt.Equal(w.clock) {
		t.Errorf("ticked off again: %v, done at %v; want it left as it was", err, got.DoneAt)
	}
	if got, err = w.svc.ChangeTask(t.Context(), p.ID, cabling.ID, projects.TaskInput{Done: ptr(false)}); err != nil ||
		got.Done || got.DoneAt != nil {
		t.Errorf("ticked back: %v, %+v; want it to do again", err, got)
	}
	if err := w.svc.RemoveTask(t.Context(), p.ID, survey.ID); err != nil {
		t.Fatal(err)
	}
	tasks := w.get(t, p.ID).Tasks
	if len(tasks) != 1 || tasks[0].ID != cabling.ID || tasks[0].Name != "Cabling plan and order" || tasks[0].Done {
		t.Errorf("tasks = %+v, want the cabling plan alone, to do", tasks)
	}
	if third, err := w.svc.AddTask(t.Context(), p.ID, "Move day"); err != nil || third.SortNo != 3 {
		t.Errorf("added after a removal: %v, place %d; want the place after the last", err, third.SortNo)
	}
	if rows := w.entries(t); len(rows) != 1 {
		t.Errorf("%d entries, want the project's alone", len(rows))
	}
}

// A task needs a name of a line's length; one of another project, or on a
// project nobody has, is not found; and a project holds so many at most.
func TestTasksAreChecked(t *testing.T) {
	w := newWorld(t)
	kestrel := w.customer(t, "Kestrel Law")
	p := w.add(t, w.hourly(kestrel))
	other := w.add(t, w.hourly(kestrel))
	task, err := w.svc.AddTask(t.Context(), p.ID, "Survey new office")
	if err != nil {
		t.Fatal(err)
	}

	_, err = w.svc.AddTask(t.Context(), p.ID, " ")
	refused(t, err, apierr.CodeValidation, "name", "A task needs a name.")
	_, err = w.svc.AddTask(t.Context(), p.ID, strings.Repeat("x", 256))
	refused(t, err, apierr.CodeValidation, "name", "That is too long: 255 characters at most.")
	_, err = w.svc.AddTask(t.Context(), 42, "Survey")
	refused(t, err, apierr.CodeNotFound, "", "There is no project 42.")
	_, err = w.svc.ChangeTask(t.Context(), p.ID, task.ID, projects.TaskInput{Name: ptr("")})
	refused(t, err, apierr.CodeValidation, "name", "A task needs a name.")
	_, err = w.svc.ChangeTask(t.Context(), other.ID, task.ID, projects.TaskInput{Done: ptr(true)})
	refused(t, err, apierr.CodeNotFound, "", fmt.Sprintf("There is no task %d on project %d.", task.ID, other.ID))
	err = w.svc.RemoveTask(t.Context(), other.ID, task.ID)
	refused(t, err, apierr.CodeNotFound, "", "")

	many := make([]models.ProjectTask, 0, 499)
	for i := range 499 {
		many = append(many, models.ProjectTask{ProjectID: p.ID, Name: "More", SortNo: i + 2, CreatedAt: now})
	}
	if err := w.db.CreateInBatches(&many, 100).Error; err != nil {
		t.Fatal(err)
	}
	_, err = w.svc.AddTask(t.Context(), p.ID, "One too many")
	refused(t, err, apierr.CodeValidation, "name", "The project has 500 tasks, which is as many as one can have.")
	var names []string
	for _, task := range w.get(t, other.ID).Tasks {
		names = append(names, task.Name)
	}
	if !slices.Equal(names, nil) {
		t.Errorf("the other project has tasks %q, want none", names)
	}
}
