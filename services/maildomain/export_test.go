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

package maildomain

import (
	"context"
	"time"
)

// LookForCheck is the worker's look, for its tests to take one at a time, at
// the times they choose, without waiting on the worker's ticker.
func (c *Checker) LookForCheck(ctx context.Context) { c.lookForCheck(ctx) }

// Nudged reports whether the worker was told to look again, and takes the
// nudge back.
func (c *Checker) Nudged() bool {
	select {
	case <-c.nudge:
		return true
	default:
		return false
	}
}

// RetryAfter is how long after the failures-th check in a row that DNS did
// not answer the next is made.
func RetryAfter(failures int) time.Duration { return retryAfter(failures) }
