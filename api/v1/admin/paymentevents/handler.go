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

// Package paymentevents is admin's Payment events: what the payment provider
// told BillCycle, and what BillCycle did with it, for staff to see that a
// payment, a refund or a dispute was recorded, and to replay an event that
// failed once what made it fail is put right.
package paymentevents

import (
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/utils"
)

// Webhooks says where a payment provider sends its events, which the page
// shows for pasting into the provider: Stripe's are services/payments/connect.
type Webhooks interface {
	WebhookURL() string
}

// Handler serves Payment events.
type Handler struct {
	payments *payments.Service
	webhooks map[string]Webhooks
}

// NewHandler returns the handler. webhooks are where each provider that
// sends its events to this server sends them, by the provider's name; the
// development stand-in has none, as it hands its events over inside the
// server.
func NewHandler(p *payments.Service, webhooks map[string]Webhooks) *Handler {
	return &Handler{payments: p, webhooks: webhooks}
}

// eventResponse is one payment event as Payment events lists it.
type eventResponse struct {
	// Event is the provider's ID for it, which its panel's address names.
	Event    string `json:"event"`
	Provider string `json:"provider"`
	Type     string `json:"type"`
	// Kind is what it is about, in BillCycle's words: payment, card_changed,
	// refunded, disputed, method_removed or method_saved; "" for a kind
	// BillCycle does not use. The page says what waits on one that failed by
	// it.
	Kind string `json:"kind"`
	// Status is pending (waiting for its first try, or between tries),
	// processed, ignored (of a kind BillCycle does not use, or about nothing
	// it keeps) or failed (out of tries).
	Status string `json:"status"`
	// OccurredAt is when it happened at the provider, and ReceivedAt when
	// BillCycle took it in.
	OccurredAt time.Time `json:"occurred_at"`
	ReceivedAt time.Time `json:"received_at"`
	// CaughtUp is an event the hourly catch-up found at the provider, which
	// never arrived by itself.
	CaughtUp bool `json:"caught_up"`
	Attempts int  `json:"attempts"`
	// Customer is whose it is, and Payment the payment it is about, as they
	// are now; null when it is about none BillCycle knows.
	Customer *customerResponse `json:"customer"`
	Payment  *paymentResponse  `json:"payment"`
	// Amount and Currency are the money it is about, and CardBrand, Last4
	// and BankName how it was paid, or PayerEmail the PayPal account it was
	// paid from or that was saved, as far as BillCycle knows; 0 and "" when
	// it does not.
	Amount     int64  `json:"amount"`
	Currency   string `json:"currency"`
	CardBrand  string `json:"card_brand"`
	Last4      string `json:"last4"`
	BankName   string `json:"bank_name"`
	PayerEmail string `json:"payer_email"`
	// ForAutopay is a method saved that the customer chose, as they saved
	// it, for autopay to charge; false for any other event, and for a method
	// removed since.
	ForAutopay bool `json:"for_autopay"`
	// ReplayedAt is when staff last replayed it; null when nobody has.
	ReplayedAt *time.Time `json:"replayed_at"`
	// Handled is whether a failed event was marked handled, so that it no
	// longer waits on Failed.
	Handled bool `json:"handled"`
	// Replayable is whether it waits for staff, who may replay it or mark it
	// handled: it ran out of tries, and nobody has dealt with it yet.
	Replayable bool `json:"replayable"`
}

func newEventResponse(l *payments.ListedEvent) eventResponse {
	e := l.Event
	out := eventResponse{
		Event: e.EventID, Provider: e.Provider, Type: e.EventType, Kind: e.Kind, Status: e.Status, OccurredAt: e.OccurredAt,
		ReceivedAt: e.ReceivedAt, CaughtUp: e.CaughtUp, Attempts: e.Attempts, Amount: e.Amount, Currency: e.Currency,
		CardBrand: e.CardBrand, Last4: e.Last4, BankName: e.BankName, PayerEmail: e.PayerEmail, ReplayedAt: e.ReplayedAt,
		ForAutopay: l.ForAutopay, Handled: e.HandledAt != nil, Replayable: e.Unhandled(),
	}
	if l.Customer != nil {
		out.Customer = &customerResponse{Slug: l.Customer.Slug, Name: l.Customer.Name}
	}
	if l.Payment != nil {
		out.Payment = &paymentResponse{Number: l.Payment.Number}
	}
	return out
}

// customerResponse is whose an event is, by the slug their page is at.
type customerResponse struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// paymentResponse is the payment an event is about, by its number, which its
// page is at.
type paymentResponse struct {
	Number string `json:"number"`
}

// eventsResponse is a page of the payment events asked for, with how many
// there are on each of the page's tabs, whatever the filters, and how the
// events of each provider this server takes payments through come.
type eventsResponse struct {
	response.Page[eventResponse]
	Counts countsResponse `json:"counts"`
	// Sources are the card provider's first; [] when this server takes no
	// payments online.
	Sources []sourceResponse `json:"sources"`
}

// countsResponse is how many payment events there are: every one, All's;
// those that ran out of tries which nobody has dealt with yet, Failed's; and
// those BillCycle does not use, Ignored's.
type countsResponse struct {
	All     int64 `json:"all"`
	Failed  int64 `json:"failed"`
	Ignored int64 `json:"ignored"`
}

// sourceResponse is how the events of a provider this server takes payments
// through come: where it sends them, "" for the development stand-in, which
// hands them over inside the server; how many there are; and when the first
// and the last came, null before the first.
type sourceResponse struct {
	Provider     string     `json:"provider"`
	WebhookURL   string     `json:"webhook_url"`
	Events       int64      `json:"events"`
	FirstEventAt *time.Time `json:"first_event_at"`
	LastEventAt  *time.Time `json:"last_event_at"`
}

// newSourceResponse is how src's events come, which reach this server where
// hooks says; nil for a provider that sends them nowhere.
func newSourceResponse(src payments.EventSource, hooks Webhooks) sourceResponse {
	out := sourceResponse{Provider: src.Provider, Events: src.Events, FirstEventAt: src.First, LastEventAt: src.Last}
	if hooks != nil {
		out.WebhookURL = hooks.WebhookURL()
	}
	return out
}

// failedResponse is how many payment events ran out of tries that nobody has
// dealt with yet, which admin's rail counts beside Payment events, and the
// latest of them, which Home and the page's alert name; null for none.
type failedResponse struct {
	Count  int64          `json:"count"`
	Latest *eventResponse `json:"latest"`
}

// eventDetailResponse is one payment event as its panel shows it: why its
// last try failed, and when it is tried next, if it is; who last replayed
// it, and who dealt with it, and when; each try, the first first; the
// invoices it is about, when it is about no payment, as a decline is; the
// event as the provider sent it; and its page in the provider's dashboard,
// "" when there is none.
type eventDetailResponse struct {
	eventResponse
	LastError     string        `json:"last_error"`
	NextAttemptAt *time.Time    `json:"next_attempt_at"`
	ProcessedAt   *time.Time    `json:"processed_at"`
	ReplayedBy    string        `json:"replayed_by"`
	HandledAt     *time.Time    `json:"handled_at"`
	HandledBy     string        `json:"handled_by"`
	Tries         []tryResponse `json:"tries"`
	// Invoices are the numbers of the invoices it is about, which their
	// pages are at.
	Invoices []string `json:"invoices"`
	// Payload is the event as the provider sent it, as text, which the panel
	// lays out.
	Payload      string `json:"payload"`
	DashboardURL string `json:"dashboard_url"`
}

func newEventDetailResponse(l utils.Locale, f *payments.EventFound) eventDetailResponse {
	e := f.Event
	out := eventDetailResponse{
		eventResponse: newEventResponse(&f.ListedEvent), LastError: apierr.Retold(l, e.LastError), NextAttemptAt: e.NextAttemptAt,
		ProcessedAt: e.ProcessedAt, ReplayedBy: e.ReplayedBy, HandledAt: e.HandledAt, HandledBy: e.HandledBy,
		Tries: make([]tryResponse, 0, len(f.Tries)), Invoices: f.Invoices, Payload: e.Payload,
		DashboardURL: f.DashboardURL,
	}
	if out.Invoices == nil {
		out.Invoices = []string{}
	}
	for _, t := range f.Tries {
		out.Tries = append(out.Tries, newTryResponse(l, t))
	}
	return out
}

// tryResponse is one try at applying an event: when, what came of it
// (processed, ignored or failed), why it failed, and who replayed it, "" for
// a try of the worker's own.
type tryResponse struct {
	TriedAt time.Time `json:"tried_at"`
	Outcome string    `json:"outcome"`
	Problem string    `json:"problem"`
	TriedBy string    `json:"tried_by"`
}

func newTryResponse(l utils.Locale, t models.PaymentEventTry) tryResponse {
	return tryResponse{TriedAt: t.TriedAt, Outcome: t.Outcome, Problem: apierr.Retold(l, t.Problem), TriedBy: t.TriedBy}
}
