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
// payment clears in a few days, and a card can be declined or disputed. A
// disputed payment is one the card holder's bank is asking for back, or
// whose payer asked PayPal for it back, which the business answers at the
// payment provider: until the bank or PayPal decides, the money stays where
// it went.
const (
	PaymentPending      = "pending"
	PaymentSucceeded    = "succeeded"
	PaymentFailed       = "failed"
	PaymentRefunded     = "refunded"
	PaymentPartRefunded = "part_refunded"
	PaymentDisputed     = "disputed"
)

// HoldingCredit are the states of a payment whose money is in hand and was
// not all given back: what of it went to no invoice (Unapplied) is the
// customer's account credit. A payment still clearing brings none until it
// clears, nor one the bank returned, one refunded in full, or one disputed.
var HoldingCredit = []string{PaymentSucceeded, PaymentPartRefunded}

// What becomes of what of a payment went to no invoice, as staff say when
// they record it (Payment.LeftOver): kept as the customer's account credit,
// which comes off their next invoice, or given back to them.
const (
	LeftCredit   = "credit"
	LeftGiveBack = "give_back"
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

// The ways a payment comes online, through a payment provider: a card, or a
// US bank account, which costs the customer no fee and takes days to clear,
// through the provider that keeps cards; or a PayPal account, through PayPal.
const (
	MethodCard        = "card"
	MethodBankAccount = "bank_account"
	MethodPayPal      = "paypal"
)

// BankCurrency is the one currency a bank account pays online: the provider
// takes payments from US bank accounts in US dollars only.
const BankCurrency = "USD"

// PayPalRefuses are the currencies BillCycle bills in that PayPal is not
// offered for: the forint and the New Taiwan dollar, which PayPal takes only
// in whole units, where BillCycle keeps cents; the won, which PayPal does not
// take; and the real, the ringgit and the yuan, which PayPal takes only for a
// business in that country. Verify: all six, for a US business's account.
var PayPalRefuses = []string{"HUF", "TWD", "KRW", "BRL", "MYR", "CNY"}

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
	// RecordedBy is who recorded it, by name, or who charged the customer's
	// saved card or bank account with it through the payment provider, with
	// their agreement; empty for a payment the customer made online.
	RecordedBy string    `gorm:"column:recorded_by;size:255;not null"`
	CreatedAt  time.Time `gorm:"column:created_at;not null"`
	// UpdatedAt is when it last changed, by the service's clock rather than
	// GORM's.
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`
	// Provider is the payment provider a payment online came through, by
	// its name, and ProviderPayment the provider's ID for it (Stripe's
	// pi_…): what a refund through the provider names, and what the
	// payment's page shows with Copy. Both are empty for a payment staff
	// recorded.
	Provider        string `gorm:"column:provider;size:16;not null;default:''"`
	ProviderPayment string `gorm:"column:provider_payment;size:255;not null;default:'';index:idx_payments_provider_payment"`
	// CardBrand, BankName and Last4 say what a payment online was paid
	// with, as its page and receipt name it ("Charged to Visa ••4242",
	// "Coming from Ledyard Bank ••3307"): the card's brand as the provider
	// gives it, or the bank's name, and the last four digits of either.
	CardBrand string `gorm:"column:card_brand;size:32;not null;default:''"`
	BankName  string `gorm:"column:bank_name;size:100;not null;default:''"`
	Last4     string `gorm:"column:last4;size:4;not null;default:''"`
	// FeeRate and FeeFixed are the terms of the card fee the payment was
	// charged, as Settings › Payments set them when it was paid: a percent,
	// in thousandths of one as tax rates are kept, and a fixed part, in
	// minor units. Its receipt names the fee by them ("Card processing fee,
	// 3%"), so that it says what was so when it was given, whatever the
	// settings say since. Both are 0 where no fee was charged.
	FeeRate  int   `gorm:"column:fee_rate;not null;default:0"`
	FeeFixed int64 `gorm:"column:fee_fixed;not null;default:0"`
	// ClearedOn is the day a bank payment cleared, as YYYY-MM-DD in the
	// business's time: the day its receipt is dated, and the day an invoice
	// it finished paying was paid. ReceivedOn is the day it started. Every
	// other payment, and a bank payment still clearing or returned, has "".
	ClearedOn string `gorm:"column:cleared_on;size:10;not null;default:''"`
	// ClearedAt is the moment a bank payment cleared, as ClearedOn is its
	// day: when its money came in, which places it among the other payments
	// of the invoices it paid when a receipt says what was left to pay of
	// them. Every other payment has none.
	ClearedAt *time.Time `gorm:"column:cleared_at"`
	// Unapplied is what of the payment went to no invoice, in minor units:
	// what was received over what the invoices it was for owed, or what an
	// invoice paid some other way meanwhile could no longer take. Once its
	// money is in hand it is the customer's account credit, which comes off
	// their next invoice; it falls as that credit is applied, and as refunds
	// give it back.
	Unapplied int64 `gorm:"column:unapplied;not null;default:0"`
	// GiveBack is what of Unapplied is marked to give back, in minor units:
	// money that goes back to the customer rather than staying as their
	// account credit, as staff said when they recorded the payment. It is
	// listed under Payments' Refunds until a refund takes it, which takes it
	// first of what no invoice took, and it is never account credit.
	GiveBack int64 `gorm:"column:give_back;not null;default:0"`
	// LeftOver is what staff said becomes of what of the payment went to no
	// invoice, as they recorded it: LeftGiveBack gives it back, and anything
	// else keeps it as account credit, as what is left of a payment made
	// online always is. Its receipt says so, whatever has become of the
	// money since.
	LeftOver string `gorm:"column:left_over;size:16;not null;default:''"`
	// Autopay marks a payment autopay charged, by itself or when staff tried
	// the card again now: Payments lists it as Autopay, and its page says it
	// was charged on its own.
	Autopay bool `gorm:"column:autopay;not null;default:false"`
	// PayerEmail is the address of the account a payment online was paid
	// from, for a provider whose accounts go by one, as PayPal's do: what
	// its page and receipt name it by ("Paid with PayPal, …"), as a card is
	// named by its brand and last four digits. "" for a card or a bank
	// account, and for a payment staff recorded.
	PayerEmail string `gorm:"column:payer_email;size:255;not null;default:''"`
	// ProviderCharge is the provider's ID for what moved the money, once
	// something has: PayPal's capture, by which its receipt names the
	// payment and PayPal's own pages find it, or Stripe's charge. A payment
	// is found by it as by ProviderPayment. "" for a payment staff recorded,
	// and for one the provider had moved nothing of when it was made.
	ProviderCharge string `gorm:"column:provider_charge;size:255;not null;default:'';index:idx_payments_provider_charge"`
	// ProviderFee is what the payment provider kept of the payment as its
	// own fee, as it said, in minor units of ProviderFeeCurrency: Stripe's,
	// from the charge's balance transaction, or PayPal's, from its capture.
	// That is the currency the provider kept it in, which can be another
	// than the payment's, and it is never converted. nil until the provider
	// says: for a payment staff recorded, one the provider has yet to work
	// its fee out for, and one whose provider never says, as the development
	// stand-in for cards keeps nothing. Its page says what the provider
	// kept, and Payments adds it up for each provider.
	ProviderFee         *int64 `gorm:"column:provider_fee"`
	ProviderFeeCurrency string `gorm:"column:provider_fee_currency;size:3;not null;default:''"`
	// DisputeFee is what the payment provider charged the business for the
	// payment's disputes, less any of it given back, as the provider's own
	// records of the disputes' money say, in minor units of
	// DisputeFeeCurrency, the currency it was charged in, never converted:
	// Stripe's, from each dispute's balance transactions, or PayPal's, from
	// each dispute's fund movements. Each read of the disputes takes the
	// place of the last, so that each dispute is counted once however many
	// of its events arrive, and a fee given back on a win leaves what is
	// left. DisputeFeeMoves is how many of those records the fee was read
	// from: they are only ever added to, so a read with fewer, made before
	// another instance's newer one, never takes its place. nil until a
	// provider says: for a payment never disputed, and for a dispute that
	// has moved no money yet, as an inquiry has not. Its page says what the
	// provider kept for its disputes, and Reports add it up.
	DisputeFee         *int64 `gorm:"column:dispute_fee"`
	DisputeFeeCurrency string `gorm:"column:dispute_fee_currency;size:3;not null;default:''"`
	DisputeFeeMoves    int    `gorm:"column:dispute_fee_moves;not null;default:0"`
}

// TableName is the payments table.
func (Payment) TableName() string { return "payments" }

// Gross is what the customer paid in all: what went to invoices, and the
// processing fee on top.
func (p *Payment) Gross() int64 { return p.Amount + p.Fee }

// Credit is what of the payment is its customer's account credit once its
// money is in hand: what went to no invoice, less what of that is marked to
// give back.
func (p *Payment) Credit() int64 { return p.Unapplied - p.GiveBack }

// CameInOn is the day the payment's money came in, as YYYY-MM-DD: the day a
// bank payment cleared, which is the day its receipt is dated, and the day
// any other was received.
func (p *Payment) CameInOn() string {
	if p.ClearedOn != "" {
		return p.ClearedOn
	}
	return p.ReceivedOn
}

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
	// FromCredit marks a share of the payment's account credit, applied to
	// an invoice after the payment was made, by AppliedBy, by name, at
	// AppliedAt, on AppliedOn (YYYY-MM-DD in the business's time): the day
	// it paid that invoice, as the sheet's "Credit applied" says, and the
	// moment that places it among the invoice's other payments. The shares
	// a payment made as it came in have none of them.
	FromCredit bool       `gorm:"column:from_credit;not null;default:false"`
	AppliedOn  string     `gorm:"column:applied_on;size:10;not null;default:''"`
	AppliedAt  *time.Time `gorm:"column:applied_at"`
	AppliedBy  string     `gorm:"column:applied_by;size:255;not null;default:''"`
}

// TableName is the payment_allocations table.
func (PaymentAllocation) TableName() string { return "payment_allocations" }

// The states of a try at paying online. A try is started before the payment
// provider is asked; the provider then leaves it waiting for the bank's
// approval, clearing (a bank account takes days), succeeded, failed (a
// decline), or called off.
const (
	TryStarted        = "started"
	TryRequiresAction = "requires_action"
	TryProcessing     = "processing"
	TrySucceeded      = "succeeded"
	TryFailed         = "failed"
	TryCanceled       = "canceled"
)

// PaymentTry is one try at paying online.
//
// It is written before the payment provider is asked, so that its
// Reference can be the provider's idempotency key, and can be named again
// when the customer comes back from their bank's approval. A try that
// succeeds, or starts to clear, becomes a payment (PaymentID), which is
// when a number is given. One that is declined stays a try: it moved no
// money and takes no number, so the count payments and receipts share
// keeps no gaps. A table of its own rather than unnumbered payments for the
// same reason, and because the drawing keeps failed tries apart from
// payments ("Try 2 of 4", their own page).
type PaymentTry struct {
	ID uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	// Reference is random and the try's own.
	Reference  string `gorm:"column:reference;size:64;not null;uniqueIndex:idx_payment_tries_reference"`
	CustomerID uint64 `gorm:"column:customer_id;not null;index:idx_payment_tries_customer_id"`
	// Status is one of the try states above.
	Status string `gorm:"column:status;size:16;not null;index:idx_payment_tries_status"`
	// Method is MethodCard or MethodBankAccount.
	Method string `gorm:"column:method;size:16;not null"`
	// Amount goes to invoices and Fee is the processing fee on top, as on
	// a payment, worked out by the server when the try is made.
	Amount int64 `gorm:"column:amount;not null"`
	Fee    int64 `gorm:"column:fee;not null;default:0"`
	// FeeRate and FeeFixed are the terms Fee was worked out by, which the
	// payment the try becomes keeps (Payment.FeeRate): the settings may
	// change while the customer's bank approves it.
	FeeRate  int    `gorm:"column:fee_rate;not null;default:0"`
	FeeFixed int64  `gorm:"column:fee_fixed;not null;default:0"`
	Currency string `gorm:"column:currency;size:3;not null"`
	// Provider is the payment provider the try was made with, by its name,
	// and ProviderPayment the provider's ID for it, once it has answered.
	Provider        string `gorm:"column:provider;size:16;not null"`
	ProviderPayment string `gorm:"column:provider_payment;size:255;not null;default:'';index:idx_payment_tries_provider_payment"`
	// FailureCode and FailureMessage are what the provider said of a
	// decline: its code, and its words.
	FailureCode    string `gorm:"column:failure_code;size:64;not null;default:''"`
	FailureMessage string `gorm:"column:failure_message;size:500;not null;default:''"`
	// PaymentID is the payment the try became.
	PaymentID *uint64   `gorm:"column:payment_id;index:idx_payment_tries_payment_id"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
	// UpdatedAt is when it last changed, by the service's clock rather than
	// GORM's.
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`
	// ChargedBy is the member of staff who charged the customer's saved card
	// or bank account with the try, with the customer's agreement, by name,
	// and ChargedByID their key; "" and nil for a try the customer made. The
	// payment the try becomes is theirs, and so is its trail, whatever lands
	// it: the provider's answer to the charge, or its event when that comes
	// first.
	ChargedBy   string  `gorm:"column:charged_by;size:255;not null;default:''"`
	ChargedByID *uint64 `gorm:"column:charged_by_id"`
	// Autopay marks a try autopay made at one invoice, by itself or when
	// staff tried it now, and Attempt is its number there, from 1: "Try 2
	// of 4", which Payments lists as ATT-2 beside the invoice. A try is
	// numbered within its invoice rather than given a number of the
	// business's, as it moved no money when it failed. 0 on every other try.
	Autopay bool `gorm:"column:autopay;not null;default:false;index:idx_payment_tries_autopay"`
	Attempt int  `gorm:"column:attempt;not null;default:0"`
	// CardBrand, BankName and Last4 are the saved card or bank account the
	// try charged, as a payment keeps them (Payment.CardBrand): a try that
	// is declined becomes no payment, and its page and Payments' Failed
	// still say what was tried, though the method be removed since. Empty
	// on a try made with a card typed in.
	CardBrand string `gorm:"column:card_brand;size:32;not null;default:''"`
	BankName  string `gorm:"column:bank_name;size:100;not null;default:''"`
	Last4     string `gorm:"column:last4;size:4;not null;default:''"`
	// PayerEmail is the address of the account the try was paid from, as
	// the provider said once the customer approved it, for a provider whose
	// accounts go by one (Payment.PayerEmail): a try that never becomes a
	// payment still says whose account it was. "" until the provider says.
	PayerEmail string `gorm:"column:payer_email;size:255;not null;default:''"`
	// Through is where the customer paid from, for a try they made, one of
	// the TryThrough ways, which the trail of the payment it becomes says;
	// "" for one staff charged, autopay's, and one made before it was kept.
	Through string `gorm:"column:came_through;size:16;not null;default:''"`
}

// TableName is the payment_tries table.
func (PaymentTry) TableName() string { return "payment_tries" }

// Where a customer paid from (PaymentTry.Through), as a quote's answer
// came: an invoice's emailed link, from whoever held it, or the portal,
// from the person signed in.
const (
	TryThroughLink   = "link"
	TryThroughPortal = "portal"
)

// Gross is what the try asks the customer for in all: what goes to
// invoices, and the processing fee on top.
func (t *PaymentTry) Gross() int64 { return t.Amount + t.Fee }

// Settled reports whether the try has had its outcome, so that it is
// landed once however many times the provider's answer is read: a payment
// made, a decline kept, or the try called off. A try the provider is still
// processing is settled once it has become a payment, as a bank account's
// will while it clears, whose own state follows the bank's from then on;
// until then it waits for the provider's answer like any other.
func (t *PaymentTry) Settled() bool {
	switch t.Status {
	case TrySucceeded, TryFailed, TryCanceled:
		return true
	case TryProcessing:
		return t.PaymentID != nil
	}
	return false
}

// PaymentTryInvoice is how much of a try was for one invoice: what the
// customer chose, shared out due-first as the Pay page showed it. When the
// try becomes a payment these become its allocations.
type PaymentTryInvoice struct {
	ID        uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	TryID     uint64 `gorm:"column:try_id;not null;index:idx_payment_try_invoices_try_id"`
	InvoiceID uint64 `gorm:"column:invoice_id;not null;index:idx_payment_try_invoices_invoice_id"`
	// Amount is in minor units of the try's currency.
	Amount int64 `gorm:"column:amount;not null"`
}

// TableName is the payment_try_invoices table.
func (PaymentTryInvoice) TableName() string { return "payment_try_invoices" }
