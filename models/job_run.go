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

package models

import "time"

// JobRun is how a worker last fared, one row for each: the work BillCycle
// does on its own, such as handing the outbox to the mail server, is
// otherwise seen only in the log, which an Admin on Settings › Server does
// not read.
//
// It holds the last run only, whichever instance ran it. What each run did
// is on the records it touched (an email's tries, the Activity page), not
// here; only how many things it did, for a worker that counts them, is kept
// for the page to say.
type JobRun struct {
	// Name is the worker's, as services/jobs names them.
	Name string `gorm:"column:name;primaryKey;size:40"`
	// LastRunAt is when it last ran, whatever came of it.
	LastRunAt time.Time `gorm:"column:last_run_at;not null"`
	// FailingSince is when the trouble it is in began, kept from the first
	// run that met it until one gets past it; nil when it is not in trouble.
	FailingSince *time.Time `gorm:"column:failing_since"`
	// Problem is what went wrong at the last run that met the trouble, in
	// the words of whatever refused: "" when it is not in trouble.
	Problem string `gorm:"column:problem;size:1000;not null"`
	// LastCount is how many things the last run that did its work did, for a
	// worker that counts them: the reminders sent, which the page says as "3
	// reminders sent". Zero for a worker that does not count.
	LastCount int `gorm:"column:last_count;not null;default:0"`
	// DoneThrough is the last day whose work is done, as 2006-01-02 where
	// the business is, for a worker that runs once a day: "" for the others,
	// and until its first run that went well. The time it runs at can be
	// changed (Settings › Server), so when it last ran does not say it.
	DoneThrough string `gorm:"column:done_through;size:10;not null;default:''"`
}

// TableName is the job runs table.
func (JobRun) TableName() string { return "job_runs" }

// Did reports whether the work of day (2006-01-02) is done, with no trouble
// since: what a worker that runs once a day asks before it does it.
func (r JobRun) Did(day string) bool { return r.FailingSince == nil && r.DoneThrough >= day }
