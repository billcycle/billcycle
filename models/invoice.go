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

// The states of an invoice. A draft is the only one that can be changed or
// deleted: sending one gives it its number, and from then on it is kept as
// it was sent.
const (
	InvoiceDraft = "draft"
)

// The kinds of line on an invoice: something billed, or a discount on the
// lines above it.
const (
	LineItem     = "item"
	LineDiscount = "discount"
)

// Invoice is a bill to a customer: its lines (InvoiceLine), the tax on them
// (InvoiceTax), and what it says beside them.
//
// Its totals are worked out from its lines whenever a draft is saved, and
// kept, so that a list of invoices reads them rather than working each one
// out again. A draft has no number: it takes the next one when it is sent,
// so a year's numbers have no gaps however many drafts are thrown away.
//
// An invoice is in its customer's currency, and is never converted.
type Invoice struct {
	ID         uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	CustomerID uint64 `gorm:"column:customer_id;not null;index:idx_invoices_customer_id"`
	// Status is one of the Invoice states above.
	Status string `gorm:"column:status;size:16;not null;index:idx_invoices_status"`
	// Number is given when the invoice is sent, and is nil on a draft. Its
	// unique index keeps two invoices from one number, and lets any number
	// of drafts have none.
	Number *string `gorm:"column:number;size:64;uniqueIndex:idx_invoices_number"`
	// Title is what the invoice is for, printed beside who it is to; empty
	// prints nothing.
	Title string `gorm:"column:title;size:255;not null"`
	// IssuedOn is the day the invoice is dated, and DueOn the day it is due,
	// each as YYYY-MM-DD in the business's time. TermsDays is how many days
	// it gives to pay, which set DueOn when they were chosen: the invoice's
	// own, starting from its customer's.
	IssuedOn  string `gorm:"column:issued_on;size:10;not null"`
	TermsDays int    `gorm:"column:terms_days;not null"`
	DueOn     string `gorm:"column:due_on;size:10;not null"`
	Currency  string `gorm:"column:currency;size:3;not null"`
	// SendTo is every address the invoice goes to: its customer's to start
	// with, and any taken off or added for this invoice alone.
	SendTo []string `gorm:"column:send_to;type:text;not null;serializer:json"`
	// Note is printed under the lines, and TermsText at the foot. An empty
	// TermsText prints the terms in words, as the invoice's terms have them.
	Note      string `gorm:"column:note;size:1000;not null"`
	TermsText string `gorm:"column:terms_text;size:1000;not null"`
	// Subtotal is what the lines come to, discounts taken off, TaxTotal the
	// tax on them, and Total the two together, in minor units of Currency.
	Subtotal int64 `gorm:"column:subtotal;not null"`
	TaxTotal int64 `gorm:"column:tax_total;not null"`
	Total    int64 `gorm:"column:total;not null"`
	// CreatedBy is who made it, by name.
	CreatedBy string    `gorm:"column:created_by;size:255;not null"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
	// UpdatedAt is when somebody last saved it, by the service's clock
	// rather than GORM's.
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`
}

// TableName is the invoices table.
func (Invoice) TableName() string { return "invoices" }

// IsDraft reports whether the invoice can still be changed.
func (i *Invoice) IsDraft() bool { return i.Status == InvoiceDraft }

// InvoiceLine is one line of an invoice, in its place among the others
// (LineNo, from 1).
//
// An item is Quantity of something at UnitPrice; a discount takes a percent
// of the lines above it (DiscountPercent) or an amount off them
// (DiscountAmount). Amount is what the line comes to, worked out when the
// invoice is saved: a discount's is below zero.
type InvoiceLine struct {
	ID        uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	InvoiceID uint64 `gorm:"column:invoice_id;not null;index:idx_invoice_lines_invoice_id"`
	LineNo    int    `gorm:"column:line_no;not null"`
	// Kind is one of the Line kinds above.
	Kind string `gorm:"column:kind;size:16;not null"`
	// ProductID is the product the line was filled in from, or nil. The line
	// keeps what it says whatever happens to the product.
	ProductID *uint64 `gorm:"column:product_id"`
	// Description is what the line is for, and Details is printed under it.
	Description string `gorm:"column:description;size:255;not null"`
	Details     string `gorm:"column:details;size:2000;not null"`
	// Quantity is in thousandths, so that 1500 is one and a half, and
	// UnitPrice is in minor units.
	Quantity  int64 `gorm:"column:quantity;not null"`
	UnitPrice int64 `gorm:"column:unit_price;not null"`
	// Taxable is a line the customer's tax rates apply to.
	Taxable bool `gorm:"column:taxable;not null"`
	// DiscountPercent is in thousandths of a percent, as tax rates are, so
	// that 12500 is 12.5%; it is 0 on a discount that takes an amount.
	DiscountPercent int   `gorm:"column:discount_percent;not null"`
	DiscountAmount  int64 `gorm:"column:discount_amount;not null"`
	Amount          int64 `gorm:"column:amount;not null"`
}

// TableName is the invoice_lines table.
func (InvoiceLine) TableName() string { return "invoice_lines" }

// InvoiceTax is one tax on an invoice's taxable lines, each a line of its
// own under the subtotal, in the order the rates apply (LineNo, from 1): a
// state's, then a town's.
type InvoiceTax struct {
	ID        uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	InvoiceID uint64 `gorm:"column:invoice_id;not null;index:idx_invoice_taxes_invoice_id"`
	LineNo    int    `gorm:"column:line_no;not null"`
	// Kind is where the rate comes from, as the tax engine says it: a
	// state's, a town's, or one of the business's named rates. Region is the
	// state's code for a state's and a town's, Town the town for a town's,
	// and Name the rate's own name for a named rate, from which a document
	// writes the tax in its customer's words: "Vermont sales tax".
	Kind   string `gorm:"column:kind;size:16;not null"`
	Region string `gorm:"column:region;size:64;not null"`
	Town   string `gorm:"column:town;size:128;not null"`
	Name   string `gorm:"column:name;size:255;not null"`
	// Rate is in thousandths of a percent; Base is what it is on, and Amount
	// what it comes to, in minor units.
	Rate   int   `gorm:"column:rate;not null"`
	Base   int64 `gorm:"column:base;not null"`
	Amount int64 `gorm:"column:amount;not null"`
}

// TableName is the invoice_taxes table.
func (InvoiceTax) TableName() string { return "invoice_taxes" }
