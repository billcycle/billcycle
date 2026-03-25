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

// Package invoices is a signed-in customer's own invoices in the portal: one
// as its page shows it, and its PDF. The list is the overview's open
// invoices, which every portal page has already for the account card.
//
// An invoice is the customer's only if it was sent to them and is not void;
// any other number is not found, whoever's it is, so that a customer learns
// nothing of any invoice but their own.
package invoices

import (
	"github.com/billcycle/billcycle/api/v1/sheet"
	invsvc "github.com/billcycle/billcycle/services/invoices"
)

// Handler serves a customer's invoices.
type Handler struct {
	invoices *invsvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *invsvc.Service) *Handler {
	return &Handler{invoices: s}
}

// invoiceResponse is an invoice as the portal's page shows it: as its link
// opens it, the day it was sent, where the business is, and the payments
// whose money came in towards it, the first first.
type invoiceResponse struct {
	sheet.Invoice
	SentOn   string         `json:"sent_on"`
	Payments []paidResponse `json:"payments"`
}

// paidResponse is a payment towards the invoice as the customer it came from
// sees it: its number, which opens its receipt, and the receipt's; the day
// it came in; how it came, with what staff wrote with it, which its receipt
// prints too, or the card it was paid online with, by brand and last four
// digits; and how much of it went to this invoice. Who recorded it is
// staff's business.
type paidResponse struct {
	Number     string `json:"number"`
	Receipt    string `json:"receipt"`
	ReceivedOn string `json:"received_on"`
	Method     string `json:"method"`
	Reference  string `json:"reference"`
	Card       string `json:"card"`
	Last4      string `json:"last4"`
	Amount     int64  `json:"amount"`
}

// newInvoiceResponse is p as its customer is shown it on today, the
// business's day, with the payments towards it whose money came in.
func newInvoiceResponse(p *invsvc.PortalInvoice, today string) invoiceResponse {
	out := invoiceResponse{
		Invoice: sheet.NewInvoice(&p.Opened, today), SentOn: p.SentOn,
		Payments: make([]paidResponse, 0, len(p.Payments)),
	}
	for _, x := range p.Payments {
		out.Payments = append(out.Payments, paidResponse{
			Number: x.Payment.Number, Receipt: x.Payment.Receipt(), ReceivedOn: x.Payment.ReceivedOn,
			Method: x.Payment.Method, Reference: x.Payment.Reference, Card: x.Payment.CardBrand, Last4: x.Payment.Last4,
			Amount: x.Amount,
		})
	}
	return out
}
