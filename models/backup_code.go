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

// BackupCode is one of the ten codes a member of staff keeps for when their
// phone is lost, each of which works once in place of a code from their
// authenticator app. Only its keyed hash is kept (services/secrets), never
// the code: the ten are shown once, as they are made, and a new ten end the
// ones before.
//
// It has no foreign key to staff: an account's codes are deleted with the
// change that ends them, in the same transaction, as its sessions are.
type BackupCode struct {
	ID      uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	StaffID uint64 `gorm:"column:staff_id;not null;index:idx_backup_codes_staff_id"`
	// Hash is the code's keyed hash, in hex, of the code as it is read
	// however it was typed (twostep.ReadBackupCode).
	Hash string `gorm:"column:code_hash;size:64;not null"`
	// UsedAt is when it was signed in with; nil while it works.
	UsedAt    *time.Time `gorm:"column:used_at"`
	CreatedAt time.Time  `gorm:"column:created_at;not null"`
}

// TableName is the backup_codes table.
func (BackupCode) TableName() string { return "backup_codes" }
