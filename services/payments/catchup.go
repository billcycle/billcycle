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

package payments

import (
	"context"
	"fmt"
	"time"

	"github.com/billcycle/billcycle/services/jobs"
)

const (
	// CatchUpEvery is how often the catch-up asks the provider for the events
	// it sent, for any that never arrived: sent to an address it could not
	// reach, or while the server was down for longer than the provider tries
	// an event again for.
	CatchUpEvery = time.Hour
	// catchUpSettle is how long the catch-up leaves the latest events to
	// arrive by themselves, so that it never races their delivery.
	catchUpSettle = 5 * time.Minute
	// catchUpOverlap is how far each catch-up looks back over what the last
	// covered, for an event the provider listed a little late.
	catchUpOverlap = 10 * time.Minute
	// catchUpFirst is how far back the first catch-up looks.
	catchUpFirst = 2 * time.Hour
	// catchUpFurthest is the furthest back any catch-up looks, within the
	// thirty days Stripe keeps its events.
	catchUpFurthest = 29 * 24 * time.Hour
)

// RunCatchUp catches up on the payment events at once, and every
// CatchUpEvery after, until ctx ends, and records how each run went.
func (s *Service) RunCatchUp(ctx context.Context) {
	for {
		n, err := s.CatchUp(ctx)
		if ctx.Err() != nil {
			return
		}
		s.recordCatchUp(ctx, n, err)
		timer := time.NewTimer(CatchUpEvery)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

// CatchUp asks the provider for the events of the kinds BillCycle acts on
// that it made since the last catch-up, and keeps any that never arrived, as
// Receive would have, marked as caught up, for the worker to apply. It
// answers how many it kept. While no provider takes payments, it has nothing
// to ask.
//
// An event the provider lists that BillCycle cannot keep is passed by, and
// logged: the rest are no less the provider's. Its errors are worded for
// Settings › Server, which says them on the provider's row: "Could not ask
// the payment provider for its events since 9:40 AM: …".
func (s *Service) CatchUp(ctx context.Context) (int, error) {
	if s.online == nil || !s.online.Ready() {
		return 0, nil
	}
	now := s.now()
	since, err := s.catchUpSince(ctx, now)
	if err != nil {
		return 0, err
	}
	bodies, err := s.online.Events(ctx, since, now.Add(-catchUpSettle))
	if err != nil {
		return 0, fmt.Errorf("could not ask the payment provider for its events: %w", err)
	}
	name := s.online.Name()
	kept := 0
	for _, raw := range bodies {
		ev, err := s.readEvent(raw)
		if err == nil && len(raw) > MaxEvent {
			err = fmt.Errorf("%d bytes, more than an event is", len(raw))
		}
		if err != nil {
			s.log.Warn("passed by an event the payment provider listed", "provider", name, "error", err)
			continue
		}
		ok, err := s.keepEvent(ctx, name, ev, raw, true)
		if err != nil {
			return kept, err
		}
		if ok {
			kept++
			s.log.Info("payment event caught up", "provider", name, "event", ev.ID, "type", ev.Type)
		}
	}
	if kept > 0 {
		s.NudgeEvents()
	}
	return kept, nil
}

// catchUpSince is where a catch-up at now begins: a little before where the
// last that went through ended, and two hours back for the first, but never
// further back than the provider keeps its events. The last that went through
// is taken to have run an interval before the run that first met the trouble
// the catch-up is in.
func (s *Service) catchUpSince(ctx context.Context, now time.Time) (time.Time, error) {
	since := now.Add(-catchUpFirst)
	if s.runs != nil {
		last, ok, err := s.runs.Last(ctx, jobs.CatchUp)
		if err != nil {
			return since, fmt.Errorf("could not find where the last catch-up ended: %w", err)
		}
		if ok {
			ran := last.LastRunAt
			if last.FailingSince != nil {
				ran = last.FailingSince.Add(-CatchUpEvery)
			}
			since = ran.Add(-catchUpSettle - catchUpOverlap)
		}
	}
	if furthest := now.Add(-catchUpFurthest); since.Before(furthest) {
		since = furthest
	}
	return since, nil
}

// recordCatchUp keeps how a catch-up went, for Settings › Server: how many
// events it kept, or the trouble it met, which the provider's health says.
func (s *Service) recordCatchUp(ctx context.Context, n int, err error) {
	if err != nil {
		s.log.Error("could not catch up on the payment events", "error", err)
	}
	switch {
	case s.runs == nil:
	case err != nil:
		s.runs.Failed(ctx, jobs.CatchUp, err)
	default:
		s.runs.Counted(ctx, jobs.CatchUp, n)
	}
}
