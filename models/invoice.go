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
	"slices"
	"strings"
	"time"

	"github.com/billcycle/billcycle/utils"
)

// The states of an invoice. A draft is the only one that can be changed or
// deleted: sending one gives it its number, and from then on it is kept as
// it was sent. A sent invoice is due until it is paid or voided; it is
// overdue while it is due after its due day, which is worked out from the
// day rather than kept, so that nothing has to change it when the day comes.
// One paid in part is still due, for what is left. A paid invoice is owed
// nothing, and is due again for whatever a refund gives back. A void invoice
// is owed nothing, and keeps its number.
const (
	InvoiceDraft = "draft"
	InvoiceDue   = "due"
	InvoicePaid  = "paid"
	InvoiceVoid  = "void"
)

// InvoiceOverdue is where a due invoice stands after its due day. It is never
// kept as a status: Standing works it out from the day.
const InvoiceOverdue = "overdue"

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
	ID uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	// CustomerID is the customer billed. Its index goes on to the status and
	// the day due, which are what tell the customers who owe, and who are
	// overdue, from the rest.
	CustomerID uint64 `gorm:"column:customer_id;not null;index:idx_invoices_customer_id,priority:1"`
	// Status is one of the Invoice states above.
	Status string `gorm:"column:status;size:16;not null;index:idx_invoices_status;index:idx_invoices_customer_id,priority:2"`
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
	DueOn     string `gorm:"column:due_on;size:10;not null;index:idx_invoices_customer_id,priority:3"`
	Currency  string `gorm:"column:currency;size:3;not null"`
	// SendTo is every address the invoice goes to: its customer's to start
	// with, and any taken off or added for this invoice alone. One let go
	// is off it while the invoice is due or scheduled (people.LetGo).
	SendTo []string `gorm:"column:send_to;type:text;not null;serializer:json"`
	// Note is printed under the lines, and TermsText at the foot. An empty
	// TermsText prints the terms in words, as the invoice's terms have them.
	Note      string `gorm:"column:note;size:1000;not null"`
	TermsText string `gorm:"column:terms_text;size:1000;not null"`
	// Subtotal is what the lines come to, discounts taken off, TaxTotal the
	// tax on them, and Total the two together, less any Deposit taken off,
	// in minor units of Currency.
	Subtotal int64 `gorm:"column:subtotal;not null"`
	TaxTotal int64 `gorm:"column:tax_total;not null"`
	Total    int64 `gorm:"column:total;not null"`
	// AmountFees is what the late fees standing on a sent invoice add to
	// Total (LateFee), which is Subtotal and TaxTotal without them: so what
	// the invoice is owed counts the fees.
	AmountFees int64 `gorm:"column:amount_fees;not null;default:0"`
	// AmountPaid is what payments have paid towards Total, less what refunds
	// gave back, and PaidOn the day the last of it came in, where the
	// business is, as 2006-01-02; "" while anything is owed. It is the day
	// the money was received, not the day it was recorded: a check is often
	// entered days after it came. What the invoice is owed is Total less
	// AmountPaid (Balance).
	AmountPaid int64  `gorm:"column:amount_paid;not null;default:0"`
	PaidOn     string `gorm:"column:paid_on;size:10;not null;default:''"`
	// CreatedBy is who made it, by name.
	CreatedBy string    `gorm:"column:created_by;size:255;not null"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
	// UpdatedAt is when somebody last saved it, by the service's clock
	// rather than GORM's.
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`

	// SentAt is when the invoice was sent, and SentBy who sent it, by name;
	// nil and empty on a draft.
	SentAt *time.Time `gorm:"column:sent_at"`
	SentBy string     `gorm:"column:sent_by;size:255;not null;default:''"`
	// VoidedAt is when it was voided, VoidedBy who voided it, by name, and
	// VoidReason why, as they wrote it.
	VoidedAt   *time.Time `gorm:"column:voided_at"`
	VoidedBy   string     `gorm:"column:voided_by;size:255;not null;default:''"`
	VoidReason string     `gorm:"column:void_reason;size:1000;not null;default:''"`
	// SentAs is what the invoice said of who it was from and to when it was
	// sent, and nil on a draft, which says what the settings and the
	// customer say now. It is a column that can be empty, because a text
	// column with a default is refused by MySQL.
	SentAs *SentAs `gorm:"column:sent_as;type:text;serializer:json"`
	// RemindersOff leaves the invoice out of reminders though its customer
	// is in them: turned off on the draft, and kept once it is sent. It says
	// what is turned off for the reason Customer.RemindersOff does.
	RemindersOff bool `gorm:"column:reminders_off;not null;default:false"`
	// LateFeesOff leaves the invoice out of late fees though its customer is
	// in them: turned off on the draft, and kept once it is sent, when it
	// keeps the invoice from being sent under the rule at all.
	LateFeesOff bool `gorm:"column:late_fees_off;not null;default:false"`
	// WaysOff are the ways to pay the invoice does not take though Settings ›
	// Payments offers them, some of InvoiceWays in that order, with commas
	// between them; "" when it takes every way offered. They are turned off
	// on the draft, and kept once it is sent. They are what is turned off
	// for the reason Customer.RemindersOff is, so that a way Settings
	// offers later is taken by the invoices nobody turned it off for. Read
	// by Takes, and written by TurnOff.
	WaysOff string `gorm:"column:ways_off;size:100;not null;default:''"`
	// PartsOff has the invoice paid online all at once, though Settings ›
	// Payments lets customers pay a part: turned off on the draft, and kept
	// once it is sent. Staff can record a payment of a part all the same.
	PartsOff bool `gorm:"column:parts_off;not null;default:false"`
	// AmountClearing is what bank payments still clearing bring to Total, in
	// minor units of Currency: left out of what can be paid (Payable) while
	// they clear, so the invoice is not asked for it twice, and moved into
	// AmountPaid once the bank confirms them. A payment the bank returns
	// takes its share back off, and the invoice is owed it again.
	AmountClearing int64 `gorm:"column:amount_clearing;not null;default:0"`
	// AmountCredit is what of AmountPaid the customer's account credit paid,
	// less what refunds of the payments it came from took back off it: the
	// sheet prints it as "Credit applied", apart from what was paid.
	AmountCredit int64 `gorm:"column:amount_credit;not null;default:0"`
	// SubscriptionID is the subscription whose run made the invoice, and
	// RunOn the day of that run, as 2006-01-02, whose month and year its
	// words name; both nil for an invoice made by hand. A run makes one
	// invoice, which the index they share keeps true, two servers at once
	// included.
	SubscriptionID *uint64 `gorm:"column:subscription_id;uniqueIndex:idx_invoices_subscription_run"`
	RunOn          *string `gorm:"column:run_on;size:10;uniqueIndex:idx_invoices_subscription_run"`
	// AutopayOn is the day autopay charges the invoice, as 2006-01-02 in
	// the business's time, and "" for an invoice autopay leaves to be paid
	// by hand. It is set once, when the invoice is sent: for a run of a
	// subscription that charges itself while its customer's autopay is on,
	// the day it is sent or its due date, as the customer chose or Settings
	// › Autopay fixes. Autopay turned on later charges the invoices sent
	// after it, as the words the customer agreed to say.
	AutopayOn string `gorm:"column:autopay_on;size:10;not null;default:''"`
	// AutopayState is where autopay is with the invoice, one of the
	// AutopayCharge states below, and "" for one it does not charge.
	AutopayState string `gorm:"column:autopay_state;size:16;not null;default:'';index:idx_invoices_autopay_state"`
	// AutopayTries is how many tries autopay has made at the invoice, each
	// a payment try of its own (PaymentTry.Attempt), and AutopayFirstOn the
	// day of the first, as 2006-01-02: the days Settings › Autopay sets for
	// the next tries are counted from it, as they stand on each day, so that
	// a change to them moves the tries still to come (NextAutopayTry).
	AutopayTries   int    `gorm:"column:autopay_tries;not null;default:0"`
	AutopayFirstOn string `gorm:"column:autopay_first_on;size:10;not null;default:''"`
	// AutopayLastOn is the day of the last try, as 2006-01-02: the next is
	// never made on the same day, so that a server back after days away
	// does not make the tries it missed one after the other.
	AutopayLastOn string `gorm:"column:autopay_last_on;size:10;not null;default:''"`
	// AutopayHeldUntil keeps autopay from trying the invoice again until
	// then: while one server charges it, so that no other does at the same
	// moment, and for a while after the payment provider could not be
	// reached, which is no try. Nil when nothing holds it.
	AutopayHeldUntil *time.Time `gorm:"column:autopay_held_until"`
	// AutopayAgreed puts the invoice on autopay when it is sent, as a run of
	// a subscription that charges itself is put: staff ticked it on the
	// draft, its customer having agreed to it being charged. It is kept as
	// ticked; whether autopay charges it once sent is AutopayState's to say,
	// as it does only while the customer's autopay is on with a method.
	AutopayAgreed bool `gorm:"column:autopay_agreed;not null;default:false"`
	// QuoteID is the quote the invoice bills a part of, and QuotePart which
	// part, one of the QuotePart values below; nil and "" for an invoice
	// made by hand or by a subscription's run. A quote bills each part once,
	// which the index they share keeps true, two servers at once included.
	QuoteID   *uint64 `gorm:"column:quote_id;uniqueIndex:idx_invoices_quote_part"`
	QuotePart string  `gorm:"column:quote_part;size:16;not null;default:'';uniqueIndex:idx_invoices_quote_part"`
	// Deposit is what the deposit invoice of the quote it bills the rest of
	// billed, taken off: Total is its lines with their tax, less Deposit, as
	// the deposit was billed with no tax, the tax on all of the work coming
	// with the rest. It is 0 on any other invoice, and on the rest of a quote
	// whose deposit was voided.
	Deposit int64 `gorm:"column:deposit;not null;default:0"`
	// ProjectID is the project whose time or milestones the invoice bills,
	// drafted from its page, by the daily run of its dated milestones or
	// with the editor's Time from a project; nil for one that bills no
	// project. A draft holds one project's work at most, so that what each
	// project has invoiced is the invoices that name it.
	ProjectID *uint64 `gorm:"column:project_id;index:idx_invoices_project_id"`
}

// QuotePartDeposit is the part of a quote an invoice bills that is the
// deposit it asks for (Invoice.QuotePart): drafted by the save that asks for
// it and held for the quote, which keeps it in step with itself until it is
// approved and the deposit is sent (services/invoices.KeepDeposit).
const QuotePartDeposit = "deposit"

// QuotePartOneTime is the part of a quote an invoice bills that is all it
// bills once (Invoice.QuotePart): made and sent when the quote is approved,
// as it asked.
const QuotePartOneTime = "one_time"

// Where autopay is with an invoice it charges (Invoice.AutopayState):
// waiting for the day it charges it; declined, with tries left; charged,
// paid or a bank payment under way, which a bank that returns it leaves to
// be paid by hand; declined at the last try, and kept due or marked
// uncollectible, as Settings › Autopay says, or kept due after a try whose
// bank wanted the customer to approve the payment, which no later try could
// be, for them to pay; or stopped before any try, autopay having been
// turned off or paused, or the subscription taken off it, before the day
// came, which leaves it to be paid by hand.
const (
	AutopayWaiting       = "waiting"
	AutopayRetrying      = "retrying"
	AutopayCharged       = "charged"
	AutopayKeptDue       = "kept_due"
	AutopayUncollectible = "uncollectible"
	AutopayStopped       = "stopped"
)

// TableName is the invoices table.
func (Invoice) TableName() string { return "invoices" }

// IsDraft reports whether the invoice can still be changed.
func (i *Invoice) IsDraft() bool { return i.Status == InvoiceDraft }

// Balance is what the invoice is still owed: nothing on a draft, a void or a
// paid invoice, and its total less what payments have paid on one due.
func (i *Invoice) Balance() int64 {
	if i.Status != InvoiceDue {
		return 0
	}
	return i.Total - i.AmountPaid
}

// Payable is what can still be paid on the invoice: its balance, less what
// bank payments still clearing bring to it, and never less than nothing. The
// invoice keeps its whole balance while they clear, as its pages show it: due,
// with what is clearing beside it.
func (i *Invoice) Payable() int64 { return max(i.Balance()-i.AmountClearing, 0) }

// PartPaid reports whether the invoice is due and payments have paid some of
// it, which the pages say beside its standing ("Part paid").
func (i *Invoice) PartPaid() bool { return i.Status == InvoiceDue && i.AmountPaid > 0 }

// AutopayTrying reports whether autopay will still try the invoice by
// itself: waiting for the day it charges it, or declined with tries left.
// Reminders leave such an invoice alone, as autopay is collecting it.
func (i *Invoice) AutopayTrying() bool {
	return i.Status == InvoiceDue && (i.AutopayState == AutopayWaiting || i.AutopayState == AutopayRetrying)
}

// AutopayQuiet reports whether reminders leave the invoice alone for
// autopay's sake, as Settings › Late fees has them unless it is told
// otherwise: autopay is collecting it, waiting for the day it charges it or
// with tries left (AutopayTrying), or it was marked uncollectible after the
// last. One kept due after the last try is reminded as any other.
func (i *Invoice) AutopayQuiet() bool {
	return i.AutopayTrying() || (i.Status == InvoiceDue && i.AutopayState == AutopayUncollectible)
}

// ForAutopay reports whether the invoice is one autopay is for: a run of a
// subscription, or one staff put on autopay, whether or not autopay charges
// it, which its customer's autopay being off when it was sent, or the
// subscription having been taken off autopay, keeps it from doing. Any other
// invoice was made by hand, and autopay leaves it to be paid by hand.
func (i *Invoice) ForAutopay() bool {
	return i.SubscriptionID != nil || i.AutopayAgreed || i.AutopayState != ""
}

// AutopayQuietStates are the states of an invoice that AutopayQuiet leaves
// out of reminders, for a query to leave them out by.
var AutopayQuietStates = []string{AutopayWaiting, AutopayRetrying, AutopayUncollectible}

// NextAutopayTry is the day autopay tries the invoice next, as 2006-01-02:
// the day it charges it while it waits for that day, and while it is
// retrying, the day of the try after the last one made, counted from the
// first by retries, the days after it that Settings › Autopay sets, as
// they stand now, and never the day of the last. ok is false when no try is
// left to make, or none is due of it.
func (i *Invoice) NextAutopayTry(retries []int) (string, bool) {
	switch {
	case i.Status != InvoiceDue:
		return "", false
	case i.AutopayState == AutopayWaiting:
		return i.AutopayOn, i.AutopayOn != ""
	case i.AutopayState != AutopayRetrying || i.AutopayTries < 1 || i.AutopayTries > len(retries):
		return "", false
	}
	first, err := time.Parse(time.DateOnly, i.AutopayFirstOn)
	if err != nil {
		return "", false
	}
	next := first.AddDate(0, 0, retries[i.AutopayTries-1]).Format(time.DateOnly)
	if last, err := time.Parse(time.DateOnly, i.AutopayLastOn); err == nil {
		next = max(next, last.AddDate(0, 0, 1).Format(time.DateOnly))
	}
	return next, true
}

// IsOverdue reports whether the invoice is due and today, a day as
// YYYY-MM-DD in the business's time, is after its due day.
func (i *Invoice) IsOverdue(today string) bool { return i.Status == InvoiceDue && i.DueOn < today }

// Standing is where the invoice stands on today, a day as YYYY-MM-DD in the
// business's time: its status, or InvoiceOverdue when it is overdue.
func (i *Invoice) Standing(today string) string {
	if i.IsOverdue(today) {
		return InvoiceOverdue
	}
	return i.Status
}

// RemindersTo is where the daily reminders of the invoice go: every address
// it goes to, less that of each of its customer's people, members, who left
// themselves out of reminders (Membership.RemindersOff). An address no
// person has is kept, as the invoice was sent there.
func (i *Invoice) RemindersTo(members []Member) []string {
	out := make([]string, 0, len(i.SendTo))
	for _, a := range i.SendTo {
		if !slices.ContainsFunc(members, func(m Member) bool {
			return m.Membership.RemindersOff && strings.EqualFold(a, m.Person.Email)
		}) {
			out = append(out, a)
		}
	}
	return out
}

// WayByHand is, among the ways to pay an invoice can turn off (WaysOff), a
// check or a bank transfer, whose money BillCycle does not take itself: staff
// record it. Turned off, the invoice says nothing of paying by check, while
// it can be paid some other way; staff can still record what comes.
const WayByHand = "by_hand"

// InvoiceWays are the ways to pay an invoice can turn off (Invoice.WaysOff),
// in the order every page lists them: those taken online, then WayByHand.
var InvoiceWays = []string{MethodCard, MethodPayPal, MethodBankAccount, WayByHand}

// Takes reports whether the invoice can be paid by way, one of InvoiceWays,
// as far as it goes itself: whether Settings › Payments offers the way, and
// its provider takes payments, is for the payments to say.
func (i *Invoice) Takes(way string) bool { return !slices.Contains(i.TurnedOff(), way) }

// TurnedOff are the ways to pay turned off for the invoice, in InvoiceWays'
// order; an empty list, never nil, when none is.
func (i *Invoice) TurnedOff() []string {
	if i.WaysOff == "" {
		return []string{}
	}
	return strings.Split(i.WaysOff, ",")
}

// TurnOff has the invoice take none of ways, and every other. Each is kept
// once, in InvoiceWays' order, so that the same ways are always kept as the
// same words; one that is none of InvoiceWays is not kept.
func (i *Invoice) TurnOff(ways []string) {
	off := []string{}
	for _, w := range InvoiceWays {
		if slices.Contains(ways, w) {
			off = append(off, w)
		}
	}
	i.WaysOff = strings.Join(off, ",")
}

// SentAs is what a sent invoice said beside its lines: who it was from, who
// it was to, and how it was laid out. It is kept with the invoice when it is
// sent, so that a change to the business, the customer or the settings
// afterwards never changes what an invoice already sent says.
type SentAs struct {
	Business SentBusiness `json:"business"`
	Customer SentCustomer `json:"customer"`
	// ShowRates is whether each taxable line printed its rate, and FootNote
	// the note Settings put at the foot of every invoice.
	ShowRates bool   `json:"show_rates"`
	FootNote  string `json:"foot_note"`
	// TaxHeading is whether Settings › Taxes headed an invoice that charges
	// tax "Tax invoice" when it was sent. A quote never is.
	TaxHeading bool `json:"tax_heading,omitempty"`
	// Language is the customer's, which the invoice and its emails are
	// written in.
	Language string `json:"language"`
	// Paying is how it said it could be paid online, in its note on paying;
	// nil when it could not be when it was sent, which an invoice sent
	// before it could be keeps saying.
	Paying *SentPaying `json:"paying,omitempty"`
	// LateFee is the late fee's rule it was sent under, which its terms
	// state, and nil when it was sent with none: late fees were off, or it
	// or its customer was left out of them. Only an invoice sent under a
	// rule takes a fee, and by that rule, whatever Settings › Late fees says
	// afterwards, but whether fees are added at all.
	LateFee *SentLateFee `json:"late_fee,omitempty"`
	// Fields are the document's own custom fields that held something when
	// it was sent, and CustomerFields its customer's that a customer is
	// shown, each in the list's order, so that a field changed or a value
	// changed afterwards never changes what was sent. A document sent
	// before custom fields has neither.
	Fields         []SentField `json:"fields,omitempty"`
	CustomerFields []SentField `json:"customer_fields,omitempty"`
}

// Locale is the language the document is written in, with the country its
// customer was in when it was sent: how it writes its amounts and days.
func (a *SentAs) Locale() utils.Locale { return utils.LocaleOf(a.Language, a.Customer.Country) }

// HeadedWith is the file ID of the business's own logo the document headed
// with when it was sent, and 0 for BillCycle's, which a document not sent
// says too.
func (a *SentAs) HeadedWith() uint64 {
	if a == nil {
		return 0
	}
	return a.Business.Logo
}

// SentPaying is how an invoice said it could be paid online when it was
// sent: at Site, the portal's address as a customer types it
// ("billing.fjord.example"), by Methods, the ways taken online then
// (MethodCard, MethodPayPal, then MethodBankAccount), a card with the fee
// Settings › Payments set then, a percent in thousandths of one (FeeRate)
// and a fixed amount in minor units (FeeFixed), both 0 for none, and PayPal
// with its own fee, likewise (PayPalFeeRate, PayPalFeeFixed), set only
// while PayPal is among the ways.
//
// PayPal's fee is kept in this JSON rather than in columns of its own, so
// that an invoice sent before PayPal could be named, which has no PayPal
// among its ways and no PayPal fee, keeps saying what it said. OnlineOnly, kept
// so too, is whether it said these ways alone, and nothing of paying by check,
// which staff had turned off for it (WayByHand).
type SentPaying struct {
	Site           string   `json:"site"`
	Methods        []string `json:"methods"`
	FeeRate        int      `json:"fee_rate"`
	FeeFixed       int64    `json:"fee_fixed"`
	PayPalFeeRate  int      `json:"paypal_fee_rate,omitempty"`
	PayPalFeeFixed int64    `json:"paypal_fee_fixed,omitempty"`
	OnlineOnly     bool     `json:"online_only,omitempty"`
}

// SentBusiness is who a sent invoice was from, as Settings › General had it,
// with how it wrote a date in English, and the logo it headed with.
type SentBusiness struct {
	Name       string `json:"name"`
	LegalName  string `json:"legal_name"`
	Address    string `json:"address"`
	TaxNumber  string `json:"tax_number"`
	Email      string `json:"email"`
	Phone      string `json:"phone"`
	Website    string `json:"website"`
	DateFormat string `json:"date_format"`
	// Logo is the business's own logo it headed with, the ID of the file
	// kept for it (StoredFile), and 0 for BillCycle's. A file kept is never
	// changed or deleted, so a document keeps its logo when the business
	// uploads another; one sent before the business had a logo of its own
	// goes on carrying BillCycle's.
	Logo uint64 `json:"logo,omitempty"`
}

// SentCustomer is who a sent invoice was to, as their record had them.
type SentCustomer struct {
	Name         string `json:"name"`
	Contact      string `json:"contact"`
	Email        string `json:"email"`
	TaxID        string `json:"tax_id"`
	AddressLine1 string `json:"address_line1"`
	AddressLine2 string `json:"address_line2"`
	City         string `json:"city"`
	Region       string `json:"region"`
	Postcode     string `json:"postcode"`
	Country      string `json:"country"`
}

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
	// TimeRef ties a line made from a project's time to the entries it
	// bills, which carry the same reference (TimeEntry.TimeRef), and a
	// milestone's line to its milestone (MilestoneRef): a draft's lines are
	// deleted and written again on each save, so their IDs cannot. It is
	// blank on a line that bills neither.
	TimeRef string `gorm:"column:time_ref;size:32;not null;default:''"`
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
	// state's, a town's, a tax charged by its own name in another country, or
	// one of the business's named rates. Region is the state's code for a
	// state's and a town's, and the place's for a tax of another country
	// (GB, CA-QC); Town the town for a town's; and Name the tax's own name
	// for the last two, from which a document writes the tax in its
	// customer's words: "Vermont sales tax", "VAT".
	Kind   string `gorm:"column:kind;size:16;not null"`
	Region string `gorm:"column:region;size:64;not null"`
	Town   string `gorm:"column:town;size:128;not null"`
	Name   string `gorm:"column:name;size:255;not null"`
	// Rate is in thousandths of a percent; Base is what it is on, and Amount
	// what it comes to, in minor units.
	Rate   int   `gorm:"column:rate;not null"`
	Base   int64 `gorm:"column:base;not null"`
	Amount int64 `gorm:"column:amount;not null"`
	// Registration is the number the business collected it under when the
	// invoice was issued, which the invoice prints under the business's
	// address: "GST number 123456789 RT0001". A tax whose number is not
	// printed, as a state's is not, has none.
	Registration string `gorm:"column:registration;size:255;not null;default:''"`
}

// TableName is the invoice_taxes table.
func (InvoiceTax) TableName() string { return "invoice_taxes" }
