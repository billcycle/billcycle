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
	"sync"
	"testing"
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
