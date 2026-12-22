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
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/utils"
)

// StagedFor is how long an uploaded file is kept, at most, for its import
// to go on with: a month, after which it is deleted however far the import
// came, as it holds every record of a business.
const StagedFor = 30 * 24 * time.Hour

// UploadLimit is the largest file the page uploads: 64 MB, which the
// file's documentation gives. The file is read whole, in memory.
const UploadLimit = 64 << 20

// Upload is a file uploaded to import: the source it is read with, by its
// name ("" for an import file), its name as it was uploaded, and its bytes;
// and for a CSV file, the kind of record it holds (CSVKinds).
type Upload struct {
	Source string
	Name   string
	Data   []byte
	Holds  string
}

// errNotEmpty refuses an import file to a BillCycle that holds records
// already, which the file's records would be mixed with, beyond undoing,
// and says what goes beside them.
func errNotEmpty() error {
	return apierr.Conflict("BillCycle already holds customers or documents, and an import file goes only into an " +
		"empty BillCycle. Add records beside them from a CSV file.")
}

// Stage keeps up, an uploaded import file, as a new import that this
// instance reads and counts next, in the background (Run), by, who
// uploaded it, and gives up any earlier import not yet imported, deleting
// its file. The file is kept in the database in parts (models.FilePart),
// so that whichever instance runs the import reads it, until the import is
// done or given up, and for StagedFor at most.
//
// A source it has no reader for is refused, as is a CSV file that does not
// say which kind of record it holds. A BillCycle that holds records already
// takes no import file, though it takes a CSV file beside them, but for one
// it imported already and still holds (refuseTwice); and none is taken
// where an import is running.
func (s *Service) Stage(ctx context.Context, by audit.Actor, up Upload) (*models.Import, error) {
	if up.Source == "" {
		up.Source = models.ImportSourceFile
	}
	if _, ok := sources[up.Source]; !ok {
		return nil, apierr.Validation("Choose where the file comes from.").WithDetails(map[string]any{"field": "source"})
	}
	if up.Source != models.ImportSourceCSV {
		up.Holds = ""
	} else if !slices.Contains(CSVKinds, up.Holds) {
		return nil, apierr.Validation("Choose what the file holds.").WithDetails(map[string]any{"field": "holds"})
	}
	if err := s.failStale(ctx); err != nil {
		return nil, err
	}
	now := s.now()
	sum := sha256.Sum256(up.Data)
	until := now.Add(StagedFor)
	imp := &models.Import{
		Source: up.Source, Holds: up.Holds, Status: models.ImportCounting, FileName: fileName(up.Name),
		FileSHA256: hex.EncodeToString(sum[:]), ByteCount: int64(len(up.Data)), StartedBy: by.Name,
		StagedUntil: &until, CreatedAt: now, UpdatedAt: now,
	}
	if by.ID != nil {
		imp.StartedByID = *by.ID
	}
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		if err := s.refuseWhere(ctx, tx, imp); err != nil {
			return err
		}
		var busy int64
		if err := tx.WithContext(ctx).Model(&models.Import{}).Where("status IN ?", running).Count(&busy).Error; err != nil {
			return fmt.Errorf("look for an import running: %w", err)
		}
		if busy > 0 {
			return errRunning()
		}
		if err := s.giveUp(ctx, tx, open, now); err != nil {
			return err
		}
		if err := tx.WithContext(ctx).Create(imp).Error; err != nil {
			return fmt.Errorf("keep the import: %w", err)
		}
		return stage(ctx, tx, imp.ID, up.Data)
	})
	if err != nil {
		return nil, err
	}
	s.enqueue(job{kind: runCount, id: imp.ID})
	s.log.Info("import file uploaded", "import", imp.ID, "name", imp.FileName, "bytes", imp.ByteCount, "by", by.Name)
	return imp, nil
}

// fileName is the name a file was uploaded with as it is kept: its last
// part, as a browser may send a path, and short enough for its column.
func fileName(name string) string {
	name = strings.TrimSpace(path.Base(strings.ReplaceAll(name, `\`, "/")))
	if name == "" || name == "." || name == "/" {
		return "import.zip"
	}
	return utils.Truncate(name, 255)
}

// refuseWhere refuses imp, read through q, where it may not go: an import
// file anywhere but an empty BillCycle (refuseUnlessEmpty), and a CSV file
// that BillCycle holds the records of already (refuseTwice).
func (s *Service) refuseWhere(ctx context.Context, q *gorm.DB, imp *models.Import) error {
	if imp.Source == models.ImportSourceCSV {
		return s.refuseTwice(ctx, q, imp)
	}
	return s.refuseUnlessEmpty(ctx, q)
}

// refuseTwice refuses a CSV file, imp, read through q, that an import
// standing brought already: the same file, whose import is imported and
// not undone. A second import of it would add every payment it holds
// again, for one.
func (s *Service) refuseTwice(ctx context.Context, q *gorm.DB, imp *models.Import) error {
	var before []models.Import
	if err := q.WithContext(ctx).Where("source = ? AND file_sha256 = ? AND status IN ? AND id <> ?",
		models.ImportSourceCSV, imp.FileSHA256, []string{models.ImportImported, models.ImportUndoing}, imp.ID).
		Order("id").Limit(1).Find(&before).Error; err != nil {
		return fmt.Errorf("look for this file imported already: %w", err)
	}
	if len(before) == 0 {
		return nil
	}
	at := before[0].ImportedAt
	if at == nil {
		return apierr.Conflict("This file was imported, and BillCycle still holds what it brought. Undo that import " +
			"to import the file again.")
	}
	v := s.settings.Current()
	return apierr.Conflict("This file was imported on %s, and BillCycle still holds what it brought. Undo that import "+
		"to import the file again.", utils.OnDay(v.General.DateFormat, at.In(zoneOf(v)).Format(time.DateOnly)))
}

// refuseUnlessEmpty refuses an import file to a BillCycle that holds any
// customer, product, document or payment, read through q. Settings, staff,
// taxes and custom fields set by hand are not records an import file
// brings, and stay out of the way.
func (s *Service) refuseUnlessEmpty(ctx context.Context, q *gorm.DB) error {
	for _, m := range []any{
		&models.Customer{}, &models.Product{}, &models.Invoice{}, &models.Quote{}, &models.CreditNote{},
		&models.Payment{}, &models.Subscription{}, &models.Project{},
	} {
		var ids []uint64
		if err := q.WithContext(ctx).Model(m).Limit(1).Pluck("id", &ids).Error; err != nil {
			return fmt.Errorf("see whether BillCycle is empty: %w", err)
		}
		if len(ids) > 0 {
			return errNotEmpty()
		}
	}
	return nil
}

// giveUp cancels each import in one of the states given, through tx at
// now, and deletes the file kept for it.
func (s *Service) giveUp(ctx context.Context, tx *gorm.DB, states []string, now time.Time) error {
	var ids []uint64
	if err := tx.WithContext(ctx).Model(&models.Import{}).Where("status IN ?", states).Pluck("id", &ids).Error; err != nil {
		return fmt.Errorf("find the imports to give up: %w", err)
	}
	if len(ids) == 0 {
		return nil
	}
	if err := tx.WithContext(ctx).Model(&models.Import{}).Where("id IN ?", ids).Updates(map[string]any{
		"status": models.ImportCancelled, "running_key": nil, "staged_until": nil, "updated_at": now,
	}).Error; err != nil {
		return fmt.Errorf("give up the earlier import: %w", err)
	}
	return unstage(ctx, tx, ids...)
}

// stage keeps data, the file of the import with id, through tx, in parts
// of models.FilePartSize.
func stage(ctx context.Context, tx *gorm.DB, id uint64, data []byte) error {
	for n := 0; n == 0 || n*models.FilePartSize < len(data); n++ {
		part := data[n*models.FilePartSize : min(len(data), (n+1)*models.FilePartSize)]
		row := models.FilePart{OwnerKind: models.FilePartImport, OwnerID: id, PartNo: n, Data: part}
		if err := tx.WithContext(ctx).Create(&row).Error; err != nil {
			return fmt.Errorf("keep the file: %w", err)
		}
	}
	return nil
}

// unstage deletes the files of the imports with ids, through tx.
func unstage(ctx context.Context, tx *gorm.DB, ids ...uint64) error {
	err := tx.WithContext(ctx).Where("owner_kind = ? AND owner_id IN ?", models.FilePartImport, ids).
		Delete(&models.FilePart{}).Error
	if err != nil {
		return fmt.Errorf("delete the file: %w", err)
	}
	return nil
}

// File is the file kept for the import with id, whole, or a refusal when
// none is kept: the import was done, given up, or its file kept so long
// that it was deleted.
func (s *Service) File(ctx context.Context, id uint64) ([]byte, error) {
	var parts []models.FilePart
	if err := s.db.WithContext(ctx).Where("owner_kind = ? AND owner_id = ?", models.FilePartImport, id).
		Order("part_no").Find(&parts).Error; err != nil {
		return nil, fmt.Errorf("read the file: %w", err)
	}
	if len(parts) == 0 {
		return nil, apierr.NotFound("The file is no longer kept: upload it again.")
	}
	var data []byte
	for _, p := range parts {
		data = append(data, p.Data...)
	}
	return data, nil
}

// Sweep deletes the files kept longer than StagedFor, giving up an import
// that was waiting on its file, and forgets each dry run older than that
// of an import never imported, which Settings › Data shows until then. An
// import that is running is let be: its run ends, or is found stopped.
func (s *Service) Sweep(ctx context.Context) error {
	now := s.now()
	var ids []uint64
	if err := s.db.WithContext(ctx).Model(&models.Import{}).
		Where("staged_until IS NOT NULL AND staged_until <= ? AND status NOT IN ?", now, running).
		Pluck("id", &ids).Error; err != nil {
		return fmt.Errorf("find the files kept too long: %w", err)
	}
	if len(ids) > 0 {
		err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
			if err := tx.WithContext(ctx).Model(&models.Import{}).Where("id IN ? AND status IN ?", ids, open).
				Updates(map[string]any{"status": models.ImportCancelled, "updated_at": now}).Error; err != nil {
				return fmt.Errorf("give up the imports kept too long: %w", err)
			}
			if err := tx.WithContext(ctx).Model(&models.Import{}).Where("id IN ?", ids).
				Update("staged_until", nil).Error; err != nil {
				return fmt.Errorf("forget the files kept too long: %w", err)
			}
			return unstage(ctx, tx, ids...)
		})
		if err != nil {
			return err
		}
		s.log.Info("deleted import files kept too long", "count", len(ids))
	}
	// The old dry runs are found first and forgotten by their IDs, as the
	// files are, so that the update locks only their imports: one that
	// looked through the table would lock it all on MySQL and MariaDB, the
	// import a run is writing included.
	old := func() *gorm.DB {
		return s.db.WithContext(ctx).Model(&models.Import{}).
			Where("dry_run_at <= ? AND status NOT IN ? AND result <> ''", now.Add(-StagedFor),
				[]string{models.ImportImported, models.ImportUndoing, models.ImportUndone})
	}
	var forget []uint64
	if err := old().Pluck("id", &forget).Error; err != nil {
		return fmt.Errorf("find the old dry runs: %w", err)
	}
	if len(forget) == 0 {
		return nil
	}
	if err := old().Where("id IN ?", forget).Updates(map[string]any{"result": "", "dry_run_key": "", "updated_at": now}).
		Error; err != nil {
		return fmt.Errorf("forget the old dry runs: %w", err)
	}
	return nil
}
