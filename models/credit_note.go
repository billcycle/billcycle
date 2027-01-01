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

// The states of a credit note. One is issued open, holding all its credit,
// and stays open while any of it is left; once none is, it is applied when
// an invoice took the last of it, and refunded when the last of it went back
// to the customer; an invoice voided gives back what it took, and the credit
// note is open again. A credit note is never changed once issued: one
// issued by mistake is voided, which takes back what is left of it and
// keeps its number, and what invoices took of it before stays theirs.
const (
	CreditNoteOpen     = "open"
	CreditNoteApplied  = "applied"
	CreditNoteRefunded = "refunded"
	CreditNoteVoid     = "void"
)

// DocumentCreditNote is the kind of document an email about a credit note
// names (Email.DocumentKind), whose PDF it carries. No link opens one: the
// email carries the credit note itself.
const DocumentCreditNote = "credit_note"

// CreditNote is money given back to a customer against what they were
// billed: why, as the customer reads it on the credit note (Reason), and how
// much. It is the customer's account credit until it is used: applied to an
// invoice, at once when it is issued or later, by staff or the customer, or
// on its own as their next invoice is sent, the oldest credit first, whatever
// it came from (services/payments).
//
// It is in its customer's currency, and is never converted.
type CreditNote struct {
	ID         uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	CustomerID uint64 `gorm:"column:customer_id;not null;index:idx_credit_notes_customer_id"`
	// InvoiceID is the invoice the credit note is for, which staff named as
	// they issued it, and nil for one for none. Naming one is what lets the
	// credit be applied to it at once; kept as credit, it comes off whichever
	// invoice is next.
	InvoiceID *uint64 `gorm:"column:invoice_id;index:idx_credit_notes_invoice_id"`
	// Number is given when the credit note is issued, from a count of its
	// own (CounterCreditNote), so the year's numbers have no gaps.
	Number string `gorm:"column:number;size:64;not null;uniqueIndex:idx_credit_notes_number"`
	// Status is one of the CreditNote states above.
	Status string `gorm:"column:status;size:16;not null;index:idx_credit_notes_status"`
	// Reason is why the credit is given, as staff wrote it for the customer,
	// who reads it on the credit note.
	Reason string `gorm:"column:reason;size:1000;not null"`
	// IssuedOn is the day it is dated, as YYYY-MM-DD in the business's time.
	IssuedOn string `gorm:"column:issued_on;size:10;not null"`
	Currency string `gorm:"column:currency;size:3;not null"`
	// Amount is the credit before tax, in minor units of Currency. Taxable
	// adds the customer's sales tax on it, as their rates stood the day it was
	// issued, each a line of its own (CreditNoteTax), TaxTotal in all; Total
	// is the two together, what the customer is credited.
	Amount   int64 `gorm:"column:amount;not null"`
	Taxable  bool  `gorm:"column:taxable;not null;default:false"`
	TaxTotal int64 `gorm:"column:tax_total;not null;default:0"`
	Total    int64 `gorm:"column:total;not null"`
	// Unused is what of Total is still the customer's to use: Total less what
	// invoices took of it (CreditNoteAllocation), what went back to the
	// customer (Refund, by its CreditNoteID) and what voiding took back
	// (TakenBack). A credit note is open while any is left.
	Unused int64 `gorm:"column:unused;not null"`
	// IssuedBy is who issued it, by name, and IssuedAt when.
	IssuedBy string    `gorm:"column:issued_by;size:255;not null"`
	IssuedAt time.Time `gorm:"column:issued_at;not null"`
	// UpdatedAt is when its credit last moved, by the service's clock rather
	// than GORM's.
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`
	// VoidedOn is the day a void one was voided, as YYYY-MM-DD in the
	// business's time, "" while it is not; VoidedAt is when, and VoidedBy
	// who voided it, by name. TakenBack is what of its credit voiding took
	// back: what was left of it then, and any share an invoice voided since
	// gave back to it. A statement raises what the customer owes by it, on
	// the day it was voided.
	VoidedOn  string     `gorm:"column:voided_on;size:10;not null;default:''"`
	VoidedAt  *time.Time `gorm:"column:voided_at"`
	VoidedBy  string     `gorm:"column:voided_by;size:255;not null;default:''"`
	TakenBack int64      `gorm:"column:taken_back;not null;default:0"`
}

// TableName is the credit_notes table.
func (CreditNote) TableName() string { return "credit_notes" }

// CreditNoteTax is one of the customer's sales tax rates on a taxable credit
// note, as InvoiceTax is on an invoice: where it comes from (Kind, Region,
// Town, Name), its rate in thousandths of a percent, what it is on (Base,
// the credit's Amount) and what it comes to, in minor units.
type CreditNoteTax struct {
	ID           uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	CreditNoteID uint64 `gorm:"column:credit_note_id;not null;index:idx_credit_note_taxes_credit_note_id"`
	Kind         string `gorm:"column:kind;size:16;not null"`
	Region       string `gorm:"column:region;size:64;not null"`
	Town         string `gorm:"column:town;size:128;not null"`
	Name         string `gorm:"column:name;size:255;not null"`
	Rate         int    `gorm:"column:rate;not null"`
	Base         int64  `gorm:"column:base;not null"`
	Amount       int64  `gorm:"column:amount;not null"`
	// Registration is the number it is collected under, as InvoiceTax's.
	Registration string `gorm:"column:registration;size:255;not null;default:''"`
}

// Invoiced is t as an invoice's tax, for what writes the taxes of every kind
// of document alike. It is on no invoice, so it names none.
func (t CreditNoteTax) Invoiced() InvoiceTax {
	return InvoiceTax{
		Kind: t.Kind, Region: t.Region, Town: t.Town, Name: t.Name, Rate: t.Rate, Base: t.Base, Amount: t.Amount,
		Registration: t.Registration,
	}
}

// TableName is the credit_note_taxes table.
func (CreditNoteTax) TableName() string { return "credit_note_taxes" }

// CreditNoteAllocation is how much of a credit note's credit went to one
// invoice, as a share of a payment's credit does (PaymentAllocation with
// FromCredit): applied by AppliedBy, by name, at AppliedAt, on AppliedOn
// (YYYY-MM-DD in the business's time), the day it paid that invoice, as the
// sheet's "Credit applied" says. A credit note used on several invoices has
// a row for each.
type CreditNoteAllocation struct {
	ID           uint64    `gorm:"column:id;primaryKey;autoIncrement"`
	CreditNoteID uint64    `gorm:"column:credit_note_id;not null;index:idx_credit_note_allocations_credit_note_id"`
	InvoiceID    uint64    `gorm:"column:invoice_id;not null;index:idx_credit_note_allocations_invoice_id"`
	Amount       int64     `gorm:"column:amount;not null"`
	AppliedOn    string    `gorm:"column:applied_on;size:10;not null"`
	AppliedAt    time.Time `gorm:"column:applied_at;not null"`
	AppliedBy    string    `gorm:"column:applied_by;size:255;not null"`
}

// TableName is the credit_note_allocations table.
func (CreditNoteAllocation) TableName() string { return "credit_note_allocations" }
