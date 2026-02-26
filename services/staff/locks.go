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

package staff

import (
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/password"
)

// lockoutOf reads an account's lockout from its row.
func lockoutOf(a *models.Staff) password.Lockout {
	l := password.Lockout{Failures: a.FailedSignIns}
	if a.LastFailedSignInAt != nil {
		l.LastFailed = *a.LastFailedSignInAt
	}
	if a.LockedUntil != nil {
		l.LockedUntil = *a.LockedUntil
	}
	return l
}

// lockoutColumns is a lockout as the row's columns, for an update.
func lockoutColumns(l password.Lockout) map[string]any {
	return map[string]any{
		"failed_sign_ins":        l.Failures,
		"last_failed_sign_in_at": timeOrNil(l.LastFailed),
		"locked_until":           timeOrNil(l.LockedUntil),
	}
}

func timeOrNil(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}
