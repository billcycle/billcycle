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
	"fmt"
	"testing"
	"time"
)

// at is a moment for the lockouts' clocks.
var at = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func TestLockout(t *testing.T) {
	now := at
	var l Lockout
	for i := range FailuresToLock - 1 {
		var lockedNow bool
		if l, lockedNow = l.Fail(now); lockedNow || l.Locked(now) || l.Failures != i+1 {
			t.Fatalf("after %d: %+v", i+1, l)
		}
		now = now.Add(FailuresForgotten - time.Second)
	}
	l, lockedNow := l.Fail(now)
	if !lockedNow || !l.Locked(now) || !l.LockedUntil.Equal(now.Add(LockFor)) || l.Failures != 0 {
		t.Fatalf("after %d: %+v", FailuresToLock, l)
	}
	now = now.Add(LockFor)
	if l.Locked(now) {
		t.Fatal("still locked when the lock ends")
	}
	if l, _ = l.Fail(now); l.Failures != 1 {
		t.Fatalf("after the lock, %d in a row", l.Failures)
	}
	// One forgotten starts the count again.
	if l, _ = l.Fail(now.Add(FailuresForgotten)); l.Failures != 1 {
		t.Fatalf("after a wrong one was forgotten, %d in a row", l.Failures)
	}
}

func TestUnknownLocksAreSwept(t *testing.T) {
	now := at
	u := NewUnknownLocks()
	for i := range 3 {
		u.Fail(fmt.Sprintf("guess%d", i), now)
	}
	for range FailuresToLock {
		u.Fail("locked", now)
	}
	if u.Len() != 4 || !u.Get("locked").Locked(now) {
		t.Fatalf("%d remembered", u.Len())
	}
	// Once their failures are forgotten the guesses go, at the next sweep;
	// the lock outlasts them by nothing, as both run fifteen minutes.
	now = now.Add(FailuresForgotten)
	u.Fail("another", now)
	if u.Len() != 1 || u.Get("locked").Locked(now) {
		t.Fatalf("after the sweep: %d remembered", u.Len())
	}
}

// Past the bound, a new name is not remembered, so the memory cannot be
// filled by guessing; the names already there carry on.
func TestUnknownLocksAreBounded(t *testing.T) {
	u := NewUnknownLocks()
	for i := range maxUnknown {
		u.locks[fmt.Sprintf("guess%d", i)] = Lockout{Failures: 1, LastFailed: at}
	}
	u.swept = at
	if l, _ := u.Fail("one-more", at); l.Failures != 1 {
		t.Fatalf("the answer for a name past the bound: %+v", l)
	}
	if u.Len() != maxUnknown {
		t.Fatalf("%d remembered, want %d", u.Len(), maxUnknown)
	}
	if l, _ := u.Fail("guess0", at); l.Failures != 2 {
		t.Fatalf("a name already there: %+v", l)
	}
}
