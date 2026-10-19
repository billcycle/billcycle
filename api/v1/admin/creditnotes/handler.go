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

// Package creditnotes is admin's Credit notes: the list, with its figures and
// the Account credit tab of every customer holding credit; New credit note,
// which works the credit note out as it is filled in and issues it; and a
// credit note's page, with its PDF, which is sent again from there.
//
// A credit note is addressed by its number (/admin/credit-notes/CN-2026-0007),
// which it takes as it is issued and never changes.
package creditnotes

import (
	"encoding/json"
	"time"

	"github.com/billcycle/billcycle/api/v1/sheet"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
	cnsvc "github.com/billcycle/billcycle/services/creditnotes"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/taxes"
)

// Handler serves the credit notes.
type Handler struct {
	notes *cnsvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *cnsvc.Service) *Handler {
	return &Handler{notes: s}
}

// creditNoteRequest is New credit note, every field each time it is sent:
// the customer's slug; the number of the open invoice of theirs it is for,
// "" for none; why it is given; the amount before tax, in minor units;
// whether it is taxable; whether it is applied now to the invoice, refunded
// now, or kept as credit; and whether it is emailed. Refund is read only as
// it is worked out: one is issued refunded at /credit-notes/refunded, whose
// group allows refunds, and /credit-notes issues none refunded. A refusal
// names the field to fix in its details by these names.
type creditNoteRequest struct {
	Customer string `json:"customer"`
	Invoice  string `json:"invoice"`
	Reason   string `json:"reason"`
	Amount   int64  `json:"amount"`
	Taxable  bool   `json:"taxable"`
	Apply    bool   `json:"apply"`
	Refund   bool   `json:"refund"`
	Email    bool   `json:"email"`
}

func (r creditNoteRequest) input() cnsvc.Input {
	return cnsvc.Input{
		Customer: r.Customer, Invoice: r.Invoice, Reason: r.Reason, Amount: r.Amount, Taxable: r.Taxable,
		Apply: r.Apply, Refund: r.Refund, Email: r.Email,
	}
}

// voidRequest is the void window: the credit note's number, typed to be
// sure.
type voidRequest struct {
	Confirm string `json:"confirm"`
}

// paymentResponse is a payment a credit note's credit went back through, or
// would: its number, how it came (method, with the card's brand or the
// bank's name and the last four digits of one paid online, or what staff
// wrote with one recorded by hand), whether it was paid online, so that the
// money goes back the same way, and the day it came in. One paid with
// PayPal names the account it came from, when PayPal said which, since
// that is where PayPal sends the money back (payer_email).
type paymentResponse struct {
	Number     string `json:"number"`
	Method     string `json:"method"`
	Reference  string `json:"reference"`
	Card       string `json:"card"`
	Bank       string `json:"bank"`
	Last4      string `json:"last4"`
	Online     bool   `json:"online"`
	ReceivedOn string `json:"received_on"`
	PayerEmail string `json:"payer_email"`
}

func newPaymentResponse(p models.Payment) paymentResponse {
	return paymentResponse{
		Number: p.Number, Method: p.Method, Reference: p.Reference, Card: p.CardBrand, Bank: p.BankName,
		Last4: p.Last4, Online: p.Provider != "", ReceivedOn: p.ReceivedOn, PayerEmail: p.PayerEmail,
	}
}

// refundedResponse is a share of a credit note's credit that went back to
// the customer: how much, the day it went back and the moment, who gave it,
// by name, and the payment it went back through.
type refundedResponse struct {
	Amount  int64           `json:"amount"`
	On      string          `json:"on"`
	At      time.Time       `json:"at"`
	By      string          `json:"by"`
	Payment paymentResponse `json:"payment"`
}

func refundsOf(rs []cnsvc.Refunded) []refundedResponse {
	out := make([]refundedResponse, 0, len(rs))
	for _, r := range rs {
		out = append(out, refundedResponse{
			Amount: r.Amount, On: r.On, At: r.At, By: r.By, Payment: newPaymentResponse(r.Payment),
		})
	}
	return out
}

// backResponse is the payment a credit note's credit would go back through
// if it were refunded now, and how much of the credit can (amount).
type backResponse struct {
	Payment paymentResponse `json:"payment"`
	Amount  int64           `json:"amount"`
}

func newBackResponse(b *payments.NoteBack) *backResponse {
	if b == nil {
		return nil
	}
	return &backResponse{Payment: newPaymentResponse(b.Payment), Amount: b.Room}
}

// customerResponse is the customer a credit note credits, as its pages name
// them: by name, with their contact and the contact's address, and the
// addresses their invoices, and so their credit notes, are emailed to; and
// their country and region, which New credit note names in saying why they
// pay no sales tax, as the invoice editor does.
type customerResponse struct {
	Slug    string   `json:"slug"`
	Name    string   `json:"name"`
	Contact string   `json:"contact"`
	Email   string   `json:"email"`
	SendTo  []string `json:"send_to"`
	Country string   `json:"country"`
	Region  string   `json:"region"`
}

func newCustomerResponse(c models.Customer) customerResponse {
	to := c.SendTo
	if len(to) == 0 && c.Email != "" {
		to = []string{c.Email}
	}
	if to == nil {
		to = []string{}
	}
	return customerResponse{
		Slug: c.Slug, Name: c.Name, Contact: c.Contact, Email: c.Email, SendTo: to, Country: c.Country, Region: c.Region,
	}
}

// appliedResponse is a share of a credit note's credit an invoice took: the
// invoice's number, the day it was applied and how much, who applied it, and
// how it came to be applied (sent: as the invoice was sent; issued: as the
// credit note was; staff; customer: in the portal), "" when not known.
type appliedResponse struct {
	Invoice string    `json:"invoice"`
	On      string    `json:"on"`
	At      time.Time `json:"at"`
	Amount  int64     `json:"amount"`
	By      string    `json:"by"`
	How     string    `json:"how"`
}

func appliedOf(as []cnsvc.Applied) []appliedResponse {
	out := make([]appliedResponse, 0, len(as))
	for _, a := range as {
		out = append(out, appliedResponse{
			Invoice: a.Invoice, On: a.On, At: a.At, Amount: a.Amount, By: a.By, How: a.How,
		})
	}
	return out
}

// listedResponse is a credit note as the lists show it: its number, where it
// stands (open, applied, refunded, void), why it was given, the day it was
// issued, its currency, what it credits before tax and with it (total), what
// is left of it, its customer, the shares of it invoices took, and those
// that went back to the customer, each the first first, and for a void one
// the day it was voided and what voiding took back ("" and 0 otherwise).
type listedResponse struct {
	Number    string             `json:"number"`
	Status    string             `json:"status"`
	Reason    string             `json:"reason"`
	IssuedOn  string             `json:"issued_on"`
	Currency  string             `json:"currency"`
	Amount    int64              `json:"amount"`
	Total     int64              `json:"total"`
	Unused    int64              `json:"unused"`
	Customer  customerResponse   `json:"customer"`
	Applied   []appliedResponse  `json:"applied"`
	Refunds   []refundedResponse `json:"refunds"`
	VoidedOn  string             `json:"voided_on"`
	TakenBack int64              `json:"taken_back"`
}

func newListedResponse(n models.CreditNote, c models.Customer, applied []cnsvc.Applied,
	refunds []cnsvc.Refunded) listedResponse {
	return listedResponse{
		Number: n.Number, Status: n.Status, Reason: n.Reason, IssuedOn: n.IssuedOn, Currency: n.Currency,
		Amount: n.Amount, Total: n.Total, Unused: n.Unused, Customer: newCustomerResponse(c),
		Applied: appliedOf(applied), Refunds: refundsOf(refunds), VoidedOn: n.VoidedOn, TakenBack: n.TakenBack,
	}
}

// sumResponse is an amount in one currency.
type sumResponse struct {
	Currency string `json:"currency"`
	Amount   int64  `json:"amount"`
}

// figureResponse is one of the list's figures: how many, and what they come
// to in each currency, the business's first.
type figureResponse struct {
	Count   int64         `json:"count"`
	Amounts []sumResponse `json:"amounts"`
}

func newFigureResponse(f cnsvc.Figure) figureResponse {
	out := figureResponse{Count: f.Count, Amounts: make([]sumResponse, 0, len(f.Amounts))}
	for _, s := range f.Amounts {
		out.Amounts = append(out.Amounts, sumResponse{Currency: s.Currency, Amount: s.Amount})
	}
	return out
}

// figuresResponse are the list's figures: this year's credit notes, what of
// them invoices took, and what of them went back to the customers, each
// counting credit notes, and the account credit customers hold now, counting
// customers, which is the Account credit tab's count too.
type figuresResponse struct {
	Issued   figureResponse `json:"issued"`
	Applied  figureResponse `json:"applied"`
	Refunded figureResponse `json:"refunded"`
	Held     figureResponse `json:"held"`
}

// creditNotesResponse is a page of the list, with the figures and today
// where the business is, which the list's year is read by.
type creditNotesResponse struct {
	response.Page[listedResponse]
	Figures figuresResponse `json:"figures"`
	Today   string          `json:"today"`
}

// nextResponse is a customer's next invoice: the day their subscription
// makes it, and what it bills before tax.
type nextResponse struct {
	On     string `json:"on"`
	Amount int64  `json:"amount"`
}

func newNextResponse(n *cnsvc.Next) *nextResponse {
	if n == nil {
		return nil
	}
	return &nextResponse{On: n.On, Amount: n.Amount}
}

// numberOf is inv's number, null for none.
func numberOf(inv *models.Invoice) *string {
	if inv == nil || inv.Number == nil {
		return nil
	}
	n := *inv.Number
	return &n
}

// holdingResponse is a row of Account credit, one for each customer
// holding credit: the customer; the first credit note of what they hold,
// by its number and why it was given, null when payments left over all of
// it; how much in all, in the customer's currency; their next invoice, null
// when none is coming; and the number of the open invoice it can be applied
// to now, null when they have none.
type holdingResponse struct {
	Customer customerResponse `json:"customer"`
	Note     *noteRefResponse `json:"note"`
	Amount   int64            `json:"amount"`
	Currency string           `json:"currency"`
	Next     *nextResponse    `json:"next"`
	UseOn    *string          `json:"use_on"`
}

// noteRefResponse names a credit note: its number and why it was given.
type noteRefResponse struct {
	Number string `json:"number"`
	Reason string `json:"reason"`
}

// holdingsResponse is Account credit.
type holdingsResponse struct {
	Items []holdingResponse `json:"items"`
}

func newHoldingsResponse(hs []cnsvc.Holding) holdingsResponse {
	out := holdingsResponse{Items: make([]holdingResponse, 0, len(hs))}
	for _, h := range hs {
		r := holdingResponse{
			Customer: newCustomerResponse(h.Customer), Amount: h.Amount, Currency: h.Customer.Currency,
			Next: newNextResponse(h.Next), UseOn: numberOf(h.UseOn),
		}
		if h.Note != nil {
			r.Note = &noteRefResponse{Number: h.Note.Number, Reason: h.Note.Reason}
		}
		out.Items = append(out.Items, r)
	}
	return out
}

// taxesOf are a credit note's taxes as the sheet writes a tax line.
func taxesOf(ts []models.CreditNoteTax) []sheet.Tax {
	out := make([]sheet.Tax, 0, len(ts))
	for _, x := range ts {
		out = append(out, sheet.Tax{
			Kind: x.Kind, Region: x.Region, Town: x.Town, Name: x.Name, Rate: taxes.FormatRate(x.Rate), Base: x.Base,
			Amount: x.Amount,
		})
	}
	return out
}

// historyResponse is one thing that happened to a credit note, as its
// History card says it: who did what, and when. Details are what the
// action's words need, by the names the action gave them.
type historyResponse struct {
	OccurredAt time.Time       `json:"occurred_at"`
	ActorKind  string          `json:"actor_kind"`
	ActorName  string          `json:"actor_name"`
	Action     string          `json:"action"`
	Details    json.RawMessage `json:"details"`
}

// creditNoteResponse is a credit note as its page shows it: as the list
// does, with whether it is taxable and the tax each rate took off, the
// number of the invoice it was issued for ("" for none), who issued it and
// when, who voided a void one and when (null otherwise), the customer's
// next invoice, the open invoice their credit can be applied to now and the
// payment what is left would go back through, refunded now (each null when
// there is none), and what happened to it, the latest first.
type creditNoteResponse struct {
	listedResponse
	Taxable  bool              `json:"taxable"`
	TaxTotal int64             `json:"tax_total"`
	Taxes    []sheet.Tax       `json:"taxes"`
	Invoice  string            `json:"invoice"`
	IssuedBy string            `json:"issued_by"`
	IssuedAt time.Time         `json:"issued_at"`
	VoidedBy string            `json:"voided_by"`
	VoidedAt *time.Time        `json:"voided_at"`
	Next     *nextResponse     `json:"next"`
	UseOn    *string           `json:"use_on"`
	Back     *backResponse     `json:"back"`
	History  []historyResponse `json:"history"`
}

func newCreditNoteResponse(o *cnsvc.One) creditNoteResponse {
	n := o.Note
	out := creditNoteResponse{
		listedResponse: newListedResponse(n, o.Customer, o.Applied, o.Refunds), Taxable: n.Taxable,
		TaxTotal: n.TaxTotal, Taxes: taxesOf(o.Taxes), Invoice: o.Invoice, IssuedBy: n.IssuedBy, IssuedAt: n.IssuedAt,
		VoidedBy: n.VoidedBy, VoidedAt: n.VoidedAt, Next: newNextResponse(o.Next), UseOn: numberOf(o.UseOn), Back: newBackResponse(o.Back),
		History: make([]historyResponse, 0, len(o.History)),
	}
	for _, h := range o.History {
		// The details are written as a JSON object, and sent as they are;
		// an entry whose details are not one has none to give.
		details := json.RawMessage(h.Details)
		if !json.Valid(details) {
			details = json.RawMessage("{}")
		}
		out.History = append(out.History, historyResponse{
			OccurredAt: h.At, ActorKind: h.ActorKind, ActorName: h.ActorName, Action: h.Action, Details: details,
		})
	}
	return out
}

// invoiceChoiceResponse is an open invoice New credit note offers: its
// number and what it is for; what it came to, and whether any of that was
// tax, which the credit note's Tax starts as; what it owes, what bank
// payments still clearing bring it, and so what can be paid of it now; and
// its currency.
type invoiceChoiceResponse struct {
	Number   string `json:"number"`
	Title    string `json:"title"`
	Total    int64  `json:"total"`
	Taxed    bool   `json:"taxed"`
	Balance  int64  `json:"balance"`
	Clearing int64  `json:"clearing"`
	Payable  int64  `json:"payable"`
	Currency string `json:"currency"`
}

func newInvoiceChoiceResponse(inv models.Invoice) invoiceChoiceResponse {
	out := invoiceChoiceResponse{
		Title: inv.Title, Total: inv.Total, Taxed: inv.TaxTotal > 0, Balance: inv.Balance(),
		Clearing: inv.AmountClearing, Payable: inv.Payable(), Currency: inv.Currency,
	}
	if inv.Number != nil {
		out.Number = *inv.Number
	}
	return out
}

// workedResponse is New credit note worked out as it stands, recording
// nothing: the number it takes when issued; the customer, null until one is
// chosen, with their open invoices and the one it is for, null for none;
// the currency it is in; each of the customer's rates with what it takes
// off, nothing when it is not taxable, or why they pay none; what it credits
// before tax, the tax, and both; the most it may come to with its tax, 0
// with no invoice and no refund; what the invoice owes now, and after when
// applied now; and the payment a refund of it would go back through, null
// when there is none.
type workedResponse struct {
	Number   string                  `json:"number"`
	Customer *customerResponse       `json:"customer"`
	Invoices []invoiceChoiceResponse `json:"invoices"`
	Invoice  *invoiceChoiceResponse  `json:"invoice"`
	Currency string                  `json:"currency"`
	Rates    []sheet.Tax             `json:"rates"`
	None     string                  `json:"none"`
	Amount   int64                   `json:"amount"`
	TaxTotal int64                   `json:"tax_total"`
	Total    int64                   `json:"total"`
	Limit    int64                   `json:"limit"`
	Owes     int64                   `json:"owes"`
	After    int64                   `json:"after"`
	Back     *backResponse           `json:"back"`
}

func newWorkedResponse(w *cnsvc.Worked) workedResponse {
	out := workedResponse{
		Number: w.Number, Invoices: make([]invoiceChoiceResponse, 0, len(w.Invoices)), Rates: taxesOf(w.Rates),
		None: w.None, Amount: w.Amount, TaxTotal: w.TaxTotal, Total: w.Total, Limit: w.Limit, Owes: w.Owes,
		After: w.After, Back: newBackResponse(w.Back),
	}
	if w.Customer != nil {
		c := newCustomerResponse(*w.Customer)
		out.Customer, out.Currency = &c, w.Customer.Currency
	}
	for _, inv := range w.Invoices {
		out.Invoices = append(out.Invoices, newInvoiceChoiceResponse(inv))
	}
	if w.Invoice != nil {
		inv := newInvoiceChoiceResponse(*w.Invoice)
		out.Invoice, out.Currency = &inv, w.Invoice.Currency
	}
	return out
}
