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

// Package search is admin's search box: what is typed, found among the
// customers, the invoices, the quotes, the payments and the subscriptions,
// and what each record opened lately is now.
package search

import (
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/quotes"
	searchsvc "github.com/billcycle/billcycle/services/search"
	subsvc "github.com/billcycle/billcycle/services/subscriptions"
)

// Handler serves the search box.
type Handler struct {
	search *searchsvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *searchsvc.Service) *Handler {
	return &Handler{search: s}
}

// owedResponse is what is owed in one currency, in its minor units.
type owedResponse struct {
	Currency string `json:"currency"`
	Total    int64  `json:"total"`
}

// customerHit is a customer as the box shows one: their name, and their
// contact and email to tell two alike apart, whether they are archived (only
// one opened lately can be), and what they owe in each currency, empty when
// nothing.
type customerHit struct {
	Slug     string         `json:"slug"`
	Name     string         `json:"name"`
	Contact  string         `json:"contact"`
	Email    string         `json:"email"`
	Archived bool           `json:"archived"`
	Owed     []owedResponse `json:"owed"`
}

func newCustomerHit(c *models.Customer, owed []invoices.Owed) *customerHit {
	out := &customerHit{
		Slug: c.Slug, Name: c.Name, Contact: c.Contact, Email: c.Email, Archived: c.ArchivedAt != nil,
		Owed: make([]owedResponse, 0, len(owed)),
	}
	for _, o := range owed {
		out.Owed = append(out.Owed, owedResponse{Currency: o.Currency, Total: o.Total})
	}
	return out
}

// customerRef names the customer an invoice is to, or whose invoices a
// search found all of.
type customerRef struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// invoiceHit is an invoice as the box shows one: its number (empty on a
// draft, which has none yet), where it stands on the business's day (draft,
// due, overdue, paid or void), whether a draft is scheduled to be sent, what
// it is for and who it is to, its total and what is left to pay of it, the
// day it is due, and the day the last of it was paid, empty until then; and
// where autopay is with it (models.Invoice.AutopayState, empty when autopay
// never charged it), with the day of its next try while autopay retries it.
type invoiceHit struct {
	ID        uint64      `json:"id"`
	Number    string      `json:"number"`
	Status    string      `json:"status"`
	Scheduled bool        `json:"scheduled"`
	Title     string      `json:"title"`
	Customer  customerRef `json:"customer"`
	Currency  string      `json:"currency"`
	Total     int64       `json:"total"`
	Balance   int64       `json:"balance"`
	DueOn     string      `json:"due_on"`
	PaidOn    string      `json:"paid_on"`
	Autopay   string      `json:"autopay"`
	NextTry   string      `json:"next_try"`
}

// newInvoiceHit is l as the box shows it on today, the business's day, with
// the day autopay tries it next, next. A draft whose scheduled send could not
// be made is a draft again, as the list badges it.
func newInvoiceHit(l *invoices.Listed, today, next string) *invoiceHit {
	inv := l.Invoice
	number := ""
	if inv.Number != nil {
		number = *inv.Number
	}
	return &invoiceHit{
		ID: inv.ID, Number: number, Status: inv.Standing(today),
		Scheduled: l.Schedule != nil && l.Schedule.FailedAt == nil, Title: inv.Title,
		Customer: customerRef{Slug: l.Customer.Slug, Name: l.Customer.Name},
		Currency: inv.Currency, Total: inv.Total, Balance: inv.Balance(), DueOn: inv.DueOn,
		PaidOn: inv.PaidOn, Autopay: inv.AutopayState, NextTry: next,
	}
}

// quoteHit is a quote as the box shows one: its number, where it stands on
// the business's day (draft, pending, approved, declined or expired), what it
// is for and who it is for, and what it comes to once, with tax, and every
// month, before tax, in minor units of Currency.
type quoteHit struct {
	Number       string      `json:"number"`
	Status       string      `json:"status"`
	Title        string      `json:"title"`
	Customer     customerRef `json:"customer"`
	Currency     string      `json:"currency"`
	Total        int64       `json:"total"`
	MonthlyTotal int64       `json:"monthly_total"`
}

func newQuoteHit(l *quotes.Listed, today string) *quoteHit {
	q := l.Quote
	return &quoteHit{
		Number: q.Number, Status: q.Standing(today), Title: q.Title,
		Customer: customerRef{Slug: l.Customer.Slug, Name: l.Customer.Name}, Currency: q.Currency,
		Total: q.Total, MonthlyTotal: q.MonthlyTotal,
	}
}

// paymentHit is a payment as the box shows one: its number and status, who
// it came from, what it came to in minor units of Currency, how it came (the
// method, and the check's number or the bank's reference, or what it was paid
// online with: a card by its brand, or a bank account by its bank, and the
// last four digits of either), the day it came in, or started, for a bank
// payment, and the numbers of the invoices it paid, empty when it paid none.
// ProviderPayment and ProviderCharge are the provider's IDs for one paid
// online (Stripe's payment and charge, PayPal's order and capture), which
// the box finds it by and shows when they are what was typed; both "" for
// one recorded by hand.
type paymentHit struct {
	Number          string      `json:"number"`
	Status          string      `json:"status"`
	Customer        customerRef `json:"customer"`
	Currency        string      `json:"currency"`
	Amount          int64       `json:"amount"`
	Method          string      `json:"method"`
	Reference       string      `json:"reference"`
	Card            string      `json:"card"`
	Bank            string      `json:"bank"`
	Last4           string      `json:"last4"`
	ReceivedOn      string      `json:"received_on"`
	Invoices        []string    `json:"invoices"`
	ProviderPayment string      `json:"provider_payment"`
	ProviderCharge  string      `json:"provider_charge"`
}

func newPaymentHit(h *payments.Hit) *paymentHit {
	p := h.Payment
	return &paymentHit{
		Number: p.Number, Status: p.Status, Customer: customerRef{Slug: h.Customer.Slug, Name: h.Customer.Name},
		Currency: p.Currency, Amount: p.Amount, Method: p.Method, Reference: p.Reference, Card: p.CardBrand,
		Bank: p.BankName, Last4: p.Last4, ReceivedOn: p.ReceivedOn, Invoices: append([]string{}, h.Invoices...),
		ProviderPayment: p.ProviderPayment, ProviderCharge: p.ProviderCharge,
	}
}

// subscriptionHit is a subscription as the box shows one: what it bills for,
// where it stands, and, when its customer cancelled it, the day it ends; who
// it bills; what each invoice bills before tax, and how often; and its next
// run (for one paused, the run it resumes with), null once it runs no more.
type subscriptionHit struct {
	ID         uint64        `json:"id"`
	Name       string        `json:"name"`
	Status     string        `json:"status"`
	Cancelled  *cancelledHit `json:"cancelled"`
	Customer   customerRef   `json:"customer"`
	Currency   string        `json:"currency"`
	Amount     int64         `json:"amount"`
	EveryCount int           `json:"every_count"`
	EveryUnit  string        `json:"every_unit"`
	OnDay      int           `json:"on_day"`
	NextRunOn  *string       `json:"next_run_on"`
}

// cancelledHit is a cancelled subscription's last day.
type cancelledHit struct {
	EndsOn string `json:"ends_on"`
}

func newSubscriptionHit(l *subsvc.Listed) *subscriptionHit {
	sub := l.Subscription
	out := &subscriptionHit{
		ID: sub.ID, Name: sub.Name, Status: sub.Status,
		Customer: customerRef{Slug: l.Customer.Slug, Name: l.Customer.Name}, Currency: sub.Currency,
		Amount: sub.Amount, EveryCount: sub.EveryCount, EveryUnit: sub.EveryUnit, OnDay: sub.OnDay,
		NextRunOn: subsvc.NextOn(sub),
	}
	if sub.Cancelled() && sub.CancelEndsOn != nil {
		out.Cancelled = &cancelledHit{EndsOn: *sub.CancelEndsOn}
	}
	return out
}

// tryHit is a try of autopay's the bank declined, as the box shows one: the
// invoice it was at and its number there, whose the invoice is, when it was
// made, what it asked for, from which card or bank account (a card by its
// brand, a bank account by its bank, and the last four digits of either), and
// what the bank said.
type tryHit struct {
	Invoice  string      `json:"invoice"`
	Attempt  int         `json:"attempt"`
	Customer customerRef `json:"customer"`
	At       time.Time   `json:"at"`
	Currency string      `json:"currency"`
	Amount   int64       `json:"amount"`
	Method   string      `json:"method"`
	Card     string      `json:"card"`
	Bank     string      `json:"bank"`
	Last4    string      `json:"last4"`
	Code     string      `json:"code"`
	Reason   string      `json:"reason"`
}

// customersGroup is the customers a search found: the best few, and how many
// there are in all.
type customersGroup struct {
	Total int64         `json:"total"`
	Items []customerHit `json:"items"`
}

// invoicesGroup is the invoices a search found: the best few, how many there
// are in all, and the customer whose invoices they all are, when they are
// every one of theirs, or null.
type invoicesGroup struct {
	Total int64        `json:"total"`
	Items []invoiceHit `json:"items"`
	Of    *customerRef `json:"of"`
}

// quotesGroup is the quotes a search found: the latest few, and how many
// there are in all.
type quotesGroup struct {
	Total int64      `json:"total"`
	Items []quoteHit `json:"items"`
}

// paymentsGroup is the payments a search found: the latest few, and how many
// there are in all.
type paymentsGroup struct {
	Total int64        `json:"total"`
	Items []paymentHit `json:"items"`
}

// subscriptionsGroup is the subscriptions a search found: the first few, and
// how many there are in all.
type subscriptionsGroup struct {
	Total int64             `json:"total"`
	Items []subscriptionHit `json:"items"`
}

// triesGroup is autopay's tries a search found, at the invoices whose numbers
// were typed: the latest few, and how many there are in all.
type triesGroup struct {
	Total int64    `json:"total"`
	Items []tryHit `json:"items"`
}

// searchResponse is what a search found, and, when it found nothing, the
// customer whose name is nearest what was typed, or null.
type searchResponse struct {
	Customers     customersGroup     `json:"customers"`
	Invoices      invoicesGroup      `json:"invoices"`
	Quotes        quotesGroup        `json:"quotes"`
	Payments      paymentsGroup      `json:"payments"`
	Subscriptions subscriptionsGroup `json:"subscriptions"`
	Tries         triesGroup         `json:"tries"`
	Suggestion    *customerHit       `json:"suggestion"`
}

func newSearchResponse(r *searchsvc.Results) searchResponse {
	out := searchResponse{
		Customers: customersGroup{Total: r.CustomersTotal, Items: make([]customerHit, 0, len(r.Customers))},
		Invoices:  invoicesGroup{Total: r.InvoicesTotal, Items: make([]invoiceHit, 0, len(r.Invoices))},
		Quotes:    quotesGroup{Total: r.QuotesTotal, Items: make([]quoteHit, 0, len(r.Quotes))},
		Payments:  paymentsGroup{Total: r.PaymentsTotal, Items: make([]paymentHit, 0, len(r.Payments))},
		Subscriptions: subscriptionsGroup{
			Total: r.SubscriptionsTotal, Items: make([]subscriptionHit, 0, len(r.Subscriptions)),
		},
		Tries: triesGroup{Total: r.TriesTotal, Items: make([]tryHit, 0, len(r.Tries))},
	}
	for i := range r.Customers {
		out.Customers.Items = append(out.Customers.Items, *newCustomerHit(&r.Customers[i].Customer, r.Customers[i].Owed))
	}
	for i := range r.Invoices {
		out.Invoices.Items = append(out.Invoices.Items,
			*newInvoiceHit(&r.Invoices[i], r.Today, r.NextTries[r.Invoices[i].Invoice.ID]))
	}
	for i := range r.Quotes {
		out.Quotes.Items = append(out.Quotes.Items, *newQuoteHit(&r.Quotes[i], r.Today))
	}
	for i := range r.Payments {
		out.Payments.Items = append(out.Payments.Items, *newPaymentHit(&r.Payments[i]))
	}
	for i := range r.Subscriptions {
		out.Subscriptions.Items = append(out.Subscriptions.Items, *newSubscriptionHit(&r.Subscriptions[i]))
	}
	for _, f := range r.Tries {
		out.Tries.Items = append(out.Tries.Items, tryHit{
			Invoice: f.Invoice, Attempt: f.Attempt, Customer: customerRef{Slug: f.Customer.Slug, Name: f.Customer.Name},
			At: f.At.UTC(), Currency: f.Currency, Amount: f.Amount, Method: f.Method, Card: f.CardBrand,
			Bank: f.BankName, Last4: f.Last4, Code: f.Code, Reason: f.Reason,
		})
	}
	if r.InvoicesOf != nil {
		out.Invoices.Of = &customerRef{Slug: r.InvoicesOf.Slug, Name: r.InvoicesOf.Name}
	}
	if r.Suggestion != nil {
		out.Suggestion = newCustomerHit(r.Suggestion, nil)
	}
	return out
}

// openedItem is a record opened lately, as it is now: Kind is customer,
// invoice, quote or payment, and the one it names is set, the others null.
type openedItem struct {
	Kind     string       `json:"kind"`
	Customer *customerHit `json:"customer"`
	Invoice  *invoiceHit  `json:"invoice"`
	Quote    *quoteHit    `json:"quote"`
	Payment  *paymentHit  `json:"payment"`
}

// openedResponse is the records opened lately, as they are now, in the order
// they were asked about.
type openedResponse struct {
	Items []openedItem `json:"items"`
}

func newOpenedResponse(l *searchsvc.Lately) openedResponse {
	out := openedResponse{Items: make([]openedItem, 0, len(l.Items))}
	for _, o := range l.Items {
		item := openedItem{Kind: o.Kind}
		if o.Customer != nil {
			item.Customer = newCustomerHit(&o.Customer.Customer, o.Customer.Owed)
		}
		if o.Invoice != nil {
			item.Invoice = newInvoiceHit(o.Invoice, l.Today, l.NextTries[o.Invoice.Invoice.ID])
		}
		if o.Quote != nil {
			item.Quote = newQuoteHit(o.Quote, l.Today)
		}
		if o.Payment != nil {
			item.Payment = newPaymentHit(o.Payment)
		}
		out.Items = append(out.Items, item)
	}
	return out
}
