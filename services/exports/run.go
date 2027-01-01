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
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/utils"
)

// ActionExported is the trail's word for an export made: what it is of,
// its file and how large it came out.
const ActionExported = "data.exported"

// beat is how often a making says it is still alive; stale is how long
// after its last word a making is taken to have stopped with the server
// that ran it. They are the import's own, which the page's words share.
const (
	beat  = 2 * time.Second
	stale = 2 * time.Minute
)

// What an export that could not be made says, as the page shows it: one
// the server stopped while making; one found left as being made
// (failMaking), as the server that made it stopped, or as its making could
// not record how it ended; and one that went wrong for a reason of
// BillCycle's own, which is logged. Each is made again from the start.
const (
	stopped apierr.Phrase = "BillCycle stopped while it was being made. Start it again."
	lost    apierr.Phrase = "BillCycle stopped while making it, or could not record how it ended. Start it again."
	failed  apierr.Phrase = "Something went wrong on the server while it was being made. Start it again."
)

// Progress is how far the making of an export has come: Done of Total
// things done, each record and each document one, a document's PDF
// counting as many, as it takes longer.
type Progress struct {
	Done  int64 `json:"done"`
	Total int64 `json:"total"`
}

// meter tells the service how far the making of the export with id has
// come, as it goes.
type meter struct {
	s     *Service
	id    uint64
	done  int64
	total int64
}

// plan adds n to what there is to do.
func (m *meter) plan(n int64) {
	m.total += n
	m.s.mark(m.id, Progress{Done: m.done, Total: m.total})
}

// did adds n to what is done.
func (m *meter) did(n int64) {
	m.done += n
	m.s.mark(m.id, Progress{Done: m.done, Total: m.total})
}

// maker writes what an export of one kind holds into z, the ZIP that is
// its file, as members, telling m how far it has come.
type maker func(ctx context.Context, e *models.Export, z *zip.Writer, m *meter) error

// makers are what writes each kind of export, by its kind.
func (s *Service) makers() map[string]maker {
	return map[string]maker{models.ExportEverything: s.everything, models.ExportAccountant: s.accountant}
}

// Everything starts an export of everything, by by, written in l and made in
// the background (Run), unless one is being made already.
func (s *Service) Everything(ctx context.Context, by audit.Actor, l utils.Locale) (*models.Export, error) {
	name := "billcycle-export-" + s.Today() + ".zip"
	return s.begin(ctx, by, models.Export{Kind: models.ExportEverything, FileName: name, Language: string(l)})
}

// begin keeps e, an export of one kind just asked for by by, as being made,
// and asks this instance to make it next, unless another of its kind is
// being made. One of each kind is made at a time: a second is the same
// records over again, and two exports of everything at once would only
// take twice as long.
//
// No column holds a key only one export may hold, as an import's run does
// (models.Import.RunningKey): the export is kept first, and then whoever
// finds another of its kind being made that was kept before its own, by a
// lower ID, gives up its own, naming who asked for that one. At least one
// of two asked for at once goes ahead. On SQLite, whose writes take turns,
// it is the one with the lower ID, and the other gives up. On PostgreSQL,
// MySQL and MariaDB the one with the higher ID may look before the other
// is kept, and on a Galera cluster, whose nodes each give IDs of their
// own, the later of two may have the lower ID, or a node see what another
// kept a moment late: then both go ahead, which is harmless, as each is
// made whole.
//
// Its writes queue behind any other on SQLite (db.WithTx), as a long one,
// such as an import's, would otherwise outlast SQLite's wait for its turn.
func (s *Service) begin(ctx context.Context, by audit.Actor, e models.Export) (*models.Export, error) {
	if err := s.failStale(ctx); err != nil {
		return nil, err
	}
	if err := s.refuseBeside(ctx, e.Kind, 0); err != nil {
		return nil, err
	}
	now := s.now()
	e.Status, e.StartedBy, e.HeartbeatAt, e.CreatedAt, e.UpdatedAt = models.ExportMaking, by.Name, &now, now, now
	if by.ID != nil {
		e.StartedByID = *by.ID
	}
	if err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		// A try that was rolled back kept no ID.
		e.ID = 0
		return tx.WithContext(ctx).Create(&e).Error
	}); err != nil {
		return nil, fmt.Errorf("keep the export: %w", err)
	}
	if err := s.refuseBeside(ctx, e.Kind, e.ID); err != nil {
		if gone := db.WithTx(context.WithoutCancel(ctx), s.db, db.DefaultRetries, func(tx *gorm.DB) error {
			return tx.Delete(&models.Export{}, e.ID).Error
		}); gone != nil {
			s.log.Error("could not give up an export asked for twice", "export", e.ID, "error", gone)
		}
		return nil, err
	}
	s.enqueue(e.ID)
	s.log.Info("export asked for", "export", e.ID, "kind", e.Kind, "by", by.Name)
	return &e, nil
}

// refuseBeside refuses an export of kind while another of that kind is
// being made, naming who is making it and, for one for the accountant, its
// period: any other, when below is 0, as one is asked for; and once one is
// kept, with the ID below, one kept before it, with a lower ID, which goes
// ahead of it.
func (s *Service) refuseBeside(ctx context.Context, kind string, below uint64) error {
	q := s.db.WithContext(ctx).Where("status = ? AND kind = ?", models.ExportMaking, kind)
	if below != 0 {
		q = q.Where("id < ?", below)
	}
	var others []models.Export
	if err := q.Order("id").Limit(1).Find(&others).Error; err != nil {
		return fmt.Errorf("look for an export being made: %w", err)
	}
	if len(others) == 0 {
		return nil
	}
	o := others[0]
	if kind == models.ExportAccountant {
		format := s.settings.Current().General.DateFormat
		return apierr.Conflict("%s is making an export for your accountant already, of %s to %s. Start yours once "+
			"it is made.", o.StartedBy, utils.OnDay(format, o.FromOn), utils.OnDay(format, o.UntilOn))
	}
	return apierr.Conflict("%s is making an export of everything already. Download it once it is made.", o.StartedBy)
}

// enqueue asks this instance's runner (Run) to make the export with id.
func (s *Service) enqueue(id uint64) {
	s.mu.Lock()
	s.jobs = append(s.jobs, id)
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// next is the first export asked for and not yet begun, if any, which is
// this instance's (ours) from then on until its making ends (build).
func (s *Service) next() (uint64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.jobs) == 0 {
		return 0, false
	}
	id := s.jobs[0]
	s.jobs = s.jobs[1:]
	s.progress[id] = Progress{}
	return id, true
}

// ours reports whether this instance is making the export with id, or has
// it waiting to be made.
func (s *Service) ours(id uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, making := s.progress[id]
	return making || slices.Contains(s.jobs, id)
}

// Run makes the exports asked of this instance, each in its own goroutine,
// until ctx ends, once it has marked failed what the server left being
// made as it last stopped (startUp); then it waits for those under way to
// end. It is the server's own background work, whose context each making
// takes, so that a shutdown stops them, each marked failed.
func (s *Service) Run(ctx context.Context) {
	s.startUp(ctx)
	var under sync.WaitGroup
	defer under.Wait()
	for {
		for id, ok := s.next(); ok && ctx.Err() == nil; id, ok = s.next() {
			under.Go(func() { s.build(ctx, id) })
		}
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		}
	}
}

// startUp marks failed, on SQLite, which is one server's, every export
// still marked as being made that was asked for before this instance
// started: it was this server's before it stopped. One asked of this
// instance since, which may be asked for while Run is starting, waits in its
// queue (ours). Elsewhere another server may be making it, and one that
// stopped is found by its heartbeat (failStale).
func (s *Service) startUp(ctx context.Context) {
	if !db.SingleWriter(s.db) {
		return
	}
	if err := s.failMaking(ctx, nil, &s.since, s.ours, true); err != nil {
		s.log.Error("could not mark the stopped exports failed", "error", err)
	}
}

// made is the file an export's making wrote: its size and its hash.
type made struct {
	bytes int64
	sum   string
}

// build makes the export with id, unless it is no longer being made, and
// keeps what came of it (settle). It is ours until then.
func (s *Service) build(ctx context.Context, id uint64) {
	defer s.forget(id)
	var e models.Export
	if err := s.db.WithContext(ctx).Take(&e, id).Error; err != nil {
		s.log.Error("could not read an export to make", "export", id, "error", err)
		return
	}
	if e.Status != models.ExportMaking {
		return
	}
	start := time.Now()
	stop := s.heartbeat(ctx, id)
	file, err := s.write(ctx, &e)
	stop()
	if err != nil {
		s.log.Error("an export could not be made", "export", id, "error", err)
	}
	s.settle(ctx, &e, file, time.Since(start), err)
}

// write writes the file of export e, a ZIP of what its kind holds, part by
// part into the database as it goes.
func (s *Service) write(ctx context.Context, e *models.Export) (made, error) {
	write, ok := s.makers()[e.Kind]
	if !ok {
		return made{}, fmt.Errorf("make an export of %q: there is no such kind", e.Kind)
	}
	return s.writeWith(ctx, e, write)
}

// writeWith writes the file of export e as write writes what it holds.
func (s *Service) writeWith(ctx context.Context, e *models.Export, write maker) (made, error) {
	p := newParts(ctx, s.db, e.ID, s.partSize)
	z := zip.NewWriter(p)
	m := &meter{s: s, id: e.ID}
	if err := write(ctx, e, z, m); err != nil {
		return made{}, err
	}
	if err := z.Close(); err != nil {
		return made{}, fmt.Errorf("end the export's file: %w", err)
	}
	if err := p.Close(); err != nil {
		return made{}, err
	}
	n, sum := p.written()
	return made{bytes: n, sum: sum}, nil
}

// errGone is an export found no longer being made as its making ends:
// marked failed meanwhile, as a making whose heartbeat went unheard for
// too long is.
var errGone = errors.New("the export is no longer being made")

// settle keeps what the making of export e came to: made, with its file,
// for a day, and the trail's entry, in one transaction; or failed, with
// what was written of its file deleted, saying why. The row is changed last
// and only while it is still being made, so that a making found stopped
// meanwhile keeps nothing; the transaction reads at READ COMMITTED, as the
// heartbeat changed the row while the file was written
// (db.WithTxReadCommitted). A failure queues behind any other write on
// SQLite, as the transaction does; one that cannot be kept even so leaves
// the export to be found stopped (failStale).
func (s *Service) settle(ctx context.Context, e *models.Export, file made, took time.Duration, failure error) {
	// The server may be stopping, which is why a making whose context ended
	// failed, and what it came to is kept all the same.
	halted := ctx.Err() != nil
	ctx = context.WithoutCancel(ctx)
	now := s.now()
	if failure == nil {
		expires := now.Add(KeptFor)
		failure = db.WithTxReadCommitted(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
			by := audit.Staff(e.StartedByID, e.StartedBy)
			details := map[string]any{"kind": e.Kind, "file": e.FileName, "bytes": file.bytes}
			if e.Kind == models.ExportAccountant {
				details["from"], details["until"] = e.FromOn, e.UntilOn
			}
			if err := audit.Record(ctx, tx, now, audit.Event{Actor: by, Action: ActionExported, Details: details}); err != nil {
				return err
			}
			res := tx.WithContext(ctx).Model(&models.Export{}).Where("id = ? AND status = ?", e.ID, models.ExportMaking).
				Updates(map[string]any{
					"status": models.ExportMade, "byte_count": file.bytes, "file_sha256": file.sum, "made_at": now,
					"expires_at": expires, "heartbeat_at": nil, "updated_at": now,
				})
			if res.Error != nil {
				return fmt.Errorf("keep the export as made: %w", res.Error)
			}
			if res.RowsAffected == 0 {
				return errGone
			}
			return nil
		})
		if failure == nil {
			s.log.Info("export made", "export", e.ID, "kind", e.Kind, "bytes", file.bytes, "took_ms",
				took.Milliseconds())
			return
		}
		if !errors.Is(failure, errGone) {
			s.log.Error("could not keep an export as made", "export", e.ID, "error", failure)
		}
	}
	problem := failed
	if halted {
		problem = stopped
	}
	if err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&models.Export{}).Where("id = ? AND status = ?", e.ID, models.ExportMaking).
			Updates(map[string]any{
				"status": models.ExportFailed, "problem": string(problem), "heartbeat_at": nil, "updated_at": now,
			}).Error
	}); err != nil {
		s.log.Error("could not mark an export failed", "export", e.ID, "error", err)
	}
	if err := s.deleteParts(ctx, e.ID); err != nil {
		s.log.Error("could not delete what was made of an export", "export", e.ID, "error", err)
	}
}

// heartbeat says, every beat until the stop it returns is called, that the
// export with id is still being made, and how far it has come, from
// another connection than the making's. The making never holds a
// transaction that changes the export's row while it writes, each part
// being written in one of its own, and the transaction that ends it reads
// at READ COMMITTED. On SQLite, which is one server's, nothing else could
// take a making for stopped while the server runs, and how far it has come
// is kept in memory only (Progress), as an import's is.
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
			if err := s.db.WithContext(ctx).Model(&models.Export{}).
				Where("id = ? AND status = ?", id, models.ExportMaking).Updates(map[string]any{
				"heartbeat_at": s.now(), "done": p.Done, "total": p.Total,
			}).Error; err != nil && ctx.Err() == nil {
				s.log.Error("could not say an export is being made", "export", id, "error", err)
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

// mark keeps how far the making of the export with id has come, in memory.
func (s *Service) mark(id uint64, p Progress) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.progress[id] = p
}

// forget forgets how far the making of the export with id came, as it
// ended.
func (s *Service) forget(id uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.progress, id)
}

// Progress is how far the making of the export with id has come, and
// whether it is being made on this instance. The page reads it while the
// export is made, which on SQLite is the only place it is kept.
func (s *Service) Progress(id uint64) (Progress, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.progress[id]
	return p, ok
}

// failStale marks failed every export left being made by a making that
// stopped (staleFailed), as a request looks for them: on SQLite it does not
// wait while the database is busy writing, as it is while an import
// writes, the page asking every few seconds, and leaves what it finds then
// to the next request, and the file of each to the sweep.
func (s *Service) failStale(ctx context.Context) error { return s.staleFailed(ctx, false) }

// staleFailed marks failed every export left being made by a making that
// stopped. On PostgreSQL, MySQL and MariaDB that is one whose making last
// said it was alive longer than stale ago: the server that made it stopped
// with it. On SQLite, which is one server's, it is one asked for longer
// than stale ago that this server is neither making nor about to make
// (ours): its making ended without keeping what it came to, as not even its
// failure could be written, and nothing else would ever end it but the
// server starting again (startUp). wait says whether to wait for SQLite's
// write while another holds it, rather than mark nothing then.
func (s *Service) staleFailed(ctx context.Context, wait bool) error {
	before := s.now().Add(-stale)
	if db.SingleWriter(s.db) {
		return s.failMaking(ctx, nil, &before, s.ours, wait)
	}
	return s.failMaking(ctx, &before, nil, nil, wait)
}

// failMaking marks failed every export being made whose making last said
// it was alive before heard, when heard is given, that was asked for before
// asked, when asked is given, and that is not ours, when ours is given,
// and deletes what was written of its file. It waits for SQLite's write
// when wait is set; otherwise it marks nothing while the database is busy
// writing (db.TryWrite), and leaves the file to the sweep, as deleting it
// would wait.
//
// The exports are found first, by one read that locks nothing, and only
// those found are changed, by their IDs: on MySQL and MariaDB, an update
// that looked through the states' index would lock its gaps, which a
// making's last statement, moving its own export to made, has to write
// into, as an import's does (imports' failRuns).
func (s *Service) failMaking(ctx context.Context, heard, asked *time.Time, ours func(uint64) bool, wait bool) error {
	stale := func(q *gorm.DB) *gorm.DB {
		q = q.WithContext(ctx).Model(&models.Export{}).Where("status = ?", models.ExportMaking)
		if heard != nil {
			q = q.Where("heartbeat_at < ?", *heard)
		}
		if asked != nil {
			q = q.Where("created_at < ?", *asked)
		}
		return q
	}
	var ids []uint64
	if err := stale(s.db).Pluck("id", &ids).Error; err != nil {
		return fmt.Errorf("look for the stopped exports: %w", err)
	}
	if ours != nil {
		ids = slices.DeleteFunc(ids, ours)
	}
	if len(ids) == 0 {
		return nil
	}
	// Still stale as they are changed: a making that spoke meanwhile is let
	// be.
	mark := func(q *gorm.DB) error {
		res := stale(q).Where("id IN ?", ids).Updates(map[string]any{
			"status": models.ExportFailed, "problem": string(lost), "heartbeat_at": nil, "updated_at": s.now(),
		})
		if res.Error != nil {
			return fmt.Errorf("mark the stopped exports failed: %w", res.Error)
		}
		s.log.Warn("exports stopped with the server that made them", "count", res.RowsAffected)
		return nil
	}
	if wait {
		if err := db.WithTx(ctx, s.db, db.DefaultRetries, mark); err != nil {
			return err
		}
	} else if err := db.TryWrite(s.db, mark); errors.Is(err, db.ErrBusy) {
		return nil
	} else if err != nil {
		return err
	}
	if !wait && db.SingleWriter(s.db) {
		return nil
	}
	var gone []uint64
	if err := s.db.WithContext(ctx).Model(&models.Export{}).Where("id IN ? AND status = ?", ids,
		models.ExportFailed).Pluck("id", &gone).Error; err != nil {
		return fmt.Errorf("find the stopped exports: %w", err)
	}
	for _, id := range gone {
		if err := s.deleteParts(ctx, id); err != nil {
			return err
		}
	}
	return nil
}
