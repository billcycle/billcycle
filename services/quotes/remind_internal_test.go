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

package quotes

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// A quote looked at again by the morning's pass is reminded of only while
// it is still due, and to a customer still on the lists.
func TestAReminderNoLongerDue(t *testing.T) {
	morning := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	s, gdb, q := sentOne(t, func() time.Time { return morning }, nil)
	if !s.dueReminder(q) {
		t.Fatal("not due on its day")
	}
	for _, x := range []models.Quote{{Status: models.QuoteDraft}, {Status: models.QuotePending, ValidUntil: "2026-12-31"}} {
		if s.dueReminder(x) {
			t.Errorf("%+v is due", x)
		}
	}
	if err := gdb.Model(&models.Customer{}).Where("id = ?", q.CustomerID).Update("archived_at", morning).Error; err != nil {
		t.Fatal(err)
	}
	if sent, err := s.remindDue(t.Context(), q.ID); sent || err != nil {
		t.Errorf("reminded the archived: %v, %v", sent, err)
	}
}

// A pass stopped while it reminds stops there, and says it was stopped.
func TestAPassStoppedPartWay(t *testing.T) {
	morning := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	ctx, cancel := context.WithCancel(t.Context())
	asked := 0
	s, gdb, q := sentOne(t, func() time.Time {
		if asked++; asked == 2 {
			cancel()
		}
		return morning
	}, nil)
	other := q
	other.ID, other.Number = 0, "QUO-2026-0002"
	if err := gdb.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	if n, err := s.RemindDue(ctx); n != 0 || !errors.Is(err, context.Canceled) {
		t.Errorf("RemindDue = %d, %v; want none, and that it was stopped", n, err)
	}
}

// A day that is not a day is left as it is, and its morning is now.
func TestDaysThatAreNot(t *testing.T) {
	s := New(nil, zoned("America/New_York"), Needs{}, Options{Now: func() time.Time { return sentDay }},
		testsupport.Logger())
	if got := s.morning("someday"); !got.Equal(sentDay) {
		t.Errorf("morning = %v", got)
	}
	if got := addDays("someday", 7); got != "someday" {
		t.Errorf("addDays = %q", got)
	}
}
