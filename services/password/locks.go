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

package password

import (
	"sync"
	"time"
)

// The lock wrong passwords put on whoever they were typed for.
const (
	// FailuresToLock wrong passwords in a row lock for LockFor, as
	// BillCycle starts (StandardLock). A wrong password is forgotten once
	// FailuresForgotten pass without another, so a typo a day locks nobody.
	FailuresToLock    = 5
	LockFor           = 15 * time.Minute
	FailuresForgotten = 15 * time.Minute
)

// Lock is how wrong passwords lock whoever they were typed for: Tries in a
// row lock for For. Staff's follows Settings › Staff sign-in; customers' is
// always StandardLock.
type Lock struct {
	Tries int
	For   time.Duration
}

// StandardLock is the lock BillCycle starts with, which the portal's sign-in
// page says: FailuresToLock wrong passwords in a row lock for LockFor.
var StandardLock = Lock{Tries: FailuresToLock, For: LockFor}

// Lockout is what locks somebody: the wrong passwords typed in a row, when
// the last was, and when a lock they caused ends. Each sign-in keeps it on
// the row of whoever it signs in, so that a restart or another instance does
// not give a guesser fresh tries.
type Lockout struct {
	Failures    int
	LastFailed  time.Time
	LockedUntil time.Time
}

// Locked reports whether the lock holds at now.
func (l Lockout) Locked(now time.Time) bool { return now.Before(l.LockedUntil) }

// Fail is the lockout after one more wrong password at now, under lock, and
// whether that one locked it. The count starts again after a lock, so the
// tries are back once the lock ends. A lock of fewer tries than were already
// counted locks at the next wrong password.
func (l Lockout) Fail(now time.Time, lock Lock) (Lockout, bool) {
	if l.LastFailed.IsZero() || now.Sub(l.LastFailed) >= FailuresForgotten {
		l.Failures = 0
	}
	l.Failures++
	l.LastFailed = now
	if l.Failures < lock.Tries {
		return l, false
	}
	l.Failures, l.LockedUntil = 0, now.Add(lock.For)
	return l, true
}

// maxUnknown bounds the names nobody has that are remembered at once. A
// guesser spread over many addresses could otherwise fill the memory with
// names; past this, a new name is not remembered and so never locks, which
// says only that the server is under a flood of guesses.
const maxUnknown = 100_000

// UnknownLocks keep the lockout of each name nobody signs in with (a
// username, an email), so that one locks after as many wrong passwords as
// somebody's does, and the answers never say who has an account.
//
// They are kept in memory, where somebody's are on their row. A second
// instance therefore starts these afresh, which only matters to somebody
// who can spread their guesses over instances and compare.
type UnknownLocks struct {
	mu    sync.Mutex
	locks map[string]Lockout
	swept time.Time
}

// NewUnknownLocks returns locks that remember nobody yet.
func NewUnknownLocks() *UnknownLocks { return &UnknownLocks{locks: map[string]Lockout{}} }

// Get is the lockout of a name nobody has.
func (u *UnknownLocks) Get(name string) Lockout {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.locks[name]
}

// Fail counts a wrong password for a name nobody has, under lock, as
// somebody's would be counted, and reports whether it locked it.
func (u *UnknownLocks) Fail(name string, now time.Time, lock Lock) (Lockout, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.sweep(now)
	l, ok := u.locks[name]
	if !ok && len(u.locks) >= maxUnknown {
		return l.Fail(now, lock)
	}
	l, lockedNow := l.Fail(now, lock)
	u.locks[name] = l
	return l, lockedNow
}

// sweep forgets, once a minute, the names whose failures are forgotten and
// whose lock has ended: a row would say the same of them.
func (u *UnknownLocks) sweep(now time.Time) {
	if now.Sub(u.swept) < time.Minute {
		return
	}
	u.swept = now
	for name, l := range u.locks {
		if now.Sub(l.LastFailed) >= FailuresForgotten && !l.Locked(now) {
			delete(u.locks, name)
		}
	}
}

// Len is how many names are remembered.
func (u *UnknownLocks) Len() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return len(u.locks)
}
