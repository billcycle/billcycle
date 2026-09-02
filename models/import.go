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

// ImportSourceFile is what an import reads its records from (Import.Source)
// when they come in an import file, BillCycle's own
// (services/imports/importfile).
const ImportSourceFile = "file"

// ImportSourceCSV is what an import reads its records from when they come
// in a CSV file: one kind of record to a file (Import.Holds), its columns
// matched to BillCycle's fields, beside the records BillCycle holds.
const ImportSourceCSV = "csv"

// The states an import is in (Import.Status), in the order it goes
// through them. Counting reads the file uploaded and counts what it holds;
// a dry run works the whole import out and writes nothing, and ends ready,
// or with the problems that stop it; importing writes it all, and ends
// imported. Waiting is a run that waits for another import's to end, as
// one runs at a time. Failed is a run BillCycle stopped during, which wrote
// nothing; cancelled an import given up before it was imported; undoing
// and undone an import taken back out.
const (
	ImportCounting   = "counting"
	ImportCounted    = "counted"
	ImportWaiting    = "waiting"
	ImportDryRunning = "dry_running"
	ImportReady      = "ready"
	ImportProblems   = "problems"
	ImportImporting  = "importing"
	ImportImported   = "imported"
	ImportFailed     = "failed"
	ImportCancelled  = "cancelled"
	ImportUndoing    = "undoing"
	ImportUndone     = "undone"
)

// ImportRunning is what Import.RunningKey holds while one of the import's
// runs is under way: the one value a unique index lets one row hold, as
// one run goes at a time.
const ImportRunning = "run"

// Import is one file uploaded to bring records into BillCycle, from its
// upload until it is imported and, perhaps, undone: what it holds, how far
// it has come, and what came of each step. The file itself is kept beside
// it (FilePart) until it is imported or given up, and for 30 days at most.
//
// What is kept as JSON is the import's own (services/imports), read and
// written whole: Found is what the file holds, Choices the kinds chosen to
// bring, Result what the last dry run or the import came to, CountersBefore
// the counts as they stood when the import began, and IDsBefore the highest
// ID each table it writes held then.
type Import struct {
	ID uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	// Source is what the records are read from (ImportSourceFile,
	// ImportSourceCSV), and Holds the kind of record a source of one kind
	// holds; "" for an import file, which holds every kind.
	Source string `gorm:"column:source;size:16;not null"`
	Holds  string `gorm:"column:holds;size:16;not null;default:''"`
	// Status is where it stands (the Import states above), and Phase what
	// its run is doing, with Done of Total things done, for the page to say
	// how far it has come.
	Status string `gorm:"column:status;size:16;not null;index:idx_imports_status"`
	Phase  string `gorm:"column:phase;size:32;not null;default:''"`
	Done   int64  `gorm:"column:done;not null;default:0"`
	Total  int64  `gorm:"column:total;not null;default:0"`
	// FileName is the file's name as it was uploaded, FileSHA256 its hash in
	// hex, by which a file imported is not imported again while it stands,
	// and ByteCount its size.
	FileName   string `gorm:"column:file_name;size:255;not null"`
	FileSHA256 string `gorm:"column:file_sha256;size:64;not null;index:idx_imports_file_sha256"`
	ByteCount  int64  `gorm:"column:byte_count;not null"`
	// WrittenBy and WrittenAt are what the file's manifest says wrote it,
	// and when; "" and nil until it is read.
	WrittenBy string     `gorm:"column:written_by;size:255;not null;default:''"`
	WrittenAt *time.Time `gorm:"column:written_at"`
	Found     string     `gorm:"column:found;type:text;not null"`
	Choices   string     `gorm:"column:choices;type:text;not null"`
	Result    string     `gorm:"column:result;type:text;not null"`
	// DryRunKey is a hash of the file and the choices its last dry run went
	// through clean, which Import now must match, and DryRunAt, DryRunBy and
	// DryRunMs when that dry run ended, who asked for it, as they were named
	// then, and how long its write took.
	DryRunKey string     `gorm:"column:dry_run_key;size:64;not null;default:''"`
	DryRunAt  *time.Time `gorm:"column:dry_run_at"`
	DryRunBy  string     `gorm:"column:dry_run_by;size:255;not null;default:''"`
	DryRunMs  int64      `gorm:"column:dry_run_ms;not null;default:0"`
	// StartedByID and StartedBy are who uploaded it, StartedBy as they were
	// named then.
	StartedByID uint64 `gorm:"column:started_by_id;not null"`
	StartedBy   string `gorm:"column:started_by;size:255;not null"`
	// RunningKey is ImportRunning while a run of this import is under way,
	// and nil otherwise: unique, so that the run that claims it is the one
	// run under way anywhere. HeartbeatAt is when the run last said it was
	// alive, which a run on PostgreSQL, MySQL or MariaDB says every two
	// seconds.
	RunningKey  *string    `gorm:"column:running_key;size:8;uniqueIndex:idx_imports_running_key"`
	HeartbeatAt *time.Time `gorm:"column:heartbeat_at"`
	// ImportedAt and ImportedBy are when it was imported and by whom, as
	// they were named then, and TookMs how long it took.
	ImportedAt *time.Time `gorm:"column:imported_at"`
	ImportedBy string     `gorm:"column:imported_by;size:255;not null;default:''"`
	TookMs     int64      `gorm:"column:took_ms;not null;default:0"`
	// CountersBefore and IDsBefore are what undo puts back and goes by.
	CountersBefore string `gorm:"column:counters_before;type:text;not null"`
	IDsBefore      string `gorm:"column:ids_before;type:text;not null"`
	// UndoneAt and UndoneBy are when it was undone and by whom.
	UndoneAt *time.Time `gorm:"column:undone_at"`
	UndoneBy string     `gorm:"column:undone_by;size:255;not null;default:''"`
	// StagedUntil is when the file kept for it is deleted, should it not be
	// imported or given up first; nil once it is gone.
	StagedUntil *time.Time `gorm:"column:staged_until"`
	// Problem is why a run failed, in words: "" when none did.
	Problem   string    `gorm:"column:problem;size:1000;not null;default:''"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`
}

// TableName is the imports table.
func (Import) TableName() string { return "imports" }

// ImportRow is one row an import wrote: which table it is in and its ID,
// the id the file gave its record, "" for a part of one, as an invoice's
// line is, and a checksum of the row as it was written. Undo removes
// exactly these rows, and only while each is as it was written. An import
// of a CSV file also changes rows BillCycle held, each kept here with what
// it held before (EarlierValues), which undo puts back.
type ImportRow struct {
	ID       uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	ImportID uint64 `gorm:"column:import_id;not null;uniqueIndex:idx_import_rows_written,priority:1"`
	// Table is the table the row is in, by its name.
	Table string `gorm:"column:table_name;size:64;not null;uniqueIndex:idx_import_rows_written,priority:2;index:idx_import_rows_table_row,priority:1"`
	RowID uint64 `gorm:"column:row_id;not null;uniqueIndex:idx_import_rows_written,priority:3;index:idx_import_rows_table_row,priority:2"`
	// FileID is the record's id in the file.
	FileID string `gorm:"column:file_id;size:64;not null;default:''"`
	// RowSum is the SHA-256, in hex, of the row's columns as they were
	// written, read back; "" for a row the import deleted.
	RowSum string `gorm:"column:row_sum;size:64;not null"`
	// EarlierValues is, for a row BillCycle held that an import of a CSV
	// file changed, what each column the import changed held before, by
	// column, as JSON; for one it deleted, as a custom field set to
	// nothing is, every column. It is null for a row the import added.
	EarlierValues *string `gorm:"column:earlier_values;type:text"`
}

// TableName is the import_rows table.
func (ImportRow) TableName() string { return "import_rows" }
