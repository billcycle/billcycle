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

// Why a refund was given, as the refund window offers them, in that order:
// the invoice was a mistake, the work was not done, the customer asked, or
// something else, which the note then says.
const (
	RefundBilledByMistake = "billed_by_mistake"
	RefundNotDelivered    = "not_delivered"
	RefundCustomerAsked   = "customer_asked"
	RefundOther           = "other"
)

// RefundReasons are the reasons a refund is given, in the order they are
// offered.
var RefundReasons = []string{RefundBilledByMistake, RefundNotDelivered, RefundCustomerAsked, RefundOther}

// RefundAtProvider is a refund made at the payment provider, in its own
// dashboard, which BillCycle learns of from the provider's event: nobody
// gave a reason in BillCycle, so it is never offered, and the refund says
// where it was made instead.
const RefundAtProvider = "at_provider"

// RefundDisputeLost is the money of a payment whose dispute was lost: the
// card holder's bank decided for them, and the payment provider took the
// money back for them, which BillCycle learns of from the provider's event.
// It is recorded as a refund, as the money went back to the payer, and never
// offered: the refund's ProviderRefund is the provider's ID for the dispute.
const RefundDisputeLost = "dispute_lost"

// RefundCreditNote is the credit left on a credit note given back to the
// customer through one of their payments (Refund.CreditNoteID): the credit
// note says why, and the refund keeps its reason as its note.
const RefundCreditNote = "credit_note"

// Refund is money given back from a payment: all of what it paid towards
// invoices, or part. A payment recorded by hand is given back outside
// BillCycle, by check or by transfer, and the refund is the record that it
// was, so that what its invoices are owed is right again. A payment made
// online is given back through the payment provider it came through, to the
// card it was paid with, and the refund is the provider's.
//
// What a refund gives back comes off the invoices the payment paid
// (RefundAllocation), each of which is owed that much again, but for the card
// fee: that was the payment's, not an invoice's, and what no invoice took of
// the payment, which paid for nothing.
type Refund struct {
	ID        uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	PaymentID uint64 `gorm:"column:payment_id;not null;index:idx_refunds_payment_id"`
	// Amount is all that went back, in minor units of the payment's currency,
	// and Fee the part of it that was the card fee the payment carried on
	// top, given back when staff asked for that too: what the provider
	// gives back is the two together, as the payment was.
	Amount int64 `gorm:"column:amount;not null"`
	Fee    int64 `gorm:"column:fee;not null;default:0"`
	// ProviderRefund is the provider's ID for the refund of a payment made
	// online (Stripe's re_…), by which one it tells BillCycle of is known
	// to be this; "" for a payment recorded by hand.
	ProviderRefund string `gorm:"column:provider_refund;size:255;not null;default:''"`
	// Reason is one of the reasons above, and Note what staff wrote with it.
	Reason string `gorm:"column:reason;size:32;not null"`
	Note   string `gorm:"column:note;size:1000;not null"`
	// RefundedOn is the day it was given back, as YYYY-MM-DD in the
	// business's time, and RefundedBy who gave it, by name.
	RefundedOn string    `gorm:"column:refunded_on;size:10;not null;index:idx_refunds_refunded_on"`
	RefundedBy string    `gorm:"column:refunded_by;size:255;not null"`
	CreatedAt  time.Time `gorm:"column:created_at;not null"`
	// CreditNoteID is the credit note whose credit this refund gave back,
	// through the payment, nil for a refund of the payment itself. It pays
	// back the credit, not the payment's invoices: none of them is owed
	// anything again, and it has no RefundAllocation.
	CreditNoteID *uint64 `gorm:"column:credit_note_id;index:idx_refunds_credit_note_id"`
	// ReversedOn is the day the money a lost dispute took came back, as
	// YYYY-MM-DD in the business's time, once the card holder's bank
	// decided for the business after all, by a late win or a dispute
	// withdrawn late, and ReversedAt the moment BillCycle learned of it; ""
	// and nil for every other refund, and for a loss that stands. A loss
	// reversed is kept, so that a statement shows the money going back on
	// its day and coming back on the reversal's, and its payment's page
	// lists it, marked reversed; nothing else counts its money as gone
	// (Reversed).
	ReversedOn string     `gorm:"column:reversed_on;size:10;not null;default:''"`
	ReversedAt *time.Time `gorm:"column:reversed_at"`
}

// TableName is the refunds table.
func (Refund) TableName() string { return "refunds" }

// Reversed reports whether the refund is a lost dispute's money that came
// back: money the business has again, which counts as given back nowhere
// but on a statement, on the day it went, and on its payment's page.
func (r *Refund) Reversed() bool { return r.ReversedOn != "" }

// RefundAllocation is how much of a refund came off one invoice. A refund of
// a payment that paid several invoices has a row for each it came off.
type RefundAllocation struct {
	ID        uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	RefundID  uint64 `gorm:"column:refund_id;not null;index:idx_refund_allocations_refund_id"`
	InvoiceID uint64 `gorm:"column:invoice_id;not null;index:idx_refund_allocations_invoice_id"`
	// Amount is in minor units of the payment's currency.
	Amount int64 `gorm:"column:amount;not null"`
}

// TableName is the refund_allocations table.
func (RefundAllocation) TableName() string { return "refund_allocations" }
