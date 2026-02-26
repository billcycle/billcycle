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
	"testing"
)

// A hasher hashes and checks in its turn, and checks against no hash as a
// mismatch, after as long as a check takes.
func TestHasher(t *testing.T) {
	h := NewHasher(HashesAtOnce)
	ctx := t.Context()
	hash, err := h.Hash(ctx, good)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Verify(ctx, good, hash); err != nil {
		t.Fatalf("Verify = %v", err)
	}
	for _, tt := range []struct {
		name, plain, hash string
		want              error
	}{
		{"the password", good, hash, nil},
		{"another", "another-long-password", hash, ErrMismatch},
		{"no hash", good, "", ErrMismatch},
		{"a hash it cannot read", good, "$argon2id$broken", ErrInvalidHash},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := h.Check(ctx, tt.plain, tt.hash); !errors.Is(err, tt.want) {
				t.Fatalf("Check = %v, want %v", err, tt.want)
			}
		})
	}
	if _, err := h.Hash(ctx, "short"); err == nil {
		t.Fatal("hashed a password the rules refuse")
	}
	if len(h.turns) != 0 {
		t.Fatalf("%d turns still taken", len(h.turns))
	}
}

// A request given up while waiting for its turn is not kept waiting, and
// takes no turn.
func TestWaitingForATurnEndsWithTheRequest(t *testing.T) {
	full := make(chan struct{}, 1)
	full <- struct{}{}
	h := HasherOn(full)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := h.Hash(ctx, good); !errors.Is(err, context.Canceled) {
		t.Fatalf("Hash = %v", err)
	}
	if err := h.Verify(ctx, good, Dummy()); !errors.Is(err, context.Canceled) {
		t.Fatalf("Verify = %v", err)
	}
	if err := h.Check(ctx, good, ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("Check = %v", err)
	}
}
