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

// Package payments is a signed-in customer's own payments in the portal:
// every one whose money came in, the latest first, with what they paid this
// year, and each one's receipt as its PDF; and paying online, through the
// payment provider, with the page after paying.
//
// A payment is the customer's only if it came from them and its money came
// in; any other number is not found, whoever's it is, so that a customer
// learns nothing of any payment but their own. A payment being made has no
// number yet, and is named by its reference, which only the customer making
// it was given.
package payments

import (
	"slices"
	"time"

	"github.com/billcycle/billcycle/models"
	paysvc "github.com/billcycle/billcycle/services/payments"
)

// Handler serves a customer's payments.
type Handler struct {
	payments *paysvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *paysvc.Service) *Handler {
	return &Handler{payments: s}
}

// sumResponse is what payments came to in one currency, in its minor units.
type sumResponse struct {
	Currency string `json:"currency"`
	Amount   int64  `json:"amount"`
}

// paymentsResponse is the portal's Payments page: what the customer paid this
// year, fees in, in each currency, their own first, and in how many payments,
// with how many of them autopay made and what their card fees came to, as
// the paid figure is put; then every payment, the latest first; and their
// account credit, which the Credit card above the payments shows, null when
// they have none.
type paymentsResponse struct {
	PaidThisYear    []sumResponse     `json:"paid_this_year"`
	ThisYear        int64             `json:"this_year"`
	AutopayThisYear int64             `json:"autopay_this_year"`
	FeesThisYear    []sumResponse     `json:"fees_this_year"`
	Payments        []paymentResponse `json:"payments"`
	Credit          *creditResponse   `json:"credit"`
}

// creditResponse is the customer's account credit: how much, in minor units
// of the currency it is in; where it came from, the oldest first: the
// payments it was left over from, by their receipts, as the list of payments
// names them, and the credit notes that gave it; and the invoice it can be
// used on, null when none can take any now.
type creditResponse struct {
	Amount   int64                `json:"amount"`
	Currency string               `json:"currency"`
	From     []creditFromResponse `json:"from"`
	UseOn    *useOnResponse       `json:"use_on"`
}

// creditFromResponse is a payment some of the credit was left over from: its
// receipt's number and the day it came in, as YYYY-MM-DD; or a credit note
// that gave some: its number (CreditNote), the day it was issued, as
// YYYY-MM-DD, and why, as the credit note says it, with the rest empty.
type creditFromResponse struct {
	Receipt    string `json:"receipt"`
	ReceivedOn string `json:"received_on"`
	CreditNote string `json:"credit_note"`
	IssuedOn   string `json:"issued_on"`
	Reason     string `json:"reason"`
}

// useOnResponse is the invoice account credit can be used on, the one owed
// that is due first: its number, the day it is due, as YYYY-MM-DD, and what
// can be paid of it now, in minor units, which leaves out what a bank
// payment still clearing brings it. Using the credit there takes all of
// that, or all of the credit when it is less.
type useOnResponse struct {
	Number  string `json:"number"`
	DueOn   string `json:"due_on"`
	Payable int64  `json:"payable"`
}

// paymentResponse is a payment as the customer it came from sees it: its
// number, which opens its receipt, and the receipt's; the day it came in; how
// it came, with what staff wrote with it, which its receipt prints too, or
// the card it was paid online with, by brand and last four digits; what
// went to invoices and the processing fee on top; whether staff recorded it
// by hand, which the list says, rather than it coming through the payment
// provider, as one the customer paid online does, and one staff charged to
// their saved card with their agreement; whether autopay made it, which the
// list says too; and the invoices it paid. Who recorded it is staff's
// business: the list says the business did.
type paymentResponse struct {
	Number     string   `json:"number"`
	Receipt    string   `json:"receipt"`
	ReceivedOn string   `json:"received_on"`
	Method     string   `json:"method"`
	Reference  string   `json:"reference"`
	Card       string   `json:"card"`
	Last4      string   `json:"last4"`
	Amount     int64    `json:"amount"`
	Fee        int64    `json:"fee"`
	Currency   string   `json:"currency"`
	ByHand     bool     `json:"by_hand"`
	Autopay    bool     `json:"autopay"`
	Invoices   []string `json:"invoices"`
}

// sums is ss as the page reads them, never nil.
func sums(ss []paysvc.Sum) []sumResponse {
	out := make([]sumResponse, 0, len(ss))
	for _, s := range ss {
		out = append(out, sumResponse{Currency: s.Currency, Amount: s.Amount})
	}
	return out
}

func newPaymentsResponse(p *paysvc.Paying) paymentsResponse {
	out := paymentsResponse{
		PaidThisYear: sums(p.PaidThisYear), ThisYear: p.ThisYear, AutopayThisYear: p.AutopayThisYear,
		FeesThisYear: sums(p.FeesThisYear), Payments: make([]paymentResponse, 0, len(p.Payments)),
	}
	for _, x := range p.Payments {
		out.Payments = append(out.Payments, paymentResponse{
			Number: x.Payment.Number, Receipt: x.Payment.Receipt(), ReceivedOn: x.Payment.ReceivedOn,
			Method: x.Payment.Method, Reference: x.Payment.Reference, Card: x.Payment.CardBrand, Last4: x.Payment.Last4,
			Amount: x.Payment.Amount, Fee: x.Payment.Fee, Currency: x.Payment.Currency, ByHand: x.Payment.Provider == "",
			Autopay: x.Payment.Autopay, Invoices: x.Invoices,
		})
	}
	if p.Credit != nil && p.Credit.Amount > 0 {
		held := p.Credit.Held()
		credit := &creditResponse{
			Amount: p.Credit.Amount, Currency: p.Credit.Currency, From: make([]creditFromResponse, 0, len(held)),
		}
		for _, h := range held {
			from := creditFromResponse{}
			if n := h.Note; n != nil {
				from.CreditNote, from.IssuedOn, from.Reason = n.Number, n.IssuedOn, n.Reason
			} else {
				from.Receipt, from.ReceivedOn = h.Payment.Receipt(), h.Payment.ReceivedOn
			}
			credit.From = append(credit.From, from)
		}
		// An invoice owed was sent, and so numbered.
		if inv := p.UseOn; inv != nil {
			credit.UseOn = &useOnResponse{Number: *inv.Number, DueOn: inv.DueOn, Payable: inv.Payable()}
		}
		out.Credit = credit
	}
	return out
}

// creditRequest is account credit used from the portal: the number of the
// invoice it goes to. How much is the server's to work out, as the page
// offers no choice of it.
type creditRequest struct {
	Invoice string `json:"invoice"`
}

// usedResponse is what using account credit on an invoice came to: the
// invoice's number, how much of the credit went to it, and what is still
// owed of it, 0 once it is paid in full, in minor units of its currency.
type usedResponse struct {
	Number   string `json:"number"`
	Used     int64  `json:"used"`
	Balance  int64  `json:"balance"`
	Currency string `json:"currency"`
}

// payRequest is a payment made online, as the Pay page sends it: the numbers
// of the open invoices chosen, what is paid towards them (0 for all they
// owe), the way it is paid, and the confirmation token the provider's field
// made of the card or the bank account, which never reaches BillCycle
// itself; or, in place of the token, the ID of the saved card or bank
// account it is paid with, whose way it pays whatever method says. What it
// costs, a fee included, is the server's to work out, and never sent.
type payRequest struct {
	Invoices []string `json:"invoices"`
	Amount   int64    `json:"amount"`
	Method   string   `json:"method"`
	Token    string   `json:"token"`
	Saved    uint64   `json:"saved"`
}

// choice is what r pays, sent from the address from, which a card declined
// counts against, in the portal.
func (r payRequest) choice(from string) paysvc.OnlineChoice {
	return paysvc.OnlineChoice{
		Choice: paysvc.Choice{Invoices: r.Invoices, Amount: r.Amount, Method: r.Method},
		Token:  r.Token, Saved: r.Saved, From: from, Through: models.TryThroughPortal,
	}
}

// triedResponse is what came of paying online: the payment's reference,
// which the page asks after it with again; its status, "succeeded" once paid
// or "processing" while the provider is still working on it; and the number
// of the payment it became, which opens the page after paying, "" until it
// has one.
//
// A card the bank declined is a 402 payment_failed instead, whose details
// carry the bank's code (code); and a payment the bank wants the customer to
// approve a 402 payment_requires_action, whose details carry what the page
// opens the bank's window with (client_secret). Both carry the reference.
type triedResponse struct {
	Reference string `json:"reference"`
	Status    string `json:"status"`
	Number    string `json:"number"`
}

func newTriedResponse(o *paysvc.Outcome) triedResponse {
	out := triedResponse{Reference: o.Try.Reference, Status: o.Try.Status}
	if o.Payment != nil {
		out.Number = o.Payment.Payment.Number
	}
	return out
}

// paidResponse is a payment the customer made online, as the page after
// paying shows it: its number and its receipt's; its status; when it was
// made; how, with the card's brand in the provider's word ("visa") and its
// last four digits; what went to invoices, the fee on top and the terms it
// was worked out by, a percent and a fixed amount in minor units, for the
// page to name it as the receipt does, and whether the customer's processing
// fees are waived (fees_off), when a payment with no fee has no fee's line,
// as their receipt has none; each invoice it paid; and the
// addresses its receipt was emailed to, the first first, none when it went
// to no invoice and so had no receipt to send, nor while it clears. One from
// a bank account names the bank (Bank, with Last4), and while it clears, the
// day it should clear about, as YYYY-MM-DD in the business's time ("" for
// any other). One from a PayPal account names the account, by the address
// PayPal gave for it (PayerEmail, "" for any other).
type paidResponse struct {
	Number     string                `json:"number"`
	Receipt    string                `json:"receipt"`
	Status     string                `json:"status"`
	PaidAt     time.Time             `json:"paid_at"`
	Method     string                `json:"method"`
	Card       string                `json:"card"`
	Last4      string                `json:"last4"`
	Bank       string                `json:"bank"`
	PayerEmail string                `json:"payer_email"`
	ClearsOn   string                `json:"clears_on"`
	Amount     int64                 `json:"amount"`
	Fee        int64                 `json:"fee"`
	FeePercent float64               `json:"fee_percent"`
	FeeFixed   int64                 `json:"fee_fixed"`
	FeesOff    bool                  `json:"fees_off"`
	Currency   string                `json:"currency"`
	Invoices   []paidInvoiceResponse `json:"invoices"`
	ReceiptTo  []string              `json:"receipt_to"`
}

// paidInvoiceResponse is an invoice a payment paid, how much of it, and
// what is still owed of it now, 0 once it is paid in full, for the page to
// say whether the payment paid it or went towards it.
type paidInvoiceResponse struct {
	Number  string `json:"number"`
	Title   string `json:"title"`
	Amount  int64  `json:"amount"`
	Balance int64  `json:"balance"`
}

func newPaidResponse(f *paysvc.Found) paidResponse {
	p := f.Payment
	out := paidResponse{
		Number: p.Number, Receipt: p.Receipt(), Status: p.Status, PaidAt: p.CreatedAt, Method: p.Method,
		Card: p.CardBrand, Last4: p.Last4, Bank: p.BankName, PayerEmail: p.PayerEmail, ClearsOn: paysvc.ClearsOn(p),
		Amount: p.Amount, Fee: p.Fee,
		FeePercent: float64(p.FeeRate) / 1000, FeeFixed: p.FeeFixed, FeesOff: f.Customer.FeesOff, Currency: p.Currency,
		Invoices: make([]paidInvoiceResponse, 0, len(f.Paid)), ReceiptTo: make([]string, 0, len(f.Emails)),
	}
	for _, x := range f.Paid {
		// Every invoice a payment paid was sent, and so numbered.
		inv := paidInvoiceResponse{Title: x.Invoice.Title, Amount: x.Amount, Balance: x.Invoice.Balance()}
		if x.Invoice.Number != nil {
			inv.Number = *x.Invoice.Number
		}
		out.Invoices = append(out.Invoices, inv)
	}
	// A receipt sent again, to an address it went to before, names it once.
	for _, e := range f.Emails {
		if !slices.Contains(out.ReceiptTo, e.ToAddress) {
			out.ReceiptTo = append(out.ReceiptTo, e.ToAddress)
		}
	}
	return out
}
