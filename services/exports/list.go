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
	"cmp"
	"context"
	"fmt"
	"io"
	"slices"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
)

// Listed is how many exports the page lists beside those being made: the
// latest, of which the last made is the one most often wanted.
const Listed = 10

// List is the exports, the latest first, as the page shows them (view):
// every one being made, and the latest Listed of the rest, once any the
// server that made them stopped with is marked failed (failStale). One
// being made stays listed however many are made after it, so that the page
// can follow it to its end. Both are read as the database stood at one
// moment (db.WithSnapshot), so that one made between the two is listed
// once.
func (s *Service) List(ctx context.Context) ([]models.Export, error) {
	if err := s.failStale(ctx); err != nil {
		return nil, err
	}
	var making, rest []models.Export
	if err := db.WithSnapshot(ctx, s.db, func(tx *gorm.DB) error {
		if err := tx.WithContext(ctx).Where("status = ?", models.ExportMaking).Find(&making).Error; err != nil {
			return err
		}
		return tx.WithContext(ctx).Where("status <> ?", models.ExportMaking).Order("created_at DESC").
			Order("id DESC").Limit(Listed).Find(&rest).Error
	}); err != nil {
		return nil, fmt.Errorf("list the exports: %w", err)
	}
	out := append(making, rest...)
	slices.SortStableFunc(out, func(a, b models.Export) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(b.ID, a.ID))
	})
	for i := range out {
		s.view(&out[i])
	}
	return out, nil
}

// One is the export with id, as List has it, or a refusal when there is
// none.
func (s *Service) One(ctx context.Context, id uint64) (*models.Export, error) {
	if err := s.failStale(ctx); err != nil {
		return nil, err
	}
	var e models.Export
	err := s.db.WithContext(ctx).Take(&e, id).Error
	if db.IsNotFound(err) {
		return nil, apierr.NotFound("There is no export %d.", id)
	}
	if err != nil {
		return nil, fmt.Errorf("read the export: %w", err)
	}
	s.view(&e)
	return &e, nil
}

// view puts into e what this instance knows better than its row: how far
// its making has come, when it is being made here, which on SQLite is
// kept nowhere else; and that it has expired, once its day is over, though
// the sweep has yet to delete its file.
func (s *Service) view(e *models.Export) {
	if p, ok := s.Progress(e.ID); ok && e.Status == models.ExportMaking {
		e.Done, e.Total = p.Done, p.Total
	}
	if e.Status == models.ExportMade && !e.Kept(s.now()) {
		e.Status = models.ExportExpired
	}
}

// File is a file of an export, to be read part by part: its name, its
// size, and what reads it.
type File struct {
	Name string
	Size int64
	Body io.Reader
}

// file is the file of export e, to read part by part through ctx, once its
// first part is read, or a refusal when it is not kept: being made still,
// failed, or expired. A file whose first part cannot be read is found so
// before anything is said of it, or sent.
func (s *Service) file(ctx context.Context, e *models.Export) (*File, error) {
	switch {
	case e.Status == models.ExportMaking:
		return nil, apierr.Conflict("This export is still being made. Download it once it is made.")
	case e.Status == models.ExportFailed:
		return nil, apierr.Conflict("This export could not be made. Start another.")
	case !e.Kept(s.now()):
		return nil, apierr.Conflict("This export has expired, and its file is deleted. Start another.")
	}
	r := &partsReader{ctx: ctx, db: s.db, id: e.ID, size: e.ByteCount}
	if err := r.fill(); err != nil {
		return nil, err
	}
	return &File{Name: e.FileName, Size: e.ByteCount, Body: r}, nil
}
