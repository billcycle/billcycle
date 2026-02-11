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

package counters_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// Each statement the service sends, failed in turn, is an error that says
// what was being done, and leaves the counts and the trail as they were: a
// raise or an issue is all written or none of it.
func TestEveryStatementThatFailsChangesNothing(t *testing.T) {
	counts := func(w *world) error {
		_, err := w.svc.Counts(t.Context())
		return err
	}
	raise := func(w *world) error {
		_, err := w.svc.Raise(t.Context(), sam, models.CounterInvoice, 500)
		return err
	}
	issue := func(w *world) error {
		_, err := w.tryIssue(t)
		return err
	}
	query := func(after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: "counters", After: after}
	}
	tests := []struct {
		name string
		// started is a count that has given a number already; otherwise
		// the call makes the count's row.
		started bool
		fault   testsupport.Fault
		do      func(*world) error
		says    string
	}{
		{"counts", true, query(0), counts, "read the counts"},
		{"the next number", true, query(0), func(w *world) error {
			_, err := w.svc.NextNumber(t.Context(), models.CounterInvoice)
			return err
		}, "read the counts"},

		{"raise: reading the count", true, query(0), raise, "read the invoice count"},
		{"raise: starting the count", false, testsupport.Fault{Op: testsupport.Create, Table: "counters"}, raise, "start the invoice count"},
		{"raise: reading the count it started", false, query(1), raise, "read the invoice count"},
		{"raise: moving it on", true, testsupport.Fault{Op: testsupport.Update, Table: "counters"}, raise, "move the invoice count on"},
		{"raise: the trail", true, testsupport.Fault{Op: testsupport.Create, Table: "activity"}, raise, "record counters.raised"},

		{"issue: reading the count", true, query(0), issue, "read the invoice count"},
		{"issue: starting the count", false, testsupport.Fault{Op: testsupport.Create, Table: "counters"}, issue, "start the invoice count"},
		{"issue: moving it on", true, testsupport.Fault{Op: testsupport.Update, Table: "counters"}, issue, "move the invoice count on"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			if tt.started {
				w.issue(t)
			}
			before := w.snapshot(t)
			w.clock = now.Add(time.Hour)

			// The fault holds for the subtest alone, so that what is there
			// afterwards can be read.
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(w)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.snapshot(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}
