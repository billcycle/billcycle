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
	"time"
)

// AnswerAfter is how long after it came a request is answered that does more
// for some people than for others and must not say for whom (Evenly). It is
// well past what making a link and queuing its email takes, with a database
// on another server too, and no wait that anybody notices.
const AnswerAfter = 400 * time.Millisecond

// Waiter waits for d, or until ctx is done, and returns ctx's error then.
type Waiter func(ctx context.Context, d time.Duration) error

// Wait is the Waiter that goes by the clock.
func Wait(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Evenly does do, and returns what came of it no sooner than AnswerAfter
// after it was called: how long it took says nothing then of what it did,
// or for whom. wait is Wait, or a test's own, so that no test waits. A
// request given up is answered with ctx's error, and waits no longer.
func Evenly(ctx context.Context, wait Waiter, do func() error) error {
	came := time.Now()
	err := do()
	if given := wait(ctx, AnswerAfter-time.Since(came)); given != nil {
		return given
	}
	return err
}
