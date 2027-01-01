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

// PasswordReset is a link emailed to a member of staff to choose a new
// password, asked for on the sign-in page or sent by an Admin from Team.
//
// The link holds a random token and the row only its hash, so a copy of the
// database opens nothing; the link itself is kept only sealed in the outbox,
// until its email is done with. It works once, before ExpiresAt, and only
// while the password is the one it was sent for: a password changed since,
// by any way, leaves it working no more.
//
// Like a session, it has no foreign key to staff: an account is never
// deleted, only turned off, which a reset then refuses.
type PasswordReset struct {
	ID      uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	StaffID uint64 `gorm:"column:staff_id;not null;index:idx_password_resets_staff_id"`
	// TokenHash is the SHA-256 of the link's token, in hex.
	TokenHash string `gorm:"column:token_hash;size:64;not null;uniqueIndex:idx_password_resets_token_hash"`
	// SentBy is the Admin who sent it from Team, by name; "" when the person
	// asked for it themselves.
	SentBy    string    `gorm:"column:sent_by;size:255;not null"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
	ExpiresAt time.Time `gorm:"column:expires_at;not null;index:idx_password_resets_expires_at"`
	// UsedAt is when a password was chosen with it, or with another link
	// sent to the same person, which leaves this one spent too.
	UsedAt *time.Time `gorm:"column:used_at"`
}

// TableName is the password resets table.
func (PasswordReset) TableName() string { return "password_resets" }
