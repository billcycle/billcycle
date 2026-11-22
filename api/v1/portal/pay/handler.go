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

// Package pay is a signed-in customer paying their invoices online, through
// the payment provider: what they owe and may pay, and what a card costs them
// more, before anything is charged.
package pay

import (
	"time"

	paysvc "github.com/billcycle/billcycle/services/payments"
)

// Handler serves paying online.
type Handler struct {
	payments *paysvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *paysvc.Service) *Handler {
	return &Handler{payments: s}
}

// payResponse is what the Pay page starts from: whether the provider takes
// payments now, which it is, and what the browser opens its card field with
// ("" for the development stand-in, whose card field is BillCycle's own);
// what the customer owes, in their currency, and the open invoices it comes
// from, soonest due first, which is the order a part payment fills them in,
// with the numbers of those that take no way online, which are paid by check
// or bank transfer (not_online); the ways they may pay, "card", "paypal" and "bank_account", PayPal's only
// while PayPal takes payments, whatever ready says of the card provider; what
// a card costs them more, a percent and a fixed amount, both 0 when nothing,
// and the words the business put beside it, "" for BillCycle's own, and what
// PayPal costs them more, likewise; the least they may pay, 0 when they pay
// all of it; the saved cards, bank accounts and PayPal account they may pay
// with, the newest first; whether they can save a PayPal account, for
// autopay to charge, in Payment methods (paypal_saving); and whether their
// processing fees are waived (fees_off), when the page says nothing of fees
// to them, not even that a way has none.
type payResponse struct {
	Ready          bool              `json:"ready"`
	Provider       string            `json:"provider"`
	PublishableKey string            `json:"publishable_key"`
	Currency       string            `json:"currency"`
	Owed           int64             `json:"owed"`
	Invoices       []invoiceResponse `json:"invoices"`
	NotOnline      []string          `json:"not_online"`
	Methods        []string          `json:"methods"`
	CardFee        feeResponse       `json:"card_fee"`
	PayPalFee      feeResponse       `json:"paypal_fee"`
	Least          int64             `json:"least"`
	Saved          []savedResponse   `json:"saved"`
	PayPalSaving   bool              `json:"paypal_saving"`
	FeesOff        bool              `json:"fees_off"`
}

// invoiceResponse is an open invoice as the Pay page lists it, with what is
// still owed of it, those of the ways offered it takes (methods), and whether
// a part of it may be paid (parts). Invoices paid together are paid by a way
// each of them takes, and in part only when each may be.
type invoiceResponse struct {
	Number  string   `json:"number"`
	Title   string   `json:"title"`
	DueOn   string   `json:"due_on"`
	Owed    int64    `json:"owed"`
	Methods []string `json:"methods"`
	Parts   bool     `json:"parts"`
}

// feeResponse is the card fee, or PayPal's: a percent of what is paid, to
// two decimal places, and a fixed amount in minor units, with what the
// customer reads beside it.
type feeResponse struct {
	Percent float64 `json:"percent"`
	Fixed   int64   `json:"fixed"`
	Wording string  `json:"wording"`
}

// savedResponse is a saved card, bank account or PayPal account as the Pay
// page offers it: its ID, which pays with it; the way it pays, "card",
// "bank_account" or "paypal"; the card's brand and expiry, or the account's
// bank; the last four digits; a PayPal account's address (email); when it
// was saved; and whether autopay charges it, which the page says beside it.
type savedResponse struct {
	ID       uint64    `json:"id"`
	Method   string    `json:"method"`
	Brand    string    `json:"brand"`
	Bank     string    `json:"bank"`
	Last4    string    `json:"last4"`
	ExpMonth int       `json:"exp_month"`
	ExpYear  int       `json:"exp_year"`
	Email    string    `json:"email"`
	SavedAt  time.Time `json:"saved_at"`
	Autopay  bool      `json:"autopay"`
}

func newPayResponse(p *paysvc.ToPay) payResponse {
	out := payResponse{
		Ready: p.Ready, Provider: p.Provider, PublishableKey: p.PublishableKey, Currency: p.Currency, Owed: p.Owed,
		Invoices: make([]invoiceResponse, 0, len(p.Invoices)), NotOnline: append([]string{}, p.NotOnline...),
		Methods:   p.Methods,
		CardFee:   feeResponse{Percent: p.FeePercent, Fixed: p.FeeFixed, Wording: p.FeeWording},
		PayPalFee: feeResponse{Percent: p.PayPalFeePercent, Fixed: p.PayPalFeeFixed, Wording: p.PayPalFeeWording},
		Least:     p.Least,
		Saved:     make([]savedResponse, 0, len(p.Saved)), PayPalSaving: p.PayPalSaving, FeesOff: p.FeesOff,
	}
	for _, inv := range p.Invoices {
		out.Invoices = append(out.Invoices, invoiceResponse{
			Number: inv.Number, Title: inv.Title, DueOn: inv.DueOn, Owed: inv.Owed,
			Methods: append([]string{}, inv.Methods...), Parts: inv.Parts,
		})
	}
	for _, m := range p.Saved {
		out.Saved = append(out.Saved, savedResponse{
			ID: m.ID, Method: m.Kind, Brand: m.CardBrand, Bank: m.BankName, Last4: m.Last4, ExpMonth: m.ExpMonth,
			ExpYear: m.ExpYear, Email: m.PayerEmail, SavedAt: m.CreatedAt, Autopay: m.ID == p.AutopayMethod,
		})
	}
	return out
}
