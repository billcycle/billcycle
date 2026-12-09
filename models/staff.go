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
	"cmp"
	"time"

	"github.com/billcycle/billcycle/utils"
)

// The roles a member of staff can have, from most to least able. What each
// may do is services/staff's to say, as the Roles page draws it.
const (
	RoleAdmin   = "admin"
	RoleBilling = "billing"
	RoleStaff   = "staff"
	RoleViewer  = "viewer"
)

// The ways a member of staff signs in, which is also how each of their
// sessions was opened.
const (
	// SourceLocal is a password whose hash BillCycle keeps.
	SourceLocal = "local"
	// SourceDirectory is the directory's password, which BillCycle checks
	// with the directory and never keeps.
	SourceDirectory = "directory"
)

// Staff is somebody who signs in to admin.
//
// Their password is never stored, only its hash. An Admin who sets a
// temporary password replaces the password with it: the temporary one works
// for a single sign-in within a day, and the session it opens can do nothing
// but choose a new password, which clears it.
type Staff struct {
	ID uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	// Username is what they sign in with, in lower case, so that "LChen" and
	// "lchen" are one person.
	Username string `gorm:"column:username;size:64;not null;uniqueIndex:idx_staff_username"`
	Name     string `gorm:"column:name;size:255;not null"`
	// Email is where BillCycle writes to them; it may be empty for an Admin
	// made on the command line.
	Email string `gorm:"column:email;size:255;not null"`
	// Role is one of the Role constants.
	Role string `gorm:"column:role;size:16;not null"`

	// PasswordHash is empty until they choose a password, and again once an
	// Admin sets a temporary one.
	PasswordHash      string     `gorm:"column:password_hash;size:255;not null"`
	PasswordChangedAt *time.Time `gorm:"column:password_changed_at"`

	// TemporaryHash is the temporary password an Admin set, kept until a
	// password is chosen so that the new one can be checked against it.
	TemporaryHash string `gorm:"column:temporary_hash;size:255;not null"`
	// TemporarySetBy is the Admin who set it, by name, for the page that
	// asks for a new password to say who to ask.
	TemporarySetBy     string     `gorm:"column:temporary_set_by;size:255;not null"`
	TemporarySetAt     *time.Time `gorm:"column:temporary_set_at"`
	TemporaryExpiresAt *time.Time `gorm:"column:temporary_expires_at"`
	// TemporaryUsedAt is when it was signed in with: it works once.
	TemporaryUsedAt *time.Time `gorm:"column:temporary_used_at"`

	// FailedSignIns counts wrong passwords in a row, LastFailedSignInAt is
	// when the last was typed, and LockedUntil is when a lock they caused
	// ends. They are on the row, not in memory, so that a restart or another
	// instance does not give a guesser fresh tries.
	FailedSignIns      int        `gorm:"column:failed_sign_ins;not null;default:0"`
	LastFailedSignInAt *time.Time `gorm:"column:last_failed_sign_in_at"`
	LockedUntil        *time.Time `gorm:"column:locked_until"`

	// Disabled is an account an Admin turned off: it cannot sign in, and its
	// sessions end. It is kept rather than deleted, for the trail.
	Disabled     bool       `gorm:"column:disabled;not null;default:false"`
	LastSignInAt *time.Time `gorm:"column:last_sign_in_at"`
	CreatedAt    time.Time  `gorm:"column:created_at;not null"`
	// UpdatedAt is when somebody last changed the account, by the service's
	// clock: GORM is told not to set it, as it would on every update, sign-in
	// counters included, by its own.
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`

	// QuoteNoticesOff and AutopayNoticesOff are the emails to staff that
	// somebody turned off for themselves in their profile: the one telling
	// them a customer answered a quote, and the one telling them autopay
	// stopped. Each is on until they turn it off, so that an Admin or a
	// member of Billing who never opens their profile is still told.
	QuoteNoticesOff   bool `gorm:"column:quote_notices_off;not null;default:false"`
	AutopayNoticesOff bool `gorm:"column:autopay_notices_off;not null;default:false"`

	// Source is how they sign in, SourceLocal or SourceDirectory. Every
	// account made before the directory is local, which is its default.
	Source string `gorm:"column:source;size:16;not null;default:'local';uniqueIndex:idx_staff_source_subject,priority:1"`
	// Subject is what the directory knows a directory account by for good,
	// as the SHA-256 in hex of its unique ID, or of its DN where it has
	// none, so that somebody renamed there is still this row. It is NULL on
	// a local account, and no two directory accounts share one.
	Subject *string `gorm:"column:subject;size:64;uniqueIndex:idx_staff_source_subject,priority:2"`
	// DirectoryGroup is the DN of the group that gave a directory account
	// its role at its last sign-in, as the settings name it; NULL on a
	// local account. LDAP sets no longest DN, hence text.
	DirectoryGroup *string `gorm:"column:directory_group;type:text"`

	// TwoStepSecret is the key their authenticator app makes codes from,
	// sealed (services/secrets) for this account alone, so that neither a
	// copy of the database nor a value moved onto another row gives codes.
	// It is NULL until they set two-step sign-in up, and again once an
	// Admin resets it; turning two-step sign-in off keeps it, so that
	// turning it on again asks nobody to set it up afresh. TwoStepSetAt is
	// when they set it up. TwoStepLastStep is the 30-second step of the
	// last code taken: no code of that step or before works again, so a
	// code read over a shoulder is no use once it has been typed.
	TwoStepSecret   *string    `gorm:"column:two_step_secret;type:text"`
	TwoStepSetAt    *time.Time `gorm:"column:two_step_set_at"`
	TwoStepLastStep int64      `gorm:"column:two_step_last_step;not null;default:0"`

	// TimeZone is the zone admin shows them its times in, by its IANA name,
	// as somebody who works in another than the business does chooses on
	// their profile. "" is the business's own, as it is until they choose,
	// rather than a copy of it, so that they follow the business to another.
	// It is about what they see and nothing else: a day is still a day where
	// the business is, and what goes out keeps the business's zone.
	TimeZone string `gorm:"column:time_zone;size:64;not null;default:''"`

	// Language is the language admin and BillCycle's emails to them are in,
	// as utils.Languages names it, chosen on their profile. "" is none
	// chosen, as it is until they choose: admin is then in their browser's
	// language, and what is emailed to them in the one new customers start
	// with. Customers are written to in their own, whoever does the writing.
	Language string `gorm:"column:language;size:16;not null;default:''"`
}

// TableName is the staff table.
func (Staff) TableName() string { return "staff" }

// Locale is the language they are written to in: their own, or first, the one
// new customers start with (Settings › General), while they have chosen none.
// Nobody says which country they read it in, so amounts and days are written
// as the language's own country writes them.
func (s *Staff) Locale(first string) utils.Locale {
	return utils.LocaleOf(cmp.Or(s.Language, first), "")
}

// LockedAt reports whether wrong passwords have locked the account at now.
func (s *Staff) LockedAt(now time.Time) bool {
	return s.LockedUntil != nil && now.Before(*s.LockedUntil)
}

// MustChoosePassword reports whether a temporary password is waiting to be
// replaced. Setting one ends every session the account had, so a session it
// has now was opened with the temporary password, and may only choose a new
// one.
func (s *Staff) MustChoosePassword() bool { return s.TemporaryHash != "" }

// HasTwoStep reports whether they have set two-step sign-in up: whether a
// sign-in asks them for a code, rather than to set it up, while it is on.
func (s *Staff) HasTwoStep() bool { return s.TwoStepSecret != nil }
