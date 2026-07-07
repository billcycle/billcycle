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
	"slices"
	"time"
)

// The purposes a file is kept for, each with its own rules for what it may
// be (services/files): the business's logo, its light version for dark
// grounds and its square icon (Settings › Branding and setup), the proof of
// an approval staff gave for a customer (Approve for them), and the copy of
// a customer's tax exemption certificate (the customer's form).
const (
	FileLogo           = "logo"
	FileLogoDark       = "logo_dark"
	FileIcon           = "icon"
	FileQuoteProof     = "quote_proof"
	FileTaxCertificate = "tax_certificate"
)

// FilePurposes are the purposes, in the order above.
func FilePurposes() []string {
	return []string{FileLogo, FileLogoDark, FileIcon, FileQuoteProof, FileTaxCertificate}
}

// IsBrandPicture reports whether purpose is one of the brand's pictures: the
// logo, the logo for dark grounds and the icon, which are shown to anybody
// (served at /brand/) and kept as PNGs. A proof or a certificate is the
// customer's business, and is shown to staff alone.
func IsBrandPicture(purpose string) bool {
	return slices.Contains([]string{FileLogo, FileLogoDark, FileIcon}, purpose)
}

// StoredFile is a file BillCycle keeps: the bytes uploaded, after the checks
// for their purpose, in the database itself, so that a backup of the
// database is a backup of every file, and the binary needs no disk of its
// own.
//
// A file is unkept until what names it is saved: a setting of Settings ›
// Branding, a quote's decision, a customer. The staff clean-up deletes the
// unkept after a day, which is what becomes of a file chosen and never
// saved. A kept file is never deleted, as a document already sent names the
// logo it was sent with.
type StoredFile struct {
	ID uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	// Purpose is what it was uploaded for, one of the File purposes above,
	// and the only thing it is ever used for.
	Purpose string `gorm:"column:purpose;size:32;not null;index:idx_stored_files_purpose"`
	// Name is its name as it was uploaded, which a download is given. A
	// brand picture is named by its content where it is served instead.
	Name string `gorm:"column:name;size:255;not null"`
	// ContentType is what its bytes were found to be, never what the
	// browser said they were: image/png for every brand picture, as each is
	// drawn again as one.
	ContentType string `gorm:"column:content_type;size:64;not null"`
	ByteCount   int64  `gorm:"column:byte_count;not null"`
	// SHA256 is of the bytes kept, in hex, which a brand picture's address
	// is made from, so that the address changes with the picture and may be
	// kept by a browser for good.
	SHA256 string `gorm:"column:sha256;size:64;not null;index:idx_stored_files_sha256"`
	// Width and Height are a picture's, in pixels; 0 for a PDF or an email.
	Width  int `gorm:"column:width;not null"`
	Height int `gorm:"column:height;not null"`
	// Content is the bytes, up to 16 MiB less a byte on every engine: a
	// mediumblob on MySQL and MariaDB, bytea on PostgreSQL and a blob on
	// SQLite. No purpose takes anything near it (services/files).
	Content []byte `gorm:"column:content;size:16777215;not null"`
	Kept    bool   `gorm:"column:kept;not null"`
	// CreatedByID and CreatedBy are who uploaded it, CreatedBy as they were
	// named then; CreatedByID is 0 for nobody on the team, as setup's logo
	// is uploaded before there is anybody.
	CreatedByID uint64    `gorm:"column:created_by_id;not null"`
	CreatedBy   string    `gorm:"column:created_by;size:255;not null"`
	CreatedAt   time.Time `gorm:"column:created_at;not null"`
}

// TableName is the stored_files table.
func (StoredFile) TableName() string { return "stored_files" }
