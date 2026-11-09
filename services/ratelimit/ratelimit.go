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
// Some events are known only once the work is done: a password is one when it
// turns out wrong. Such work holds a place under the limit while it lasts
// (Hold), so that the limit holds for what is being worked on as well as for
// what has been counted.
//
// The windows are kept in memory, by each instance. A limit is there to slow
// abuse down, and kept per instance it is only as many times looser as there
// are instances, which for BillCycle is one or a few. Keys are never secrets:
// callers pass the network an address is on (Network), or a username.
package ratelimit

import (
	"context"
	"net/netip"
	"slices"
	"sync"
	"time"
)

// maxPerKey bounds what one key holds, whatever the limits asked for, so a
// caller adding without checking cannot grow a key without end.
const maxPerKey = 1000

// lineBits is how much of an IPv6 address is the line's it comes from: a home
// or an office is given a /64 at least, and its computers choose the rest of
// their addresses themselves, a new one as often as they like.
const lineBits = 64

// Network is the network an address is on, for the key of whatever is counted
// by where it came from: an IPv4 address whole, and the /64 of an IPv6 one,
// so that a line is one network whichever of its addresses it uses. An IPv4
// address written as an IPv6 one is the IPv4 one it is, and what is no address
// stands for itself.
func Network(address string) string {
	at, err := netip.ParseAddr(address)
	if err != nil {
		return address
	}
	if at = at.Unmap(); at.Is4() {
		return at.String()
	}
	return netip.PrefixFrom(at, lineBits).Masked().String()
}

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
	// held is how many places are held under the key, and waiting is
	// whoever waits for one, in the order they came.
	held    int
	waiting []*waiter
}

// waiter is a request that waits for a place, under a limit of its own.
type waiter struct {
	limit  int
	window time.Duration
	// answered is closed once there is an answer: the place, or, when the
	// limit has filled meanwhile, until when it is full.
	answered chan struct{}
	place    *Place
	until    time.Time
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
	m.prune(key, window, now).add(now)
}

// Place is a place held under a key's limit by something whose outcome is
// not known yet. It is settled once, as counted (Count) or given back
// (GiveBack), and settling it again does nothing, so that whoever holds one
// can defer giving it back and count it before then. A nil place, which is
// what somebody no limit is for holds, settles to nothing.
type Place struct {
	m       *Memory
	e       *entry
	settled bool
}

// Hold takes a place under key for something that may come to count towards
// limit events in window, once its outcome is known. The events counted and
// the places held fill the limit between them:
//
//   - while there is room, it is given a place;
//   - once the events counted fill it alone, it is refused at once: without
//     a place, and with until when, as Until says;
//   - where places held fill what is left, it waits. As each is settled,
//     those waiting are answered in the order they came, the first with the
//     place given back, or all of them with a refusal once the limit is
//     full.
//
// So nobody waits longer than whoever holds the places takes. A request
// given up stops waiting, and is told ctx's error.
func (m *Memory) Hold(ctx context.Context, key string, limit int, window time.Duration) (*Place, time.Time, error) {
	w := &waiter{limit: limit, window: window, answered: make(chan struct{})}
	m.mu.Lock()
	now := m.now()
	e := m.prune(key, window, now)
	e.waiting = append(e.waiting, w)
	m.answer(e, now)
	m.mu.Unlock()

	select {
	case <-w.answered:
	case <-ctx.Done():
		if m.leave(e, w) {
			return nil, time.Time{}, ctx.Err()
		}
	}
	return w.place, w.until, nil
}

// answer answers those waiting under e, in the order they came, as far as
// there is an answer for them.
func (m *Memory) answer(e *entry, now time.Time) {
	for len(e.waiting) > 0 {
		w := e.waiting[0]
		e.forget(w.window, now)
		switch {
		case len(e.times) >= w.limit:
			w.until = e.until(w.limit, w.window)
		case len(e.times)+e.held >= w.limit:
			return
		default:
			e.held++
			w.place = &Place{m: m, e: e}
		}
		e.waiting = e.waiting[1:]
		close(w.answered)
	}
}

// leave has w wait under e no longer, as its request was given up, and
// reports whether it still was: one answered in the same moment has its
// answer, and the place it may hold is its to settle.
func (m *Memory) leave(e *entry, w *waiter) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	at := slices.Index(e.waiting, w)
	if at < 0 {
		return false
	}
	e.waiting = slices.Delete(e.waiting, at, at+1)
	return true
}

// Count settles the place as an event, which counts from now on.
func (p *Place) Count() { p.settle(true) }

// GiveBack settles the place as nothing that counts.
func (p *Place) GiveBack() { p.settle(false) }

func (p *Place) settle(counts bool) {
	if p == nil {
		return
	}
	p.m.mu.Lock()
	defer p.m.mu.Unlock()
	if p.settled {
		return
	}
	p.settled = true
	p.e.held--
	now := p.m.now()
	if counts {
		p.e.add(now)
	}
	p.m.answer(p.e, now)
}

// Until is when key will have room again under limit: the zero time when it
// has room now. It is what a refusal tells the person refused.
func (m *Memory) Until(key string, limit int, window time.Duration) time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.prune(key, window, m.now()).until(limit, window)
}

// prune drops key's events older than window and returns its entry, made if
// need be. Once a minute it also drops every key with nothing left in its
// window, so addresses seen once do not stay in memory.
func (m *Memory) prune(key string, window time.Duration, now time.Time) *entry {
	if now.Sub(m.lastSweep) >= time.Minute {
		for k, e := range m.entries {
			if e.idle(now) {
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
	e.forget(window, now)
	return e
}

// add counts an event at now.
func (e *entry) add(now time.Time) {
	if len(e.times) >= maxPerKey {
		e.times = e.times[1:]
	}
	e.times = append(e.times, now)
}

// forget drops the events older than window.
func (e *entry) forget(window time.Duration, now time.Time) {
	cut := 0
	for cut < len(e.times) && now.Sub(e.times[cut]) >= window {
		cut++
	}
	e.times = e.times[cut:]
}

// until is when there is room again for one more event under limit in
// window, as Until says it.
func (e *entry) until(limit int, window time.Duration) time.Time {
	if limit <= 0 || len(e.times) < limit {
		return time.Time{}
	}
	// The events are in the order they happened. Room comes when all but
	// limit-1 of them have left the window, which the one at this place
	// does last.
	return e.times[len(e.times)-limit].Add(window)
}

// idle reports whether nothing of e is of use at now. One with a place held
// or waited for always is: whoever settles the place has to find those who
// wait for it.
func (e *entry) idle(now time.Time) bool {
	return e.held == 0 && len(e.waiting) == 0 &&
		(len(e.times) == 0 || now.Sub(e.times[len(e.times)-1]) >= e.window)
}

// Len reports how many keys are held, for tests.
func (m *Memory) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.entries)
}
