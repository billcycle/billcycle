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

// Package ratelimit counts events in sliding windows, so that sign-in can slow
// down somebody guessing passwords.
//
// The windows are kept in memory, by each instance. A limit is there to slow
// abuse down, and kept per instance it is only as many times looser as there
// are instances, which for BillCycle is one or a few. Keys are never secrets:
// callers pass an address or a username.
package ratelimit

import (
	"sync"
	"time"
)

// maxPerKey bounds what one key holds, whatever the limits asked for, so a
// caller adding without checking cannot grow a key without end.
const maxPerKey = 1000

// Memory counts events per key in a sliding window, in this process.
type Memory struct {
	now func() time.Time

	mu        sync.Mutex
	entries   map[string]*entry
	lastSweep time.Time
}

type entry struct {
	times  []time.Time
	window time.Duration
}

// NewMemory returns an empty limiter. now is the clock; nil means time.Now.
func NewMemory(now func() time.Time) *Memory {
	if now == nil {
		now = time.Now
	}
	return &Memory{now: now, entries: map[string]*entry{}}
}

// Take records an event and reports whether it was within limit. An event
// over the limit is not recorded, so a client that keeps trying is let back
// in as its earlier events age out, rather than held off for ever.
func (m *Memory) Take(key string, limit int, window time.Duration) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	e := m.prune(key, window, now)
	if len(e.times) >= limit {
		return false
	}
	e.times = append(e.times, now)
	return true
}

// Full reports whether key has reached limit, recording nothing.
func (m *Memory) Full(key string, limit int, window time.Duration) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.prune(key, window, m.now()).times) >= limit
}

// Add records an event without checking a limit, for counting an outcome,
// such as a wrong password, that a later Full refuses on.
func (m *Memory) Add(key string, window time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	e := m.prune(key, window, now)
	if len(e.times) >= maxPerKey {
		e.times = e.times[1:]
	}
	e.times = append(e.times, now)
}

// Until is when key will have room again under limit: the zero time when it
// has room now. It is what a refusal tells the person refused.
func (m *Memory) Until(key string, limit int, window time.Duration) time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.prune(key, window, m.now())
	if limit <= 0 || len(e.times) < limit {
		return time.Time{}
	}
	// The events are in the order they happened. Room comes when all but
	// limit-1 of them have left the window, which the one at this place
	// does last.
	return e.times[len(e.times)-limit].Add(window)
}

// prune drops key's events older than window and returns its entry, made if
// need be. Once a minute it also drops every key with nothing left in its
// window, so addresses seen once do not stay in memory.
func (m *Memory) prune(key string, window time.Duration, now time.Time) *entry {
	if now.Sub(m.lastSweep) >= time.Minute {
		for k, e := range m.entries {
			if len(e.times) == 0 || now.Sub(e.times[len(e.times)-1]) >= e.window {
				delete(m.entries, k)
			}
		}
		m.lastSweep = now
	}
	e, ok := m.entries[key]
	if !ok {
		e = &entry{}
		m.entries[key] = e
	}
	if window > e.window {
		e.window = window
	}
	cut := 0
	for cut < len(e.times) && now.Sub(e.times[cut]) >= window {
		cut++
	}
	e.times = e.times[cut:]
	return e
}

// Len reports how many keys are held, for tests.
func (m *Memory) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.entries)
}
