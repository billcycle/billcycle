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
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
)

// Direct is an import file imported at once, in the foreground, as the
// import command imports one: its name and its bytes, who it is recorded
// as, and whether it is a dry run only, which writes nothing at all.
type Direct struct {
	Name   string
	Data   []byte
	By     audit.Actor
	DryRun bool
	// Choices are what it brings: every kind the file holds, as the
	// command takes them all, and the earlier links unless they are left
	// out; and whether it invites the people who had a login.
	Choices Choices
	// Progress, when set, is told how far the run has come.
	Progress func(Progress)
}

// DirectRun is what an import made at once came to: what its file holds,
// and who wrote it when, as its manifest says, nothing when it could not
// be read; what stops the import, or what it brings and what is worth
// knowing; how long its write took; and its import's ID, once it is kept.
type DirectRun struct {
	Found     Found
	WrittenBy string
	WrittenAt time.Time
	Result    Result
	Took      time.Duration
	Import    uint64
}

// RunDirect imports d at once, as a run in the background does (execute),
// as its choices say: it reads the file, works the import out
// in memory, and writes it in one transaction, which it keeps only when it
// is not a dry run and nothing stopped it. The run is its own dry run.
//
// The import's own row is written first in that transaction, holding the
// right to run as a run from the page holds it, so that no other run goes
// on beside it, and Settings › Data shows the import once it is kept and
// can undo it. An upload not yet imported is given up, as another upload
// would give it up. A dry run writes nothing at all, its row included.
//
// The transaction reads at READ COMMITTED, as a run's does. Nothing else
// changes the import's own row while it writes: nobody sees the row until
// it is kept, and no heartbeat speaks for it. But a server running beside
// the command goes on changing rows that the transaction changes after it
// first read: a count's, which numbering a document or raising a next
// number by hand moves, and which the import moves on as its write ends
// (moveCounters); and an upload's, which it gives up. MariaDB with
// snapshot isolation on refuses those at REPEATABLE READ
// (db.WithTxReadCommitted).
func (s *Service) RunDirect(ctx context.Context, d Direct) (*DirectRun, error) {
	tell := func(p Progress) {
		if d.Progress != nil {
			d.Progress(p)
		}
	}
	tell(Progress{Phase: PhaseReading})
	b, ps, err := sources[models.ImportSourceFile].Read(ctx, Staged{Name: d.Name, Data: d.Data}, d.Choices)
	if err != nil {
		return nil, err
	}
	out := &DirectRun{}
	if ps.Count() > 0 {
		out.Result = Result{Problems: ps}
		return out, nil
	}
	out.Found = found(b.File, s.settings.Current().Invoicing)
	out.WrittenBy, out.WrittenAt = b.File.Manifest.WrittenBy, writtenAt(b.File.Manifest)
	tell(Progress{Phase: PhaseChecking})
	w := s.newWork(b, d.By)
	w.progress, w.invite = d.Progress, d.Choices.Invite
	if err := w.check(ctx); err != nil {
		return nil, err
	}
	if w.problems.Count() > 0 {
		out.Result = w.result()
		return out, nil
	}
	imp := s.direct(d, b, out.Found)
	start := time.Now()
	err = db.WithTxReadCommitted(ctx, s.db, 0, func(tx *gorm.DB) error {
		if err := s.refuseUnlessEmpty(ctx, tx); err != nil {
			e, ok := apierr.As(err)
			if !ok {
				return err
			}
			w.problems.Add(Problem{Text: e.Message})
			return errRolledBack
		}
		if err := s.claimDirect(ctx, tx, imp); err != nil {
			return err
		}
		w.importID = imp.ID
		if err := w.write(ctx, tx); err != nil {
			return err
		}
		if w.problems.Count() > 0 || d.DryRun {
			return errRolledBack
		}
		return s.imported(ctx, tx, imp, w, time.Since(start))
	})
	out.Took = time.Since(start)
	if err != nil && !errors.Is(err, errRolledBack) {
		return nil, err
	}
	out.Result = w.result()
	if err == nil {
		out.Import = imp.ID
		s.log.Info("import written", "import", imp.ID, "took_ms", out.Took.Milliseconds(), "by", d.By.Name)
	}
	return out, nil
}

// direct is the import made at once of d, whose file read as b holds what
// was found, as it is kept while it runs: importing, and holding the right
// to run. Nothing of its file is kept, as it is read whole at once.
func (s *Service) direct(d Direct, b *Batch, found Found) *models.Import {
	now := s.now()
	sum := sha256.Sum256(d.Data)
	run := models.ImportRunning
	written := writtenAt(b.File.Manifest)
	imp := &models.Import{
		Source: models.ImportSourceFile, Status: models.ImportImporting, FileName: fileName(d.Name),
		FileSHA256: hex.EncodeToString(sum[:]), ByteCount: int64(len(d.Data)), WrittenBy: b.File.Manifest.WrittenBy,
		WrittenAt: &written, Found: jsonOf(found), Choices: jsonOf(d.Choices), StartedBy: d.By.Name, RunningKey: &run,
		HeartbeatAt: &now, CreatedAt: now, UpdatedAt: now,
	}
	if d.By.ID != nil {
		imp.StartedByID = *d.By.ID
	}
	return imp
}

// claimDirect keeps imp, an import made at once, through tx, its
// transaction, holding the right to run, once any import not yet imported
// is given up: refused while another import runs, which holds that right
// itself.
func (s *Service) claimDirect(ctx context.Context, tx *gorm.DB, imp *models.Import) error {
	var busy int64
	if err := tx.WithContext(ctx).Model(&models.Import{}).Where("status IN ?", running).Count(&busy).Error; err != nil {
		return fmt.Errorf("look for an import running: %w", err)
	}
	if busy > 0 {
		return errRunning()
	}
	if err := s.giveUp(ctx, tx, open, imp.CreatedAt); err != nil {
		return err
	}
	if err := tx.WithContext(db.ExpectDuplicate(ctx)).Create(imp).Error; err != nil {
		// A run that began meanwhile holds the right to run.
		if db.IsDuplicateKey(err) {
			return errRunning()
		}
		return fmt.Errorf("keep the import: %w", err)
	}
	return nil
}
