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

import (
	"testing"
	"time"
)

// A timer stopped makes an entry of the minutes it ran, to the nearest
// minute: one at least, as a timer stopped at once still logged something,
// and a day at most, as much as an entry holds.
func TestTimerMinutes(t *testing.T) {
	started := time.Date(2026, 12, 6, 12, 30, 0, 0, time.UTC)
	tests := []struct {
		name string
		ran  time.Duration
		want int
	}{
		{"stopped at once", 0, 1},
		{"under half a minute", 29 * time.Second, 1},
		{"half a minute, which rounds up", 30 * time.Second, 1},
		{"a minute and a half, to the nearest", 90 * time.Second, 2},
		{"just under two minutes", 2*time.Minute - time.Second, 2},
		{"an hour and 42 minutes", time.Hour + 42*time.Minute + 16*time.Second, 102},
		{"a whole day", 24 * time.Hour, MaxEntryMinutes},
		{"left running for three days", 72 * time.Hour, MaxEntryMinutes},
		{"a clock that went back", -time.Minute, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			timer := Timer{StartedAt: started}
			if got := timer.Minutes(started.Add(tt.ran)); got != tt.want {
				t.Errorf("Minutes after %v = %d, want %d", tt.ran, got, tt.want)
			}
		})
	}
}

// Each table is named as the queries name it.
func TestTimeTableNames(t *testing.T) {
	tests := []struct {
		got, want string
	}{
		{TimeEntry{}.TableName(), "time_entries"},
		{Timer{}.TableName(), "timers"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("TableName() = %q, want %q", tt.got, tt.want)
			}
		})
	}
}
