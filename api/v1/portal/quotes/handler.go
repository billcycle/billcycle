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

// Package quotes is a signed-in customer's own quotes in the portal: those
// waiting for them, and the earlier ones, as Quotes lists them, with how
// many are waiting, which the side nav counts; and one as its page shows it,
// with its PDF.
//
// A quote is the customer's only once it was sent to them; any other number
// is not found, whoever's it is, so that a customer learns nothing of any
// quote but their own.
package quotes

import (
	"github.com/billcycle/billcycle/api/v1/sheet"
	"github.com/billcycle/billcycle/models"
	qsvc "github.com/billcycle/billcycle/services/quotes"
)

// Handler serves a customer's quotes.
type Handler struct {
	quotes *qsvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *qsvc.Service) *Handler {
	return &Handler{quotes: s}
}

// listedResponse is a quote as Quotes lists it: where it stands today, as
// the tabs of admin name it (pending, approved, declined or expired); what it
// is for; the day it was last sent and the last day it can be approved, as
// 2026-12-31; what it comes to once, with tax, and every month, before
// tax, in minor units of its currency; and the deposit approving it
// invoices, its percent and what that comes to, both 0 when it asks for
// none.
type listedResponse struct {
	Number         string `json:"number"`
	Status         string `json:"status"`
	Title          string `json:"title"`
	SentOn         string `json:"sent_on"`
	ValidUntil     string `json:"valid_until"`
	Currency       string `json:"currency"`
	Total          int64  `json:"total"`
	MonthlyTotal   int64  `json:"monthly_total"`
	DepositPercent int    `json:"deposit_percent"`
	Deposit        int64  `json:"deposit"`
}

func (h *Handler) listed(qs []models.Quote, today string) []listedResponse {
	out := make([]listedResponse, 0, len(qs))
	for _, q := range qs {
		out = append(out, listedResponse{
			Number: q.Number, Status: q.Standing(today), Title: q.Title, SentOn: h.quotes.SentOn(q),
			ValidUntil: q.ValidUntil, Currency: q.Currency, Total: q.Total, MonthlyTotal: q.MonthlyTotal,
			DepositPercent: q.DepositPercent, Deposit: q.Deposit,
		})
	}
	return out
}

// quotesResponse is Quotes: those waiting for the customer, the soonest to
// run out first, and the earlier ones, the last sent first, on today, the
// business's day as 2026-12-31.
type quotesResponse struct {
	Waiting []listedResponse `json:"waiting"`
	Earlier []listedResponse `json:"earlier"`
	Today   string           `json:"today"`
}

// waitingResponse is how many quotes wait for the customer.
type waitingResponse struct {
	Count int64 `json:"count"`
}

// quoteResponse is a quote as its page shows it, on today.
type quoteResponse struct {
	sheet.Quote
	Today string `json:"today"`
}
