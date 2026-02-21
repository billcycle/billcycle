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

package settings

import (
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
)

// A reminder before the due date goes one of the few days offered before
// it, and those after it are up to three days, each from 1 to 365 and later
// than the one before; none at all is allowed. Anything else is refused,
// said in words by what it is called.
func TestWhenRemindersGo(t *testing.T) {
	tests := []struct {
		name    string
		change  func(*LateFees)
		setting string // "" when it passes
		says    string
	}{
		{"as first start leaves them", func(*LateFees) {}, "", ""},
		{"a day before, and a week after", func(l *LateFees) { l.RemindBeforeDays, l.RemindAfter = 1, "7" }, "", ""},
		{"none before, as a week before is still checked", func(l *LateFees) {
			l.RemindBefore, l.RemindBeforeDays = false, 7
		}, "", ""},
		{"none after", func(l *LateFees) { l.RemindAfter = "" }, "", ""},
		{"spaces and empty boxes", func(l *LateFees) { l.RemindAfter = " 3, , 07 ,14 " }, "", ""},
		{"the last a year on", func(l *LateFees) { l.RemindAfter = "30,90,365" }, "", ""},
		{"two days before", func(l *LateFees) { l.RemindBeforeDays = 2 }, "remind_before_days",
			"The days before the due date must be one of: 1, 3, 7."},
		{"four after", func(l *LateFees) { l.RemindAfter = "3,7,14,30" }, "remind_after",
			"The days after the due date are 3 at most."},
		{"a word", func(l *LateFees) { l.RemindAfter = "3,a week" }, "remind_after",
			"The days after the due date are whole numbers of days, from 1 to 365."},
		{"the due date itself", func(l *LateFees) { l.RemindAfter = "0,7" }, "remind_after",
			"The days after the due date are whole numbers of days, from 1 to 365."},
		{"more than a year on", func(l *LateFees) { l.RemindAfter = "3,366" }, "remind_after",
			"The days after the due date are whole numbers of days, from 1 to 365."},
		{"falling", func(l *LateFees) { l.RemindAfter = "14,7" }, "remind_after",
			"The days after the due date must rise, each later than the one before."},
		{"the same day twice", func(l *LateFees) { l.RemindAfter = "7,7" }, "remind_after",
			"The days after the due date must rise, each later than the one before."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := defaults()
			tt.change(&v.LateFees)
			v = tidy(v)
			err := check(SectionLateFees, v)
			if tt.setting == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			e, ok := apierr.As(err)
			if !ok || e.Code != apierr.CodeValidation || e.Details["setting"] != tt.setting || e.Message != tt.says {
				t.Fatalf("check = %v, want %s refused saying %q", err, tt.setting, tt.says)
			}
		})
	}
}

// A first start reminds 3 days before the due date, and 3, 7 and 14 days
// after it. The days after are kept as plain whole numbers, without the
// spaces, the empty boxes or the zeros in front that a form may send.
func TestTheRemindersAsFirstStartLeavesThem(t *testing.T) {
	l := defaults().LateFees
	if !l.RemindBefore || l.RemindBeforeDays != 3 || l.RemindAfter != "3,7,14" || !slices.Equal(l.After(), []int{3, 7, 14}) {
		t.Errorf("first start = %+v", l)
	}
	s := newService(t, openDB(t), Options{})
	saved, err := s.Save(t.Context(), edit(SectionLateFees, map[string]any{
		"remind_before": false, "remind_before_days": 7, "remind_after": " 5, ,010 ,",
	}))
	if err != nil {
		t.Fatal(err)
	}
	got := saved.Values.LateFees
	if got.RemindBefore || got.RemindBeforeDays != 7 || got.RemindAfter != "5,10" || !slices.Equal(got.After(), []int{5, 10}) ||
		strings.Join(saved.Changed, ",") != "remind_before,remind_before_days,remind_after" {
		t.Errorf("saved = %+v, changed %v", got, saved.Changed)
	}
	if got := strings.Join(choices["late_fees.remind_before_days"], ","); got != "1,3,7" {
		t.Errorf("choices for the days before = %s", got)
	}
}

// After gives the days that are days, and nothing for an empty list; an
// item no check would have let through is left out alone.
func TestTheDaysAfterTheDueDate(t *testing.T) {
	for list, want := range map[string][]int{
		"":           nil,
		"3,7,14":     {3, 7, 14},
		"3,soon,14":  {3, 14},
		"0,-2,30":    {30},
		" 1 , 2 ,  ": {1, 2},
	} {
		if got := (LateFees{RemindAfter: list}).After(); !slices.Equal(got, want) {
			t.Errorf("After of %q = %v, want %v", list, got, want)
		}
	}
}
