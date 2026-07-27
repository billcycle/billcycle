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

// Package links is the site's side of a document's link: the invoice it
// opens, without signing in, and its PDF, paying it online and the receipts
// of what paid it, and a fresh link emailed in place of one that has run
// out; and the receipt a receipt's email links to, as its PDF.
//
// The link is the credential. It opens its one document and nothing else of
// the customer's account, and what it shows is what the document said when
// it was sent. A link that opens nothing is a 404, whether it never did or
// its document is no longer there; one that has run out is a 410 saying
// which document it opened, when it stopped, and where it was sent, masked.
package links

import (
	"context"
	"slices"

	"github.com/billcycle/billcycle/api/v1/sheet"
	"github.com/billcycle/billcycle/models"
	invsvc "github.com/billcycle/billcycle/services/invoices"
	paysvc "github.com/billcycle/billcycle/services/payments"
)

// Handler serves the links.
type Handler struct {
	invoices *invsvc.Service
	payments *paysvc.Service
	logos    sheet.Logos
}

// NewHandler returns the handler. logos say where the logo an invoice was
// sent with is served.
func NewHandler(inv *invsvc.Service, pay *paysvc.Service, logos sheet.Logos) *Handler {
	return &Handler{invoices: inv, payments: pay, logos: logos}
}

// receiptLinkResponse is the receipt a link opens, by its number: what the
// page says while the browser goes on to its PDF.
type receiptLinkResponse struct {
	Number string `json:"number"`
}

// renewedResponse says where the fresh link went: the address the old one
// was sent to, masked (d•••a@example.com), as the page says it.
type renewedResponse struct {
	SentTo string `json:"sent_to"`
}

// linkResponse is the invoice the link opens, as it was sent, on today, the
// business's day; the payments towards it whose money came in, the first
// first; and what can be paid of it online, null while nothing can be: no
// way Settings › Payments offers has a provider taking payments now, the
// invoice is owed nothing, or Settings › Customer portal keeps links from
// paying. sign_in_to_pay says the last alone stands in the way, while the
// portal takes the payment once whoever has the link signs in.
type linkResponse struct {
	sheet.Invoice
	Payments    []paidResponse `json:"payments"`
	Pay         *payResponse   `json:"pay"`
	SignInToPay bool           `json:"sign_in_to_pay"`
}

// paidResponse is a payment towards the invoice, as the page says how it was
// paid: its number and its receipt's, the day its money came in, how, with
// the card's brand in the provider's word ("visa") and its last four digits,
// and how much of it went to this invoice. A credit note's credit is one by
// the credit note's number alone. A payment from a PayPal account is "with
// PayPal", without the account's address: anybody the link was forwarded to
// reads this.
type paidResponse struct {
	Number     string `json:"number"`
	Receipt    string `json:"receipt"`
	ReceivedOn string `json:"received_on"`
	Method     string `json:"method"`
	Card       string `json:"card"`
	Last4      string `json:"last4"`
	Amount     int64  `json:"amount"`
}

// payResponse is what the page offers to pay online: who takes the money by
// card and bank account, and what their card field opens with ("" for the
// development stand-in's own); what is owed of the invoice, in its currency;
// the ways it may be paid now, of "card", "paypal" and "bank_account", in
// that order; the card fee and PayPal's; the least that may be paid of it,
// 0 when all of it is; and whether the customer's processing fees are waived
// (fees_off), when the page says nothing of fees, not even that a way has
// none.
type payResponse struct {
	Provider       string      `json:"provider"`
	PublishableKey string      `json:"publishable_key"`
	Currency       string      `json:"currency"`
	Owed           int64       `json:"owed"`
	Methods        []string    `json:"methods"`
	CardFee        feeResponse `json:"card_fee"`
	PayPalFee      feeResponse `json:"paypal_fee"`
	Least          int64       `json:"least"`
	FeesOff        bool        `json:"fees_off"`
}

// feeResponse is the card fee, or PayPal's: a percent of what is paid, to
// two decimal places, and a fixed amount in minor units, with what the
// customer reads beside it, "" for BillCycle's own words.
type feeResponse struct {
	Percent float64 `json:"percent"`
	Fixed   int64   `json:"fixed"`
	Wording string  `json:"wording"`
}

func newLinkResponse(ctx context.Context, o *invsvc.Opened, today string, pay *paysvc.ToPay,
	logos sheet.Logos,
) linkResponse {
	out := linkResponse{
		Invoice: sheet.NewInvoice(ctx, o, today, logos), Payments: make([]paidResponse, 0, len(o.Payments)),
		SignInToPay: pay.SignInFirst,
	}
	for _, x := range o.Payments {
		receipt := x.Payment.Receipt()
		if x.CreditNote != nil {
			receipt = ""
		}
		out.Payments = append(out.Payments, paidResponse{
			Number: x.Number(), Receipt: receipt, ReceivedOn: x.Payment.ReceivedOn,
			Method: x.Payment.Method, Card: x.Payment.CardBrand, Last4: x.Payment.Last4, Amount: x.Amount,
		})
	}
	if usable := pay.Usable(); len(usable) > 0 && pay.Owed > 0 {
		out.Pay = &payResponse{
			Provider: pay.Provider, PublishableKey: pay.PublishableKey, Currency: pay.Currency, Owed: pay.Owed,
			Methods: usable, CardFee: feeResponse{Percent: pay.FeePercent, Fixed: pay.FeeFixed, Wording: pay.FeeWording},
			PayPalFee: feeResponse{Percent: pay.PayPalFeePercent, Fixed: pay.PayPalFeeFixed, Wording: pay.PayPalFeeWording},
			Least:     pay.Least, FeesOff: pay.FeesOff,
		}
	}
	return out
}

// payRequest is the page paying the invoice its link opens, and nothing
// else: what is paid towards it, in minor units, as the page showed it; the
// way; and the confirmation token the card field made of the card. What it
// costs in all, the fee included, is the server's to work out, as the page
// did.
type payRequest struct {
	Amount int64  `json:"amount"`
	Method string `json:"method"`
	Token  string `json:"token"`
}

// choice is what r pays by the link p, sent from the address from: its
// invoice alone, a bank's own approval page, or PayPal's, sending whoever
// pays back to the page the link opens, and a card declined counted against
// from.
func (r payRequest) choice(p *invsvc.Payer, from string) paysvc.OnlineChoice {
	number := ""
	if p.Invoice.Number != nil {
		number = *p.Invoice.Number
	}
	return paysvc.OnlineChoice{
		Choice: paysvc.Choice{Invoices: []string{number}, Amount: r.Amount, Method: r.Method},
		Token:  r.Token, ReturnTo: p.Page, From: from, Through: models.TryThroughLink,
	}
}

// triedResponse is what came of paying, as the portal's Pay page is told:
// the payment's reference, which the page asks after it with again; its
// status, "succeeded" once paid or "processing" while the provider is still
// working on it; the number of the payment it became, "" until it has one;
// where that payment's receipt was emailed, for the page to say, none until
// then; and, for a payment from a bank account that is clearing, the day it
// should clear by, "" for any other.
//
// A card the bank declined is a 402 payment_failed instead, whose details
// carry the bank's code (code); and a payment the bank wants approved a 402
// payment_requires_action, whose details carry what the page opens the
// bank's window with (client_secret), or, for PayPal, the address of the
// page the payer approves it on (approve_url). Both carry the reference.
type triedResponse struct {
	Reference string   `json:"reference"`
	Status    string   `json:"status"`
	Number    string   `json:"number"`
	ReceiptTo []string `json:"receipt_to"`
	ClearsOn  string   `json:"clears_on"`
}

func newTriedResponse(o *paysvc.Outcome) triedResponse {
	out := triedResponse{Reference: o.Try.Reference, Status: o.Try.Status, ReceiptTo: []string{}}
	if o.Payment != nil {
		out.Number = o.Payment.Payment.Number
		out.ClearsOn = paysvc.ClearsOn(o.Payment.Payment)
		// A receipt sent again, to an address it went to before, names it
		// once.
		for _, e := range o.Payment.Emails {
			if !slices.Contains(out.ReceiptTo, e.ToAddress) {
				out.ReceiptTo = append(out.ReceiptTo, e.ToAddress)
			}
		}
	}
	return out
}
