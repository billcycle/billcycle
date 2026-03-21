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
	"strings"
	"time"
)

// The states of a payment. A payment recorded by staff has succeeded when it
// is recorded. Refunded and part refunded are a payment some or all of which
// went back. Pending, failed and disputed come with paying online: a bank
// payment clears in a few days, and a card can be declined or disputed.
const (
	PaymentPending      = "pending"
	PaymentSucceeded    = "succeeded"
	PaymentFailed       = "failed"
	PaymentRefunded     = "refunded"
	PaymentPartRefunded = "part_refunded"
)

// The ways a payment comes. Staff record a check, a bank transfer, cash or
// some other way (the methods by hand); a card or a bank account is paid
// online, through a payment provider.
const (
	MethodCheck    = "check"
	MethodTransfer = "transfer"
	MethodCash     = "cash"
	MethodOther    = "other"
)

// The ways a payment comes online, through the payment provider: a card, or
// a US bank account, which costs the customer no fee and takes days to clear.
const (
	MethodCard        = "card"
	MethodBankAccount = "bank_account"
)

// MethodsByHand are the methods staff record, in the order they are offered.
var MethodsByHand = []string{MethodCheck, MethodTransfer, MethodCash, MethodOther}

// Payment is money that came in from a customer, and what it paid: the
// invoices it went to (PaymentAllocation).
//
// Amount is what it paid towards invoices; a processing fee the customer
// paid on top is Fee, and never part of an invoice's total. Both are in
// minor units of Currency, the currency of the invoices it paid, which is
// never converted.
type Payment struct {
	ID uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	// Number is the payment's own, from its counter, which its receipt
	// shares: given as it is recorded, in the transaction that records it.
	Number     string `gorm:"column:number;size:64;not null;uniqueIndex:idx_payments_number"`
	CustomerID uint64 `gorm:"column:customer_id;not null;index:idx_payments_customer_id"`
	// Status is one of the Payment states above.
	Status string `gorm:"column:status;size:16;not null;index:idx_payments_status"`
	// Method is how it came, one of the methods above, and Reference what
	// staff wrote with it, such as the check's number.
	Method    string `gorm:"column:method;size:16;not null"`
	Reference string `gorm:"column:reference;size:200;not null"`
	Amount    int64  `gorm:"column:amount;not null"`
	Fee       int64  `gorm:"column:fee;not null;default:0"`
	Currency  string `gorm:"column:currency;size:3;not null"`
	// ReceivedOn is the day the money came in, as YYYY-MM-DD in the
	// business's time.
	ReceivedOn string `gorm:"column:received_on;size:10;not null;index:idx_payments_received_on"`
	// RecordedBy is who recorded it, by name; empty for a payment that came
	// through a payment provider.
	RecordedBy string    `gorm:"column:recorded_by;size:255;not null"`
	CreatedAt  time.Time `gorm:"column:created_at;not null"`
	// UpdatedAt is when it last changed, by the service's clock rather than
	// GORM's.
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`
}

// TableName is the payments table.
func (Payment) TableName() string { return "payments" }

// Gross is what the customer paid in all: what went to invoices, and the
// processing fee on top.
func (p *Payment) Gross() int64 { return p.Amount + p.Fee }

// Receipt is the number of the payment's receipt, which shares the
// payment's: RCT in place of the PAY it starts with, as Settings › Invoices
// & quotes says ("Each receipt has the same number, as RCT-2026-0415"), and
// RCT- before a number the business gave another form. Both stay the
// payment's own, so no receipt number is ever given twice.
func (p *Payment) Receipt() string {
	if rest, ok := strings.CutPrefix(p.Number, "PAY"); ok {
		return "RCT" + rest
	}
	return "RCT-" + p.Number
}

// PaymentAllocation is how much of a payment went to one invoice. A payment
// shared between a customer's invoices has a row for each.
type PaymentAllocation struct {
	ID        uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	PaymentID uint64 `gorm:"column:payment_id;not null;index:idx_payment_allocations_payment_id"`
	InvoiceID uint64 `gorm:"column:invoice_id;not null;index:idx_payment_allocations_invoice_id"`
	// Amount is in minor units of the payment's currency.
	Amount int64 `gorm:"column:amount;not null"`
}

// TableName is the payment_allocations table.
func (PaymentAllocation) TableName() string { return "payment_allocations" }
