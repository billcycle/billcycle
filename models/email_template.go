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

// The most of each sized text an email template's row holds, as its column
// tags say.
const (
	// MaxTemplateSubject is the longest a template's subject may be, as
	// typed. It is longer than an email's own, as it holds the words for
	// every case the email is sent in, of which one is written: BillCycle's
	// longest come to some 350.
	MaxTemplateSubject = 1000
	// MaxTemplateEditor is the most of an editor's name the row keeps.
	MaxTemplateEditor = 255
)

// EmailTemplate is a template staff wrote, under Settings › Email templates,
// for one kind of email (services/mail) in one language: its subject and its
// whole HTML, in the template language, which take the place of BillCycle's
// own when an email of that kind is written in that language. There is at
// most one for each kind and language; one that is reset is deleted, and
// BillCycle's own is sent again.
//
// It is kept as it was typed, and compiled when the server starts and when
// it is saved, so that a template that no longer compiles after an upgrade
// (a variable gone) is set aside with a warning rather than sent.
type EmailTemplate struct {
	ID uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	// Kind is the kind of email it writes, by its template's name
	// ("overdue"), and Language the language it is written in ("en").
	Kind     string `gorm:"column:kind;size:64;not null;uniqueIndex:idx_email_templates_kind_language,priority:1"`
	Language string `gorm:"column:language;size:16;not null;uniqueIndex:idx_email_templates_kind_language,priority:2"`
	// Subject is its subject, at most MaxTemplateSubject bytes, and HTML the
	// whole email, at most services/mail's MaxTemplate.
	Subject string `gorm:"column:subject;size:1000;not null"`
	HTML    string `gorm:"column:html;type:text;not null"`
	// UpdatedByID and UpdatedBy are who saved it last, UpdatedBy as they
	// were named then; UpdatedByID is 0 for nobody on the team.
	UpdatedByID uint64    `gorm:"column:updated_by_id;not null"`
	UpdatedBy   string    `gorm:"column:updated_by;size:255;not null"`
	CreatedAt   time.Time `gorm:"column:created_at;not null"`
	// UpdatedAt is when it was last saved, by the service's clock rather
	// than GORM's.
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`
}

// TableName is the email_templates table.
func (EmailTemplate) TableName() string { return "email_templates" }
