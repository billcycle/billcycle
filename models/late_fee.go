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

// LateFee is a fee added to a sent invoice that stayed unpaid, by the rule
// it was sent under (SentAs.LateFee): a line of its totals, under its taxes,
// with the day it was added.
//
// A fee is inside the invoice's Total, which rises by what the fee adds
// (Total), so that everything that reads what an invoice is owed, Total less
// AmountPaid, owes it without knowing of fees. The invoice's lines and taxes
// stay as they were sent. Invoice.AmountFees is what the fees standing add
// to Total.
//
// A fee removed is kept, with when and by whom, and comes off Total again; it
// no longer counts towards the most an invoice takes, and the next is still
// due on the day it would have been. No table declares a foreign key: the
// invoice is never deleted once sent, which is the only kind a fee is added
// to.
type LateFee struct {
	ID uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	// InvoiceID is the invoice, and FeeNo the fee's place among its fees,
	// from 1, those removed counted: the index they share is what keeps two
	// servers adding the same fee at once from both adding it.
	InvoiceID uint64 `gorm:"column:invoice_id;not null;uniqueIndex:idx_late_fees_invoice_fee"`
	FeeNo     int    `gorm:"column:fee_no;not null;uniqueIndex:idx_late_fees_invoice_fee"`
	// AddedOn is the day it was added, as 2006-01-02 where the business is,
	// which the invoice prints beside it, and AddedAt when.
	AddedOn string    `gorm:"column:added_on;size:10;not null;index:idx_late_fees_added_on"`
	AddedAt time.Time `gorm:"column:added_at;not null"`
	// Base is what the percent was of: what the invoice owed that day, less
	// the fees standing then. Rate and Smallest are the rule it was worked
	// out by, the percent in thousandths of one and the smallest fee in minor
	// units, as History says them.
	Base     int64 `gorm:"column:base;not null"`
	Rate     int   `gorm:"column:rate;not null"`
	Smallest int64 `gorm:"column:smallest;not null"`
	// Amount is the fee and Tax the tax on it, both in minor units of the
	// invoice's currency, and Taxes the rates it was taxed at, each with
	// what it came to: none when Settings › Taxes did not tax a fee that day.
	// Total is what the fee added to the invoice's Total, Amount and Tax
	// together. With prices that include the tax, the fee the rule worked
	// out is Total, and its tax was taken out of it, so Amount is the fee
	// less its tax, as the invoice prints it above the tax.
	Amount int64        `gorm:"column:amount;not null"`
	Tax    int64        `gorm:"column:tax;not null"`
	Taxes  []LateFeeTax `gorm:"column:taxes;type:text;not null;serializer:json"`
	Total  int64        `gorm:"column:total;not null"`
	// RemovedAt is when staff removed it, and RemovedBy who, by name; nil and
	// empty while it stands.
	RemovedAt *time.Time `gorm:"column:removed_at"`
	RemovedBy string     `gorm:"column:removed_by;size:255;not null;default:''"`
}

// LateFeeTax is one of the rates a late fee was taxed at, named as an
// invoice's taxes are (InvoiceTax), with its rate in thousandths of a percent
// and what it came to in minor units.
type LateFeeTax struct {
	Kind   string `json:"kind"`
	Region string `json:"region"`
	Town   string `json:"town"`
	Name   string `json:"name"`
	Rate   int    `json:"rate"`
	Amount int64  `json:"amount"`
}

// TableName is the late_fees table.
func (LateFee) TableName() string { return "late_fees" }

// Standing reports whether the fee is still on its invoice.
func (f *LateFee) Standing() bool { return f.RemovedAt == nil }

// SentLateFee is the late fee's rule as it stood when an invoice was sent
// under it, which its terms stated: a percent of what it owes, in
// thousandths of one (Rate), and never less than Smallest, in minor units;
// the first After days after the due date, then one Every days after the last,
// Most at most.
type SentLateFee struct {
	Rate     int   `json:"rate"`
	Smallest int64 `json:"smallest"`
	After    int   `json:"after"`
	Every    int   `json:"every"`
	Most     int   `json:"most"`
}

// wholePercent is a hundred percent in the thousandths a rate is kept in.
const wholePercent = 100_000

// Fee is the fee on base, what an invoice owes less the fees standing on it:
// Rate of it, rounded half up to the minor unit, and never less than
// Smallest. Nothing owed takes no fee, whatever the smallest.
func (r SentLateFee) Fee(base int64) int64 {
	if base <= 0 {
		return 0
	}
	return max((base*int64(r.Rate)+wholePercent/2)/wholePercent, r.Smallest)
}

// NextLateFee is the day the invoice's next late fee is due by the rule it
// was sent under, as 2006-01-02, given fees, its fees in the order they were
// added: the first After days after the due date, and then Every days after
// the last added, removed or not. ok is false when no fee is to come: the
// invoice was sent with no rule, is not due, or has Most standing.
func (i *Invoice) NextLateFee(fees []LateFee) (day string, ok bool) {
	if i.SentAs == nil || i.SentAs.LateFee == nil || i.Status != InvoiceDue {
		return "", false
	}
	r := i.SentAs.LateFee
	standing := 0
	for _, f := range fees {
		if f.Standing() {
			standing++
		}
	}
	if standing >= r.Most {
		return "", false
	}
	from, after := i.DueOn, r.After
	if n := len(fees); n > 0 {
		from, after = fees[n-1].AddedOn, r.Every
	}
	d, err := time.Parse(time.DateOnly, from)
	if err != nil {
		return "", false
	}
	return d.AddDate(0, 0, after).Format(time.DateOnly), true
}
