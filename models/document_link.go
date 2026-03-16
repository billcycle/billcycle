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

// The kinds of document a link opens: an invoice, and a payment's receipt.
// Quotes join them when they come.
const (
	LinkInvoice = "invoice"
	LinkReceipt = "receipt"
)

// DocumentLink is a link that opens one document without signing in: one
// for each address a document is sent to, and one for staff to copy.
//
// The row holds no part of the link that opens it. The link is the row's ID
// signed with a key derived from SECRET_KEY, so that a copy of the database
// opens nothing, while the server can write the same link again to show
// staff. Revoking a link is marking its row.
type DocumentLink struct {
	ID uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	// Kind is one of the Link kinds above, and DocumentID the document's.
	Kind       string `gorm:"column:kind;size:16;not null;index:idx_document_links_document,priority:1"`
	DocumentID uint64 `gorm:"column:document_id;not null;index:idx_document_links_document,priority:2"`
	// Email is the address the link was sent to, and Name who it was sent
	// to there, when that is known. Both are empty on staff's own link.
	Email string `gorm:"column:email;size:254;not null"`
	Name  string `gorm:"column:name;size:200;not null"`
	// CreatedAt is when the link was made, and ExpiresAt when it stops
	// opening the document. RevokedAt, once set, stops it at once.
	CreatedAt time.Time  `gorm:"column:created_at;not null"`
	ExpiresAt time.Time  `gorm:"column:expires_at;not null"`
	RevokedAt *time.Time `gorm:"column:revoked_at"`
	// FirstViewedAt and LastViewedAt are when the link first and last
	// opened the document, and Views how many times it has.
	FirstViewedAt *time.Time `gorm:"column:first_viewed_at"`
	LastViewedAt  *time.Time `gorm:"column:last_viewed_at"`
	Views         int64      `gorm:"column:views;not null"`
}

// TableName is the document_links table.
func (DocumentLink) TableName() string { return "document_links" }

// IsStaffs reports whether the link is staff's own, sent to nobody.
func (l *DocumentLink) IsStaffs() bool { return l.Email == "" }

// Opens reports whether the link still opens its document at now.
func (l *DocumentLink) Opens(now time.Time) bool {
	return l.RevokedAt == nil && now.Before(l.ExpiresAt)
}
