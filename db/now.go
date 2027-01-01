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

package db

import "time"

// Now is the clock for what is written to the database: the time now, in UTC
// and in whole milliseconds.
// GORM stamps rows with it (initializers.InitDatabase), and every service that
// writes a time takes it as its clock unless a test gives another.
//
// SQLite keeps a time as text (modernc.org/sqlite writes time.Time.String()),
// and a query such as "expires_at <= ?" compares the texts, not the times. Two
// texts sort in the order of their times only when both were written in the
// same zone. UTC is one zone, with no daylight saving, so a server's local zone
// can never mix two kinds of text in one column. The other three engines keep
// zones straight themselves; UTC on all four keeps one rule for all of them.
// Taking the time in UTC also drops the monotonic reading time.Now carries,
// which String would otherwise write into every row.
//
// MySQL keeps milliseconds, and rounds to the nearest where MariaDB cuts off
// the rest. What was to be done now was so kept as up to half a millisecond
// from now, and a worker that looked at once passed over it until its next
// look. Whole milliseconds are kept as they are by all four engines.
func Now() time.Time { return time.Now().UTC().Truncate(time.Millisecond) }
