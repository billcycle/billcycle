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
)

// HashesAtOnce bounds the password hashes worked on at once. Each takes 64
// MiB while it runs, and a burst of sign-ins must not take the server's
// memory with it: the rest wait their turn.
const HashesAtOnce = 2

// Hasher hashes and checks passwords a few at a time. Main builds one, and
// everything that takes a password shares it, staff's and customers' alike:
// the bound is on the server's memory, which they share too.
type Hasher struct {
	// turns holds a place for each hash being worked on: one is taken by
	// sending, and given back by receiving.
	turns chan struct{}
}

// NewHasher returns a hasher that works on at most atOnce passwords at a
// time.
func NewHasher(atOnce int) *Hasher { return &Hasher{turns: make(chan struct{}, atOnce)} }

// HasherOn returns a hasher whose turns are taken and given back through
// turns, for a test that hands them out itself, or takes them all first.
func HasherOn(turns chan struct{}) *Hasher { return &Hasher{turns: turns} }

// Hash hashes a new password, which its rules have passed, in its turn.
func (h *Hasher) Hash(ctx context.Context, plain string) (string, error) {
	release, err := h.turn(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	return Hash(plain)
}

// Verify checks a password against a hash, in its turn.
func (h *Hasher) Verify(ctx context.Context, plain, hash string) error {
	release, err := h.turn(ctx)
	if err != nil {
		return err
	}
	defer release()
	return Verify(plain, hash)
}

// Check checks plain against a stored hash, or against none for somebody
// without a password: that is checked against the dummy, to take as long as
// any other check, and never matches, whatever was typed.
func (h *Hasher) Check(ctx context.Context, plain, hash string) error {
	if hash != "" {
		return h.Verify(ctx, plain, hash)
	}
	if err := h.Verify(ctx, plain, Dummy()); err != nil && !errors.Is(err, ErrMismatch) {
		return err
	}
	return ErrMismatch
}

// turn waits for a turn to hash, or for the request to be given up.
func (h *Hasher) turn(ctx context.Context) (func(), error) {
	select {
	case h.turns <- struct{}{}:
		return func() { <-h.turns }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
