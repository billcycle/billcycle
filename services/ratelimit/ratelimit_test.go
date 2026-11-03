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

package ratelimit

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }
func newClock() *clock                   { return &clock{t: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)} }

func TestTakeSlidesItsWindow(t *testing.T) {
	c := newClock()
	m := NewMemory(c.now)
	for i := range 3 {
		if !m.Take("addr:192.0.2.1", 3, time.Hour) {
			t.Fatalf("event %d refused", i+1)
		}
		c.advance(10 * time.Minute)
	}
	if m.Take("addr:192.0.2.1", 3, time.Hour) {
		t.Fatal("the fourth event in the hour was allowed")
	}
	// The first event leaves the window an hour after it happened, and only
	// then is there room.
	c.advance(29 * time.Minute)
	if m.Take("addr:192.0.2.1", 3, time.Hour) {
		t.Fatal("allowed before the first event left the window")
	}
	c.advance(time.Minute)
	if !m.Take("addr:192.0.2.1", 3, time.Hour) {
		t.Fatal("refused after the first event left the window")
	}
}

// An address counts for the network it is on: its line's /64 where it is an
// IPv6 one, however it is written, and itself where it is an IPv4 one,
// written as either.
func TestNetwork(t *testing.T) {
	for _, tt := range []struct{ name, address, want string }{
		{"IPv4", "203.0.113.7", "203.0.113.7"},
		{"the next IPv4 one", "203.0.113.8", "203.0.113.8"},
		{"IPv4 written as IPv6", "::ffff:203.0.113.7", "203.0.113.7"},
		{"IPv6", "2001:db8:77:1::1", "2001:db8:77:1::/64"},
		{"another on its line", "2001:db8:77:1:a11:ce:f00d:9", "2001:db8:77:1::/64"},
		{"written whole", "2001:0DB8:0077:0001:0000:0000:0000:0001", "2001:db8:77:1::/64"},
		{"the next line", "2001:db8:77:2::1", "2001:db8:77:2::/64"},
		{"with a zone", "fe80::1%en0", "fe80::/64"},
		{"no address", "unix socket", "unix socket"},
		{"nothing", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := Network(tt.address); got != tt.want {
				t.Fatalf("Network(%q) = %q, want %q", tt.address, got, tt.want)
			}
		})
	}
}

func TestRefusedEventsAreNotCounted(t *testing.T) {
	c := newClock()
	m := NewMemory(c.now)
	m.Take("k", 1, time.Hour)
	for range 10 {
		c.advance(time.Minute)
		if m.Take("k", 1, time.Hour) {
			t.Fatal("over the limit, but allowed")
		}
	}
	c.advance(50 * time.Minute)
	if !m.Take("k", 1, time.Hour) {
		t.Fatal("still refused an hour after the only counted event")
	}
}

func TestFullAddAndUntil(t *testing.T) {
	c := newClock()
	m := NewMemory(c.now)
	start := c.now()
	if m.Full("user:lchen", 2, time.Hour) || !m.Until("user:lchen", 2, time.Hour).IsZero() {
		t.Fatal("full before anything was added")
	}
	m.Add("user:lchen", time.Hour)
	c.advance(10 * time.Minute)
	if m.Full("user:lchen", 2, time.Hour) {
		t.Fatal("full after one of two")
	}
	m.Add("user:lchen", time.Hour)
	c.advance(10 * time.Minute)
	m.Add("user:lchen", time.Hour)
	if !m.Full("user:lchen", 2, time.Hour) {
		t.Fatal("not full after three of two")
	}
	// Room comes when only one is left in the window: once the second has
	// left it, an hour after it happened.
	if got, want := m.Until("user:lchen", 2, time.Hour), start.Add(10*time.Minute+time.Hour); !got.Equal(want) {
		t.Fatalf("Until = %s, want %s", got, want)
	}
	c.advance(time.Hour)
	if m.Full("user:lchen", 2, time.Hour) || !m.Until("user:lchen", 2, time.Hour).IsZero() {
		t.Fatal("still full after the window passed")
	}
}

func TestAKeyIsBounded(t *testing.T) {
	m := NewMemory(newClock().now)
	for range maxPerKey + 10 {
		m.Add("k", time.Hour)
	}
	if n := len(m.entries["k"].times); n != maxPerKey {
		t.Fatalf("the key holds %d events, want %d", n, maxPerKey)
	}
}

func TestIdleKeysAreSwept(t *testing.T) {
	c := newClock()
	m := NewMemory(c.now)
	for _, addr := range []string{"a", "b", "c"} {
		m.Take(addr, 5, time.Minute)
	}
	if m.Len() != 3 {
		t.Fatalf("Len = %d", m.Len())
	}
	c.advance(2 * time.Minute)
	m.Take("d", 5, time.Minute)
	if m.Len() != 1 {
		t.Fatalf("Len after the sweep = %d, want only the new key", m.Len())
	}
}

// Requests are answered at once, so one limiter is taken from by many at
// once; the race detector checks it holds.
func TestTakeFromMany(t *testing.T) {
	m := NewMemory(nil)
	var allowed sync.WaitGroup
	var mu sync.Mutex
	n := 0
	for range 50 {
		allowed.Go(func() {
			if m.Take("k", 20, time.Hour) {
				mu.Lock()
				n++
				mu.Unlock()
			}
		})
	}
	allowed.Wait()
	if n != 20 {
		t.Fatalf("%d of 50 allowed, want 20", n)
	}
}

// hold is a place there is room for, so nothing is waited for.
func hold(t *testing.T, m *Memory, key string, limit int, window time.Duration) *Place {
	t.Helper()
	p, until, err := m.Hold(t.Context(), key, limit, window)
	if p == nil || !until.IsZero() || err != nil {
		t.Fatalf("Hold = %v, until %s, %v, want a place", p, until, err)
	}
	return p
}

// A place counts only when it is settled so, and only once: one given back
// leaves the limit as it was, whatever is done with it after.
func TestAPlaceIsSettledOnce(t *testing.T) {
	for _, tt := range []struct {
		name   string
		settle func(p *Place)
		counts int
	}{
		{"counted", (*Place).Count, 1},
		{"given back", (*Place).GiveBack, 0},
		{"counted twice", func(p *Place) { p.Count(); p.Count() }, 1},
		{"counted, then given back", func(p *Place) { p.Count(); p.GiveBack() }, 1},
		{"given back, then counted", func(p *Place) { p.GiveBack(); p.Count() }, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := NewMemory(newClock().now)
			tt.settle(hold(t, m, "k", 3, time.Hour))
			if e := m.entries["k"]; len(e.times) != tt.counts || e.held != 0 {
				t.Fatalf("%d counted and %d held, want %d and none", len(e.times), e.held, tt.counts)
			}
		})
	}
	// Somebody no limit is for holds no place, and settles it all the same.
	var none *Place
	none.Count()
	none.GiveBack()
}

// Once the events counted fill the limit, there is no place to wait for: it
// is refused at once, until the first of them leaves the window.
func TestHoldIsRefusedOnceTheLimitIsFull(t *testing.T) {
	c := newClock()
	m := NewMemory(c.now)
	start := c.now()
	hold(t, m, "k", 2, time.Hour).Count()
	c.advance(10 * time.Minute)
	hold(t, m, "k", 2, time.Hour).Count()
	c.advance(10 * time.Minute)
	p, until, err := m.Hold(t.Context(), "k", 2, time.Hour)
	if p != nil || err != nil || !until.Equal(start.Add(time.Hour)) || !until.Equal(m.Until("k", 2, time.Hour)) {
		t.Fatalf("Hold = %v, until %s, %v, want it refused until %s", p, until, err, start.Add(time.Hour))
	}
	// A limit of nothing at all is always full, with no end to it.
	if p, until, err := m.Hold(t.Context(), "none", 0, time.Hour); p != nil || !until.IsZero() || err != nil {
		t.Fatalf("under a limit of none, Hold = %v, until %s, %v", p, until, err)
	}
	c.advance(40 * time.Minute)
	hold(t, m, "k", 2, time.Hour).GiveBack()
}

// answered is what Hold answered somebody who had to wait.
type answered struct {
	name  string
	place *Place
	until time.Time
	err   error
}

// waiting asks for a place under "k" for somebody, whose answer comes on the
// channel, and returns once they are waiting for it. It runs in a synctest
// bubble.
func waiting(ctx context.Context, m *Memory, name string, limit int, answers chan answered) {
	go func() {
		p, until, err := m.Hold(ctx, "k", limit, time.Hour)
		answers <- answered{name, p, until, err}
	}()
	synctest.Wait()
}

// none fails the test when somebody waiting has been answered.
func none(t *testing.T, answers chan answered) {
	t.Helper()
	synctest.Wait()
	select {
	case a := <-answers:
		t.Fatalf("%s was answered %+v, want them still waiting", a.name, a)
	default:
	}
}

// While others hold the places left, the next waits, and those waiting are
// let in one for each place given back, in the order they came.
func TestThoseWaitingAreLetInAsPlacesComeFree(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := NewMemory(nil)
		m.Add("k", time.Hour)
		first, second := hold(t, m, "k", 3, time.Hour), hold(t, m, "k", 3, time.Hour)
		answers := make(chan answered, 3)
		for _, name := range []string{"third", "fourth", "fifth"} {
			waiting(t.Context(), m, name, 3, answers)
		}
		none(t, answers)
		var held []*Place
		for _, step := range []struct {
			free func()
			name string
		}{{first.GiveBack, "third"}, {second.GiveBack, "fourth"}} {
			step.free()
			a := <-answers
			if a.name != step.name || a.place == nil || a.err != nil {
				t.Fatalf("answered %+v, want the %s let in", a, step.name)
			}
			held = append(held, a.place)
			// They hold the place now, so the next still waits.
			none(t, answers)
		}
		// One of the two counts, and there is still a place to wait for;
		// both do, and there is none.
		held[0].Count()
		none(t, answers)
		held[1].Count()
		if a := <-answers; a.name != "fifth" || a.place != nil || a.until.IsZero() {
			t.Fatalf("answered %+v, want the fifth refused", a)
		}
	})
}

// Those waiting when the last event the limit takes is counted are all
// refused, until when it has room again: nobody waits for a place that will
// not come.
func TestThoseWaitingAreRefusedOnceTheLimitIsFull(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := NewMemory(nil)
		p := hold(t, m, "k", 1, time.Hour)
		answers := make(chan answered, 2)
		waiting(t.Context(), m, "second", 1, answers)
		waiting(t.Context(), m, "third", 1, answers)
		time.Sleep(time.Minute)
		none(t, answers)
		p.Count()
		until := time.Now().Add(time.Hour)
		for range 2 {
			if a := <-answers; a.place != nil || a.err != nil || !a.until.Equal(until) {
				t.Fatalf("answered %+v, want refused until %s", a, until)
			}
		}
	})
}

// A request given up while it waits stops waiting, and holds up nobody
// behind it.
func TestAWaitGivenUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := NewMemory(nil)
		p := hold(t, m, "k", 1, time.Hour)
		answers := make(chan answered, 2)
		ctx, cancel := context.WithCancel(t.Context())
		waiting(ctx, m, "given up", 1, answers)
		waiting(t.Context(), m, "behind it", 1, answers)
		cancel()
		if a := <-answers; a.name != "given up" || a.place != nil || !errors.Is(a.err, context.Canceled) {
			t.Fatalf("answered %+v, want the one given up told so", a)
		}
		none(t, answers)
		p.GiveBack()
		a := <-answers
		if a.name != "behind it" || a.place == nil {
			t.Fatalf("answered %+v, want the one behind it let in", a)
		}
		a.place.GiveBack()
		// A request given up in the moment it is answered has the answer: it
		// holds the place, and settles it as any other does. Which of the
		// two it sees first is chance, so it is given many.
		for range 100 {
			p, _, err := m.Hold(ctx, "k", 1, time.Hour)
			if p == nil || err != nil {
				t.Fatalf("Hold = %v, %v, want the place there is", p, err)
			}
			p.GiveBack()
		}
	})
}

// A place whose holder panics is given back on the way out, where giving it
// back was deferred.
func TestAPanicGivesThePlaceBack(t *testing.T) {
	m := NewMemory(newClock().now)
	func() {
		defer func() {
			if recover() == nil {
				t.Error("nothing panicked")
			}
		}()
		defer hold(t, m, "k", 1, time.Hour).GiveBack()
		panic("in between")
	}()
	hold(t, m, "k", 1, time.Hour).GiveBack()
}

// A key somebody holds a place under, or waits under, is not swept, however
// long that takes: what settles the place and who waits for it are kept
// there.
func TestAKeyWithAPlaceHeldIsNotSwept(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := NewMemory(nil)
		p := hold(t, m, "k", 1, time.Minute)
		answers := make(chan answered, 1)
		waiting(t.Context(), m, "waiting", 1, answers)
		time.Sleep(2 * time.Hour)
		m.Take("another", 1, time.Minute) // which sweeps
		p.GiveBack()
		a := <-answers
		if a.place == nil {
			t.Fatalf("answered %+v, want them let in", a)
		}
		time.Sleep(2 * time.Hour)
		m.Take("another", 1, time.Minute)
		if a.place.Count(); !m.Full("k", 1, time.Hour) {
			t.Fatal("what was held through a sweep was not counted")
		}
		time.Sleep(2 * time.Hour)
		m.Take("another", 1, time.Minute)
		if m.Len() != 1 {
			t.Fatalf("%d keys after a sweep with no place held, want the one just used", m.Len())
		}
	})
}

// However many come at once, no more are let in than the limit has room for,
// at any moment and in all, and the rest are refused once it is full.
func TestHoldFromMany(t *testing.T) {
	const limit, many = 20, 300
	m := NewMemory(nil)
	var (
		mu                 sync.Mutex
		inside, most, held int
		refused            int
		all                sync.WaitGroup
	)
	for range many {
		all.Go(func() {
			p, until, err := m.Hold(t.Context(), "k", limit, time.Hour)
			defer p.GiveBack()
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err != nil:
				t.Error(err)
			case p == nil:
				if refused++; until.IsZero() {
					t.Error("refused without saying until when")
				}
			default:
				held++
				inside++
				most = max(most, inside)
				mu.Unlock()
				time.Sleep(time.Millisecond)
				mu.Lock()
				inside--
				p.Count()
			}
		})
	}
	all.Wait()
	if held != limit || refused != many-limit || most > limit {
		t.Fatalf("%d let in, at most %d at once, and %d refused, want %d and %d", held, most, refused, limit, many-limit)
	}
}

// Under a limit of one, always given back, everybody has their turn, one at
// a time, and those given up while they wait leave no place taken and
// nobody waiting.
func TestTurnsOfOne(t *testing.T) {
	const many = 300
	m := NewMemory(nil)
	var (
		inside    sync.Mutex
		all       sync.WaitGroup
		had, left = make([]bool, many), make([]bool, many)
	)
	for i := range many {
		all.Go(func() {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if i%3 == 0 {
				all.Go(cancel)
			}
			p, _, err := m.Hold(ctx, "k", 1, time.Hour)
			if err != nil {
				left[i] = true
				return
			}
			defer p.GiveBack()
			if !inside.TryLock() {
				t.Error("two had their turn at once")
				return
			}
			had[i] = true
			inside.Unlock()
		})
	}
	all.Wait()
	for i := range many {
		if had[i] == left[i] || left[i] && i%3 != 0 {
			t.Fatalf("number %d had a turn: %v, gave up: %v", i, had[i], left[i])
		}
	}
	if e := m.entries["k"]; e.held != 0 || len(e.waiting) != 0 || len(e.times) != 0 {
		t.Fatalf("after them all, %d held, %d waiting and %d counted", e.held, len(e.waiting), len(e.times))
	}
}
