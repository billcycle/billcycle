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

package imports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// One is an import as Settings › Data shows it: the import, what its
// columns of JSON hold, read back, how far its run has come, and what
// stands in the way of its next step.
type One struct {
	Import models.Import
	// Found is what its file holds, once counted, and Choices the kinds
	// its last dry run left out.
	Found   Found
	Choices Choices
	// Result is what its last dry run or its import came to, or the
	// problems that stopped its file being read: nil before any of them.
	Result *Result
	// Progress is how far its run has come: as this instance keeps it in
	// memory while the run is its own, which on SQLite is the only place
	// it is kept, and otherwise as the run last wrote it to the import.
	Progress Progress
	// Refusal is why an import imported can no longer be undone, in words,
	// or "" while it can, as for an import in any other state.
	Refusal apierr.Phrase
	// Bound is why Import now is refused on SQLite for the time the dry
	// run's write took, in words, or nil when it is not.
	Bound utils.Worded
}

// Standing is where importing stands, as Settings › Data's overview shows
// it: the import under way, the last dry run, and the import last brought
// in, when nothing has been uploaded since.
type Standing struct {
	// Current is the import under way, from its upload until it is
	// imported or given up: nil when there is none.
	Current *One
	// DryRun is the import whose dry run was the last, while what it came
	// to is kept, whatever became of the import since: nil when there is
	// none.
	DryRun *One
	// Last is the last import of all, when it was imported: imported, being
	// undone, or undone. nil when there is none, or another was uploaded
	// since.
	Last *One
}

// underWay are the states of an import from its upload until it is
// imported or given up: the open ones, and those of a run that may still
// end in either.
var underWay = append(slices.Clone(open), models.ImportDryRunning, models.ImportImporting)

// brought are the states of an import that was imported.
var brought = []string{models.ImportImported, models.ImportUndoing, models.ImportUndone}

// Get is the import with id as Settings › Data shows it, once any run
// another server stopped with is marked failed.
func (s *Service) Get(ctx context.Context, id uint64) (*One, error) {
	imp, err := s.current(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.one(ctx, imp)
}

// Current is where importing from source stands, once any run another
// server stopped with is marked failed: an import file's, which Settings ›
// Data's overview and its import show, or a CSV file's, which its own page
// shows.
func (s *Service) Current(ctx context.Context, source string) (*Standing, error) {
	if err := s.failStale(ctx); err != nil {
		return nil, err
	}
	// A session, so that each query below starts from the source alone.
	q := s.db.WithContext(ctx).Where("source = ?", source).Session(&gorm.Session{})
	var st Standing
	var err error
	if st.Current, err = s.first(ctx, q.Where("status IN ?", underWay).Order("id DESC")); err != nil {
		return nil, err
	}
	// A dry run's result is kept as long as its file, and the overview
	// shows it as long, after which the sweep forgets it.
	if st.DryRun, err = s.first(ctx, q.Where("dry_run_at > ? AND result <> ''", s.now().Add(-StagedFor)).
		Order("dry_run_at DESC, id DESC")); err != nil {
		return nil, err
	}
	last, err := s.first(ctx, q.Order("id DESC"))
	if err != nil {
		return nil, err
	}
	if last != nil && slices.Contains(brought, last.Import.Status) {
		st.Last = last
	}
	return &st, nil
}

// first is the first import q finds, as Settings › Data shows it, or nil
// when it finds none.
func (s *Service) first(ctx context.Context, q *gorm.DB) (*One, error) {
	var imps []models.Import
	if err := q.Limit(1).Find(&imps).Error; err != nil {
		return nil, fmt.Errorf("read the imports: %w", err)
	}
	if len(imps) == 0 {
		return nil, nil
	}
	return s.one(ctx, &imps[0])
}

// one is imp as Settings › Data shows it.
func (s *Service) one(ctx context.Context, imp *models.Import) (*One, error) {
	o := &One{
		Import: *imp, Found: Found{Kinds: []FoundKind{}},
		Progress: Progress{Phase: imp.Phase, Done: imp.Done, Total: imp.Total},
	}
	if err := errors.Join(readJSON(imp.Found, &o.Found), readJSON(imp.Choices, &o.Choices)); err != nil {
		return nil, fmt.Errorf("read import %d: %w", imp.ID, err)
	}
	if imp.Result != "" {
		o.Result = &Result{}
		if err := readJSON(imp.Result, o.Result); err != nil {
			return nil, fmt.Errorf("read import %d: %w", imp.ID, err)
		}
	}
	if p, ok := s.Progress(imp.ID); ok {
		o.Progress = p
	}
	switch imp.Status {
	case models.ImportImported:
		reason, err := s.refusal(ctx, s.db, imp)
		if err != nil {
			return nil, err
		}
		o.Refusal = reason
	case models.ImportReady:
		o.Bound = s.bound(imp)
	}
	return o, nil
}

// LastImportedOn is the day, where the business is now, that the last
// import file still standing was imported on: imported, or being undone,
// which leaves its records in place until it is done; "" when there is
// none. An import undone took its records back out, and one never imported
// brought none. The projects' run drafts no milestone dated before this day
// (projects.Imports): the system an import's projects came from had the
// days before it to bill them, and an import sets nothing off. A CSV file
// brings no projects, and leaves BillCycle's own to the run.
func (s *Service) LastImportedOn(ctx context.Context) (string, error) {
	var imps []models.Import
	if err := s.db.WithContext(ctx).Where("source = ?", models.ImportSourceFile).
		Where("status IN ? AND imported_at IS NOT NULL", []string{models.ImportImported, models.ImportUndoing}).
		Order("imported_at DESC").Limit(1).Find(&imps).Error; err != nil {
		return "", fmt.Errorf("read the last import: %w", err)
	}
	if len(imps) == 0 {
		return "", nil
	}
	return imps[0].ImportedAt.In(zoneOf(s.settings.Current())).Format(time.DateOnly), nil
}

// readJSON reads col, a column of JSON, into v, unless it is empty, as it
// is before the step that writes it.
func readJSON(col string, v any) error {
	if col == "" {
		return nil
	}
	return json.Unmarshal([]byte(col), v)
}
