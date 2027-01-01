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

package subscriptions

import (
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
)

func on(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

// A run moves on by the schedule: days and weeks count on from the run, and
// months and years land on their day, or the month's last when it is
// shorter, coming back to the day in a longer month.
func TestAfter(t *testing.T) {
	tests := []struct {
		name  string
		every Every
		from  string
		want  []string
	}{
		{"every month on the 1st, from a start that is not", Every{1, models.EveryMonths, 1}, "2026-12-12",
			[]string{"2027-01-01", "2027-02-01", "2027-03-01"}},
		{"every month on the 31st", Every{1, models.EveryMonths, 31}, "2027-01-31",
			[]string{"2027-02-28", "2027-03-31", "2027-04-30"}},
		{"every month on the 29th, through a leap year's February", Every{1, models.EveryMonths, 29}, "2028-01-29",
			[]string{"2028-02-29", "2028-03-29"}},
		{"a quarter on the 1st, over the year's end", Every{3, models.EveryMonths, 1}, "2026-10-01",
			[]string{"2027-01-01", "2027-04-01"}},
		{"a year on the 1st, in the month of the run before", Every{1, models.EveryYears, 1}, "2025-03-15",
			[]string{"2026-03-01", "2027-03-01"}},
		{"a year on the 29th of February", Every{1, models.EveryYears, 29}, "2028-02-29",
			[]string{"2029-02-28", "2030-02-28"}},
		{"every 10 days, over the year's end", Every{10, models.EveryDays, 0}, "2026-12-28",
			[]string{"2027-01-07", "2027-01-17"}},
		{"every 2 weeks", Every{2, models.EveryWeeks, 0}, "2026-12-08",
			[]string{"2026-12-22", "2027-01-05"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for d := on(tt.from); len(got) < len(tt.want); {
				d = tt.every.After(d)
				got = append(got, d.Format(time.DateOnly))
			}
			if strings.Join(got, " ") != strings.Join(tt.want, " ") {
				t.Errorf("after %s: %v, want %v", tt.from, got, tt.want)
			}
		})
	}
}

// The runs to come stop at the last day one may fall on, and after as many
// as are left; a schedule that never ends gives as many as asked for.
func TestRuns(t *testing.T) {
	monthly := Every{1, models.EveryMonths, 1}
	tests := []struct {
		name string
		end  End
		want string
	}{
		{"never", Never, "2027-01-01 2027-02-01 2027-03-01"},
		{"on a day between runs", End{On: on("2027-02-15"), Left: -1}, "2027-01-01 2027-02-01"},
		{"on a run's own day", End{On: on("2027-02-01"), Left: -1}, "2027-01-01 2027-02-01"},
		{"after two", End{Left: 2}, "2027-01-01 2027-02-01"},
		{"with none left", End{Left: 0}, ""},
		{"before it starts", End{On: on("2026-12-31"), Left: -1}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, d := range monthly.Runs(on("2027-01-01"), tt.end, 3) {
				got = append(got, d.Format(time.DateOnly))
			}
			if strings.Join(got, " ") != tt.want {
				t.Errorf("runs %v, want %s", got, tt.want)
			}
		})
	}
}

// Monthly recurring counts a quarter as a third, a year as a twelfth, a week
// as 52 twelfths and a day as 365 twelfths, rounded half up.
func TestMonthly(t *testing.T) {
	tests := []struct {
		name   string
		every  Every
		amount int64
		want   int64
	}{
		{"a month", Every{1, models.EveryMonths, 1}, 95000, 95000},
		{"a quarter", Every{3, models.EveryMonths, 1}, 28500, 9500},
		{"a year", Every{1, models.EveryYears, 1}, 24000, 2000},
		{"two years, rounded down", Every{2, models.EveryYears, 1}, 1300, 54},
		{"a week", Every{1, models.EveryWeeks, 0}, 1000, 4333},
		{"two weeks, rounded up", Every{2, models.EveryWeeks, 0}, 1000, 2167},
		{"a day", Every{1, models.EveryDays, 0}, 100, 3042},
		{"no schedule", Every{0, models.EveryMonths, 1}, 1000, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.every.Monthly(tt.amount); got != tt.want {
				t.Errorf("monthly %d, want %d", got, tt.want)
			}
		})
	}
}

// A subscription's end counts the invoices it made already against how many
// it makes in all.
func TestEndOf(t *testing.T) {
	ends, after := "2027-06-30", 12
	sub := models.Subscription{EndsOn: &ends, EndsAfter: &after}
	end := endOf(sub, 5)
	if !end.On.Equal(on(ends)) || end.Left != 7 {
		t.Errorf("end %+v", end)
	}
	if end := endOf(sub, 20); end.Left != 0 {
		t.Errorf("past its count, %d left", end.Left)
	}
	if end := endOf(models.Subscription{}, 3); !end.On.IsZero() || end.Left != -1 {
		t.Errorf("never: %+v", end)
	}
}

// The last run of a subscription that ends on a day is the last on or before
// it, however many runs come first; a customer told of the end is told that
// day.
func TestLastRun(t *testing.T) {
	day := func(s string) *string { return &s }
	tests := []struct {
		name string
		next string
		ends string
		want string
	}{
		{"its next run", "2027-01-01", "2027-01-15", "2027-01-01"},
		{"three runs on", "2027-01-01", "2027-03-15", "2027-03-01"},
		{"on the day it ends", "2027-01-01", "2027-03-01", "2027-03-01"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sub := models.Subscription{
				EveryCount: 1, EveryUnit: models.EveryMonths, OnDay: 1, NextRunOn: day(tt.next), EndsOn: day(tt.ends),
			}
			if got := lastRun(sub); got != tt.want {
				t.Errorf("the last run is %s, want %s", got, tt.want)
			}
		})
	}
}

// A subscription with no next run has no runs to come, however far ahead.
func TestRunsThroughWithNoNextRun(t *testing.T) {
	if got := runsThrough(models.Subscription{EveryCount: 1, EveryUnit: models.EveryDays}, "2027-12-31"); len(got) != 0 {
		t.Fatalf("runs %v", got)
	}
}
