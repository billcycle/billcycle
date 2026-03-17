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
// year, and each one's receipt as its PDF.
//
// A payment is the customer's only if it came from them and its money came
// in; any other number is not found, whoever's it is, so that a customer
// learns nothing of any payment but their own.
package payments

import (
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
// then every payment, the latest first.
type paymentsResponse struct {
	PaidThisYear []sumResponse     `json:"paid_this_year"`
	ThisYear     int64             `json:"this_year"`
	Payments     []paymentResponse `json:"payments"`
}

// paymentResponse is a payment as the customer it came from sees it: its
// number, which opens its receipt, and the receipt's; the day it came in; how
// it came, with what staff wrote with it, which its receipt prints too; what
// went to invoices and the processing fee on top; whether staff recorded it,
// which the list says, rather than the customer paying it online; and the
// invoices it paid. Who recorded it is staff's business: the list says the
// business did.
type paymentResponse struct {
	Number     string   `json:"number"`
	Receipt    string   `json:"receipt"`
	ReceivedOn string   `json:"received_on"`
	Method     string   `json:"method"`
	Reference  string   `json:"reference"`
	Amount     int64    `json:"amount"`
	Fee        int64    `json:"fee"`
	Currency   string   `json:"currency"`
	ByHand     bool     `json:"by_hand"`
	Invoices   []string `json:"invoices"`
}

func newPaymentsResponse(p *paysvc.Paying) paymentsResponse {
	out := paymentsResponse{
		PaidThisYear: make([]sumResponse, 0, len(p.PaidThisYear)),
		ThisYear:     p.ThisYear,
		Payments:     make([]paymentResponse, 0, len(p.Payments)),
	}
	for _, s := range p.PaidThisYear {
		out.PaidThisYear = append(out.PaidThisYear, sumResponse{Currency: s.Currency, Amount: s.Amount})
	}
	for _, x := range p.Payments {
		out.Payments = append(out.Payments, paymentResponse{
			Number: x.Payment.Number, Receipt: x.Payment.Receipt(), ReceivedOn: x.Payment.ReceivedOn,
			Method: x.Payment.Method, Reference: x.Payment.Reference, Amount: x.Payment.Amount, Fee: x.Payment.Fee,
			Currency: x.Payment.Currency, ByHand: x.Payment.RecordedBy != "", Invoices: x.Invoices,
		})
	}
	return out
}
