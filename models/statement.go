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

// DocumentStatement is the kind of document an email that carries a
// customer's statement names (Email.DocumentKind), whose PDF it carries. No
// link opens one: the email carries the statement itself.
const DocumentStatement = "statement"

// Statement is a statement of a customer's account as it was emailed to
// them: the days it covers, and its PDF as it was drawn then. An invoice is
// drawn again each time it is opened, as what it bills does not change. A
// statement says how an account stood on a day, which the next payment
// changes, so what the customer was sent is kept as they have it, for staff
// and the customer to open from the email.
//
// A statement opened without being sent is drawn for whoever opens it, and
// kept nowhere.
type Statement struct {
	ID         uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	CustomerID uint64 `gorm:"column:customer_id;not null;index:idx_statements_customer_id"`
	// StartsOn is the first day it covers and EndsOn the last, the day it
	// was sent, each as YYYY-MM-DD in the business's time.
	StartsOn string `gorm:"column:starts_on;size:10;not null"`
	EndsOn   string `gorm:"column:ends_on;size:10;not null"`
	// Name is its file's name, and Pages how many pages it has, which the
	// email names it by where it is shown again.
	Name  string `gorm:"column:name;size:255;not null"`
	Pages int    `gorm:"column:pages;not null"`
	// Content is the PDF, in the column StoredFile keeps its bytes in: up to
	// 16 MiB less a byte on every engine, which no statement comes near.
	Content []byte `gorm:"column:content;size:16777215;not null"`
	// SentBy is who sent it, by name, and SentAt when.
	SentBy string    `gorm:"column:sent_by;size:255;not null"`
	SentAt time.Time `gorm:"column:sent_at;not null"`
}

// TableName is the statements table.
func (Statement) TableName() string { return "statements" }
