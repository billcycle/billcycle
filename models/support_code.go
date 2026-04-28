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

// SupportCode is a code BillCycle emailed a customer's account owner for them
// to read back to staff, as their say-so for staff to turn autopay on
// (services/payments). Only its keyed hash is kept, never its digits: the
// email that carried it held them sealed while it waited, and nothing holds
// them once it went. It works once, for a while and a few tries, and a newer
// one ends it.
type SupportCode struct {
	ID         uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	CustomerID uint64 `gorm:"column:customer_id;not null;index:idx_support_codes_customer_id"`
	// SentTo is the address it went to: the account owner's, as the
	// customer's details had it then.
	SentTo string `gorm:"column:sent_to;size:254;not null"`
	// AskedBy is the member of staff who asked for it, as they were named
	// then.
	AskedBy string `gorm:"column:asked_by;size:255;not null"`
	// MethodID is the saved card or bank account it turns autopay on with,
	// ChargeOn the day autopay charges each invoice, and Words what the
	// customer agrees to, as Settings › Autopay words it for that method and
	// day: what the agreement keeps once the code is read back.
	MethodID uint64 `gorm:"column:method_id;not null"`
	ChargeOn string `gorm:"column:charge_on;size:8;not null"`
	Words    string `gorm:"column:words;type:text;not null"`
	// Hash is the code's keyed hash, in hex (services/secrets).
	Hash string `gorm:"column:code_hash;size:64;not null"`
	// Tries is how many wrong codes were entered against it.
	Tries     int       `gorm:"column:tries;not null;default:0"`
	ExpiresAt time.Time `gorm:"column:expires_at;not null;index:idx_support_codes_expires_at"`
	// UsedAt is when it was read back and turned autopay on, and EndedAt when
	// it stopped working otherwise: out of tries, or a newer one sent. Both
	// are nil while it works.
	UsedAt    *time.Time `gorm:"column:used_at"`
	EndedAt   *time.Time `gorm:"column:ended_at"`
	CreatedAt time.Time  `gorm:"column:created_at;not null"`
}

// TableName is the support_codes table.
func (SupportCode) TableName() string { return "support_codes" }

// Works reports whether the code can still be read back at now: not used,
// not ended, and not past its time.
func (c SupportCode) Works(now time.Time) bool {
	return c.UsedAt == nil && c.EndedAt == nil && now.Before(c.ExpiresAt)
}
