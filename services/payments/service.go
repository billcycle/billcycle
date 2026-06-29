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

// Package payments keeps the money that comes in from customers, and what it
// paid.
//
// A payment is shared between a customer's open invoices: each share is a
// row of its own (models.PaymentAllocation), and each invoice it goes to has
// its paid amount raised by the share in the same transaction, so that what
// an invoice is owed, its total less what it was paid, never disagrees with
// the payments that paid it. An invoice paid in full is paid, and owed
// nothing.
//
// Staff record the payments that come some other way than through a payment
// provider: a check, a bank transfer, cash. Each takes the next number from a
// count of its own, in the transaction that records it, and its receipt
// shares the number: the receipt is the payment drawn as a PDF, from the
// payment and what it paid.
//
// Who may do what is the route groups' to say (api/v1/routes.go); the
// service takes who did it, for the trail.
package payments

import (
	"context"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/ratelimit"
	"github.com/billcycle/billcycle/services/settings"
)

// ActionRecorded is a payment recorded by staff, about the payment and
// concerning its customer, whose page lists it, and the invoices it paid,
// whose pages list it among what happened to them.
const ActionRecorded = "payments.recorded"

// Settings is where the service reads where the business is, whose time
// zone says what day it is.
type Settings interface {
	Current() settings.Values
}

// Counters give a payment its number, and say which the next would be given
// (services/counters).
type Counters interface {
	Issue(ctx context.Context, tx *gorm.DB, name string) (counters.Number, error)
	NextNumber(ctx context.Context, name string) (string, error)
}

// Options configure the service.
type Options struct {
	// Now is the clock; nil means db.Now, the time in UTC.
	Now func() time.Time
	// Cards is the payment provider customers pay through by card and from a
	// bank account, and save either with: Stripe, or the development
	// stand-in for it; nil means none, and neither is paid online.
	Cards Online
	// PayPal is the payment provider customers pay through with a PayPal
	// account; nil means none, and nothing is paid with one.
	PayPal Online
	// PayPage is the portal's Pay page, PUBLIC_URL's /pay, which a bank's
	// own approval page sends the customer back to; "" means none, and the
	// provider opens every approval over the page.
	PayPage string
	// MethodsPage is the portal's Payment methods, PUBLIC_URL's
	// /payment-methods, which a bank's own approval page sends the customer
	// back to after saving a card; "" means none, as PayPage.
	MethodsPage string
	// SubscriptionsPage is the portal's Subscriptions, PUBLIC_URL's
	// /subscriptions, under which each subscription's page is, by its ID:
	// PayPal's page sends a customer who saved their account there, turning
	// autopay on, back to it. "" sends them to MethodsPage instead.
	SubscriptionsPage string
	// Site is the portal's address as a customer types it, PUBLIC_URL
	// without its scheme ("billing.fjord.example"), which an invoice's note
	// on paying names; "" means none, and no invoice says it can be paid
	// online.
	Site string
	// Limits counts the cards declined, by network and by customer
	// (tooManyDeclined), in the limiter sign-in counts wrong passwords in.
	// Nil makes one for the service alone.
	Limits *ratelimit.Memory
	// Runs records how the payment events worker fared at each look, for
	// Settings › Server; nil records nothing.
	Runs Runs
	// Codes keeps the support codes customers read back to staff as keyed
	// hashes (services/secrets). Nil keeps them under a key made for the
	// service alone, which a restart forgets, ending every code sent.
	Codes Codes
}

// Service keeps the payments.
type Service struct {
	db       *gorm.DB
	settings Settings
	counters Counters
	receipts Receipts
	// cards and paypal are the payment providers a payment or a saving goes
	// through, by its way to pay (through); providers are those there are,
	// the card provider first, which whatever was paid or saved through one
	// finds again by its name (named).
	cards, paypal Online
	providers     []Online
	payPage       string
	methodsPage   string
	subsPage      string
	charging      Charging
	site          string
	limits        *ratelimit.Memory
	now           func() time.Time
	log           *slog.Logger
	// events nudges the worker that applies payment events (NudgeEvents).
	events chan struct{}
	runs   Runs
	codes  Codes
}

// New returns the service.
func New(gdb *gorm.DB, st Settings, cs Counters, rc Receipts, opts Options, log *slog.Logger) *Service {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	limits := opts.Limits
	if limits == nil {
		limits = ratelimit.NewMemory(now)
	}
	codes := opts.Codes
	if codes == nil {
		codes = newOwnCodes()
	}
	var providers []Online
	for _, p := range []Online{opts.Cards, opts.PayPal} {
		if p != nil {
			providers = append(providers, p)
		}
	}
	return &Service{
		db: gdb, settings: st, counters: cs, receipts: rc, cards: opts.Cards, paypal: opts.PayPal,
		providers: providers, payPage: opts.PayPage, methodsPage: opts.MethodsPage, subsPage: opts.SubscriptionsPage,
		site: opts.Site, limits: limits,
		now: now, log: log.With("component", "payments"), events: make(chan struct{}, 1), runs: opts.Runs,
		codes: codes,
	}
}

// Today is the date it is now where the business is, as 2006-01-02: the day
// a payment is received on unless another is chosen.
func (s *Service) Today() string { return s.now().In(s.zone()).Format(time.DateOnly) }

// HandMethods are the ways Settings › Payments offers a payment recorded by
// hand to come, in the order Record a payment offers them.
func (s *Service) HandMethods() []string { return s.settings.Current().Payments.Hand() }

// zone is where the business is, as Settings › General says; UTC when it
// names no zone this server knows.
func (s *Service) zone() *time.Location {
	loc, err := time.LoadLocation(s.settings.Current().General.TimeZone)
	if err != nil {
		return time.UTC
	}
	return loc
}
