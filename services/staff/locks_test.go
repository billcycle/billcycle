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
	"fmt"
	"testing"
	"time"
)

func TestLockout(t *testing.T) {
	c := newClock()
	var l lockout
	for i := range failuresToLock - 1 {
		var lockedNow bool
		if l, lockedNow = l.fail(c.now()); lockedNow || l.locked(c.now()) || l.failures != i+1 {
			t.Fatalf("after %d: %+v", i+1, l)
		}
		c.advance(failuresForgotten - time.Second)
	}
	l, lockedNow := l.fail(c.now())
	if !lockedNow || !l.locked(c.now()) || !l.lockedUntil.Equal(c.now().Add(lockFor)) || l.failures != 0 {
		t.Fatalf("after %d: %+v", failuresToLock, l)
	}
	c.advance(lockFor)
	if l.locked(c.now()) {
		t.Fatal("still locked when the lock ends")
	}
	if l, _ = l.fail(c.now()); l.failures != 1 {
		t.Fatalf("after the lock, %d in a row", l.failures)
	}

	cols := lockout{}.columns()
	if cols["failed_sign_ins"] != 0 || cols["last_failed_sign_in_at"] != (*time.Time)(nil) || cols["locked_until"] != (*time.Time)(nil) {
		t.Fatalf("a clear lockout's columns %v", cols)
	}
}

func TestUnknownLocksAreSwept(t *testing.T) {
	c := newClock()
	u := newUnknownLocks()
	for i := range 3 {
		u.fail(fmt.Sprintf("guess%d", i), c.now())
	}
	for range failuresToLock {
		u.fail("locked", c.now())
	}
	if u.len() != 4 {
		t.Fatalf("%d remembered", u.len())
	}
	// Once their failures are forgotten the guesses go, at the next sweep;
	// the lock outlasts them by nothing, as both run fifteen minutes.
	c.advance(failuresForgotten)
	u.fail("another", c.now())
	if u.len() != 1 || u.get("locked").locked(c.now()) {
		t.Fatalf("after the sweep: %d remembered", u.len())
	}
}

// Past the bound, a new name is not remembered, so the memory cannot be
// filled by guessing; the names already there carry on.
func TestUnknownLocksAreBounded(t *testing.T) {
	c := newClock()
	u := newUnknownLocks()
	for i := range maxUnknown {
		u.locks[fmt.Sprintf("guess%d", i)] = lockout{failures: 1, lastFailed: c.now()}
	}
	u.swept = c.now()
	if l, _ := u.fail("one-more", c.now()); l.failures != 1 {
		t.Fatalf("the answer for a name past the bound: %+v", l)
	}
	if u.len() != maxUnknown {
		t.Fatalf("%d remembered, want %d", u.len(), maxUnknown)
	}
	if l, _ := u.fail("guess0", c.now()); l.failures != 2 {
		t.Fatalf("a name already there: %+v", l)
	}
}
