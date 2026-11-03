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
	"fmt"
	"time"

	"github.com/billcycle/billcycle/services/ratelimit"
)

// ErrTooMany is a network that has sent too many wrong passwords lately: the
// next is not checked, whoever it is for. Each sign-in says so in words of
// its own.
var ErrTooMany = errors.New("password: too many wrong ones from this network")

// Tries holds the passwords typed at one sign-in, staff's or the portal's,
// to the limits on wrong ones, however many are sent at once.
//
// Whether a password is wrong is known only once it has been checked, and a
// limit has to hold meanwhile. So each first holds a place among those from
// its network, of which there are as many as it may still send wrong, and
// then takes the turn of whoever it was typed for, which one has at a time:
// it is checked knowing how the one before it went. They are always taken in
// that order, and nobody holds a turn while they wait for another, so no two
// can wait for each other.
type Tries struct {
	limits *ratelimit.Memory
	kind   string
	most   int
	window time.Duration
}

// NewTries returns the tries of one sign-in, counted by limits, which other
// sign-ins may share: kind, such as "staff-password", tells its own apart.
// most wrong passwords from one network in window refuse the next.
func NewTries(limits *ratelimit.Memory, kind string, most int, window time.Duration) *Tries {
	return &Tries{limits: limits, kind: kind, most: most, window: window}
}

// Key is the limiter's key for the wrong passwords from the network that
// address is on.
func (t *Tries) Key(address string) string { return t.kind + ":addr:" + ratelimit.Network(address) }

// Full reports whether the network at address has sent as many wrong
// passwords as it may, for what is refused and counted alongside them
// without being waited for, such as a code or a link's token.
func (t *Tries) Full(address string) bool {
	return address != "" && t.limits.Full(t.Key(address), t.most, t.window)
}

// Count counts one more against the network at address, for what Full is
// asked about.
func (t *Tries) Count(address string) {
	if address != "" {
		t.limits.Add(t.Key(address), t.window)
	}
}

// Start begins a try from the network at address: it takes a place there,
// waiting for one while others hold all that are left, or answers ErrTooMany.
// A request that came from no address anybody knows is held to no network's
// limit. Whoever starts a try defers its Done.
func (t *Tries) Start(ctx context.Context, address string) (*Try, error) {
	try := &Try{of: t}
	if address == "" {
		return try, nil
	}
	place, _, err := t.limits.Hold(ctx, t.Key(address), t.most, t.window)
	switch {
	case err != nil:
		return nil, fmt.Errorf("wait to check a password: %w", err)
	case place == nil:
		return nil, ErrTooMany
	}
	try.network = place
	return try, nil
}

// Try is one password typed, from when it was sent until it is answered.
type Try struct {
	of            *Tries
	network, turn *ratelimit.Place
}

// Turn waits for the turn of whoever the password was typed for, and has it
// until the try is done, or takes another. The account is to be read once
// the turn has come: its lock and its hash are then what the try before this
// one left them.
//
// whose is the account, by its ID, where there is one: a database may find
// one account by several spellings of its name, which all have its turn. It
// is the name, as it was looked up, where nobody has it.
func (t *Try) Turn(ctx context.Context, whose string) error {
	t.turn.GiveBack()
	// A turn never counts as anything, so the limit of one never fills.
	turn, _, err := t.of.limits.Hold(ctx, t.of.kind+":turn:"+whose, 1, t.of.window)
	if err != nil {
		return fmt.Errorf("wait for a turn to check a password: %w", err)
	}
	t.turn = turn
	return nil
}

// Wrong counts the password as wrong against the network it came from.
// Nothing else does: a right one, one refused unchecked for a lock, a fault
// and a request given up all leave the network's count as it was.
func (t *Try) Wrong() { t.network.Count() }

// Done ends the try, and gives back what it still holds.
func (t *Try) Done() {
	t.turn.GiveBack()
	t.network.GiveBack()
}
