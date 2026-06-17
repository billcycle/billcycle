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

// The states of a payment event. An event is pending from when it is taken
// in until it has been applied: waiting for its first try, or between tries
// after one failed. It is processed once applied, and ignored when it is
// about nothing BillCycle keeps. It is failed once its tries have run out,
// and waits for staff to replay it, or to mark it handled.
const (
	EventPending   = "pending"
	EventProcessed = "processed"
	EventIgnored   = "ignored"
	EventFailed    = "failed"
)

// PaymentEvent is an event a payment provider sent: that a payment went
// through, was declined, was refunded or was disputed. It is kept as the
// provider sent it, once however often it arrives, and applied by a worker of
// its own, so that the provider is answered at once and an event that cannot
// be applied yet is tried again rather than lost.
//
// An event is a nudge, not the truth: applying one reads the objects it names
// back from the provider, whose API says what they are now.
type PaymentEvent struct {
	ID uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	// Provider is the provider it came from, by its name, and EventID the
	// provider's ID for it (Stripe's evt_…): an event is kept once, by the
	// two together, as a provider sends one again until it is answered.
	Provider string `gorm:"column:provider;size:16;not null;uniqueIndex:idx_payment_events_event,priority:1"`
	EventID  string `gorm:"column:event_id;size:191;not null;uniqueIndex:idx_payment_events_event,priority:2"`
	// EventType is the provider's own name for it ("charge.refunded"), and
	// Kind what it is about in BillCycle's words (provider.EventKind), ""
	// for an event BillCycle does not use.
	EventType string `gorm:"column:event_type;size:128;not null;index:idx_payment_events_event_type"`
	Kind      string `gorm:"column:kind;size:16;not null"`
	// OccurredAt is when it happened at the provider, and ReceivedAt when
	// BillCycle took it in. CaughtUp is an event the hourly catch-up found
	// at the provider rather than one the provider sent.
	OccurredAt time.Time `gorm:"column:occurred_at;not null;index:idx_payment_events_occurred_at"`
	ReceivedAt time.Time `gorm:"column:received_at;not null"`
	CaughtUp   bool      `gorm:"column:caught_up;not null;default:false"`
	// Payload is the event as the provider sent it, for staff to read, and
	// as large as an event can be: a medium text on MySQL and MariaDB, whose
	// plain text holds no more than 64 KB.
	Payload string `gorm:"column:payload;size:1048576;not null"`
	// Status is one of the event states above.
	Status string `gorm:"column:status;size:16;not null;index:idx_payment_events_status"`
	// Attempts is how many times it has been tried, and NextAttemptAt when it
	// is tried next: while it is tried, the end of the hold that keeps another
	// instance from trying it too. It is nil for an event that is not to be
	// tried again until it is replayed.
	Attempts      int        `gorm:"column:attempts;not null;default:0"`
	NextAttemptAt *time.Time `gorm:"column:next_attempt_at;index:idx_payment_events_next_attempt_at"`
	ProcessedAt   *time.Time `gorm:"column:processed_at"`
	// LastError is why its last try failed, in words staff can act on.
	LastError string `gorm:"column:last_error;type:text;not null"`
	// ProviderPayment and ProviderCharge are the provider's payment and
	// charge it names, by their IDs there: what a try reads back, and what
	// staff can find it by.
	ProviderPayment string `gorm:"column:provider_payment;size:255;not null;default:'';index:idx_payment_events_provider_payment"`
	ProviderCharge  string `gorm:"column:provider_charge;size:255;not null;default:''"`
	// ProviderMethod is the saved card or bank account it names, by the
	// provider's ID for it, for an event about one: a card its network
	// updated, or one taken off its customer.
	ProviderMethod string `gorm:"column:provider_method;size:255;not null;default:''"`
	// CustomerID, PaymentID and TryID are what it is about in BillCycle, as
	// far as is known: found when it is taken in, and again by each try, so
	// that an event that failed still says whose it is.
	CustomerID *uint64 `gorm:"column:customer_id;index:idx_payment_events_customer_id"`
	PaymentID  *uint64 `gorm:"column:payment_id;index:idx_payment_events_payment_id"`
	TryID      *uint64 `gorm:"column:try_id"`
	// Amount and Currency are the money it is about, and CardBrand, BankName
	// and Last4 what it was paid with, as its row on Payment events says it:
	// "Atlas Fabrication · Mastercard ••5100", or "· $220.00".
	Amount    int64  `gorm:"column:amount;not null;default:0"`
	Currency  string `gorm:"column:currency;size:3;not null;default:''"`
	CardBrand string `gorm:"column:card_brand;size:32;not null;default:''"`
	BankName  string `gorm:"column:bank_name;size:100;not null;default:''"`
	Last4     string `gorm:"column:last4;size:4;not null;default:''"`
	// ReplayedAt and ReplayedBy are when a failed event was last run again by
	// staff, and by whom; HandledAt and HandledBy when one was closed without
	// running it, and by whom.
	ReplayedAt *time.Time `gorm:"column:replayed_at"`
	ReplayedBy string     `gorm:"column:replayed_by;size:255;not null;default:''"`
	HandledAt  *time.Time `gorm:"column:handled_at"`
	HandledBy  string     `gorm:"column:handled_by;size:255;not null;default:''"`
	CreatedAt  time.Time  `gorm:"column:created_at;not null"`
	// UpdatedAt is when it last changed, by the service's clock rather than
	// GORM's.
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`
	// PayerEmail is the address of the account the payment it is about was
	// paid from, for a provider whose accounts go by one, as CardBrand names
	// a card: whose PayPal account, on the row that lists it.
	PayerEmail string `gorm:"column:payer_email;size:255;not null;default:''"`
}

// TableName is the payment_events table.
func (PaymentEvent) TableName() string { return "payment_events" }

// Unhandled reports whether the event failed and nobody has dealt with it
// yet, by replaying it or marking it handled: what the rail counts, and what
// Home lists under Needs attention.
func (e PaymentEvent) Unhandled() bool { return e.Status == EventFailed && e.HandledAt == nil }

// The outcomes of a try at applying an event.
const (
	EventTryProcessed = "processed"
	EventTryIgnored   = "ignored"
	EventTryFailed    = "failed"
)

// PaymentEventTry is one try at applying a payment event: what its panel lists
// under What happened.
type PaymentEventTry struct {
	ID             uint64    `gorm:"column:id;primaryKey;autoIncrement"`
	PaymentEventID uint64    `gorm:"column:payment_event_id;not null;index:idx_payment_event_tries_payment_event_id"`
	TriedAt        time.Time `gorm:"column:tried_at;not null"`
	// Outcome is one of the try outcomes above, and Problem why a try failed.
	Outcome string `gorm:"column:outcome;size:16;not null"`
	Problem string `gorm:"column:problem;type:text;not null"`
	// TriedBy is who replayed the event, by name, and "" for a try of the
	// worker's own.
	TriedBy string `gorm:"column:tried_by;size:255;not null;default:''"`
}

// TableName is the payment_event_tries table.
func (PaymentEventTry) TableName() string { return "payment_event_tries" }
