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

// Package overview is where a signed-in customer stands, for the portal's
// overview and the account card beside every portal page.
package overview

import (
	"github.com/billcycle/billcycle/services/invoices"
)

// Handler serves the portal's overview.
type Handler struct {
	invoices *invoices.Service
}

// NewHandler returns the handler.
func NewHandler(s *invoices.Service) *Handler {
	return &Handler{invoices: s}
}

// owedResponse is what open invoices come to in one currency, in its minor
// units.
type owedResponse struct {
	Currency string `json:"currency"`
	Total    int64  `json:"total"`
}

// openResponse is an open invoice as the overview lists it under To pay:
// Total is what it came to, and Balance what is left to pay of it once
// payments have paid some. Clearing is what of Balance bank payments still
// clearing bring, which the invoice still owes until the bank answers.
type openResponse struct {
	Number   string `json:"number"`
	Title    string `json:"title"`
	IssuedOn string `json:"issued_on"`
	DueOn    string `json:"due_on"`
	Currency string `json:"currency"`
	Total    int64  `json:"total"`
	Balance  int64  `json:"balance"`
	Clearing int64  `json:"clearing"`
}

// stepResponse is the balance at the end of a day it moved.
type stepResponse struct {
	On      string `json:"on"`
	Balance int64  `json:"balance"`
}

// historyResponse is the balance over the last year, in the customer's own
// currency: what it was as the year began, and each day it moved since.
type historyResponse struct {
	From    string         `json:"from"`
	To      string         `json:"to"`
	Opening int64          `json:"opening"`
	Steps   []stepResponse `json:"steps"`
}

// overviewResponse is where the customer stands. Today is the business's
// day, which says what is late and how long until the next is due. Owed is
// empty when nothing is owed, and the balance is then nothing in Currency.
// NextDue and OverdueSince are "" when there is none. Invoiced is whether
// they have been sent an invoice, which a customer new to the portal has not.
type overviewResponse struct {
	Today        string          `json:"today"`
	Currency     string          `json:"currency"`
	Owed         []owedResponse  `json:"owed"`
	Open         []openResponse  `json:"open"`
	NextDue      string          `json:"next_due"`
	OverdueSince string          `json:"overdue_since"`
	Overdue      int             `json:"overdue"`
	Invoiced     bool            `json:"invoiced"`
	History      historyResponse `json:"history"`
}

// newOverviewResponse maps where a customer stands. Every open invoice was
// sent, so has its number.
func newOverviewResponse(a *invoices.Account) overviewResponse {
	out := overviewResponse{
		Today: a.Today, Currency: a.Currency, Owed: []owedResponse{}, Open: []openResponse{},
		NextDue: a.NextDue, OverdueSince: a.OverdueSince, Overdue: a.Overdue, Invoiced: a.Invoiced,
		History: historyResponse{From: a.History.From, To: a.History.To, Opening: a.History.Opening, Steps: []stepResponse{}},
	}
	for _, o := range a.Owed {
		out.Owed = append(out.Owed, owedResponse{Currency: o.Currency, Total: o.Total})
	}
	for _, inv := range a.Open {
		out.Open = append(out.Open, openResponse{
			Number: *inv.Number, Title: inv.Title, IssuedOn: inv.IssuedOn, DueOn: inv.DueOn, Currency: inv.Currency,
			Total: inv.Total, Balance: inv.Balance(), Clearing: inv.AmountClearing,
		})
	}
	for _, s := range a.History.Steps {
		out.History.Steps = append(out.History.Steps, stepResponse{On: s.On, Balance: s.Balance})
	}
	return out
}
