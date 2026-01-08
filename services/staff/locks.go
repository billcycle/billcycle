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

package staff

import (
	"sync"
	"time"

	"github.com/billcycle/billcycle/models"
)

// lockout is what locks an account: the wrong passwords typed in a row, when
// the last was, and when a lock they caused ends.
type lockout struct {
	failures    int
	lastFailed  time.Time
	lockedUntil time.Time
}

// lockoutOf reads an account's lockout from its row.
func lockoutOf(a *models.Staff) lockout {
	l := lockout{failures: a.FailedSignIns}
	if a.LastFailedSignInAt != nil {
		l.lastFailed = *a.LastFailedSignInAt
	}
	if a.LockedUntil != nil {
		l.lockedUntil = *a.LockedUntil
	}
	return l
}

// locked reports whether the lock holds at now.
func (l lockout) locked(now time.Time) bool { return now.Before(l.lockedUntil) }

// fail is the lockout after one more wrong password at now, and whether that
// one locked it. The count starts again after a lock, so the account has its
// tries back once the lock ends.
func (l lockout) fail(now time.Time) (lockout, bool) {
	if l.lastFailed.IsZero() || now.Sub(l.lastFailed) >= failuresForgotten {
		l.failures = 0
	}
	l.failures++
	l.lastFailed = now
	if l.failures < failuresToLock {
		return l, false
	}
	l.failures, l.lockedUntil = 0, now.Add(lockFor)
	return l, true
}

// columns is the lockout as the row's columns, for an update.
func (l lockout) columns() map[string]any {
	return map[string]any{
		"failed_sign_ins":        l.failures,
		"last_failed_sign_in_at": timeOrNil(l.lastFailed),
		"locked_until":           timeOrNil(l.lockedUntil),
	}
}

func timeOrNil(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// maxUnknown bounds the usernames nobody has that are remembered at once. A
// guesser spread over many addresses could otherwise fill the memory with
// names; past this, a new name is not remembered and so never locks, which
// says only that the server is under a flood of guesses.
const maxUnknown = 100_000

// unknownLocks keep the lockout of each username nobody has, so that one
// locks after five wrong passwords just as an account does, and the answers
// never say which usernames exist.
//
// They are kept in memory, where an account's are on its row. A second
// instance therefore starts these afresh, which only matters to somebody
// who can spread their guesses over instances and compare.
type unknownLocks struct {
	mu    sync.Mutex
	locks map[string]lockout
	swept time.Time
}

func newUnknownLocks() *unknownLocks { return &unknownLocks{locks: map[string]lockout{}} }

// get is the lockout of a username nobody has.
func (u *unknownLocks) get(username string) lockout {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.locks[username]
}

// fail counts a wrong password for a username nobody has, as an account would
// count it, and reports whether it locked it.
func (u *unknownLocks) fail(username string, now time.Time) (lockout, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.sweep(now)
	l, ok := u.locks[username]
	if !ok && len(u.locks) >= maxUnknown {
		return l.fail(now)
	}
	l, lockedNow := l.fail(now)
	u.locks[username] = l
	return l, lockedNow
}

// sweep forgets, once a minute, the usernames whose failures are forgotten
// and whose lock has ended: an account's row would say the same of them.
func (u *unknownLocks) sweep(now time.Time) {
	if now.Sub(u.swept) < time.Minute {
		return
	}
	u.swept = now
	for name, l := range u.locks {
		if now.Sub(l.lastFailed) >= failuresForgotten && !l.locked(now) {
			delete(u.locks, name)
		}
	}
}

// len is how many usernames are remembered, for the tests.
func (u *unknownLocks) len() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return len(u.locks)
}
