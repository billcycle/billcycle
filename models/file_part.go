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

// FilePartImport is the owner (FilePart.OwnerKind) of a file kept for an
// import (Import), until it is imported or given up.
const FilePartImport = "import"

// FilePartExport is the owner of an export's file (Export), from the moment
// its making writes the first part until it expires.
const FilePartExport = "export"

// FilePartSize is the most a part holds: 4 MiB, well under MariaDB's
// default 16 MiB packet, which a row larger than it could not be written
// in.
const FilePartSize = 4 << 20

// FilePart is one part of a file kept in the database while something
// works on it, as an import file is until it is imported, or while it waits
// to be downloaded, as an export does: a file in parts of FilePartSize, by
// its owner and its place among them, from 0. Each part is written and
// read on its own, so that no file is ever held whole by one statement.
type FilePart struct {
	ID        uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	OwnerKind string `gorm:"column:owner_kind;size:16;not null;uniqueIndex:idx_file_parts_part,priority:1"`
	OwnerID   uint64 `gorm:"column:owner_id;not null;uniqueIndex:idx_file_parts_part,priority:2"`
	PartNo    int    `gorm:"column:part_no;not null;uniqueIndex:idx_file_parts_part,priority:3"`
	// Data is the part's bytes, kept as a stored file's are
	// (StoredFile.Content).
	Data []byte `gorm:"column:data;size:16777215;not null"`
}

// TableName is the file_parts table.
func (FilePart) TableName() string { return "file_parts" }
