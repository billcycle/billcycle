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

package utils

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

// Whatever was done, and however long it took, the answer comes as long
// after it was asked for, unless what was done took longer than that.
func TestEvenly(t *testing.T) {
	failed := errors.New("the disk is full")
	for _, tt := range []struct {
		name string
		does time.Duration
		err  error
		want time.Duration
	}{
		{"nothing to do", 0, nil, AnswerAfter},
		{"a link to queue", 30 * time.Millisecond, nil, AnswerAfter},
		{"a fault", 5 * time.Millisecond, failed, AnswerAfter},
		{"just in time", AnswerAfter, nil, AnswerAfter},
		{"a database that takes its time", 2 * AnswerAfter, nil, 2 * AnswerAfter},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				came := time.Now()
				err := Evenly(t.Context(), Wait, func() error {
					time.Sleep(tt.does)
					return tt.err
				})
				if took := time.Since(came); took != tt.want || !errors.Is(err, tt.err) {
					t.Fatalf("answered %v after %s, want %v after %s", err, took, tt.err, tt.want)
				}
			})
		})
	}
}

// Whoever gives up is waited for no longer. What was being done is done all
// the same.
func TestEvenlyGivenUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, leave := context.WithCancel(t.Context())
		time.AfterFunc(AnswerAfter/4, leave)
		came, done := time.Now(), false
		err := Evenly(ctx, Wait, func() error {
			done = true
			return nil
		})
		if took := time.Since(came); !errors.Is(err, context.Canceled) || took != AnswerAfter/4 || !done {
			t.Fatalf("answered %v after %s, done: %v", err, took, done)
		}
	})
}
