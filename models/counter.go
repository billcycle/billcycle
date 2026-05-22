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

// The kinds of document a counter numbers.
const (
	CounterInvoice    = "invoice"
	CounterPayment    = "payment"
	CounterCreditNote = "credit_note"
	CounterQuote      = "quote"
)

// Counter is the count one kind of document is numbered by, which gives each
// number once, in order: the row is locked in the transaction that issues a
// document, so two documents sent at once take one number each, and a send
// that fails gives its number back with everything else it did.
//
// Year is the year, in the business's time, that the count is in. When the
// business starts its counts again each year, the first number given in a
// new year is 1; either way, Issued and Skipped count Year's numbers alone,
// for Settings › Invoices & quotes to say. A row that has given nothing yet,
// or none this year, is read as it would be after the new year: there is no
// work at midnight on December 31.
type Counter struct {
	// Kind is the kind of document, one of the Counter kinds above.
	Kind string `gorm:"column:kind;primaryKey;size:16"`
	Year int    `gorm:"column:year;not null"`
	// Next is the number the next document takes.
	Next int64 `gorm:"column:next_number;not null"`
	// Issued is how many numbers have been given in Year, and Skipped how
	// many a raise by hand passed over in it, which are never given.
	Issued  int64 `gorm:"column:issued;not null"`
	Skipped int64 `gorm:"column:skipped;not null"`
	// RaisedAt and RaisedBy are when the next number was last raised by hand
	// in Year, and by whom; nil and "" when it was not.
	RaisedAt *time.Time `gorm:"column:raised_at"`
	RaisedBy string     `gorm:"column:raised_by;size:200;not null"`
	// UpdatedAt is when the count last moved, by the service's clock rather
	// than GORM's.
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`
}

// TableName is the counters table.
func (Counter) TableName() string { return "counters" }
