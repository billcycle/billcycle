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
// customers, the invoices and the payments, and what each record opened
// lately is now.
package search

import (
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/payments"
	searchsvc "github.com/billcycle/billcycle/services/search"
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
// day it is due, and the day the last of it was paid, empty until then.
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
}

// newInvoiceHit is l as the box shows it on today, the business's day. A
// draft whose scheduled send could not be made is a draft again, as the list
// badges it.
func newInvoiceHit(l *invoices.Listed, today string) *invoiceHit {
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
		PaidOn: inv.PaidOn,
	}
}

// paymentHit is a payment as the box shows one: its number and status, who
// it came from, what it came to in minor units of Currency, how it came (the
// method, and the check's number or the bank's reference, or what it was paid
// online with: a card by its brand, or a bank account by its bank, and the
// last four digits of either), the day it came in, or started, for a bank
// payment, and the numbers of the invoices it paid, empty when it paid none.
type paymentHit struct {
	Number     string      `json:"number"`
	Status     string      `json:"status"`
	Customer   customerRef `json:"customer"`
	Currency   string      `json:"currency"`
	Amount     int64       `json:"amount"`
	Method     string      `json:"method"`
	Reference  string      `json:"reference"`
	Card       string      `json:"card"`
	Bank       string      `json:"bank"`
	Last4      string      `json:"last4"`
	ReceivedOn string      `json:"received_on"`
	Invoices   []string    `json:"invoices"`
}

func newPaymentHit(h *payments.Hit) *paymentHit {
	p := h.Payment
	return &paymentHit{
		Number: p.Number, Status: p.Status, Customer: customerRef{Slug: h.Customer.Slug, Name: h.Customer.Name},
		Currency: p.Currency, Amount: p.Amount, Method: p.Method, Reference: p.Reference, Card: p.CardBrand,
		Bank: p.BankName, Last4: p.Last4, ReceivedOn: p.ReceivedOn, Invoices: append([]string{}, h.Invoices...),
	}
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

// paymentsGroup is the payments a search found: the latest few, and how many
// there are in all.
type paymentsGroup struct {
	Total int64        `json:"total"`
	Items []paymentHit `json:"items"`
}

// searchResponse is what a search found, and, when it found nothing, the
// customer whose name is nearest what was typed, or null.
type searchResponse struct {
	Customers  customersGroup `json:"customers"`
	Invoices   invoicesGroup  `json:"invoices"`
	Payments   paymentsGroup  `json:"payments"`
	Suggestion *customerHit   `json:"suggestion"`
}

func newSearchResponse(r *searchsvc.Results) searchResponse {
	out := searchResponse{
		Customers: customersGroup{Total: r.CustomersTotal, Items: make([]customerHit, 0, len(r.Customers))},
		Invoices:  invoicesGroup{Total: r.InvoicesTotal, Items: make([]invoiceHit, 0, len(r.Invoices))},
		Payments:  paymentsGroup{Total: r.PaymentsTotal, Items: make([]paymentHit, 0, len(r.Payments))},
	}
	for i := range r.Customers {
		out.Customers.Items = append(out.Customers.Items, *newCustomerHit(&r.Customers[i].Customer, r.Customers[i].Owed))
	}
	for i := range r.Invoices {
		out.Invoices.Items = append(out.Invoices.Items, *newInvoiceHit(&r.Invoices[i], r.Today))
	}
	for i := range r.Payments {
		out.Payments.Items = append(out.Payments.Items, *newPaymentHit(&r.Payments[i]))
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
// invoice or payment, and the one it names is set, the others null.
type openedItem struct {
	Kind     string       `json:"kind"`
	Customer *customerHit `json:"customer"`
	Invoice  *invoiceHit  `json:"invoice"`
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
			item.Invoice = newInvoiceHit(o.Invoice, l.Today)
		}
		if o.Payment != nil {
			item.Payment = newPaymentHit(o.Payment)
		}
		out.Items = append(out.Items, item)
	}
	return out
}
