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
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/payments/provider"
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

// RunCatchUp catches up on each provider's payment events at once, and every
// CatchUpEvery after, until ctx ends, and records how each provider's run
// went.
func (s *Service) RunCatchUp(ctx context.Context) {
	for {
		for _, c := range s.catchUps() {
			n, err := s.catchUpOn(ctx, c)
			if ctx.Err() != nil {
				return
			}
			s.recordCatchUp(ctx, c, n, err)
		}
		timer := time.NewTimer(CatchUpEvery)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

// catchUp is a provider whose events the catch-up asks for, and the job its
// runs are kept under (services/jobs).
type catchUp struct {
	from Online
	job  string
}

// catchUps are the providers whose events the catch-up asks for, the card
// provider first. Each keeps its runs under a job of its own, so that each
// looks back from where its own last run ended, and one provider out of
// reach never hides how the other fares: the card provider's under
// jobs.CatchUp, as it was while it was the only one, and PayPal's under
// jobs.CatchUpPayPal.
func (s *Service) catchUps() []catchUp {
	var out []catchUp
	if s.cards != nil {
		out = append(out, catchUp{from: s.cards, job: jobs.CatchUp})
	}
	if s.paypal != nil {
		out = append(out, catchUp{from: s.paypal, job: jobs.CatchUpPayPal})
	}
	return out
}

// CatchUpJob is the job the catch-up on the provider called name keeps its
// runs under (catchUps), for Settings › Server to say the trouble it is in on
// that provider's row of Health; "" for a provider this server has none of.
func (s *Service) CatchUpJob(name string) string {
	for _, c := range s.catchUps() {
		if c.from.Name() == name {
			return c.job
		}
	}
	return ""
}

// CatchUp catches up on every provider's events (catchUpOn), and answers how
// many it kept of them all. One provider failing does not keep the next from
// its turn; their errors are answered together.
func (s *Service) CatchUp(ctx context.Context) (int, error) {
	kept := 0
	var errs []error
	for _, c := range s.catchUps() {
		n, err := s.catchUpOn(ctx, c)
		kept += n
		errs = append(errs, err)
	}
	return kept, errors.Join(errs...)
}

// catchUpOn asks the provider of c for the events of the kinds BillCycle acts
// on that it made since its last catch-up, and keeps any that never arrived,
// as Receive would have, marked as caught up, for the worker to apply. It
// answers how many it kept. While the provider takes no payments, it has
// nothing to ask.
//
// An event the provider lists that BillCycle cannot keep is passed by, and
// logged: the rest are no less the provider's. Its errors are worded for
// Settings › Server, which says them on the provider's row: "Could not ask
// the payment provider for its events since 9:40 AM: …".
func (s *Service) catchUpOn(ctx context.Context, c catchUp) (int, error) {
	if !c.from.Ready() {
		return 0, nil
	}
	now := s.now()
	since, err := s.catchUpSince(ctx, c.job, now)
	if err != nil {
		return 0, err
	}
	bodies, err := c.from.Events(ctx, since, now.Add(-catchUpSettle))
	if err != nil {
		return 0, fmt.Errorf("could not ask the payment provider for its events: %w", err)
	}
	name := c.from.Name()
	var listed []caught
	for _, raw := range bodies {
		ev, err := readEvent(c.from, raw)
		if err == nil && len(raw) > MaxEvent {
			err = fmt.Errorf("%d bytes, more than an event is", len(raw))
		}
		if err != nil {
			s.log.Warn("passed by an event the payment provider listed", "provider", name, "error", err)
			continue
		}
		listed = append(listed, caught{ev: ev, raw: raw})
	}
	held, err := s.heldEvents(ctx, name, listed)
	if err != nil {
		return 0, err
	}
	kept := 0
	for _, e := range listed {
		if held[e.ev.ID] {
			continue
		}
		ok, err := s.keepEvent(ctx, name, e.ev, e.raw, true)
		if err != nil {
			return kept, err
		}
		if ok {
			kept++
			s.log.Info("payment event caught up", "provider", name, "event", e.ev.ID, "type", e.ev.Type)
		}
	}
	if kept > 0 {
		s.NudgeEvents()
	}
	return kept, nil
}

// caught is an event a catch-up found listed, read, and as it was listed.
type caught struct {
	ev  provider.Event
	raw []byte
}

// heldEventsAtOnce is how many event IDs heldEvents names in one statement.
const heldEventsAtOnce = 100

// heldEvents is which of the events listed BillCycle holds already, from the
// provider called name, by their IDs. Nearly every event a catch-up finds
// arrived by itself long before, and is passed by without trying to keep it
// again, which the database would refuse.
func (s *Service) heldEvents(ctx context.Context, name string, listed []caught) (map[string]bool, error) {
	ids := make([]string, len(listed))
	for i, e := range listed {
		ids[i] = e.ev.ID
	}
	held := make(map[string]bool, len(ids))
	for part := range slices.Chunk(ids, heldEventsAtOnce) {
		var have []string
		if err := s.db.WithContext(ctx).Model(&models.PaymentEvent{}).
			Where("provider = ? AND event_id IN ?", name, part).Pluck("event_id", &have).Error; err != nil {
			return nil, fmt.Errorf("could not look for the events kept already: %w", err)
		}
		for _, id := range have {
			held[id] = true
		}
	}
	return held, nil
}

// catchUpSince is where a catch-up at now, whose runs are kept under job,
// begins: a little before where the last that went through ended, and two
// hours back for the first, but never further back than the provider keeps
// its events. The last that went through is taken to have run an interval
// before the run that first met the trouble the catch-up is in.
func (s *Service) catchUpSince(ctx context.Context, job string, now time.Time) (time.Time, error) {
	since := now.Add(-catchUpFirst)
	if s.runs != nil {
		last, ok, err := s.runs.Last(ctx, job)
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

// recordCatchUp keeps how the catch-up on c's provider went, for Settings ›
// Server: how many events it kept, or the trouble it met, which the
// provider's health says.
func (s *Service) recordCatchUp(ctx context.Context, c catchUp, n int, err error) {
	if err != nil {
		s.log.Error("could not catch up on the payment events", "provider", c.from.Name(), "error", err)
	}
	switch {
	case s.runs == nil:
	case err != nil:
		s.runs.Failed(ctx, c.job, err)
	default:
		s.runs.Counted(ctx, c.job, n)
	}
}
