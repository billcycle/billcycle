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

// The statuses a subscription is in. A scheduled one has made no invoice
// yet, its first run still to come; an active one makes an invoice at each
// run; a paused one makes none until it is resumed; an ended one makes no
// more, and stays ended: billing the customer again takes a new one.
const (
	SubscriptionScheduled = "scheduled"
	SubscriptionActive    = "active"
	SubscriptionPaused    = "paused"
	SubscriptionEnded     = "ended"
)

// The units a subscription's schedule counts in: every so many days, weeks,
// months or years.
const (
	EveryDays   = "days"
	EveryWeeks  = "weeks"
	EveryMonths = "months"
	EveryYears  = "years"
)

// Subscription is an invoice made again and again, on a schedule, from the
// same lines, for one customer, in their currency.
//
// It has no number of its own: it is named by what it bills and who for, and
// addressed by its ID. The invoices it makes are ordinary invoices, numbered
// with the rest when they are sent.
//
// Its schedule is every EveryCount EveryUnits; a schedule in months or years
// runs on OnDay of the month, or the month's last day when it has fewer (the
// 31st runs on Feb 28), and one in years in the month it started. The first
// run is StartsOn, and each run moves NextRunOn on by the schedule, so that
// the next run is always kept rather than worked out again from the start: a
// change to the schedule takes effect from it.
type Subscription struct {
	ID         uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	CustomerID uint64 `gorm:"column:customer_id;not null;index:idx_subscriptions_customer_id"`
	// Name is what it bills for, shown on each invoice and in the portal.
	Name string `gorm:"column:name;size:255;not null"`
	// Status is one of the Subscription statuses above.
	Status string `gorm:"column:status;size:16;not null;index:idx_subscriptions_status"`
	// Currency is its customer's, which its amounts are in.
	Currency   string `gorm:"column:currency;size:3;not null"`
	EveryCount int    `gorm:"column:every_count;not null"`
	// EveryUnit is one of the units above.
	EveryUnit string `gorm:"column:every_unit;size:8;not null"`
	// OnDay is the day of the month a schedule in months or years runs on,
	// from 1 to 31, and 0 for one in days or weeks.
	OnDay int `gorm:"column:on_day;not null"`
	// StartsOn is the day of its first run, as 2006-01-02, and NextRunOn
	// the day of its next, nil once it has none.
	StartsOn  string  `gorm:"column:starts_on;size:10;not null"`
	NextRunOn *string `gorm:"column:next_run_on;size:10;index:idx_subscriptions_next_run_on"`
	// EndsOn is the last day it may run on, and EndsAfter how many invoices
	// it makes in all; nil when it runs until it is ended. It has one or
	// the other, or neither.
	EndsOn    *string `gorm:"column:ends_on;size:10"`
	EndsAfter *int    `gorm:"column:ends_after"`
	// TermsDays is how long each invoice gives to pay it, from the day it is
	// made.
	TermsDays int `gorm:"column:terms_days;not null"`
	// SendItself sends each invoice as it is made, to every address the
	// customer's invoices go to; off, each is kept as a draft for staff to
	// check and send.
	SendItself bool `gorm:"column:send_itself;not null"`
	// Amount is what its lines come to before tax, which each invoice adds
	// as the customer's rates are on the day it is made; Monthly is the
	// share of it that falls in a month, which monthly recurring adds up and
	// the list is sorted by: a quarter's a third, a week's 52 twelfths.
	Amount  int64 `gorm:"column:amount;not null"`
	Monthly int64 `gorm:"column:monthly;not null"`

	CreatedBy string    `gorm:"column:created_by;size:255;not null"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
	// UpdatedAt is when somebody last changed it, by the service's clock
	// rather than GORM's.
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`
	// Runs is how many invoices its runs have made, which a subscription
	// that ends after so many counts down from; a skipped run is none.
	Runs int `gorm:"column:runs;not null;default:0"`
	// PausedUntil is the day a paused subscription runs again from, as
	// 2006-01-02, the runs before it left unmade, and PausedBy who paused
	// it, as the page names them; nil and empty unless it is paused.
	PausedUntil *string `gorm:"column:paused_until;size:10"`
	PausedBy    string  `gorm:"column:paused_by;size:255;not null;default:''"`
	// ChargeItself has autopay charge each invoice it makes, with the
	// customer's saved card or bank account, on the day their autopay
	// charges. It is on only while their autopay is (Customer.AutopayCharges):
	// turning autopay on turns it on for each of their subscriptions, as the
	// words they agree to cover all of them; staff may turn it off for one;
	// and turning autopay off turns it off for every one.
	ChargeItself bool `gorm:"column:charge_itself;not null;default:false"`
	// CancelledAt is when its customer cancelled it in the portal, which
	// CancelledBy names them as the page does, CancelReason says why in
	// their words, and CancelEndsOn is the last day of the period last
	// invoiced (2006-01-02), which it runs to: nil and empty unless it was
	// cancelled. A cancelled one stays active, with no next run, and ends
	// the morning after that day; keeping it puts its next run back and
	// clears them all. One that ended as cancelled keeps them, as its page
	// says so.
	CancelledAt  *time.Time `gorm:"column:cancelled_at"`
	CancelledBy  string     `gorm:"column:cancelled_by;size:255;not null;default:''"`
	CancelReason string     `gorm:"column:cancel_reason;size:500;not null;default:''"`
	CancelEndsOn *string    `gorm:"column:cancel_ends_on;size:10"`
	// Note is its own note to the customer, printed under the lines of each
	// invoice it makes as an invoice's is, above the note every invoice has
	// at its foot (Settings › Invoices & quotes); empty for none.
	Note string `gorm:"column:note;size:1000;not null;default:''"`
	// QuoteID is the quote whose approval made it, to bill what the quote
	// bills every month; nil for one staff made.
	QuoteID *uint64 `gorm:"column:quote_id;index:idx_subscriptions_quote_id"`
}

// TableName is the subscriptions table.
func (Subscription) TableName() string { return "subscriptions" }

// SubscriptionLine is one line a subscription bills at each run, kept as an
// invoice keeps its lines (InvoiceLine), from which each invoice's are
// written.
type SubscriptionLine struct {
	ID             uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	SubscriptionID uint64 `gorm:"column:subscription_id;not null;index:idx_subscription_lines_subscription_id"`
	LineNo         int    `gorm:"column:line_no;not null"`
	// Kind is one of the Line kinds.
	Kind string `gorm:"column:kind;size:16;not null"`
	// ProductID is the product the line was filled in from, or nil. The line
	// keeps its own price when the product's changes, unless whoever changes
	// it asks for the subscriptions that bill it at that price to change too.
	ProductID *uint64 `gorm:"column:product_id"`
	// Description is what the line is for, and Details is printed under it;
	// either may say {month} and {year}, which each run fills in.
	Description string `gorm:"column:description;size:255;not null"`
	Details     string `gorm:"column:details;size:2000;not null"`
	// Quantity is in thousandths, UnitPrice in minor units, and a discount's
	// percent in thousandths of a percent, as on an invoice's line.
	Quantity        int64 `gorm:"column:quantity;not null"`
	UnitPrice       int64 `gorm:"column:unit_price;not null"`
	Taxable         bool  `gorm:"column:taxable;not null"`
	DiscountPercent int   `gorm:"column:discount_percent;not null"`
	DiscountAmount  int64 `gorm:"column:discount_amount;not null"`
	Amount          int64 `gorm:"column:amount;not null"`
	// QuoteID is the quote whose approval added the line, one it billed every
	// month; nil for a line staff wrote.
	QuoteID *uint64 `gorm:"column:quote_id"`
	// Once marks a line billed by one run alone, the first that bills it,
	// which then takes it off: what a quote bills once, billed with an
	// invoice of the subscription its approval started or grew. Every other
	// line is billed at each run, and counts in Amount.
	Once bool `gorm:"column:once;not null;default:false"`
	// StartsOn is the day of the first run that bills the line, as
	// 2006-01-02, the runs before it leaving it out; nil for a line billed
	// from the next run there is. A quote's lines added to a subscription
	// start from the run after its approval, or a later one staff move them
	// to, when the new work starts.
	StartsOn *string `gorm:"column:starts_on;size:10"`
}

// TableName is the subscription_lines table.
func (SubscriptionLine) TableName() string { return "subscription_lines" }

// Cancelled reports whether its customer cancelled it and it has yet to end:
// it runs to CancelEndsOn, with no next run, until it is kept or it ends.
func (s Subscription) Cancelled() bool {
	return s.CancelledAt != nil && s.Status != SubscriptionEnded
}
