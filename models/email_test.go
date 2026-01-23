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

import "testing"

// An email is done with once it is sent or failed: only one still queued is
// tried again.
func TestEmailDone(t *testing.T) {
	tests := []struct {
		status string
		want   bool
	}{
		{EmailQueued, false},
		{EmailSent, true},
		{EmailFailed, true},
	}
	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			if got := (Email{Status: tt.status}).Done(); got != tt.want {
				t.Fatalf("an email %s: Done() = %v, want %v", tt.status, got, tt.want)
			}
		})
	}
}
