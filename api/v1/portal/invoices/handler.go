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

// Package invoices is a signed-in customer's own invoices in the portal: the
// paid ones, as the Invoices page lists them, and one as its page shows it,
// with its PDF. The ones to pay are the overview's open invoices, which every
// portal page has already for the account card, so the list here is only of
// the paid.
//
// An invoice is the customer's only if it was sent to them and is not void;
// any other number is not found, whoever's it is, so that a customer learns
// nothing of any invoice but their own.
package invoices

import (
	"context"

	"github.com/billcycle/billcycle/api/v1/sheet"
	"github.com/billcycle/billcycle/models"
	invsvc "github.com/billcycle/billcycle/services/invoices"
)

// Handler serves a customer's invoices.
type Handler struct {
	invoices *invsvc.Service
	logos    sheet.Logos
}

// NewHandler returns the handler. logos say where the logo an invoice was
// sent with is served.
func NewHandler(s *invsvc.Service, logos sheet.Logos) *Handler {
	return &Handler{invoices: s, logos: logos}
}

// invoiceResponse is an invoice as the portal's page shows it: as its link
// opens it, the day it was sent, where the business is, and the payments
// whose money came in towards it, the first first. Subscription is the ID of
// the customer's subscription that issued it, null for one made by hand,
// whose page is where autopay is managed, and RunOn the day of the run that
// made it, as YYYY-MM-DD, whose month the page names it by, "" for one made
// by hand. ForAutopay is whether it is one autopay is for, a run's or one
// staff put on autopay (models.Invoice.ForAutopay): while the customer's
// autopay is on, the page says that one that is not waits for them to pay
// it. NextFee is the late fee it takes next if it stays unpaid, which the
// page warns of while it is overdue, null when none is to come.
type invoiceResponse struct {
	sheet.Invoice
	SentOn       string           `json:"sent_on"`
	Payments     []paidResponse   `json:"payments"`
	Subscription *uint64          `json:"subscription"`
	RunOn        string           `json:"run_on"`
	ForAutopay   bool             `json:"for_autopay"`
	NextFee      *nextFeeResponse `json:"next_fee"`
}

// nextFeeResponse is the late fee an invoice takes next if it stays unpaid:
// the day it is added, as YYYY-MM-DD, and what it adds to the invoice, in
// minor units of its currency.
type nextFeeResponse struct {
	On     string `json:"on"`
	Amount int64  `json:"amount"`
}

// paidResponse is a payment towards the invoice as the customer it came from
// sees it: its number, which opens its receipt, and the receipt's; the day
// it came in; how it came, with what staff wrote with it, which its receipt
// prints too, or the card it was paid online with, by brand and last four
// digits; and how much of it went to this invoice. Who recorded it is
// staff's business.
//
// Credit is whether it was the customer's account credit, held on the
// payment, that paid this much, on AppliedOn (YYYY-MM-DD, "" for any other),
// rather than the payment as it came in: the page names it as credit, as
// the payment's receipt is of what it paid as it came, and does not name
// this invoice. A credit note's credit is credit too, under the credit
// note's number, with no receipt.
//
// Fee is the card fee charged on top, for a payment that paid this invoice
// alone, with its terms: a percent, to two places, and a fixed amount in
// minor units ("Card fee, 3%"). One that paid others too charged its fee for
// all of them together, and no share of it is this invoice's, so it says
// none here, as the invoice's page in admin does; nor does credit, whose
// payment's fee was for what it paid as it came.
//
// Autopay is whether autopay made the payment, by itself or when staff tried
// it again, with ReceiptTo where its receipt was emailed, each address once;
// empty for any other payment, whose page says nothing of where its receipt
// went.
type paidResponse struct {
	Number     string   `json:"number"`
	Receipt    string   `json:"receipt"`
	ReceivedOn string   `json:"received_on"`
	Method     string   `json:"method"`
	Reference  string   `json:"reference"`
	Card       string   `json:"card"`
	Last4      string   `json:"last4"`
	Amount     int64    `json:"amount"`
	Credit     bool     `json:"credit"`
	AppliedOn  string   `json:"applied_on"`
	Fee        int64    `json:"fee"`
	FeePercent float64  `json:"fee_percent"`
	FeeFixed   int64    `json:"fee_fixed"`
	Autopay    bool     `json:"autopay"`
	ReceiptTo  []string `json:"receipt_to"`
}

// newInvoiceResponse is p as its customer is shown it on today, the
// business's day, with the payments towards it whose money came in, and the
// logo it was sent with, which logos say where to find.
func newInvoiceResponse(ctx context.Context, p *invsvc.PortalInvoice, today string, logos sheet.Logos,
) invoiceResponse {
	out := invoiceResponse{
		Invoice: sheet.NewInvoice(ctx, &p.Opened, today, logos), SentOn: p.SentOn,
		Payments: make([]paidResponse, 0, len(p.Payments)), Subscription: p.Invoice.SubscriptionID,
		RunOn: runOn(p.Invoice), ForAutopay: p.Invoice.ForAutopay(),
	}
	if p.NextFee != nil {
		out.NextFee = &nextFeeResponse{On: p.NextFee.On, Amount: p.NextFee.Amount}
	}
	for _, x := range p.Payments {
		paid := paidResponse{
			Number: x.Number(), Receipt: receiptOf(x), ReceivedOn: x.Payment.ReceivedOn,
			Method: x.Payment.Method, Reference: x.Payment.Reference, Card: x.Payment.CardBrand, Last4: x.Payment.Last4,
			Amount: x.Amount, Credit: x.Credit, AppliedOn: x.AppliedOn, Autopay: x.Payment.Autopay && !x.Credit,
			ReceiptTo: append([]string{}, p.ReceiptTo[x.Payment.ID]...),
		}
		if !x.Credit && x.Amount == x.Payment.Amount && x.Payment.Fee > 0 {
			paid.Fee = x.Payment.Fee
			paid.FeePercent, paid.FeeFixed = float64(x.Payment.FeeRate)/1000, x.Payment.FeeFixed
		}
		out.Payments = append(out.Payments, paid)
	}
	return out
}

// invoicesResponse is the customer's invoices as their Invoices page lists
// them beside the ones to pay: the paid ones, the latest paid first.
type invoicesResponse struct {
	Paid []paidInvoiceResponse `json:"paid"`
}

// paidInvoiceResponse is a paid invoice as the Paid card lists it: its
// number, which opens it, and title, with the day of the run that made it,
// whose month the card names under the title, "" for one made by hand; the
// day the last of it came in, as YYYY-MM-DD where the business is; its
// total, in minor units of its currency; and how it was paid: in how many
// payments, and how the first of them came, as the invoice's page names a
// payment (paidResponse), or that it was account credit (Credit), which the
// card says when it was the only one, or that autopay made it (Autopay).
type paidInvoiceResponse struct {
	Number    string `json:"number"`
	Title     string `json:"title"`
	RunOn     string `json:"run_on"`
	PaidOn    string `json:"paid_on"`
	Total     int64  `json:"total"`
	Currency  string `json:"currency"`
	Payments  int    `json:"payments"`
	Method    string `json:"method"`
	Reference string `json:"reference"`
	Card      string `json:"card"`
	Last4     string `json:"last4"`
	Credit    bool   `json:"credit"`
	Autopay   bool   `json:"autopay"`
}

// newInvoicesResponse is the customer's paid invoices as their page lists
// them.
func newInvoicesResponse(paid []invsvc.PaidInvoice) invoicesResponse {
	out := invoicesResponse{Paid: make([]paidInvoiceResponse, 0, len(paid))}
	for _, p := range paid {
		row := paidInvoiceResponse{
			Number: *p.Invoice.Number, Title: p.Invoice.Title, RunOn: runOn(p.Invoice), PaidOn: p.Invoice.PaidOn,
			Total: p.Invoice.Total, Currency: p.Invoice.Currency, Payments: len(p.Payments),
		}
		if len(p.Payments) > 0 {
			first := p.Payments[0].Payment
			row.Method, row.Reference, row.Card, row.Last4 = first.Method, first.Reference, first.CardBrand, first.Last4
			row.Credit = p.Payments[0].Credit
			row.Autopay = first.Autopay && !row.Credit
		}
		out.Paid = append(out.Paid, row)
	}
	return out
}

// receiptOf is the number of the receipt of the payment x is, "" for a credit
// note's credit, which has none.
func receiptOf(x invsvc.PaidBy) string {
	if x.CreditNote != nil {
		return ""
	}
	return x.Payment.Receipt()
}

// runOn is the day of the run that made inv, "" for one made by hand.
func runOn(inv models.Invoice) string {
	if inv.RunOn == nil {
		return ""
	}
	return *inv.RunOn
}
