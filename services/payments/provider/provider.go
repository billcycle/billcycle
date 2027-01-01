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

// Package provider is what BillCycle asks of a payment provider: Stripe in
// production, the development stand-in locally. The adapters implement
// Provider, and nothing outside them names one. A server can take payments
// through more than one, each by a way to pay of its own, and every payment,
// saved method and event keeps the name of the one it came through, which
// is how it finds that one again.
//
// It is a package of its own, with nothing but the standard library under it,
// so that the adapters and the payments service depend on it and not on each
// other.
package provider

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/billcycle/billcycle/apierr"
)

// Provider keeps customers' cards and moves money, and that is all. What is
// owed is BillCycle's: invoices, what each payment paid, autopay and when to
// try a failed charge again are worked out and stored by BillCycle, and the
// provider is asked for amounts.
//
// A card number never reaches BillCycle. The browser hands it to the
// provider's own card field, which answers with a confirmation token that
// stands for it, and the server pays or saves the card with that token.
type Provider interface {
	// Name is the provider as it is stored and routed: "stripe" or "dev". No
	// two providers a server has share one.
	Name() string
	// PublishableKey is what the browser opens the provider's card field
	// with, or "" for a provider whose card field is BillCycle's own (the
	// development one).
	PublishableKey() string

	// SaveCustomer makes the provider's customer for one of BillCycle's, or
	// brings the one it has (Customer.ID) up to date, and returns its ID.
	// Cards are saved to it.
	SaveCustomer(ctx context.Context, c Customer) (string, error)

	// Pay asks for a payment and confirms it at once: with a card the
	// browser just gave, or with a saved one. A card that is declined is a
	// result (Failed), not an error; an error is the provider failing, or
	// refusing the request itself.
	Pay(ctx context.Context, req Request) (Result, error)
	// Payment reads a payment back, when an event names it.
	Payment(ctx context.Context, id string) (Result, error)
	// Complete finishes a payment the customer approved, once the browser is
	// back from approving it, and answers it as it then stands. A provider
	// whose payments wait for the merchant once approved, as PayPal's orders
	// do, takes the money now, with an idempotency key of its own, so that
	// the customer coming back twice takes it once; one that takes it as the
	// customer approves it, as Stripe does, reads the payment back.
	Complete(ctx context.Context, id string) (Result, error)
	// CancelPayment gives up a payment that has not gone through, so that it
	// never can: one waiting for an approval nobody will give now.
	CancelPayment(ctx context.Context, id string) error

	// SaveMethod saves a card or a bank account the browser gave, for later
	// payments, or asks for a PayPal account to be saved, which its payer
	// agrees to on PayPal's own page (Setup's ApproveURL).
	SaveMethod(ctx context.Context, req SetupRequest) (Setup, error)
	// Setup reads a card, a bank account or a PayPal account being saved
	// back.
	Setup(ctx context.Context, id string) (Setup, error)
	// CompleteSetup finishes saving what the customer approved, once the
	// browser is back from approving it, as Complete finishes a payment: a
	// provider that saves it only when asked again, as PayPal does, saves it
	// now, and one that saved it as it was approved reads it back.
	CompleteSetup(ctx context.Context, id string) (Setup, error)
	// Card reads a saved card, for what of it is shown.
	Card(ctx context.Context, paymentMethodID string) (Card, error)
	// RemoveMethod takes a saved card, bank account or PayPal account off
	// its customer: one the customer removed, or replaced with another.
	RemoveMethod(ctx context.Context, paymentMethodID string) error

	// Refund gives back an amount of a payment, or all that is left of it
	// when the amount is 0.
	Refund(ctx context.Context, req RefundRequest) (Refund, error)
	// Charge reads a charge, as a refund or a dispute at the provider names
	// it: the payment it was for, its refunds, and whether it is disputed.
	Charge(ctx context.Context, id string) (Charge, error)

	// VerifyWebhook checks that body was sent by the provider. It runs on the
	// raw body before anything else reads it. Stripe's signature is checked
	// where it arrives; ctx is for a provider that checks one by asking its
	// own API, as PayPal does.
	VerifyWebhook(ctx context.Context, header http.Header, body []byte) error
	// ParseEvent reads a verified event. It reads only what names the
	// objects to read back: the event is a nudge, and the provider's API is
	// the truth.
	ParseEvent(body []byte) (Event, error)
	// Events lists the provider's events of the kinds BillCycle acts on, from
	// since until until, each as a body ParseEvent reads, for the catch-up to
	// store any that never arrived.
	Events(ctx context.Context, since, until time.Time) ([][]byte, error)

	// DashboardURL is the provider's own page for one of its objects, kind
	// LinkPayment, LinkCharge, LinkCustomer or LinkEvent, for staff; "" when
	// it has none.
	DashboardURL(kind, id string) string
}

// The kinds of object DashboardURL links to.
const (
	LinkPayment = "payment"
	// LinkCharge is what moved a payment's money, by the provider's ID for
	// it, for a provider whose pages go by that rather than by the payment,
	// as PayPal's go by the capture rather than the order.
	LinkCharge   = "charge"
	LinkCustomer = "customer"
	// LinkEvent is one of the provider's payment events, by its ID there.
	LinkEvent = "event"
)

// What the adapters' errors can mean. They wrap one of these so that
// BillCycle can tell the customer something true without knowing which
// provider said it.
var (
	// ErrNotFound means the provider has no such object.
	ErrNotFound = errors.New("the payment provider has no such object")
	// ErrUnavailable means the provider could not be reached, or failed: the
	// same request may work later.
	ErrUnavailable = errors.New("the payment provider is unavailable")
	// ErrCardDetails means the card the browser gave can't be used as it was
	// given: the confirmation token is unknown, used already or too old. The
	// card is typed in again.
	ErrCardDetails = errors.New("the card details can't be used")
	// ErrNothingToRefund means the payment has nothing left to give back.
	ErrNothingToRefund = errors.New("there is nothing to refund")
)

// RefusedError is a refund the provider won't make for a reason of its own
// that the business can act on, such as a payment older than the provider
// gives back. Why says so in a sentence that is shown to staff as it is;
// Err is the provider's answer, for the log.
type RefusedError struct {
	Why apierr.Phrase
	Err error
}

func (e *RefusedError) Error() string { return e.Err.Error() }

func (e *RefusedError) Unwrap() error { return e.Err }

// Customer is one of BillCycle's customers as the provider keeps them.
type Customer struct {
	// ID is the provider's ID for them, "" to make one.
	ID    string
	Email string
	Name  string
	// Reference is what BillCycle knows them by, their slug. It is kept in
	// the provider's metadata, for whoever looks there, and makes a request
	// to make one, sent again, the same request.
	Reference string
}

// The ways a payment is made online, as a Request names them, in the words
// BillCycle stores them in: a card, or a US bank account, which costs the
// customer no fee and takes days to clear (Processing), through the provider
// that keeps cards; or a PayPal account, through PayPal.
const (
	MethodCard        = "card"
	MethodBankAccount = "bank_account"
	MethodPayPal      = "paypal"
)

// Request is a payment to make.
type Request struct {
	// Reference is BillCycle's own for the payment, written before the
	// provider is asked. It is the request's idempotency key, so that a
	// request sent again is the same payment, and it is in the payment's
	// metadata, which is how an event about it finds it.
	Reference string
	// Customer is the provider's customer it is for.
	Customer string
	Amount   int64
	Currency string
	// Description says what it was for, at the provider and on the card
	// holder's statement where the bank shows it.
	Description string
	// Business is the business's name, for a provider whose own page names
	// who is being paid, as PayPal's does; "" leaves it to the provider.
	Business string

	// Method is what the payment is made with, MethodCard,
	// MethodBankAccount or MethodPayPal; "" is a card. The provider is asked
	// for a payment of that kind, which must be the kind the confirmation
	// token, or the saved method, is.
	Method string

	// ConfirmationToken is a card or a bank account the browser just gave,
	// for a payment the customer is making now; PaymentMethod is a saved
	// card, bank account or PayPal account. One of the two, but for a
	// payment from a PayPal account given on PayPal's page, which has
	// neither.
	ConfirmationToken string
	PaymentMethod     string
	// OffSession is a payment made with nobody there: autopay. One whose bank
	// wants it approved fails at once, with FailureCode
	// CodeAuthenticationRequired, rather than waiting for somebody who is not
	// coming.
	OffSession bool
	// SaveCard keeps the card the browser gave for later payments, with the
	// customer. A bank account is never saved by paying with it.
	SaveCard bool
	// ReturnURL is where a bank's own page sends the customer back to, for
	// the few cards whose approval is a page of the bank's rather than a
	// window over this one, and where the provider's own page sends them
	// once they approved, for a provider whose approval is always one.
	ReturnURL string
	// CancelURL is where the provider's own page sends the customer back to
	// when they give up there, for a provider whose page offers that, as
	// PayPal's does; "" for one whose page does not.
	CancelURL string
}

// Status is a payment's or a card setup's state at the provider, in
// BillCycle's words.
type Status string

// The states.
const (
	Succeeded Status = "succeeded"
	// RequiresAction waits for the customer to approve it: with their bank,
	// on the page that asked for it, with the ClientSecret, or on the
	// provider's own page, at the ApproveURL.
	RequiresAction Status = "requires_action"
	// Processing has been sent and not answered for good: rare for a card.
	Processing Status = "processing"
	Failed     Status = "failed"
	Canceled   Status = "canceled"
)

// CodeAuthenticationRequired is the failure of a payment made with nobody
// there whose bank wanted it approved: the customer approves it by paying in
// the portal.
const CodeAuthenticationRequired = "authentication_required"

// CodeBankNotVerified is the failure of a payment by bank whose account could
// not be verified at once, through the bank's own sign-in, and would wait for
// small deposits to be checked instead: a way of verifying BillCycle does not
// take, so the payment is called off before anything moves.
const CodeBankNotVerified = "bank_not_verified"

// Result is a payment as the provider has it.
type Result struct {
	ID       string
	Status   Status
	Amount   int64
	Currency string
	// Customer is the provider's customer it was for.
	Customer string
	// Reference is BillCycle's own for the payment, from the metadata.
	Reference string
	// ClientSecret is what the browser approves a payment with, while it
	// waits for that (RequiresAction). It goes to the customer's own browser
	// and nowhere else, and is never logged or stored.
	ClientSecret string
	// ApproveURL is the provider's own page the customer approves a payment
	// on, while it waits for that, for a provider whose approval is a page
	// of its own rather than a window over BillCycle's, as PayPal's is. It
	// is as ClientSecret: for the customer's own browser, and nowhere else.
	ApproveURL string
	// PayerEmail is the address of the account that paid, for a provider
	// whose accounts go by one, as PayPal's do; "" for a card.
	PayerEmail string
	// PaymentMethod is the card it was paid with, or is being: saved with the
	// customer when the request asked for that.
	PaymentMethod string
	// Card is what of that card is shown, when the provider said; Bank is
	// what of the bank account is, for a payment by bank.
	Card *Card
	Bank *Bank
	// ChargeID is the charge that moved the money, once one has.
	ChargeID string
	// ProviderFee is what the provider kept of the payment as its own fee,
	// in minor units of ProviderFeeCurrency, the currency it kept it in,
	// which can be another than the payment's: nil until it says, as before
	// it has worked the fee out, or where it never says, as the development
	// stand-in for cards, which keeps nothing.
	ProviderFee         *int64
	ProviderFeeCurrency string
	// FailureCode and FailureMessage say why a payment failed: the provider's
	// word ("card_declined", CodeAuthenticationRequired…), and the bank's
	// answer in words a customer can be shown.
	FailureCode    string
	FailureMessage string
}

// SetupRequest is a card, a bank account or a PayPal account to save.
type SetupRequest struct {
	// Reference makes a request sent again the same one.
	Reference string
	// Customer is the provider's customer it is saved to.
	Customer string
	// Method is what is saved, MethodCard, MethodBankAccount or
	// MethodPayPal; "" is a card. It must be the kind the confirmation token
	// carries.
	Method            string
	ConfirmationToken string
	// ReturnURL and CancelURL are as a Request's: where the customer comes
	// back to from a page of their bank's, or the provider's.
	ReturnURL string
	CancelURL string
	// CustomerReference is BillCycle's customer, by their slug, kept in the
	// metadata.
	CustomerReference string
	// Business is the business's name, as a Request's: for a provider whose
	// own page names who asks to save the account, as PayPal's does.
	Business string
}

// Setup is a card, a bank account or a PayPal account being saved, as the
// provider has it.
type Setup struct {
	ID     string
	Status Status
	// Customer is the provider's customer it is saved to.
	Customer string
	// CustomerReference is BillCycle's customer, from the metadata.
	CustomerReference string
	// ClientSecret and ApproveURL are as Result's: for the customer's own
	// browser only.
	ClientSecret  string
	ApproveURL    string
	PaymentMethod string
	// PayerEmail is the address of the account saved, as Result's.
	PayerEmail string
	// Card is what of a card saved is shown, and Bank what of a bank
	// account is.
	Card           *Card
	Bank           *Bank
	FailureCode    string
	FailureMessage string
}

// Card is a payment card, as much of it as is ever shown. Brand is the
// provider's word ("visa", "mastercard", "amex"…), which the pages put into
// words, and Name the card holder's, or "".
type Card struct {
	Brand    string
	Last4    string
	ExpMonth int
	ExpYear  int
	Name     string
	// Country and PostalCode are the card holder's, when the card field asked
	// for them.
	Country    string
	PostalCode string
}

// Bank is a bank account, as much of it as is ever shown: its bank's name, as
// the provider gives it, and the last four digits of the account's number.
type Bank struct {
	Name  string
	Last4 string
}

// RefundRequest is money to give back.
type RefundRequest struct {
	// Reference makes a request sent again the same refund.
	Reference string
	// PaymentID is the provider's payment, and ChargeID the charge that
	// moved its money, for a provider that refunds a charge rather than a
	// payment, as PayPal refunds a capture; "" where the payment is enough.
	PaymentID string
	ChargeID  string
	// Amount is what to give back, or 0 for all that is left, and Currency
	// the payment's, for a provider that names the currency of an amount it
	// is asked for, as PayPal does.
	Amount   int64
	Currency string
}

// Refund is a refund made.
type Refund struct {
	ID       string
	Amount   int64
	Currency string
	// Pending is a refund the provider took and has yet to finish, as
	// PayPal's is while the payment it gives back has yet to clear the
	// payer's bank: made all the same, as the provider finishes it on its
	// own.
	Pending bool
}

// Charge is a charge at the provider, as a refund or a dispute names it.
type Charge struct {
	ID string
	// PaymentID is the provider's payment it belongs to.
	PaymentID      string
	Amount         int64
	AmountRefunded int64
	Currency       string
	// Refunds are the refunds made of it, oldest first.
	Refunds  []Refund
	Disputed bool
	// Dispute is its latest dispute, as it stands now, for a provider that
	// says how its disputes end, as Stripe does; nil for a charge never
	// disputed, or a provider that says only that it was.
	Dispute *Dispute
	// Disputes are all its disputes, the latest among them, each as it
	// stands now, for what the provider kept for each (Dispute.Fee): an
	// inquiry the bank escalated is one dispute, and the chargeback it
	// became another, as Stripe has them. Empty for a charge never
	// disputed, or a provider that lists none.
	Disputes []Dispute
}

// DisputeStatus is where a dispute stands, in BillCycle's words.
type DisputeStatus string

// The statuses. Open is a dispute the bank, or the provider, is still
// deciding, answered or not, an appeal of the bank's first answer included,
// which comes before the decision. Won is one decided for the business,
// which keeps the money, or gets it back when the dispute was lost before,
// by a late win or a dispute withdrawn late. InquiryClosed is an inquiry
// the bank closed without its becoming a chargeback: it never took
// anything. Lost is one decided for the payer, to whom the money went back.
// Closed is one that ended without being decided, as one prevented ends:
// the money that ended it went back by a refund, which its own event tells
// of.
const (
	DisputeOpen          DisputeStatus = "open"
	DisputeWon           DisputeStatus = "won"
	DisputeInquiryClosed DisputeStatus = "inquiry_closed"
	DisputeLost          DisputeStatus = "lost"
	DisputeClosed        DisputeStatus = "closed"
)

// Dispute is a dispute of a charge: the provider's ID for it, how much of the
// charge it is about, in minor units of Currency, and where it stands.
type Dispute struct {
	ID       string
	Amount   int64
	Currency string
	Status   DisputeStatus
	// Fee is what the provider kept for the dispute, the fees it took less
	// any it gave back, in minor units of FeeCurrency, as the movements of
	// money the dispute made say now: Stripe's balance transactions of the
	// dispute, PayPal's fund movements of the business. Moves is how many
	// movements it was read from; they are only ever added to, so a read
	// with fewer is an older one. Fee is nil, and Moves 0, while the
	// dispute has moved no money, as an inquiry has not, and for a
	// provider that says nothing of its fees.
	Fee         *int64
	FeeCurrency string
	Moves       int
}

// EventKind is what an event is about, in BillCycle's words.
type EventKind string

// The kinds. Anything else the provider sends is stored and ignored.
const (
	// EventPayment is a payment that changed: it went through, failed, was
	// given up, or waits for the customer.
	EventPayment EventKind = "payment"
	// EventCardChanged is a saved card its network updated: a new expiry
	// date, or a new number for a card that was replaced.
	EventCardChanged EventKind = "card_changed"
	// EventRefunded is money given back from a charge, by BillCycle or in the
	// provider's dashboard.
	EventRefunded EventKind = "refunded"
	// EventChargeChanged is a charge the provider changed after making it,
	// as Stripe does when it attaches the charge's balance transaction, and
	// so the fee it kept, a few seconds after the charge: BillCycle takes the
	// fee from it, for a payment it holds without one.
	EventChargeChanged EventKind = "charge_changed"
	// EventDisputed is a chargeback: the card holder's bank taking the money
	// back, or a PayPal payer asking PayPal for it.
	EventDisputed EventKind = "disputed"
	// EventDisputeClosed is a dispute decided, won or lost, or otherwise
	// ended, which the charge's dispute, read back, says.
	EventDisputeClosed EventKind = "dispute_closed"
	// EventMethodRemoved is a saved card, bank account or PayPal account
	// taken off its customer at the provider: by BillCycle, by somebody in
	// the provider's dashboard, or by a PayPal payer who took the business
	// off their account.
	EventMethodRemoved EventKind = "method_removed"
	// EventMethodSaved is a payment method saved with its customer at the
	// provider, for a provider that says so by an event of its own, as
	// PayPal does once a customer agreed to have their account saved.
	EventMethodSaved EventKind = "method_saved"
)

// Event is a provider's event, reduced to what it names.
type Event struct {
	ID string
	// Type is the provider's own name for it, kept for the record.
	Type       string
	Kind       EventKind
	OccurredAt time.Time

	// Which of these are set depends on the kind: a payment's ID for
	// EventPayment, a saved card's or bank account's for EventCardChanged
	// and EventMethodRemoved, and a charge's for a refund, a dispute or a
	// charge changed (with its payment's, when the event says).
	PaymentID       string
	PaymentMethodID string
	ChargeID        string
	// CustomerID is the provider's customer the event is about, when it
	// says: staff list a customer's events by it.
	CustomerID string
}
