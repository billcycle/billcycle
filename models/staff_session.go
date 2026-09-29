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

// StaffSession is one browser signed in to admin.
//
// The cookie holds a random token and the row only its hash, so a copy of the
// database cannot be used to sign in. A session ends at ExpiresAt, or once it
// has gone unused for long enough, whichever is first; the limits are
// services/staff's.
//
// It has no foreign key to staff: the sessions of an account are deleted with
// the change that ends them, in the same transaction.
type StaffSession struct {
	ID      uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	StaffID uint64 `gorm:"column:staff_id;not null;index:idx_staff_sessions_staff_id"`
	// TokenHash is the SHA-256 of the cookie's token, in hex.
	TokenHash  string    `gorm:"column:token_hash;size:64;not null;uniqueIndex:idx_staff_sessions_token_hash"`
	CreatedAt  time.Time `gorm:"column:created_at;not null"`
	LastSeenAt time.Time `gorm:"column:last_seen_at;not null"`
	ExpiresAt  time.Time `gorm:"column:expires_at;not null"`
	// RecentAuthAt is when the password was last typed in this session, at
	// sign-in or since. Changes that need it typed lately check it.
	RecentAuthAt time.Time `gorm:"column:recent_auth_at;not null"`
	// IPAddress and UserAgent are where it signed in from, for the list of
	// places a person is signed in.
	IPAddress string `gorm:"column:ip_address;size:45;not null"`
	UserAgent string `gorm:"column:user_agent;size:255;not null"`
	// Via is how it was opened, SourceLocal or SourceDirectory, for the
	// trail to say who signed in with the directory.
	Via string `gorm:"column:via;size:16;not null;default:'local'"`
	// NeedsTwoStep is a session opened with the password alone while
	// two-step sign-in is on: until the code is typed, or two-step is set
	// up, it may do nothing else, as a session opened with a temporary
	// password may do nothing but choose a password.
	NeedsTwoStep bool `gorm:"column:needs_two_step;not null;default:false"`
}

// TableName is the staff sessions table.
func (StaffSession) TableName() string { return "staff_sessions" }
