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

package payments_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// sentOnce is the event the stand-in sent of Harbor's payment, as it sent it,
// for a test that lists it as the provider would.
func sentOnce(t *testing.T, w *world) []byte {
	t.Helper()
	prov := stand()
	box := catching(prov)
	paidOnline(t, w, prov)
	return box.of(t, prov, "payment_intent.succeeded")[0].body
}

// Events the provider made that never arrived are found by the catch-up,
// which keeps them as caught up, for the worker to apply as any other. One
// that arrives after all is kept once, and a catch-up that finds nothing new
// keeps nothing.
func TestCatchingUpOnEventsThatNeverArrived(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	box := catching(prov)
	svc, harbor, _, p := paidOnline(t, w, prov)
	w.clock = now.Add(10 * time.Minute)
	if n, err := svc.CatchUp(t.Context()); err != nil || n != 1 {
		t.Fatalf("CatchUp = %d, %v; want 1 kept", n, err)
	}
	e := w.eventOf(t, "payment_intent.succeeded")
	if !e.CaughtUp || e.Status != models.EventPending || !e.ReceivedAt.Equal(w.clock) || !e.OccurredAt.Equal(now) ||
		e.PaymentID == nil || *e.PaymentID != p.ID || *e.CustomerID != harbor.ID {
		t.Errorf("caught up %+v", e)
	}
	apply(t, svc, 1)
	failed := testsupport.Failures(t, w.db)
	box.takeIn(t, prov, svc, "payment_intent.succeeded")
	testsupport.Answered(t, failed())
	// The catch-up passes by the event it holds, rather than meet it again
	// in the index on its ID.
	if n, err := svc.CatchUp(t.Context()); err != nil || n != 0 || len(w.events(t)) != 1 || len(failed()) != 1 {
		t.Errorf("CatchUp again = %d, %v, with %d events kept, meeting %d statements that failed", n, err,
			len(w.events(t)), len(failed()))
	}
	if e := w.eventOf(t, "payment_intent.succeeded"); e.Status != models.EventProcessed || !e.CaughtUp {
		t.Errorf("the event came to %+v", e)
	}
}

// A catch-up asks which of the events listed BillCycle holds already, a
// hundred at a time, and passes those by without trying to keep them again.
func TestACatchUpPassesByTheEventsHeld(t *testing.T) {
	w := newWorld(t)
	good := sentOnce(t, w)
	var bodies [][]byte
	for i := range 120 {
		bodies = append(bodies, bytes.Replace(good, []byte(`"id":"evt_dev_`), fmt.Appendf(nil, `"id":"evt_dev_m%03d_`, i), 1))
	}
	prov := stand()
	prov.events = func(time.Time, time.Time) ([][]byte, error) { return bodies, nil }
	svc := paying(t, w, prov)
	if n, err := svc.CatchUp(t.Context()); err != nil || n != 120 {
		t.Fatalf("CatchUp = %d, %v; want 120 kept", n, err)
	}
	failed := testsupport.Failures(t, w.db)
	if n, err := svc.CatchUp(t.Context()); err != nil || n != 0 || len(w.events(t)) != 120 || len(failed()) != 0 {
		t.Errorf("CatchUp again = %d, %v, with %d events kept, meeting %v", n, err, len(w.events(t)), failed())
	}
}

// A catch-up looks back from a little before where the last that went
// through ended, and two hours for the first, but never further than the
// provider keeps its events; the last five minutes it leaves to arrive by
// themselves.
func TestWhereACatchUpLooks(t *testing.T) {
	for _, tt := range []struct {
		name  string
		last  *models.JobRun
		since time.Time
	}{
		{"the first", nil, now.Add(-2 * time.Hour)},
		{"after one that went through", &models.JobRun{LastRunAt: now.Add(-time.Hour)}, now.Add(-75 * time.Minute)},
		{
			"in trouble since",
			&models.JobRun{LastRunAt: now.Add(-time.Hour), FailingSince: new(now.Add(-3 * time.Hour))},
			now.Add(-4*time.Hour - 15*time.Minute),
		},
		{"long ago", &models.JobRun{LastRunAt: now.Add(-40 * 24 * time.Hour)}, now.Add(-29 * 24 * time.Hour)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			var asked [][2]time.Time
			prov := stand()
			prov.events = func(since, until time.Time) ([][]byte, error) {
				asked = append(asked, [2]time.Time{since, until})
				return nil, nil
			}
			l := newLooks()
			l.catchUp = tt.last
			n, err := working(t, w, prov, l).CatchUp(t.Context())
			if err != nil || n != 0 || len(asked) != 1 || !asked[0][0].Equal(tt.since) ||
				!asked[0][1].Equal(now.Add(-5*time.Minute)) {
				t.Errorf("CatchUp = %d, %v, asking %v; want from %v", n, err, asked, tt.since)
			}
		})
	}
}

// While no provider takes payments, a catch-up has nothing to ask.
func TestACatchUpWithoutAProvider(t *testing.T) {
	w := newWorld(t)
	unready := online{name: devpay.Name, events: func(time.Time, time.Time) ([][]byte, error) {
		t.Error("the provider was asked")
		return nil, nil
	}}
	for _, prov := range []payments.Online{nil, unready} {
		if n, err := paying(t, w, prov).CatchUp(t.Context()); err != nil || n != 0 {
			t.Errorf("CatchUp = %d, %v", n, err)
		}
	}
}

// An event the provider lists that BillCycle cannot keep is passed by, and
// the rest kept. A catch-up fails, saying what it was doing, when the
// provider does not answer, or the database does not.
func TestWhatACatchUpPassesByAndFailsWith(t *testing.T) {
	listing := func(bodies ...[]byte) func(time.Time, time.Time) ([][]byte, error) {
		return func(time.Time, time.Time) ([][]byte, error) { return bodies, nil }
	}
	t.Run("passed by", func(t *testing.T) {
		w := newWorld(t)
		good := sentOnce(t, w)
		// An event as good, but for its own ID and more bytes than an event
		// is, as spaces, which JSON allows: kept, it would be a second.
		big := bytes.TrimSpace(bytes.Replace(good, []byte(`"id":"evt_dev_`), []byte(`"id":"evt_dev_big`), 1))
		big = append(bytes.TrimSuffix(big, []byte("}")), strings.Repeat(" ", payments.MaxEvent)+"}"...)
		prov := stand()
		prov.events = listing([]byte("not an event"), big, []byte("{\"id\":\"evt_dev_\xff\"}"), good)
		if n, err := paying(t, w, prov).CatchUp(t.Context()); err != nil || n != 1 || len(w.events(t)) != 1 {
			t.Errorf("CatchUp = %d, %v, with %d events kept", n, err, len(w.events(t)))
		}
	})

	for _, tt := range []struct {
		name   string
		prov   func(online) online
		looks  func(*looks)
		fault  *testsupport.Fault
		says   string
		target error
	}{
		{
			name: "the provider",
			prov: func(o online) online {
				o.events = func(time.Time, time.Time) ([][]byte, error) {
					return nil, fmt.Errorf("list events: %w", provider.ErrUnavailable)
				}
				return o
			},
			says: "could not ask the payment provider for its events", target: provider.ErrUnavailable,
		},
		{
			name:  "where the last ended",
			looks: func(l *looks) { l.lastErr = testsupport.ErrInjected },
			says:  "could not find where the last catch-up ended", target: testsupport.ErrInjected,
		},
		{
			name:  "looking for those kept already",
			fault: &testsupport.Fault{Op: testsupport.Query, Table: "payment_events"},
			says:  "could not look for the events kept already", target: testsupport.ErrInjected,
		},
		{
			name:  "keeping one",
			fault: &testsupport.Fault{Op: testsupport.Create, Table: "payment_events"},
			says:  "keep payment event", target: testsupport.ErrInjected,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			good := sentOnce(t, w)
			prov := stand()
			prov.events = listing(good)
			if tt.prov != nil {
				prov = tt.prov(prov)
			}
			l := newLooks()
			if tt.looks != nil {
				tt.looks(l)
			}
			if tt.fault != nil {
				testsupport.Fail(t, w.db, *tt.fault)
			}
			n, err := working(t, w, prov, l).CatchUp(t.Context())
			if n != 0 || err == nil || !strings.Contains(err.Error(), tt.says) || !errors.Is(err, tt.target) {
				t.Errorf("CatchUp = %d, %v; want %q", n, err, tt.says)
			}
		})
	}
}

// The catch-up runs when the server starts, and every hour after, keeping how
// each run went for Settings › Server; it stops with the server, keeping
// nothing of a run it stopped in.
func TestTheCatchUp(t *testing.T) {
	t.Run("counted", func(t *testing.T) {
		w := newWorld(t)
		good := sentOnce(t, w)
		prov := stand()
		prov.events = func(time.Time, time.Time) ([][]byte, error) { return [][]byte{good}, nil }
		l := newLooks()
		run(t, working(t, w, prov, l).RunCatchUp)
		l.next(t, "catch_up: counted 1")
	})

	t.Run("failed", func(t *testing.T) {
		w := newWorld(t)
		prov := stand()
		prov.events = func(time.Time, time.Time) ([][]byte, error) { return nil, provider.ErrUnavailable }
		l := newLooks()
		run(t, working(t, w, prov, l).RunCatchUp)
		l.next(t, "catch_up: failed: could not ask the payment provider for its events: "+provider.ErrUnavailable.Error())
	})

	t.Run("stopped mid-run", func(t *testing.T) {
		w := newWorld(t)
		ctx, stop := context.WithCancel(t.Context())
		prov := stand()
		prov.events = func(time.Time, time.Time) ([][]byte, error) {
			stop()
			return nil, nil
		}
		l := newLooks()
		svc := working(t, w, prov, l)
		done := make(chan struct{})
		go func() {
			defer close(done)
			svc.RunCatchUp(ctx)
		}()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("the catch-up did not stop")
		}
		select {
		case got := <-l.ran:
			t.Errorf("the run was kept: %q", got)
		default:
		}
	})

	t.Run("keeping no record", func(t *testing.T) {
		w := newWorld(t)
		asked := make(chan struct{}, 1)
		prov := stand()
		prov.events = func(time.Time, time.Time) ([][]byte, error) {
			asked <- struct{}{}
			return nil, nil
		}
		run(t, paying(t, w, prov).RunCatchUp)
		select {
		case <-asked:
		case <-time.After(10 * time.Second):
			t.Fatal("the catch-up did not ask the provider")
		}
	})
}
