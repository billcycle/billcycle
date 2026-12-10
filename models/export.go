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

// The kinds of export there are (Export.Kind): everything BillCycle holds,
// as CSV files, the PDF of every document sent and an import file that
// another BillCycle reads; and a period's invoices, payments, credit notes
// and refunds, as CSV files for the business's accountant.
const (
	ExportEverything = "everything"
	ExportAccountant = "accountant"
)

// The states an export is in (Export.Status). Making is while it is made,
// in the background; made once its file is kept, to be downloaded until it
// expires; failed when it could not be made, BillCycle having stopped
// meanwhile, for one; and expired once its file is deleted, a day after it
// was made, when the row stays, to list it.
const (
	ExportMaking  = "making"
	ExportMade    = "made"
	ExportFailed  = "failed"
	ExportExpired = "expired"
)

// Export is one export asked for under Settings › Import & export, from
// the moment it is asked for until long after its file has gone: what it
// is of, how far its making has come, and the file it made. The file is kept
// beside it (FilePart), for a day.
type Export struct {
	ID uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	// Kind is what it is of (ExportEverything, ExportAccountant), and Status
	// where it stands (the Export states above).
	Kind   string `gorm:"column:kind;size:16;not null"`
	Status string `gorm:"column:status;size:16;not null;index:idx_exports_status"`
	// Done of Total things done is how far its making has come, for the
	// page's bar: written every two seconds on PostgreSQL, MySQL and
	// MariaDB, and kept in memory on SQLite.
	Done  int64 `gorm:"column:done;not null;default:0"`
	Total int64 `gorm:"column:total;not null;default:0"`
	// FromOn and UntilOn are the days an export for the accountant is of,
	// both included, as the business's days are written (2026-11-01); ""
	// for one of everything.
	FromOn  string `gorm:"column:from_on;size:10;not null;default:''"`
	UntilOn string `gorm:"column:until_on;size:10;not null;default:''"`
	// FileName is the name its file downloads as, ByteCount its size and
	// FileSHA256 its hash in hex, each known once it is made.
	FileName   string `gorm:"column:file_name;size:255;not null;default:''"`
	ByteCount  int64  `gorm:"column:byte_count;not null;default:0"`
	FileSHA256 string `gorm:"column:file_sha256;size:64;not null;default:''"`
	// StartedByID and StartedBy are who asked for it, StartedBy as they were
	// named then.
	StartedByID uint64 `gorm:"column:started_by_id;not null"`
	StartedBy   string `gorm:"column:started_by;size:255;not null"`
	// HeartbeatAt is when its making last said it was alive, which it says
	// every two seconds on PostgreSQL, MySQL and MariaDB, so that one the
	// server stopped with is found and marked failed.
	HeartbeatAt *time.Time `gorm:"column:heartbeat_at"`
	// MadeAt is when it was made, and ExpiresAt when its file is deleted, a
	// day later.
	MadeAt    *time.Time `gorm:"column:made_at"`
	ExpiresAt *time.Time `gorm:"column:expires_at"`
	// Downloads is how many times its file was downloaded.
	Downloads int `gorm:"column:downloads;not null;default:0"`
	// Problem is why it failed, in words: "" when it did not.
	Problem   string    `gorm:"column:problem;size:1000;not null;default:''"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`
	// Language is the language its files are written in, with the country
	// where that is known ("es-MX"): that of whoever asked for it, as they
	// read admin. "" is English.
	Language string `gorm:"column:language;size:16;not null;default:''"`
}

// Locale is the language its files are written in.
func (e *Export) Locale() utils.Locale { return cmp.Or(utils.Locale(e.Language), utils.English) }

// TableName is the exports table.
func (Export) TableName() string { return "exports" }

// Kept reports whether the export's file may be downloaded at now: it was
// made, and has not expired, whether or not the sweep has deleted it yet.
func (e Export) Kept(now time.Time) bool {
	return e.Status == ExportMade && e.ExpiresAt != nil && now.Before(*e.ExpiresAt)
}
