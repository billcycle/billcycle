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
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/billcycle/billcycle/services/ratelimit"
)

// here is the network these passwords are typed on, and most how many wrong
// ones it may send.
const (
	here = "203.0.113.24"
	most = 3
)

func newTries() (*Tries, *ratelimit.Memory) {
	limits := ratelimit.NewMemory(nil)
	return NewTries(limits, "staff-password", most, time.Hour), limits
}

func start(t *testing.T, tries *Tries, address string) *Try {
	t.Helper()
	try, err := tries.Start(t.Context(), address)
	if err != nil {
		t.Fatalf("Start = %v", err)
	}
	return try
}

// givenUp is the context of a request whose browser has already gone.
func givenUp(t *testing.T) context.Context {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
}

// counted fails the test unless want wrong passwords count against the
// network.
func counted(t *testing.T, tries *Tries, limits *ratelimit.Memory, want int) {
	t.Helper()
	key := tries.Key(here)
	if limits.Full(key, want+1, time.Hour) || want > 0 && !limits.Full(key, want, time.Hour) {
		t.Fatalf("the network's count is not %d", want)
	}
}

// Only a wrong password counts against its network, and once, however the
// try ends; one from no address anybody knows counts against none.
func TestOnlyAWrongPasswordCounts(t *testing.T) {
	for _, tt := range []struct {
		name string
		do   func(try *Try)
		want int
	}{
		{"wrong", func(try *Try) { try.Wrong() }, 1},
		{"wrong, said twice", func(try *Try) { try.Wrong(); try.Wrong() }, 1},
		{"anything else", func(*Try) {}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tries, limits := newTries()
			try := start(t, tries, here)
			tt.do(try)
			try.Done()
			counted(t, tries, limits, tt.want)
			if try := start(t, tries, ""); try.network != nil {
				t.Fatal("a place was held for no network")
			} else {
				tt.do(try)
				try.Done()
			}
			counted(t, tries, limits, tt.want)
		})
	}
}

// A network that has sent as many wrong passwords as it may is refused the
// next, whichever way they were counted, and another is not.
func TestANetworkWithTooManyWrongOnes(t *testing.T) {
	tries, _ := newTries()
	for range most - 1 {
		try := start(t, tries, here)
		try.Wrong()
		try.Done()
	}
	if tries.Full(here) {
		t.Fatal("full with one left")
	}
	tries.Count(here)
	if _, err := tries.Start(t.Context(), here); !errors.Is(err, ErrTooMany) || !tries.Full(here) {
		t.Fatalf("Start = %v, want too many", err)
	}
	start(t, tries, "198.51.100.40").Done()
	for range most {
		tries.Count("")
	}
	if tries.Full("") {
		t.Fatal("no address at all is a network that is full")
	}
	start(t, tries, "").Done()
}

// While as many are being checked as the network may still send wrong, the
// next waits, and a request given up meanwhile takes no place.
func TestAPlaceWaitedFor(t *testing.T) {
	tries, _ := newTries()
	var held []*Try
	for range most {
		held = append(held, start(t, tries, here))
	}
	if _, err := tries.Start(givenUp(t), here); !errors.Is(err, context.Canceled) {
		t.Fatalf("Start = %v, want it given up", err)
	}
	held[0].Done()
	start(t, tries, here).Done()
}

// One password is checked at a time for each name, on whichever networks it
// is typed, and at the same time as others' are.
func TestTurnsAreTakenOneAtATime(t *testing.T) {
	tries, _ := newTries()
	var (
		lee sync.Mutex
		all sync.WaitGroup
	)
	sams := start(t, tries, "")
	defer sams.Done()
	if err := sams.Turn(t.Context(), "name:sam"); err != nil {
		t.Fatal(err)
	}
	for range 50 {
		all.Go(func() {
			try, err := tries.Start(t.Context(), "")
			if err != nil {
				t.Error(err)
				return
			}
			defer try.Done()
			if err := try.Turn(t.Context(), "name:lee"); err != nil {
				t.Error(err)
				return
			}
			if !lee.TryLock() {
				t.Error("two had Lee's turn at once")
				return
			}
			time.Sleep(time.Millisecond)
			lee.Unlock()
		})
	}
	all.Wait()
}

// Taking another turn gives back the one held, so that no two wait for each
// other's; a turn whose wait is given up leaves none held.
func TestTakingAnotherTurn(t *testing.T) {
	tries, _ := newTries()
	one, other := start(t, tries, here), start(t, tries, here)
	if err := one.Turn(t.Context(), "name:lee@example.net"); err != nil {
		t.Fatal(err)
	}
	if err := one.Turn(t.Context(), "id:7"); err != nil {
		t.Fatal(err)
	}
	if err := other.Turn(t.Context(), "name:lee@example.net"); err != nil {
		t.Fatalf("the turn given back = %v", err)
	}
	if err := other.Turn(givenUp(t), "id:7"); !errors.Is(err, context.Canceled) {
		t.Fatalf("a turn somebody holds = %v, want it given up", err)
	}
	other.Done()
	if err := one.Turn(t.Context(), "name:lee@example.net"); err != nil {
		t.Fatal(err)
	}
	one.Done()
	again := start(t, tries, here)
	defer again.Done()
	if err := again.Turn(t.Context(), "name:lee@example.net"); err != nil {
		t.Fatalf("once it was done with = %v", err)
	}
}
