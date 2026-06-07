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

// Package subscriptions is a signed-in customer's own subscriptions in the
// portal: what each bills and how often, the invoice its next run will make,
// what its invoices paid this year, and on its own page the latest invoices
// it sent them.
//
// A subscription is the customer's only if it bills them; any other ID is
// not found, whoever's it is, so that a customer learns nothing of anybody
// else's. Nothing here says how staff set a subscription up beyond what its
// invoices bill: who made it, its history and why a run waits are admin's.
package subscriptions

import (
	"time"

	"github.com/billcycle/billcycle/api/v1/sheet"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	subsvc "github.com/billcycle/billcycle/services/subscriptions"
)

// Handler serves a customer's subscriptions.
type Handler struct {
	subscriptions *subsvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *subsvc.Service) *Handler {
	return &Handler{subscriptions: s}
}

// subscriptionsResponse is the customer's subscriptions, and the business's
// day, which the page counts the days to an invoice from.
type subscriptionsResponse struct {
	Subscriptions []subscriptionResponse `json:"subscriptions"`
	Today         string                 `json:"today"`
}

// subscriptionResponse is a subscription as the portal shows it: what it is
// called and where it stands; how often it runs (every EveryCount
// EveryUnit, on the day of the month OnDay for months and years, 0 for
// none); the day it started, or starts; the day it ends, if one is set; the
// day a paused one runs again from; what each invoice bills before tax, in
// minor units of Currency; its next invoice, null once it runs no more or
// while its runs wait; and what its invoices paid this year. ChargeItself
// is whether autopay pays its invoices while it is on: false for one staff
// took off autopay, whose invoices are emailed to pay, as they are for every
// subscription while autopay is off. CancelEnds is the day it would run to
// if it were cancelled now, null when it cannot be; Cancelled is its
// cancellation, null unless it was; and Forgone is the invoice a cancelled
// one's next run would have made, which keeping it makes after all. Pending
// is the charge autopay is still to make for an invoice it sent, null for
// none, which a cancelled or ended one still has made.
type subscriptionResponse struct {
	ID           uint64             `json:"id"`
	Name         string             `json:"name"`
	Status       string             `json:"status"`
	Currency     string             `json:"currency"`
	EveryCount   int                `json:"every_count"`
	EveryUnit    string             `json:"every_unit"`
	OnDay        int                `json:"on_day"`
	StartsOn     string             `json:"starts_on"`
	EndsOn       *string            `json:"ends_on"`
	PausedUntil  *string            `json:"paused_until"`
	Amount       int64              `json:"amount"`
	ChargeItself bool               `json:"charge_itself"`
	Next         *nextResponse      `json:"next"`
	Paid         paidResponse       `json:"paid"`
	CancelEnds   *string            `json:"cancel_ends"`
	Cancelled    *cancelledResponse `json:"cancelled"`
	Forgone      *nextResponse      `json:"forgone"`
	Pending      *pendingResponse   `json:"pending"`
	// Waiting are the quotes waiting on the customer that approving would
	// add to it, the earliest first.
	Waiting []waitingResponse `json:"waiting"`
	// Quote is the quote whose approval made it, null for one made
	// otherwise.
	Quote *madeByResponse `json:"quote"`
}

// madeByResponse is the quote whose approval made a subscription: its
// number, what it is for, who approved it and the day they did, as
// 2006-01-02.
type madeByResponse struct {
	Number     string `json:"number"`
	Title      string `json:"title"`
	ApprovedBy string `json:"approved_by"`
	ApprovedOn string `json:"approved_on"`
}

// waitingResponse is a quote waiting on the customer that approving would add
// to a subscription: its number, and what it adds a month before tax, in
// minor units of the subscription's currency.
type waitingResponse struct {
	Number  string `json:"number"`
	Monthly int64  `json:"monthly"`
}

// pendingResponse is a charge autopay is still to make for an invoice a
// subscription sent: the invoice's number, what it will charge before any
// card fee, in minor units of the subscription's currency, and the day of
// its next try, which is the day it charges it unless the bank declines.
type pendingResponse struct {
	Invoice string `json:"invoice"`
	Amount  int64  `json:"amount"`
	On      string `json:"on"`
}

// cancelledResponse is when a subscription was cancelled, and the day it
// runs to, after which it ends.
type cancelledResponse struct {
	At     time.Time `json:"at"`
	EndsOn string    `json:"ends_on"`
}

// cancelRequest is why the customer cancels, in their words, which they may
// leave out.
type cancelRequest struct {
	Reason string `json:"reason"`
}

// changeRequest is a change the customer asks for: what (add, remove, pause
// or other), what they say of it, and the day it would start from as
// 2006-01-02, or empty for as soon as can be.
type changeRequest struct {
	What string `json:"what"`
	More string `json:"more"`
	From string `json:"from"`
}

// nextResponse is the invoice a subscription's next run will make, as it
// would be made today: the day of the run, the day the invoice will be due,
// its lines with what each comes to, the tax on them, and its total.
type nextResponse struct {
	On       string             `json:"on"`
	DueOn    string             `json:"due_on"`
	Lines    []nextLineResponse `json:"lines"`
	Subtotal int64              `json:"subtotal"`
	Taxes    []sheet.Tax        `json:"taxes"`
	Total    int64              `json:"total"`
}

// nextLineResponse is a line of a next invoice, with whether it is billed
// once: a quote's one-time part, billed with the run, which the page says
// came from the quote.
type nextLineResponse struct {
	sheet.Line
	Once bool `json:"once"`
}

// paidResponse is how many of a subscription's invoices issued this year
// are paid, what they came to, and how many of them autopay paid.
type paidResponse struct {
	Count   int64 `json:"count"`
	Total   int64 `json:"total"`
	Autopay int64 `json:"autopay"`
}

// pageResponse is a subscription as its page shows it: as listed, with the
// latest invoices it sent, the newest run first, and how many it sent this
// year.
type pageResponse struct {
	subscriptionResponse
	Invoices []invoiceResponse `json:"invoices"`
	ThisYear int64             `json:"this_year"`
	Today    string            `json:"today"`
}

// invoiceResponse is an invoice a subscription sent, as its page lists it:
// its number; the day of the run that made it, which names its month; where
// it stands today (due, overdue or paid); what it came to and what is left
// of it (models.Invoice.Balance); and, once paid, the day the last of it
// came in and how.
type invoiceResponse struct {
	Number   string            `json:"number"`
	RunOn    string            `json:"run_on"`
	IssuedOn string            `json:"issued_on"`
	DueOn    string            `json:"due_on"`
	Standing string            `json:"standing"`
	Total    int64             `json:"total"`
	Balance  int64             `json:"balance"`
	PaidOn   string            `json:"paid_on"`
	PaidWith *paidWithResponse `json:"paid_with"`
}

// paidWithResponse is how a paid invoice was paid, as the portal's lists
// say it: the payment's method and what was written with it, the card or
// the bank account it was paid online with, or the customer's account
// credit. Autopay is whether autopay made the payment, which the lists say
// in place of the card.
type paidWithResponse struct {
	Method    string `json:"method"`
	Reference string `json:"reference"`
	Card      string `json:"card"`
	Bank      string `json:"bank"`
	Last4     string `json:"last4"`
	Credit    bool   `json:"credit"`
	Autopay   bool   `json:"autopay"`
}

func newSubscriptionResponse(p subsvc.Portal) subscriptionResponse {
	sub := p.Subscription
	out := subscriptionResponse{
		ID: sub.ID, Name: sub.Name, Status: sub.Status, Currency: sub.Currency, EveryCount: sub.EveryCount,
		EveryUnit: sub.EveryUnit, OnDay: sub.OnDay, StartsOn: sub.StartsOn, EndsOn: sub.EndsOn,
		PausedUntil: sub.PausedUntil, Amount: sub.Amount, ChargeItself: sub.ChargeItself,
		Paid:    paidResponse{Count: p.PaidCount, Total: p.PaidTotal, Autopay: p.PaidByAutopay},
		Waiting: make([]waitingResponse, 0, len(p.Waiting)),
	}
	for _, q := range p.Waiting {
		out.Waiting = append(out.Waiting, waitingResponse{Number: q.Number, Monthly: q.Monthly})
	}
	if p.Next != nil {
		out.Next = newNextResponse(p.Next)
	}
	if m := p.MadeBy; m != nil {
		out.Quote = &madeByResponse{Number: m.Number, Title: m.Title, ApprovedBy: m.By, ApprovedOn: m.On}
	}
	if ends, ok := subsvc.CancelEnds(sub); ok {
		out.CancelEnds = &ends
	}
	if sub.Cancelled() {
		out.Cancelled = &cancelledResponse{At: *sub.CancelledAt, EndsOn: *sub.CancelEndsOn}
	}
	if p.Forgone != nil {
		out.Forgone = newNextResponse(p.Forgone)
	}
	if p.Pending != nil {
		out.Pending = &pendingResponse{Invoice: p.Pending.Invoice, Amount: p.Pending.Amount, On: p.Pending.On}
	}
	return out
}

func newNextResponse(n *subsvc.NextInvoice) *nextResponse {
	inv := n.Sheet.Invoice
	lines := sheet.Lines(n.Sheet.Lines, nil)
	out := &nextResponse{
		On: n.Run.On, DueOn: inv.DueOn, Lines: make([]nextLineResponse, len(lines)), Subtotal: inv.Subtotal,
		Taxes: sheet.Worked(n.Sheet.Worked.Taxes), Total: inv.Total,
	}
	for i, l := range lines {
		out.Lines[i] = nextLineResponse{Line: l, Once: i < len(n.Once) && n.Once[i]}
	}
	return out
}

// newInvoiceResponse is inv as its subscription's page lists it, on today,
// the business's day, with how it was paid from paid, by its ID.
func newInvoiceResponse(inv models.Invoice, paid map[uint64]invoices.PaidBy, today string) invoiceResponse {
	out := invoiceResponse{
		IssuedOn: inv.IssuedOn, DueOn: inv.DueOn, Standing: inv.Standing(today), Total: inv.Total,
		Balance: inv.Balance(), PaidOn: inv.PaidOn,
	}
	if inv.Number != nil {
		out.Number = *inv.Number
	}
	if inv.RunOn != nil {
		out.RunOn = *inv.RunOn
	}
	if p, ok := paid[inv.ID]; ok {
		out.PaidWith = &paidWithResponse{
			Method: p.Payment.Method, Reference: p.Payment.Reference, Card: p.Payment.CardBrand,
			Bank: p.Payment.BankName, Last4: p.Payment.Last4, Credit: p.Credit,
			Autopay: p.Payment.Autopay && !p.Credit,
		}
	}
	return out
}
