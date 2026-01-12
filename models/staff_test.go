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

func TestStaffLockedAt(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	later := now.Add(15 * time.Minute)
	tests := []struct {
		name  string
		until *time.Time
		at    time.Time
		want  bool
	}{
		{"never locked", nil, now, false},
		{"during the lock", &later, now, true},
		{"the moment it ends", &later, later, false},
		{"after it", &later, later.Add(time.Second), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := Staff{LockedUntil: tt.until}
			if got := s.LockedAt(tt.at); got != tt.want {
				t.Fatalf("LockedAt = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestStaffMustChoosePassword(t *testing.T) {
	if (&Staff{PasswordHash: "$argon2id$…"}).MustChoosePassword() {
		t.Fatal("an account with only its own password must choose one")
	}
	if !(&Staff{TemporaryHash: "$argon2id$…"}).MustChoosePassword() {
		t.Fatal("an account with a temporary password need not choose one")
	}
}
