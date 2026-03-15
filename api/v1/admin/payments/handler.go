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

// Package payments is admin's Payments: every payment that came in, one
// payment's page, and recording a payment that came some other way than
// through a payment provider, shared between the customer's open invoices.
package payments

import (
	"encoding/json"
	"time"

	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
	paysvc "github.com/billcycle/billcycle/services/payments"
)

// Handler serves the payments.
type Handler struct {
	payments *paysvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *paysvc.Service) *Handler {
	return &Handler{payments: s}
}

// paymentRequest is a payment as the page or the invoice's window records
// it. The field names are those a refusal names in its details, for the
// form to say what is wrong under the field. Amounts are in minor units of
// the customer's currency: the page turns what is typed into them, so no
// amount crosses as a fraction that could round.
type paymentRequest struct {
	// Customer is the slug of the customer it came from.
	Customer   string `json:"customer"`
	Amount     int64  `json:"amount"`
	ReceivedOn string `json:"received_on"`
	Method     string `json:"method"`
	Reference  string `json:"reference"`
	// Invoices are what it pays: each open invoice by its number, and how
	// much goes to it.
	Invoices []applyRequest `json:"invoices"`
}

// applyRequest is how much of a payment goes to one invoice.
type applyRequest struct {
	Number string `json:"number"`
	Amount int64  `json:"amount"`
}

func (r paymentRequest) input() paysvc.Input {
	in := paysvc.Input{
		Customer: r.Customer, Amount: r.Amount, ReceivedOn: r.ReceivedOn, Method: r.Method, Reference: r.Reference,
		Invoices: make([]paysvc.Apply, 0, len(r.Invoices)),
	}
	for _, a := range r.Invoices {
		in.Invoices = append(in.Invoices, paysvc.Apply{Number: a.Number, Amount: a.Amount})
	}
	return in
}

// customerResponse is who a payment came from, by the slug their page is at.
type customerResponse struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// listedResponse is a payment as the list shows it: its number, its
// receipt's, which shares it, and its status, who it came from, the day it
// came in, how it came and who recorded it, and what it paid towards
// invoices and the processing fee on top, in minor units of Currency.
type listedResponse struct {
	Number     string           `json:"number"`
	Receipt    string           `json:"receipt"`
	Status     string           `json:"status"`
	Customer   customerResponse `json:"customer"`
	ReceivedOn string           `json:"received_on"`
	Method     string           `json:"method"`
	Reference  string           `json:"reference"`
	RecordedBy string           `json:"recorded_by"`
	Currency   string           `json:"currency"`
	Amount     int64            `json:"amount"`
	Fee        int64            `json:"fee"`
}

func newListedResponse(p *models.Payment, c *models.Customer) listedResponse {
	return listedResponse{
		Number: p.Number, Receipt: p.Receipt(), Status: p.Status, Customer: customerResponse{Slug: c.Slug, Name: c.Name},
		ReceivedOn: p.ReceivedOn, Method: p.Method, Reference: p.Reference, RecordedBy: p.RecordedBy,
		Currency: p.Currency, Amount: p.Amount, Fee: p.Fee,
	}
}

// paymentsResponse is a page of payments, with what the page says above
// them whatever its filters but whose payments they are: how many came in
// this year and what they brought in, and what came in over the last 30 days
// and in how many payments, each sum in every currency, the customer's or the
// business's first.
type paymentsResponse struct {
	response.Page[listedResponse]
	ThisYear       int64         `json:"this_year"`
	Paid           []sumResponse `json:"paid"`
	Collected      []sumResponse `json:"collected"`
	CollectedCount int64         `json:"collected_count"`
}

// sums are some sums as the API says them.
func sums(in []paysvc.Sum) []sumResponse {
	out := make([]sumResponse, 0, len(in))
	for _, s := range in {
		out = append(out, sumResponse{Currency: s.Currency, Amount: s.Amount})
	}
	return out
}

// sumResponse is what payments come to in one currency, in its minor units.
type sumResponse struct {
	Currency string `json:"currency"`
	Amount   int64  `json:"amount"`
}

// paymentResponse is a payment as its page shows it: as the list has it,
// with when it was recorded, what it paid, and its trail, the latest first.
type paymentResponse struct {
	listedResponse
	CreatedAt time.Time       `json:"created_at"`
	Paid      []paidResponse  `json:"paid"`
	Trail     []trailResponse `json:"trail"`
}

// paidResponse is how much of a payment went to one invoice, and what the
// invoice was for.
type paidResponse struct {
	Number string `json:"number"`
	Title  string `json:"title"`
	Amount int64  `json:"amount"`
}

// trailResponse is one thing that happened to a payment: who did what, and
// when. Details are what the action's words need, by the names the action
// gave them.
type trailResponse struct {
	OccurredAt time.Time       `json:"occurred_at"`
	ActorKind  string          `json:"actor_kind"`
	ActorName  string          `json:"actor_name"`
	Action     string          `json:"action"`
	Details    json.RawMessage `json:"details"`
}

// newPaymentResponse is f as its page shows it. Its times are written in UTC,
// as each engine hands them back in a zone of its own (PostgreSQL in the
// session's), so that the same moment always reads the same.
func newPaymentResponse(f *paysvc.Found) paymentResponse {
	out := paymentResponse{
		listedResponse: newListedResponse(&f.Payment, &f.Customer), CreatedAt: f.Payment.CreatedAt.UTC(),
		Paid: make([]paidResponse, 0, len(f.Paid)), Trail: make([]trailResponse, 0, len(f.Trail)),
	}
	for _, p := range f.Paid {
		number := ""
		if p.Invoice.Number != nil {
			number = *p.Invoice.Number
		}
		out.Paid = append(out.Paid, paidResponse{Number: number, Title: p.Invoice.Title, Amount: p.Amount})
	}
	for _, a := range f.Trail {
		// The details are written as a JSON object (services/audit), and
		// sent as they are; an entry whose details are not one has none to
		// give.
		details := json.RawMessage(a.Details)
		if !json.Valid(details) {
			details = json.RawMessage("{}")
		}
		out.Trail = append(out.Trail, trailResponse{
			OccurredAt: a.OccurredAt.UTC(), ActorKind: a.ActorKind, ActorName: a.ActorName, Action: a.Action,
			Details: details,
		})
	}
	return out
}

// choicesResponse is what recording a payment offers: the customers it can
// come from, by name; the ways it can have come, in the order offered; and
// Today, the business's day, which it is received on unless another is
// chosen and which it can be received on at the latest.
type choicesResponse struct {
	Customers []customerResponse `json:"customers"`
	Methods   []string           `json:"methods"`
	Today     string             `json:"today"`
}

// openResponse is a customer's open invoices, the soonest due first, the
// order a payment fills them in; the customer's currency, which a payment
// from them is in; Next, the number the payment would take; and Today, the
// business's day, which says what is late.
type openResponse struct {
	Customer customerResponse `json:"customer"`
	Currency string           `json:"currency"`
	Invoices []openInvoice    `json:"invoices"`
	Next     string           `json:"next"`
	Today    string           `json:"today"`
}

// openInvoice is an open invoice as the page lists it to be paid: its number
// and what it was for, the day it is due, its total and what is left to pay
// of it, in minor units of its currency.
type openInvoice struct {
	Number   string `json:"number"`
	Title    string `json:"title"`
	DueOn    string `json:"due_on"`
	Currency string `json:"currency"`
	Total    int64  `json:"total"`
	Balance  int64  `json:"balance"`
}
