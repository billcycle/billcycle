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

// Package autopay is a signed-in customer's autopay: the saved card, bank
// account or PayPal account that pays their subscriptions' invoices by
// itself, the day it charges, and the words they agreed to.
package autopay

import (
	"time"

	"github.com/billcycle/billcycle/models"
	paysvc "github.com/billcycle/billcycle/services/payments"
)

// Handler serves autopay.
type Handler struct {
	payments *paysvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *paysvc.Service) *Handler {
	return &Handler{payments: s}
}

// autopayResponse is the customer's autopay: its status (on, paused or off);
// the method it charges, null while off or paused; the day it charges each
// invoice (issued or due), and whether Settings fixes it for everyone
// (fixed) rather than the customer choosing; the agreement in force, null
// while off or paused; the saved methods it may charge; what a new one is
// saved with, as Payment methods saves one (ready, provider,
// publishable_key, currency, the ways one can be saved for autopay, "paypal"
// among them while a PayPal account can be, the card fee and PayPal's, and
// whether the customer's processing fees are waived, fees_off, when nothing
// is said of fees, not even that a way has none); and the words the
// customer agrees to, by the method (a saved one's ID, or card,
// bank_account, paypal or either for one being saved) and by the day. How
// autopay works, as the portal tells it: how many days before each charge
// the customer is emailed (email_before, 0 while they are not), the days
// after a declined first try that it is tried again (retries, empty for one
// try), and whether they are emailed when a try is declined (email_failed).
// While it is paused, gave_up and left_out say why: gave_up is the number of
// the invoice whose last try was declined, when that paused it; left_out
// what keeps autopay from the method they chose, which stays saved, when
// that pauses it: its kind, which the business leaves out (bank_account or
// paypal), or that it can't pay the currency they are billed in (currency).
// Both are "" when the method it charged was taken away, and while autopay
// is on or off.
type autopayResponse struct {
	Status         string                       `json:"status"`
	Method         *methodResponse              `json:"method"`
	ChargeOn       string                       `json:"charge_on"`
	Fixed          bool                         `json:"fixed"`
	Agreement      *agreementResponse           `json:"agreement"`
	Methods        []methodResponse             `json:"methods"`
	Ready          bool                         `json:"ready"`
	Provider       string                       `json:"provider"`
	PublishableKey string                       `json:"publishable_key"`
	Currency       string                       `json:"currency"`
	Kinds          []string                     `json:"kinds"`
	CardFee        feeResponse                  `json:"card_fee"`
	PayPalFee      feeResponse                  `json:"paypal_fee"`
	FeesOff        bool                         `json:"fees_off"`
	Words          map[string]map[string]string `json:"words"`
	EmailBefore    int                          `json:"email_before"`
	Retries        []int                        `json:"retries"`
	EmailFailed    bool                         `json:"email_failed"`
	GaveUp         string                       `json:"gave_up"`
	LeftOut        string                       `json:"left_out"`
}

// methodResponse is a saved method, as Payment methods shows it: a PayPal
// account by its address (email), "" for a card or bank account.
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

// agreementResponse is what the customer agreed to: the words, word for word,
// paragraphs separated by a blank line; the method as it was shown; the day;
// who agreed, how (portal, or support_code) and when.
type agreementResponse struct {
	Words    string    `json:"words"`
	Method   string    `json:"method"`
	ChargeOn string    `json:"charge_on"`
	AgreedBy string    `json:"agreed_by"`
	How      string    `json:"how"`
	AgreedAt time.Time `json:"agreed_at"`
}

// feeResponse is a fee, the card's or PayPal's: a percent of what is paid, to
// two decimal places, and a fixed amount in minor units, both 0 while there is
// none.
type feeResponse struct {
	Percent float64 `json:"percent"`
	Fixed   int64   `json:"fixed"`
}

func newAutopayResponse(a *paysvc.Autopay) autopayResponse {
	out := autopayResponse{
		Status: a.Status, ChargeOn: a.ChargeOn, Fixed: a.Fixed, Methods: make([]methodResponse, 0, len(a.Methods)),
		Ready: a.Offer.Ready, Provider: a.Offer.Provider, PublishableKey: a.Offer.PublishableKey,
		Currency: a.Offer.Currency, Kinds: a.Offer.Methods,
		CardFee:   feeResponse{Percent: a.Offer.FeePercent, Fixed: a.Offer.FeeFixed},
		PayPalFee: feeResponse{Percent: a.Offer.PayPalFeePercent, Fixed: a.Offer.PayPalFeeFixed},
		FeesOff:   a.Offer.FeesOff, Words: a.Words,
		EmailBefore: a.EmailBefore, Retries: a.Retries, EmailFailed: a.EmailFailed, GaveUp: a.GaveUp,
		LeftOut: a.LeftOut,
	}
	if a.Method != nil {
		m := newMethodResponse(*a.Method)
		out.Method = &m
	}
	for _, m := range a.Methods {
		out.Methods = append(out.Methods, newMethodResponse(m))
	}
	if g := a.Agreement; g != nil {
		out.Agreement = &agreementResponse{
			Words: g.Words, Method: g.Method, ChargeOn: g.ChargeOn, AgreedBy: g.AgreedBy, How: g.How,
			AgreedAt: g.AgreedAt,
		}
	}
	return out
}

func newMethodResponse(m models.PaymentMethod) methodResponse {
	return methodResponse{
		ID: m.ID, Method: m.Kind, Brand: m.CardBrand, Bank: m.BankName, Last4: m.Last4, ExpMonth: m.ExpMonth,
		ExpYear: m.ExpYear, Email: m.PayerEmail, SavedAt: m.CreatedAt,
	}
}

// agreeRequest is what the customer agrees to: autopay charging their saved
// method (method_id) on the day each invoice is issued or on its due date
// (charge_on; not asked while Settings fixes the day), in the words they were
// shown (words). Words that are no longer the business's are refused as 409
// words_changed, whose details carry the words as they are now (words).
type agreeRequest struct {
	MethodID uint64 `json:"method_id"`
	ChargeOn string `json:"charge_on"`
	Words    string `json:"words"`
}
