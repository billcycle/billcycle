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

// The states of a quote. One is a draft from its first save, when it is
// numbered, until it is sent; then it is pending, waiting for the customer's
// answer, until they approve or decline it. Expired is never kept: a pending
// quote is expired from the day after the last day it is valid, which is
// worked out whenever it is read (Quote.Standing), so nothing need change it
// at midnight.
const (
	QuoteDraft    = "draft"
	QuotePending  = "pending"
	QuoteApproved = "approved"
	QuoteDeclined = "declined"
	QuoteExpired  = "expired"
)

// Quote is work offered to a customer before it is billed: some billed once,
// some every month, each a line (QuoteLine). It is a table of its own rather
// than an invoice of another kind, so that nothing that counts what invoices
// are owed ever has to leave quotes out, and its states are its own.
//
// A quote is numbered when it is first saved, from a count of its own
// (CounterQuote), so a draft has its number; one thrown away leaves a gap,
// which nothing promises quotes will not have. It is in its customer's
// currency, and is never converted.
type Quote struct {
	ID         uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	CustomerID uint64 `gorm:"column:customer_id;not null;index:idx_quotes_customer_id"`
	Number     string `gorm:"column:number;size:64;not null;uniqueIndex:idx_quotes_number"`
	// Status is one of the Quote states above but expired, which is worked
	// out.
	Status string `gorm:"column:status;size:16;not null;index:idx_quotes_status"`
	// Title is what the quote is for, printed beside who it is for; empty
	// prints nothing.
	Title string `gorm:"column:title;size:255;not null"`
	// IssuedOn is the day the quote is dated, and ValidUntil the last day it
	// can be approved, each as YYYY-MM-DD in the business's time.
	IssuedOn   string `gorm:"column:issued_on;size:10;not null"`
	ValidUntil string `gorm:"column:valid_until;size:10;not null"`
	Currency   string `gorm:"column:currency;size:3;not null"`
	// SendTo is every address the quote goes to: its customer's to start
	// with, and any taken off or added for this quote alone. One let go is
	// off it while the quote waits for an answer (people.LetGo).
	SendTo []string `gorm:"column:send_to;type:text;not null;serializer:json"`
	// Note is the note to the customer, printed under the lines.
	Note string `gorm:"column:note;size:1000;not null"`
	// PreparedByID is the member of staff who prepared it, whom staff see
	// beside it and the customer never does.
	PreparedByID uint64 `gorm:"column:prepared_by_id;not null"`
	// Subtotal is what the lines billed once come to, discounts taken off,
	// TaxTotal the tax on them, and Total the two together; MonthlyTotal is
	// what the lines billed every month come to, before tax, which each
	// invoice that bills them is charged on its own day. Each is in minor
	// units of Currency.
	Subtotal     int64 `gorm:"column:subtotal;not null"`
	TaxTotal     int64 `gorm:"column:tax_total;not null"`
	Total        int64 `gorm:"column:total;not null"`
	MonthlyTotal int64 `gorm:"column:monthly_total;not null"`
	// CreatedBy is who first saved it, by name.
	CreatedBy string    `gorm:"column:created_by;size:255;not null"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
	// UpdatedAt is when somebody last saved it, by the service's clock
	// rather than GORM's.
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`
	// Version counts the times the quote was sent: 0 for a draft, then 1,
	// and one more each time it is sent again, changed or given a new last
	// day. The customer reads the latest, by whichever of its links.
	Version int `gorm:"column:version;not null;default:0"`
	// SentAt is when it was last sent, and SentBy who sent it then, by name;
	// nil and empty for a draft.
	SentAt *time.Time `gorm:"column:sent_at"`
	SentBy string     `gorm:"column:sent_by;size:255;not null;default:''"`
	// SentAs is what it said of who it was from and to when it was last
	// sent, which it prints from then on, as an invoice does; nil for a
	// draft, which prints them as they are.
	SentAs *SentAs `gorm:"column:sent_as;type:text;serializer:json"`
	// ViewedAt is when the customer first opened it after it was last sent,
	// by a link sent to somebody or in the portal, and ViewedBy who, by name
	// or else by the address the link went to; nil and empty until then.
	// Staff's own link, and staff viewing the portal as the customer, never
	// count.
	ViewedAt *time.Time `gorm:"column:viewed_at"`
	ViewedBy string     `gorm:"column:viewed_by;size:255;not null;default:''"`
	// RemindedAt is when the customer was last reminded that it runs out in
	// a week, since it was last sent; nil when they have not been. Each send
	// clears it, as the reminder is of the last day the latest says.
	RemindedAt *time.Time `gorm:"column:reminded_at"`
	// OneTimeAs is what approving the quote does with what it bills once,
	// one of the QuoteOnce choices, and MonthlyAs with what it bills every
	// month, one of the QuoteMonthly choices. Each is kept as the editor
	// chose it, and acted on only when the quote bills something that way.
	OneTimeAs string `gorm:"column:one_time_as;size:16;not null;default:'invoice'"`
	MonthlyAs string `gorm:"column:monthly_as;size:16;not null;default:'own'"`
	// DepositPercent is the deposit asked, a whole percent of Total, and 0
	// unless approving sends the deposit invoice; Deposit is what that
	// comes to, in minor units of Currency, worked out whenever Total is.
	DepositPercent int   `gorm:"column:deposit_percent;not null;default:0"`
	Deposit        int64 `gorm:"column:deposit;not null;default:0"`
	// SubscriptionID is the subscription of the customer's that the lines
	// billed every month are added to, while the quote waits on them, and
	// once it is approved the one they were added to or that it started;
	// nil while it starts one of its own.
	SubscriptionID *uint64 `gorm:"column:subscription_id;index:idx_quotes_subscription_id"`
	// SignedCopy emails each address the quote went to its signed copy, the
	// PDF of the approval, once the customer approves it online. The editor
	// turns it on for a new quote; its default here is off only because
	// GORM leaves a false value out of an insert and lets the column's
	// default stand in for it.
	SignedCopy bool `gorm:"column:signed_copy;not null;default:false"`
}

// What approving a quote does with what it bills once (Quote.OneTimeAs):
// sends the deposit invoice, drafted with the quote, for a share of it and
// leaves the rest to be invoiced when the work is done; sends an invoice
// for all of it; nothing yet, staff invoicing it when they choose; or bills
// it with the first invoice of the subscription its monthly lines start,
// or the next of the one they are added to, which only a quote billing
// something every month can.
const (
	QuoteOnceDeposit      = "deposit"
	QuoteOnceInvoice      = "invoice"
	QuoteOnceLater        = "later"
	QuoteOnceSubscription = "subscription"
)

// What approving a quote does with what it bills every month
// (Quote.MonthlyAs): adds it to a subscription the customer has
// (Quote.SubscriptionID), or starts a subscription of its own.
const (
	QuoteMonthlyAdd = "add"
	QuoteMonthlyOwn = "own"
)

// DepositOf is percent of total, a quote's deposit, in the same minor units:
// rounded half up to the nearest, and nothing of nothing.
func DepositOf(total int64, percent int) int64 {
	if total <= 0 || percent <= 0 {
		return 0
	}
	return (total*int64(percent) + 50) / 100
}

// TableName is the quotes table.
func (Quote) TableName() string { return "quotes" }

// IsDraft reports whether the quote has not been sent yet.
func (q Quote) IsDraft() bool { return q.Status == QuoteDraft }

// QuoteRemindDays is how many days before a quote's last day its customer is
// reminded that it is about to run out.
const QuoteRemindDays = 7

// Standing is where the quote stands on today, the business's day as
// YYYY-MM-DD: its status, but expired for a pending quote whose last day has
// gone by.
func (q Quote) Standing(today string) string {
	if q.Status == QuotePending && q.ValidUntil < today {
		return QuoteExpired
	}
	return q.Status
}

// QuoteLine is one line of a quote, as an invoice's line is (InvoiceLine),
// billed once or every month.
type QuoteLine struct {
	ID      uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	QuoteID uint64 `gorm:"column:quote_id;not null;index:idx_quote_lines_quote_id"`
	LineNo  int    `gorm:"column:line_no;not null"`
	// Kind is one of the Line kinds: an item or a discount.
	Kind string `gorm:"column:kind;size:16;not null"`
	// ProductID is the product the line was filled in from, or nil. The line
	// keeps what it says whatever happens to the product.
	ProductID   *uint64 `gorm:"column:product_id"`
	Description string  `gorm:"column:description;size:255;not null"`
	Details     string  `gorm:"column:details;size:2000;not null"`
	// Quantity is in thousandths, and UnitPrice in minor units.
	Quantity  int64 `gorm:"column:quantity;not null"`
	UnitPrice int64 `gorm:"column:unit_price;not null"`
	// Taxable is a line the customer's tax rates apply to: on a line billed
	// once, as the quote is worked out; on one billed every month, on each
	// invoice that bills it.
	Taxable         bool  `gorm:"column:taxable;not null"`
	DiscountPercent int   `gorm:"column:discount_percent;not null"`
	DiscountAmount  int64 `gorm:"column:discount_amount;not null"`
	Amount          int64 `gorm:"column:amount;not null"`
	// Monthly marks an item billed every month; every other line is billed
	// once, and a discount comes off those.
	Monthly bool `gorm:"column:monthly;not null"`
}

// TableName is the quote_lines table.
func (QuoteLine) TableName() string { return "quote_lines" }

// QuoteTax is one tax on a quote's taxable lines billed once, as an
// invoice's is (InvoiceTax): where the rate comes from, the rate in
// thousandths of a percent, what it is on and what it comes to, in the
// order the rates apply (LineNo, from 1).
type QuoteTax struct {
	ID      uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	QuoteID uint64 `gorm:"column:quote_id;not null;index:idx_quote_taxes_quote_id"`
	LineNo  int    `gorm:"column:line_no;not null"`
	Kind    string `gorm:"column:kind;size:16;not null"`
	Region  string `gorm:"column:region;size:64;not null"`
	Town    string `gorm:"column:town;size:128;not null"`
	Name    string `gorm:"column:name;size:255;not null"`
	Rate    int    `gorm:"column:rate;not null"`
	Base    int64  `gorm:"column:base;not null"`
	Amount  int64  `gorm:"column:amount;not null"`
	// Registration is the number it is collected under, as InvoiceTax's.
	Registration string `gorm:"column:registration;size:255;not null;default:''"`
}

// TableName is the quote_taxes table.
func (QuoteTax) TableName() string { return "quote_taxes" }

// Invoiced is t as an invoice's tax, for what writes the taxes of every kind
// of document alike. It is on no invoice, so it names none.
func (t QuoteTax) Invoiced() InvoiceTax {
	return InvoiceTax{
		LineNo: t.LineNo, Kind: t.Kind, Region: t.Region, Town: t.Town, Name: t.Name, Rate: t.Rate, Base: t.Base,
		Amount: t.Amount, Registration: t.Registration,
	}
}

// QuoteDecision is a customer's answer to a quote, of which a quote has one:
// given online, by the quote's link or in the portal, or to staff, who
// record it for them (Approve for them). It keeps the version of the quote
// answered, who answered and how, and who recorded it. It is the business's
// record of the customer's word, so it is kept as it was given and never
// changed, as an autopay agreement is not.
type QuoteDecision struct {
	ID      uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	QuoteID uint64 `gorm:"column:quote_id;not null;uniqueIndex:idx_quote_decisions_quote_id"`
	// Answer is the quote's status it gave: QuoteApproved or QuoteDeclined.
	Answer string `gorm:"column:answer;size:16;not null"`
	// Version is the quote's version that was answered (Quote.Version).
	Version int `gorm:"column:version;not null"`
	// ByName is who answered, at the customer, as they were named: the
	// person signed in to the portal; whom the link was sent to, by name, or
	// else by the address it went to; the name typed on a link that was sent
	// to nobody; or whom staff say gave them the answer.
	ByName string `gorm:"column:by_name;size:255;not null"`
	// Through is how the answer came, one of the QuoteThrough ways; GivenAs
	// is how a yes was given to staff, one of the QuoteGiven ways, and ""
	// for an answer given online; and GivenOn the day it was given, where
	// the business is, as YYYY-MM-DD.
	Through string `gorm:"column:came_through;size:16;not null"`
	GivenAs string `gorm:"column:given_as;size:16;not null;default:''"`
	GivenOn string `gorm:"column:given_on;size:10;not null"`
	// DecidedAt is when the answer was recorded, which is when what it
	// starts was started.
	DecidedAt time.Time `gorm:"column:decided_at;not null"`
	// RecordedBy and RecordedByID are the member of staff who recorded it;
	// "" and nil for an answer the customer gave online.
	RecordedBy   string  `gorm:"column:recorded_by;size:255;not null;default:''"`
	RecordedByID *uint64 `gorm:"column:recorded_by_id"`
	// TypedName is the name typed to sign a yes given online, as typed, and
	// Terms the words agreed to with it, word for word, as they were shown
	// then; both "" for a decline and for a yes given to staff.
	TypedName string `gorm:"column:typed_name;size:255;not null;default:''"`
	Terms     string `gorm:"column:terms;type:text;not null"`
	// Reason is why the quote was declined, in the customer's words, ""
	// when they gave none.
	Reason string `gorm:"column:reason;size:1000;not null;default:''"`
	// IPAddress is the address an answer given online came from, and
	// UserAgent what its browser said it was, which the device it was given
	// on is read from when it is shown; both "" for one given to staff.
	IPAddress string `gorm:"column:ip_address;size:45;not null;default:''"`
	UserAgent string `gorm:"column:user_agent;size:255;not null;default:''"`
	// ProofFileID is the file kept as the proof of a yes given to staff:
	// the email it came in, or the page they signed (models.StoredFile, for
	// FileQuoteProof); nil for none, and for an answer given online.
	ProofFileID *uint64 `gorm:"column:proof_file_id"`
}

// TableName is the quote_decisions table.
func (QuoteDecision) TableName() string { return "quote_decisions" }

// How a quote's answer came (QuoteDecision.Through): by the quote's link,
// from whoever held it; in the portal, from the person signed in; or as a
// yes given to staff, who recorded it.
const (
	QuoteThroughLink   = "link"
	QuoteThroughPortal = "portal"
	QuoteThroughStaff  = "staff"
)

// The ways a yes is given to staff (QuoteDecision.GivenAs): by phone, by
// email, in person, or signed on paper.
const (
	QuoteGivenPhone    = "phone"
	QuoteGivenEmail    = "email"
	QuoteGivenInPerson = "in_person"
	QuoteGivenPaper    = "paper"
)
