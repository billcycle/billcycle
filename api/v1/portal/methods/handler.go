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

// Package methods is a signed-in customer's saved cards, bank accounts and
// PayPal account: kept by the payment provider, which BillCycle lists by
// what is shown of them, to pay with again on the Pay page.
package methods

import (
	"time"

	"github.com/billcycle/billcycle/models"
	paysvc "github.com/billcycle/billcycle/services/payments"
)

// Handler serves Payment methods.
type Handler struct {
	payments *paysvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *paysvc.Service) *Handler {
	return &Handler{payments: s}
}

// methodsResponse is what Payment methods shows: the saved cards, bank
// accounts and PayPal account, the newest first; whether the card provider
// saves cards and bank accounts now, which it is, and what the browser opens
// its field with ("" for the development stand-in, whose field is
// BillCycle's own); the customer's currency, which the field is opened in;
// the ways another can be saved, "paypal" among them while a PayPal account
// can be; what a card and PayPal cost them more, each a percent and a fixed
// amount, both 0 when nothing; what they paid in card fees and in PayPal
// fees this year; and whether their processing fees are waived (fees_off),
// when the page says nothing of fees to come, not even that a way has none.
type methodsResponse struct {
	Saved          []methodResponse `json:"saved"`
	Ready          bool             `json:"ready"`
	Provider       string           `json:"provider"`
	PublishableKey string           `json:"publishable_key"`
	Currency       string           `json:"currency"`
	Methods        []string         `json:"methods"`
	CardFee        feeResponse      `json:"card_fee"`
	CardFees       int64            `json:"card_fees"`
	PayPalFee      feeResponse      `json:"paypal_fee"`
	PayPalFees     int64            `json:"paypal_fees"`
	FeesOff        bool             `json:"fees_off"`
}

// feeResponse is a fee: a percent of what is paid, to two decimal places,
// and a fixed amount in minor units.
type feeResponse struct {
	Percent float64 `json:"percent"`
	Fixed   int64   `json:"fixed"`
}

// methodResponse is a saved card, bank account or PayPal account as the
// portal shows it: its ID, which pays with it and removes it; the way it
// pays, "card", "bank_account" or "paypal"; the card's brand and expiry, or
// the account's bank, "" when the provider did not say; the last four
// digits; a PayPal account's address (email); and when it was saved.
type methodResponse struct {
	ID       uint64    `json:"id"`
	Method   string    `json:"method"`
	Brand    string    `json:"brand"`
	Bank     string    `json:"bank"`
	Last4    string    `json:"last4"`
	ExpMonth int       `json:"exp_month"`
	ExpYear  int       `json:"exp_year"`
	Email    string    `json:"email"`
	SavedAt  time.Time `json:"saved_at"`
}

func newMethodsResponse(s *paysvc.Saving) methodsResponse {
	out := methodsResponse{
		Saved: make([]methodResponse, 0, len(s.Saved)), Ready: s.Offer.Ready, Provider: s.Offer.Provider,
		PublishableKey: s.Offer.PublishableKey, Currency: s.Offer.Currency, Methods: s.Offer.Methods,
		CardFee: feeResponse{Percent: s.Offer.FeePercent, Fixed: s.Offer.FeeFixed}, CardFees: s.CardFees,
		PayPalFee:  feeResponse{Percent: s.Offer.PayPalFeePercent, Fixed: s.Offer.PayPalFeeFixed},
		PayPalFees: s.PayPalFees, FeesOff: s.Offer.FeesOff,
	}
	for _, m := range s.Saved {
		out.Saved = append(out.Saved, newMethodResponse(m))
	}
	return out
}

func newMethodResponse(m models.PaymentMethod) methodResponse {
	return methodResponse{
		ID: m.ID, Method: m.Kind, Brand: m.CardBrand, Bank: m.BankName, Last4: m.Last4, ExpMonth: m.ExpMonth,
		ExpYear: m.ExpYear, Email: m.PayerEmail, SavedAt: m.CreatedAt,
	}
}

// saveRequest is a card, a bank account or a PayPal account to save: the
// way it pays (method), the confirmation token the provider's field made of
// it (token; none for a PayPal account), and the ID of the saved method it
// takes the place of, 0 for none (replaces).
//
// A card whose bank wants to approve it is a 402 payment_requires_action,
// whose details carry what the page opens the bank's window with
// (client_secret) and the setup the page then asks after (setup). One the
// bank declined is a 402 payment_failed, whose details carry the bank's code
// (code). A PayPal account is always a 402 payment_requires_action, whose
// details carry PayPal's page, which the browser goes to (approve_url), and
// the saving's reference, which PayPal's page sends it back with (setup).
//
// With autopay, autopay charges it once it is saved, as the customer agreed
// to: the words they were shown are refused as 409 words_changed when they
// are no longer the business's, with the words as they are now (words). A
// PayPal account saved as autopay is turned on from a subscription's page
// names the subscription (subscription), whose page PayPal's sends the
// customer back to; one of another customer's is a 404 not_found.
type saveRequest struct {
	Method       string          `json:"method"`
	Token        string          `json:"token"`
	Replaces     uint64          `json:"replaces"`
	Autopay      *autopayRequest `json:"autopay"`
	Subscription uint64          `json:"subscription"`
}

// choice is what r saves, sent from the address from, which a card declined
// counts against.
func (r saveRequest) choice(from string) paysvc.MethodChoice {
	return paysvc.MethodChoice{
		Method: r.Method, Token: r.Token, Replaces: r.Replaces, From: from, Autopay: r.Autopay.choice(from),
		Subscription: r.Subscription,
	}
}

// setupRequest is the saved method the card the bank approved takes the
// place of, 0 for none, and what the customer agreed to for autopay, as the
// page asked for them before the bank's window. A PayPal account takes
// neither.
type setupRequest struct {
	Replaces uint64          `json:"replaces"`
	Autopay  *autopayRequest `json:"autopay"`
}

// autopayRequest is what a customer agrees to for autopay: the day it
// charges each invoice (charge_on, "issued" or "due"; not asked while
// Settings fixes one) and the words they were shown (words).
type autopayRequest struct {
	ChargeOn string `json:"charge_on"`
	Words    string `json:"words"`
}

// choice is what r agrees to, from the address from; nil for none.
func (r *autopayRequest) choice(from string) *paysvc.AutopayChoice {
	if r == nil {
		return nil
	}
	return &paysvc.AutopayChoice{ChargeOn: r.ChargeOn, Words: r.Words, From: from}
}
