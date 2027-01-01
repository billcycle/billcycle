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
	"time"

	"github.com/billcycle/billcycle/models"
)

// Every is a schedule: every Count Units, on OnDay of the month for one in
// months or years.
type Every struct {
	Count int
	Unit  string
	OnDay int
}

// EveryOf is the schedule sub keeps.
func EveryOf(sub models.Subscription) Every {
	return Every{Count: sub.EveryCount, Unit: sub.EveryUnit, OnDay: sub.OnDay}
}

// After is the run after one on day. A schedule in days or weeks counts on
// from day itself; one in months lands on its day of the month, or on the
// month's last day when the month is shorter, so that the 31st runs on Feb 28
// and on Mar 31 again; one in years does the same in day's month.
//
// The first run is the day a subscription starts, which need not be its day
// of the month: one started on Dec 12 to run on the 1st runs on Dec 12, then
// on Jan 1.
func (e Every) After(day time.Time) time.Time {
	switch e.Unit {
	case models.EveryDays:
		return day.AddDate(0, 0, e.Count)
	case models.EveryWeeks:
		return day.AddDate(0, 0, 7*e.Count)
	case models.EveryYears:
		return onDay(day.Year()+e.Count, day.Month(), e.OnDay)
	default:
		return onDay(day.Year(), day.Month()+time.Month(e.Count), e.OnDay)
	}
}

// onDay is day d of month m of year y, or the month's last day when it has
// fewer. A month past December is in the years after, as time.Date counts.
func onDay(y int, m time.Month, d int) time.Time {
	first := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return time.Date(first.Year(), first.Month(), min(d, last), 0, 0, 0, 0, time.UTC)
}

// End is where a schedule stops: no run after On, and no more than Left
// runs; a zero End never stops.
type End struct {
	// On is the last day a run may fall on, and the zero time for none.
	On time.Time
	// Left is how many runs are still to be made, and below zero for no
	// limit.
	Left int
}

// Never is the End of a schedule that runs until it is ended.
var Never = End{Left: -1}

// Runs are the next n runs of e, from next, which is one, stopping at end.
func (e Every) Runs(next time.Time, end End, n int) []time.Time {
	var out []time.Time
	for day := next; len(out) < n; day = e.After(day) {
		if (!end.On.IsZero() && day.After(end.On)) || (end.Left >= 0 && len(out) >= end.Left) {
			break
		}
		out = append(out, day)
	}
	return out
}

// Monthly is the share of amount, billed every e, that falls in a month, as
// monthly recurring counts it: a quarter's third, a year's twelfth, a week's
// 52 twelfths and a day's 365 twelfths, rounded half up to the minor unit.
func (e Every) Monthly(amount int64) int64 {
	if e.Count <= 0 {
		return 0
	}
	per, months := int64(1), int64(e.Count)
	switch e.Unit {
	case models.EveryDays:
		per, months = 365, 12*int64(e.Count)
	case models.EveryWeeks:
		per, months = 52, 12*int64(e.Count)
	case models.EveryYears:
		months = 12 * int64(e.Count)
	}
	return (amount*per + months/2) / months
}

// day reads a day kept as 2006-01-02. A day the service wrote always reads.
func day(kept string) time.Time {
	d, _ := time.Parse(time.DateOnly, kept)
	return d
}
