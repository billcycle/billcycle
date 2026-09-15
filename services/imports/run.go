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
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
)

// ActionImported is the trail's word for an import written: its file, what
// it brought of each kind, and how long it took.
const ActionImported = "data.imported"

// The phases of a run, as its progress names them: reading the file,
// checking its records in memory, and writing them; or, for an undo,
// deleting them.
const (
	PhaseReading  = "reading"
	PhaseChecking = "checking"
	PhaseWriting  = "writing"
	PhaseUndoing  = "undoing"
)

// Progress is how far a run has come: its phase, and in the writing, how
// many of the records it writes are written, of how many.
type Progress struct {
	Phase string `json:"phase"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
}

// beat is how often a run says it is still running, and a run that waits
// its turn tries again; stale is how long after its last word a run is
// taken to have stopped with the server that ran it.
const (
	beat  = 2 * time.Second
	stale = 2 * time.Minute
)

// sqliteBound is the longest a dry run's write may have taken for its
// import to be run from the page on SQLite, which holds every other change,
// a sign-in's included, for as long as the import writes.
const sqliteBound = 20 * time.Second

// What a run that ended without writing anything says, as the page shows
// it: one the server stopped during, one that went wrong for a reason of
// BillCycle's own, which is logged, and an upload that could not be read
// for one.
const (
	stopped = "BillCycle stopped while it ran. Nothing was written."
	failed  = "Something went wrong on the server, and nothing was written. Try the dry run again."
	unread  = "Something went wrong on the server while it read the file. Upload it again."
)

// running are the states of an import whose run holds the right to run,
// which nothing may cut short; open those of an import still to be
// imported or given up, whose file is kept for it.
var (
	running = []string{models.ImportDryRunning, models.ImportImporting, models.ImportUndoing}
	open    = []string{
		models.ImportCounting, models.ImportCounted, models.ImportWaiting, models.ImportReady,
		models.ImportProblems, models.ImportFailed,
	}
)

// errRunning refuses what would cut short an import's run, or start one
// beside it.
func errRunning() error {
	return apierr.Conflict("An import is running. Try again once it has ended.")
}

// errChanged refuses what was asked of an import that another request
// moved on meanwhile.
func errChanged() error {
	return apierr.Conflict("The import changed meanwhile. Look at it again.")
}

// runKind is what a run does.
type runKind int

const (
	// runCount reads an upload and counts what it holds.
	runCount runKind = iota
	// runDry works the import out and writes it, then rolls it back.
	runDry
	// runImport does the same, and keeps it.
	runImport
	// runUndo takes an import back out.
	runUndo
)

// job is a run asked of this instance: of the import with id, by whom, and
// as which choices.
type job struct {
	kind    runKind
	id      uint64
	by      audit.Actor
	choices Choices
}

// dryRunKey is what a dry run of the file with sum, as choices say, is
// known by: the import that follows it must be of the same file and the
// same choices, every one of them, the kinds in whatever order they were
// left out.
func dryRunKey(sum string, choices Choices) string {
	leave := slices.Clone(choices.Leave)
	slices.Sort(leave)
	choices.Leave = slices.Compact(leave)
	h := sha256.Sum256([]byte(sum + "\n" + jsonOf(choices)))
	return hex.EncodeToString(h[:])
}

// DryRun starts the dry run of the import with id, by by, as choices say:
// the import worked out and written in full, then rolled back, in the
// background. It waits its turn while another import's run holds the
// right to run. A CSV file's choices are where its columns go, as
// csvChoices keeps them.
func (s *Service) DryRun(ctx context.Context, by audit.Actor, id uint64, choices Choices) (*models.Import, error) {
	imp, err := s.current(ctx, id)
	if err != nil {
		return nil, err
	}
	switch {
	case imp.Status == models.ImportCounting:
		return nil, apierr.Conflict("BillCycle is still reading the file. Try again once it has counted it.")
	case imp.Status == models.ImportWaiting || slices.Contains(running, imp.Status):
		return nil, errRunning()
	case !slices.Contains(open, imp.Status):
		return nil, apierr.Conflict("This import can no longer have a dry run.")
	case imp.Found == "":
		return nil, apierr.Conflict("This file cannot be read. Upload it again, or another.")
	}
	var found Found
	if err := json.Unmarshal([]byte(imp.Found), &found); err != nil {
		return nil, fmt.Errorf("read what the file holds: %w", err)
	}
	if imp.Source == models.ImportSourceCSV {
		if choices, err = csvChoices(imp.Holds, found, choices); err != nil {
			return nil, err
		}
		return s.queue(ctx, imp, job{kind: runDry, id: id, by: by, choices: choices})
	}
	// Only a CSV file's columns are matched, and only its records may be
	// BillCycle's already.
	choices.Columns, choices.Existing = nil, ""
	for _, kind := range choices.Leave {
		if !slices.ContainsFunc(found.Kinds, func(k FoundKind) bool { return k.Kind == kind }) {
			return nil, apierr.Validation("The file holds no %s to leave out.", kind).
				WithDetails(map[string]any{"field": "leave"})
		}
	}
	return s.queue(ctx, imp, job{kind: runDry, id: id, by: by, choices: choices})
}

// Import starts writing the import with id for good, by by, in the
// background: the same as its dry run, which must have been of the same
// file and choices (key), and kept. On SQLite, a file whose dry run took
// longer than sqliteBound to write is refused, as BillCycle would hold
// every other change for as long.
func (s *Service) Import(ctx context.Context, by audit.Actor, id uint64, key string) (*models.Import, error) {
	imp, err := s.current(ctx, id)
	if err != nil {
		return nil, err
	}
	if imp.Status == models.ImportWaiting || slices.Contains(running, imp.Status) {
		return nil, errRunning()
	}
	if imp.Status != models.ImportReady || imp.DryRunKey == "" || key != imp.DryRunKey {
		return nil, apierr.Conflict("Do a dry run of these choices first.")
	}
	if bound := s.bound(imp); bound != "" {
		return nil, apierr.Conflict("%s", bound)
	}
	var choices Choices
	if err := json.Unmarshal([]byte(imp.Choices), &choices); err != nil {
		return nil, fmt.Errorf("read the dry run's choices: %w", err)
	}
	return s.queue(ctx, imp, job{kind: runImport, id: id, by: by, choices: choices})
}

// bound is why imp may not be imported from the page, in words: on SQLite,
// its dry run's write took longer than sqliteBound, and BillCycle would
// hold every other change for as long. It is "" when it may.
func (s *Service) bound(imp *models.Import) string {
	took := time.Duration(imp.DryRunMs) * time.Millisecond
	if !db.SingleWriter(s.db) || took <= sqliteBound {
		return ""
	}
	if imp.Source == models.ImportSourceCSV {
		// The command reads import files only. A CSV file's rows stand
		// apart, so one in parts is the same import, part by part.
		return fmt.Sprintf("This file takes %s to write, and BillCycle on SQLite holds every other change "+
			"meanwhile. Split it into smaller files, each with the row of column names first, and import them one "+
			"after another, or move to PostgreSQL first.", Spoken(took))
	}
	return fmt.Sprintf("This file takes %s to write, and BillCycle on SQLite holds every other change meanwhile. "+
		"Import it with the command, with BillCycle stopped, or move to PostgreSQL first.", Spoken(took))
}

// Cancel gives up the import with id before it is imported, and deletes
// the file kept for it. One that is running, or that went further, is
// refused.
func (s *Service) Cancel(ctx context.Context, id uint64) error {
	imp, err := s.current(ctx, id)
	if err != nil {
		return err
	}
	if slices.Contains(running, imp.Status) {
		return errRunning()
	}
	if !slices.Contains(open, imp.Status) {
		return apierr.Conflict("This import can no longer be cancelled.")
	}
	return s.cancel(ctx, imp)
}

// cancel gives up imp, as it was read, unless it was moved on meanwhile.
func (s *Service) cancel(ctx context.Context, imp *models.Import) error {
	id, now := imp.ID, s.now()
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		res := tx.WithContext(ctx).Model(&models.Import{}).Where("id = ? AND status = ?", id, imp.Status).
			Updates(map[string]any{"status": models.ImportCancelled, "staged_until": nil, "updated_at": now})
		if res.Error != nil {
			return fmt.Errorf("cancel the import: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return errChanged()
		}
		return unstage(ctx, tx, id)
	})
	if err != nil {
		return err
	}
	s.log.Info("import cancelled", "import", id)
	return nil
}

// current is the import with id, or a refusal when there is none, once
// any run another server stopped with is marked failed (failStale).
func (s *Service) current(ctx context.Context, id uint64) (*models.Import, error) {
	if err := s.failStale(ctx); err != nil {
		return nil, err
	}
	var imp models.Import
	if err := s.db.WithContext(ctx).Take(&imp, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apierr.NotFound("There is no import %d.", id)
		}
		return nil, fmt.Errorf("read the import: %w", err)
	}
	return &imp, nil
}

// queue asks this instance for j, a run of imp, which waits its turn from
// now on, unless imp was moved on meanwhile. A dry run forgets the one
// before it, and keeps the choices it is of.
func (s *Service) queue(ctx context.Context, imp *models.Import, j job) (*models.Import, error) {
	now := s.now()
	cols := map[string]any{
		"status": models.ImportWaiting, "heartbeat_at": now, "phase": "", "done": 0, "total": 0, "problem": "",
		"updated_at": now,
	}
	if j.kind == runDry {
		cols["choices"], cols["dry_run_key"] = jsonOf(j.choices), ""
	}
	res := s.db.WithContext(ctx).Model(&models.Import{}).Where("id = ? AND status = ?", imp.ID, imp.Status).
		Updates(cols)
	if res.Error != nil {
		return nil, fmt.Errorf("ask for the run: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, errChanged()
	}
	s.enqueue(j)
	s.log.Info("import run asked for", "import", imp.ID, "commit", j.kind == runImport, "by", j.by.Name)
	return s.current(ctx, imp.ID)
}

// enqueue asks this instance's runner (Run) for j, after what it was asked
// for before.
func (s *Service) enqueue(j job) {
	s.mu.Lock()
	s.jobs = append(s.jobs, j)
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// next is the first run asked for and not yet begun, if any.
func (s *Service) next() (job, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.jobs) == 0 {
		return job{}, false
	}
	j := s.jobs[0]
	s.jobs = s.jobs[1:]
	return j, true
}

// Run makes the runs asked of this instance, one at a time, until ctx ends,
// once it has taken up what the server left as it last stopped (start). It
// is the server's own background work, whose context each run takes, so
// that a shutdown rolls back what a run was writing.
func (s *Service) Run(ctx context.Context) {
	s.start(ctx)
	for {
		for j, ok := s.next(); ok && ctx.Err() == nil; j, ok = s.next() {
			s.do(ctx, j)
		}
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		}
	}
}

// start takes up what the server left as it last stopped: on SQLite, which
// is one server's, a run still marked as waiting or running was this
// server's, and is marked failed; and on every engine, an upload still to
// be read is read.
func (s *Service) start(ctx context.Context) {
	if db.SingleWriter(s.db) {
		if err := s.failRuns(ctx, nil); err != nil {
			s.log.Error("could not mark the stopped imports failed", "error", err)
		}
	}
	var ids []uint64
	if err := s.db.WithContext(ctx).Model(&models.Import{}).Where("status = ?", models.ImportCounting).
		Pluck("id", &ids).Error; err != nil {
		s.log.Error("could not find the uploads still to read", "error", err)
	}
	for _, id := range ids {
		s.enqueue(job{kind: runCount, id: id})
	}
}

// do makes the run j, once it holds the right to run, and keeps what it
// came to. Reading an upload needs no right, as it writes nothing but the
// import's own row.
func (s *Service) do(ctx context.Context, j job) {
	switch j.kind {
	case runCount:
		s.count(ctx, j.id)
		return
	case runUndo:
		// An undo claimed the right to run as it was asked for (Undo).
		defer s.forget(j.id)
		s.mark(j.id, Progress{Phase: PhaseUndoing})
		stop := s.heartbeat(ctx, j.id)
		reason, err := s.undo(ctx, j)
		stop()
		if err != nil {
			s.log.Error("an import's undo failed", "import", j.id, "error", err)
		}
		s.settleUndo(ctx, j, reason, err)
		return
	}
	if !s.claim(ctx, j) {
		return
	}
	defer s.forget(j.id)
	stop := s.heartbeat(ctx, j.id)
	out, err := s.execute(ctx, j)
	stop()
	if err != nil {
		s.log.Error("an import's run failed", "import", j.id, "error", err)
	}
	s.settle(ctx, j, out, err)
}

// count reads and counts the upload of the import with id (Count), and
// marks the import failed when that fails for a reason of BillCycle's own,
// which is logged, so that the page asks for the file again. One the server
// stopped during is left to be read again as it starts.
func (s *Service) count(ctx context.Context, id uint64) {
	s.mark(id, Progress{Phase: PhaseReading})
	defer s.forget(id)
	err := s.Count(ctx, id)
	if err == nil || ctx.Err() != nil {
		return
	}
	s.log.Error("could not read an import's file", "import", id, "error", err)
	if err := s.db.WithContext(ctx).Model(&models.Import{}).Where("id = ? AND status = ?", id, models.ImportCounting).
		Updates(map[string]any{"status": models.ImportFailed, "problem": unread, "updated_at": s.now()}).
		Error; err != nil {
		s.log.Error("could not mark an import's reading failed", "import", id, "error", err)
	}
}

// claim waits until the run j holds the right to run, the import's
// running_key, which one import holds at a time on every instance, trying
// again every beat and saying meanwhile that it waits. It reports whether
// it holds it: false when the import was moved on meanwhile, or ctx ended.
// A run another server stopped with is failed first (failStale), so that
// its right is let go.
func (s *Service) claim(ctx context.Context, j job) bool {
	status := models.ImportDryRunning
	if j.kind == runImport {
		status = models.ImportImporting
	}
	for {
		if err := s.failStale(ctx); err != nil {
			s.log.Error("could not mark the stopped imports failed", "error", err)
		}
		now := s.now()
		res := s.db.WithContext(db.ExpectDuplicate(ctx)).Model(&models.Import{}).
			Where("id = ? AND status = ?", j.id, models.ImportWaiting).Updates(map[string]any{
			"running_key": models.ImportRunning, "status": status, "heartbeat_at": now, "updated_at": now,
		})
		switch {
		case res.Error == nil && res.RowsAffected == 1:
			s.mark(j.id, Progress{Phase: PhaseReading})
			return true
		case res.Error == nil:
			return false
		case !db.IsDuplicateKey(res.Error):
			s.log.Error("could not claim the run of an import", "import", j.id, "error", res.Error)
		}
		// Another import's run holds the right: this one says it still
		// waits, so that it is not taken for stopped.
		if err := s.db.WithContext(ctx).Model(&models.Import{}).
			Where("id = ? AND status = ?", j.id, models.ImportWaiting).Update("heartbeat_at", now).Error; err != nil {
			s.log.Error("could not say an import waits", "import", j.id, "error", err)
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(s.beat):
		}
	}
}

// outcome is what a run came to: the import as it was read as the run
// began, what it came to, how long its write took, and whether it was
// kept.
type outcome struct {
	imp    *models.Import
	result Result
	took   time.Duration
	kept   bool
}

// errRolledBack ends an import's transaction without keeping what it
// wrote: a dry run's always, and any run's that found what stops it.
var errRolledBack = errors.New("rolled back")

// execute makes the run j: it reads the import's file as j's choices say,
// works the import out in memory, and writes it in one transaction, which
// it keeps as imported when j is the import and nothing stopped it, and
// otherwise rolls all of back. Only the write holds the transaction:
// reading and checking come before it. A BillCycle that came to hold
// records since the file was uploaded takes it no more, nor one that
// imported the same CSV file meanwhile (refuseWhere). The transaction
// reads at READ COMMITTED, as the run's heartbeat changes the import's
// row while it writes, and the transaction changes that row as it ends
// (imported).
func (s *Service) execute(ctx context.Context, j job) (outcome, error) {
	var imp models.Import
	if err := s.db.WithContext(ctx).Take(&imp, j.id).Error; err != nil {
		return outcome{}, fmt.Errorf("read the import: %w", err)
	}
	out := outcome{imp: &imp}
	data, err := s.File(ctx, j.id)
	if err != nil {
		return out, err
	}
	b, ps, err := sources[imp.Source].Read(ctx, Staged{Name: imp.FileName, Data: data, Holds: imp.Holds}, j.choices)
	if err != nil {
		return out, err
	}
	if ps.Count() > 0 {
		out.result = Result{Problems: ps}
		return out, nil
	}
	s.mark(j.id, Progress{Phase: PhaseChecking})
	w := s.newWork(b, j.by)
	w.importID, w.progress, w.invite = j.id, func(p Progress) { s.mark(j.id, p) }, j.choices.Invite
	if err := w.check(ctx); err != nil {
		return out, err
	}
	if w.problems.Count() == 0 {
		start := time.Now()
		err := db.WithTxReadCommitted(ctx, s.db, 0, func(tx *gorm.DB) error {
			if err := s.refuseWhere(ctx, tx, &imp); err != nil {
				e, ok := apierr.As(err)
				if !ok {
					return err
				}
				w.problems.Add(Problem{Text: e.Message})
				return errRolledBack
			}
			if err := w.write(ctx, tx); err != nil {
				return err
			}
			if w.problems.Count() > 0 || j.kind != runImport {
				return errRolledBack
			}
			return s.imported(ctx, tx, &imp, w, time.Since(start))
		})
		out.took = time.Since(start)
		if err != nil && !errors.Is(err, errRolledBack) {
			return out, err
		}
		out.kept = err == nil
	}
	out.result = w.result()
	return out, nil
}

// imported keeps imp as imported, through tx, the import's own
// transaction, once w is written, which took took: the trail's entry; its
// file, deleted, as BillCycle holds its records now; the invitations of
// the people who had a login, when it was asked to send them
// (invitePeople); and its own row, last of all, so that the run's word
// that it is still running, which touches that row from another
// connection, never waits long. That word may have changed the row since
// the transaction first read, which is why the transaction reads at READ
// COMMITTED: MariaDB refuses the change at REPEATABLE READ, with snapshot
// isolation on (db.WithTxReadCommitted).
func (s *Service) imported(ctx context.Context, tx *gorm.DB, imp *models.Import, w *work, took time.Duration) error {
	now := s.now()
	if err := unstage(ctx, tx, imp.ID); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, now, audit.Event{Actor: w.by, Action: ActionImported, Details: map[string]any{
		"file": imp.FileName, "brought": w.brought(), "took_ms": took.Milliseconds(),
	}}); err != nil {
		return err
	}
	if err := s.invitePeople(ctx, tx, w); err != nil {
		return err
	}
	if err := tx.WithContext(ctx).Model(&models.Import{}).Where("id = ?", imp.ID).Updates(map[string]any{
		"status": models.ImportImported, "imported_at": now, "imported_by": w.by.Name, "took_ms": took.Milliseconds(),
		"counters_before": jsonOf(w.moved), "ids_before": jsonOf(w.before), "result": jsonOf(w.result()),
		"running_key": nil, "staged_until": nil, "phase": "", "done": 0, "total": 0, "updated_at": now,
	}).Error; err != nil {
		return fmt.Errorf("keep the import as imported: %w", err)
	}
	return nil
}

// settle keeps what the run j came to, out, unless it was kept as imported
// in its own transaction, and lets go of the right to run. A dry run that
// found nothing to stop it leaves the import ready, under the key of its
// file and choices, and one that found something lists what; a run that
// failed says so, as one the server stopped during does. Nothing is kept
// of a run whose import was given up meanwhile.
func (s *Service) settle(ctx context.Context, j job, out outcome, failure error) {
	if out.kept {
		s.log.Info("import written", "import", j.id, "took_ms", out.took.Milliseconds(), "by", j.by.Name)
		return
	}
	// The server may be stopping, which is why a run whose context ended
	// failed, and what the run came to is kept all the same.
	halted := ctx.Err() != nil
	ctx = context.WithoutCancel(ctx)
	now := s.now()
	cols := map[string]any{"running_key": nil, "phase": "", "done": 0, "total": 0, "updated_at": now}
	switch {
	case failure != nil:
		cols["status"], cols["problem"], cols["dry_run_key"] = models.ImportFailed, failed, ""
		if halted {
			cols["problem"] = stopped
		}
	case out.result.Problems.Count() > 0:
		cols["status"], cols["result"], cols["dry_run_key"] = models.ImportProblems, jsonOf(out.result), ""
	default:
		cols["status"], cols["result"] = models.ImportReady, jsonOf(out.result)
		cols["dry_run_key"] = dryRunKey(out.imp.FileSHA256, j.choices)
	}
	if failure == nil && j.kind == runDry {
		cols["dry_run_at"], cols["dry_run_by"], cols["dry_run_ms"] = now, j.by.Name, out.took.Milliseconds()
	}
	if err := s.db.WithContext(ctx).Model(&models.Import{}).
		Where("id = ? AND running_key = ?", j.id, models.ImportRunning).Updates(cols).Error; err != nil {
		s.log.Error("could not keep what an import's run came to", "import", j.id, "error", err)
		return
	}
	s.log.Info("import run ended", "import", j.id, "status", cols["status"], "commit", j.kind == runImport,
		"problems", out.result.Problems.Count(), "took_ms", out.took.Milliseconds())
}

// heartbeat says, every beat until the stop it returns is called, that the
// run of the import with id is still running, and how far it has come:
// from another connection than the run's, which never waits long, as the
// run's transaction touches the import's row only in its last statement,
// and reads at READ COMMITTED, to change the row these words changed.
// SQLite writes one transaction at a time, and the run holds it, so there
// how far it has come is kept in memory only (Progress), and nothing else
// could take the run for stopped.
func (s *Service) heartbeat(ctx context.Context, id uint64) (stop func()) {
	if db.SingleWriter(s.db) {
		return func() {}
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(s.beat)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			p, _ := s.Progress(id)
			if err := s.db.WithContext(ctx).Model(&models.Import{}).
				Where("id = ? AND running_key = ?", id, models.ImportRunning).Updates(map[string]any{
				"heartbeat_at": s.now(), "phase": p.Phase, "done": p.Done, "total": p.Total,
			}).Error; err != nil && ctx.Err() == nil {
				s.log.Error("could not say an import runs", "import", id, "error", err)
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

// mark keeps how far the run of the import with id has come, in memory.
func (s *Service) mark(id uint64, p Progress) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.progress[id] = p
}

// forget forgets how far the run of the import with id came, as it ended.
func (s *Service) forget(id uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.progress, id)
}

// Progress is how far the run of the import with id has come, and whether
// the run is under way on this instance. The page reads it while the run
// writes, which on SQLite is the only place it is kept.
func (s *Service) Progress(id uint64) (Progress, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.progress[id]
	return p, ok
}

// failStale marks failed every run whose last word that it was still
// running came longer than stale ago: one the server that ran it stopped
// with. On SQLite, which is one server's, there is none but at startup
// (Run), and a long write holds the database, so it marks none.
func (s *Service) failStale(ctx context.Context) error {
	if db.SingleWriter(s.db) {
		return nil
	}
	before := s.now().Add(-stale)
	return s.failRuns(ctx, &before)
}

// failRuns marks failed every run waiting or running whose last word that
// it was came before before, or every one when before is nil: its right
// to run is let go, and it wrote nothing, as its transaction never ended.
// An undo stopped so undid nothing, and its import is imported again.
//
// The runs are found first, by one read that locks nothing, and only those
// found are changed, by their IDs. The page asks every second while a run
// writes, and each asking looks for stopped runs: on MySQL and MariaDB, an
// update that looked through the states' index would lock its gaps, which
// the run's last statement, moving its own import to another state, has to
// write into, and the two would deadlock.
func (s *Service) failRuns(ctx context.Context, before *time.Time) error {
	now := s.now()
	stops := []struct {
		from []string
		cols map[string]any
	}{
		{[]string{models.ImportWaiting, models.ImportDryRunning, models.ImportImporting}, map[string]any{
			"status": models.ImportFailed, "problem": stopped, "dry_run_key": "",
		}},
		{[]string{models.ImportUndoing}, map[string]any{"status": models.ImportImported, "problem": undoStopped}},
	}
	stale := func(from []string) *gorm.DB {
		q := s.db.WithContext(ctx).Model(&models.Import{}).Where("status IN ?", from)
		if before != nil {
			q = q.Where("heartbeat_at < ?", *before)
		}
		return q
	}
	var from []string
	for _, stop := range stops {
		from = append(from, stop.from...)
	}
	var ids []uint64
	if err := stale(from).Pluck("id", &ids).Error; err != nil {
		return fmt.Errorf("look for the stopped imports: %w", err)
	}
	if len(ids) == 0 {
		return nil
	}
	for _, stop := range stops {
		cols := map[string]any{"running_key": nil, "phase": "", "done": 0, "total": 0, "updated_at": now}
		maps.Copy(cols, stop.cols)
		// Still stale as they are changed: a run that spoke meanwhile is let be.
		res := stale(stop.from).Where("id IN ?", ids).Updates(cols)
		if res.Error != nil {
			return fmt.Errorf("mark the stopped imports failed: %w", res.Error)
		}
		if res.RowsAffected > 0 {
			s.log.Warn("imports stopped with the server that ran them", "count", res.RowsAffected)
		}
	}
	return nil
}

// Spoken is d as a sentence says it, to the second: "1 minute 12 seconds",
// or "less than a second" for what took no longer.
func Spoken(d time.Duration) string {
	secs := int(d.Round(time.Second) / time.Second)
	if secs == 0 {
		return "less than a second"
	}
	minutes, seconds := secs/60, secs%60
	var parts []string
	if minutes > 0 {
		parts = append(parts, counted(minutes, "minute"))
	}
	if seconds > 0 || minutes == 0 {
		parts = append(parts, counted(seconds, "second"))
	}
	return strings.Join(parts, " ")
}

// counted is n of what word names, as a sentence says it: "1 minute", "12
// seconds".
func counted(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}
