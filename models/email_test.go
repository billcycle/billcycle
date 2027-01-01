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

// Only a failed email nobody has dealt with waits on Failed: one queued or
// sent needs nothing, and one handled has been seen to.
func TestEmailUnhandled(t *testing.T) {
	handled := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)
	tests := []struct {
		name  string
		email Email
		want  bool
	}{
		{"queued", Email{Status: EmailQueued}, false},
		{"sent", Email{Status: EmailSent}, false},
		{"failed", Email{Status: EmailFailed}, true},
		{"failed and handled", Email{Status: EmailFailed, HandledAt: &handled}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.email.Unhandled(); got != tt.want {
				t.Fatalf("Unhandled() = %v, want %v", got, tt.want)
			}
		})
	}
}
