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

// Package dev is what the development stand-in for the payment provider
// answers in place of others: the customer's bank, approving or refusing a
// payment in a window of its own over the Pay page; Stripe's dashboard, where
// a payment is refunded or disputed; and Stripe itself, out of reach. PayPal's
// stand-in answers for PayPal's approval page, which the portal draws, for
// PayPal settling a capture it held back, and for PayPal's own pages, where a
// payment is refunded or disputed and a dispute decided. It is mounted only
// on a server run with BILLING_PROVIDER=dev, which production refuses, so
// that each can be seen, and tested end to end, with no money moving.
//
// The bank's window needs no sign-in, as a bank's needs none of BillCycle's:
// the client secret is the proof, and the page then asks the server what came
// of the payment, as it does after a real bank's window. The dashboard is
// for whoever holds the provider's keys, as Stripe's is theirs, and hurrying
// the tries of the events waiting for whoever may replay one.
//
// It also makes the morning's subscription runs when asked, rather than at
// six, for whoever may set subscriptions up; the morning's drafts of the
// milestones dated today, rather than at six, for whoever may invoice a
// project's work; autopay's charges, rather than
// at seven, for whoever may charge a saved card; and sends the morning's
// reminders of saved cards about to run out, rather than at nine, for whoever
// may send reminders. So, for them too, does it make the reminders worker's
// morning pass, the day's late fees and the reminders after them, rather
// than at seven: a development server's clock is the computer's, and a run,
// a try, a fee or a reminder is otherwise a day's wait.
package dev

import (
	"time"

	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/projects"
	"github.com/billcycle/billcycle/services/subscriptions"
)

// Handler serves the stand-ins' bank, page and dashboard, and the runs.
type Handler struct {
	bank          *devpay.Provider
	paypal        *devpaypal.Provider
	payments      *payments.Service
	subscriptions *subscriptions.Service
	invoices      *invoices.Service
	projects      *projects.Service
}

// NewHandler returns the handler.
func NewHandler(p *devpay.Provider, pal *devpaypal.Provider, pays *payments.Service, subs *subscriptions.Service,
	inv *invoices.Service, work *projects.Service) *Handler {
	return &Handler{bank: p, paypal: pal, payments: pays, subscriptions: subs, invoices: inv, projects: work}
}

// dayBefore is the day before day (2006-01-02).
func dayBefore(day string) string {
	t, _ := time.Parse(time.DateOnly, day)
	return t.AddDate(0, 0, -1).Format(time.DateOnly)
}

// paypalOrderResponse is an order as the stand-in's approval page shows it:
// what is paid, to whom and for what, and whether it waits for an answer;
// or a PayPal account being saved (saving), which pays nothing.
type paypalOrderResponse struct {
	Token       string `json:"token"`
	Amount      int64  `json:"amount"`
	Currency    string `json:"currency"`
	Description string `json:"description"`
	Business    string `json:"business"`
	Open        bool   `json:"open"`
	Saving      bool   `json:"saving"`
}

// paypalAnswerRequest is the payer's answer on the stand-in's approval page:
// "approve", "decline", "pending" or "cancel", as the account typed there.
type paypalAnswerRequest struct {
	Answer string `json:"answer"`
	Payer  string `json:"payer"`
}

// paypalBackResponse is where the approval page sends the browser: the
// address BillCycle gave the order, with PayPal's own query.
type paypalBackResponse struct {
	To string `json:"to"`
}

// methodEventRequest is what is done to a saved method at its stand-in:
// Kind "remove" takes it off, as in the provider's own pages.
type methodEventRequest struct {
	Kind string `json:"kind"`
}

// paypalEventRequest is what PayPal does to a capture it held back: Kind
// "complete" or "deny".
type paypalEventRequest struct {
	Kind string `json:"kind"`
}

// authenticationRequest is the customer's answer in the stand-in's bank
// window: the client secret the payment's refusal gave the page, and whether
// they approve the payment.
type authenticationRequest struct {
	ClientSecret string `json:"client_secret"`
	Approve      bool   `json:"approve"`
}

// simulationRequest is what is done to a payment at its stand-in: Kind
// "refund" gives back Amount, or all that is left when it is 0; Kind
// "inquiry" has the card holder's bank ask about all of it, which takes
// nothing, through Stripe's stand-in alone; Kind "dispute" has the card
// holder's bank, or the PayPal payer, dispute all of it, the bank
// escalating its inquiry; Kinds "dispute_won" and "dispute_lost" have the
// card holder's bank, or PayPal, decide its dispute, for the business or
// for the one who disputed; Kind "dispute_reversed" has the card holder's
// bank undo a loss later, by a late win or a dispute withdrawn late,
// through Stripe's stand-in alone; and Kinds "clear" and "return" have the
// bank of a bank payment still clearing confirm it, or send it back. All
// but "refund" ignore Amount.
type simulationRequest struct {
	Kind   string `json:"kind"`
	Amount int64  `json:"amount"`
}

// outageRequest puts the stand-in out of BillCycle's reach, or back in it.
type outageRequest struct {
	On bool `json:"on"`
}

// triesResponse is how many events waiting for a try were tried.
type triesResponse struct {
	Tried int `json:"tried"`
}

// runsResponse is what the runs made: invoices, and how many of them were
// sent as they were made; the milestones' run sends none.
type runsResponse struct {
	Made int `json:"made"`
	Sent int `json:"sent"`
}

// autopayResponse is what a pass of autopay came to: the tries it made, of
// them those that went through and those declined, and the emails before a
// charge it queued.
type autopayResponse struct {
	Tried    int `json:"tried"`
	Charged  int `json:"charged"`
	Declined int `json:"declined"`
	Told     int `json:"told"`
}

// morningResponse is what the reminders worker's morning pass did: the late
// fees it added, how many invoices have been reminded today, by it or a pass
// before it, and how many quotes it reminded customers of.
type morningResponse struct {
	Fees     int `json:"fees"`
	Reminded int `json:"reminded"`
	Quotes   int `json:"quotes"`
}

// expiryResponse is what the card reminders found: how many saved cards end
// this month, as Settings › Server says of the worker's run.
type expiryResponse struct {
	Ending int `json:"ending"`
}
