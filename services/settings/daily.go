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
	"cmp"
	"fmt"
	"time"

	"github.com/billcycle/billcycle/services/jobs"
)

// A worker that runs once a day, such as the one that makes the day's
// invoices, does at a time of its own, where the business is, which Settings
// › Server sets. Whatever the time, a day's work is done once: each worker
// keeps the day it has done (models.JobRun.DoneThrough), so one whose time is
// moved to later does not do the day's again, and one whose time is moved to
// before now does the day's at once, if it has not yet.

// dailyTimes are when each such worker runs until its time is changed, by the
// name services/jobs has for it. The subscriptions' runs and the milestones'
// drafts come first and early, so that each invoice is in its customer's
// inbox, and each draft waiting for whoever sends it, before anybody looks;
// with them the check of the domain, which is told of before the day's email
// goes. Autopay and the reminders come an hour later, so that each customer
// has the day's invoice before it is charged, and nobody is reminded in the
// night. Cards about to run out are told of in the working day.
var dailyTimes = map[string]string{
	jobs.Subscriptions: "06:00",
	jobs.Milestones:    "06:00",
	jobs.DomainCheck:   "06:00",
	jobs.Autopay:       "07:00",
	jobs.Reminders:     "07:00",
	jobs.CardExpiry:    "09:00",
}

// clock is how a time of day is kept: 06:00, and 18:30.
const clock = "15:04"

// RunTimes are the times of day a worker that runs once a day may run at:
// each half hour from midnight. The last leaves half an hour of its day to
// run in, as the reminders of a day that is over are not sent.
var RunTimes = func() []string {
	out := make([]string, 0, 48)
	for hour := range 24 {
		out = append(out, fmt.Sprintf("%02d:00", hour), fmt.Sprintf("%02d:30", hour))
	}
	return out
}()

// DailyTime is the time of day the worker named worker runs at, where the
// business is ("06:00"); "" for one that does not run once a day.
func (s Server) DailyTime(worker string) string {
	at := ""
	switch worker {
	case jobs.Subscriptions:
		at = s.SubscriptionsAt
	case jobs.Milestones:
		at = s.MilestonesAt
	case jobs.Autopay:
		at = s.AutopayAt
	case jobs.Reminders:
		at = s.RemindersAt
	case jobs.DomainCheck:
		at = s.DomainCheckAt
	case jobs.CardExpiry:
		at = s.CardExpiryAt
	}
	return cmp.Or(at, dailyTimes[worker])
}

// RunAt is when the worker named worker, which runs once a day, runs on t's
// day, where t is. On the day the clocks go forward, a time they skip is taken
// as one an hour from it.
func (s Server) RunAt(worker string, t time.Time) time.Time {
	// The setting passed its checks to be here, so what does not parse is
	// not met.
	at, _ := time.Parse(clock, s.DailyTime(worker))
	return time.Date(t.Year(), t.Month(), t.Day(), at.Hour(), at.Minute(), 0, 0, t.Location())
}

// RunsThrough is the last day whose run has come by now, as 2006-01-02 where
// now is: now's own from the worker's time on, and the day before until then.
func (s Server) RunsThrough(worker string, now time.Time) string {
	if now.Before(s.RunAt(worker, now)) {
		now = now.AddDate(0, 0, -1)
	}
	return now.Format(time.DateOnly)
}
