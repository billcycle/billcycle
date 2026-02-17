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

// Package links is the site's side of an invoice's link: the invoice it
// opens, without signing in, and its PDF; and a fresh link emailed in place
// of one that has run out.
//
// The link is the credential. It opens its one invoice and nothing else of
// the customer's account, and what it shows is what the invoice said when it
// was sent. A link that opens nothing is a 404, whether it never did or its
// invoice is no longer there; one that has run out is a 410 saying which
// invoice it opened, when it stopped, and where a fresh one would go, masked.
package links

import (
	"github.com/billcycle/billcycle/api/v1/sheet"
	invsvc "github.com/billcycle/billcycle/services/invoices"
)

// Handler serves the links.
type Handler struct {
	invoices *invsvc.Service
}

// NewHandler returns the handler.
func NewHandler(inv *invsvc.Service) *Handler {
	return &Handler{invoices: inv}
}

// openedResponse is an invoice as its link shows it: what the sheet prints,
// and where it stands on Today, the business's day: due, overdue or void.
// The amounts are in minor units of Currency. Its lines name no product,
// which is the business's own word for what it sells.
type openedResponse struct {
	Number    string       `json:"number"`
	Status    string       `json:"status"`
	Today     string       `json:"today"`
	Title     string       `json:"title"`
	IssuedOn  string       `json:"issued_on"`
	TermsDays int          `json:"terms_days"`
	DueOn     string       `json:"due_on"`
	Currency  string       `json:"currency"`
	Note      string       `json:"note"`
	TermsText string       `json:"terms_text"`
	Lines     []sheet.Line `json:"lines"`
	Taxes     []sheet.Tax  `json:"taxes"`
	Subtotal  int64        `json:"subtotal"`
	TaxTotal  int64        `json:"tax_total"`
	Total     int64        `json:"total"`
	SentAs    sheet.SentAs `json:"sent_as"`
}

func newOpenedResponse(o *invsvc.Opened, today string) openedResponse {
	inv := o.Invoice
	return openedResponse{
		Number: *inv.Number, Status: inv.Standing(today), Today: today, Title: inv.Title, IssuedOn: inv.IssuedOn,
		TermsDays: inv.TermsDays, DueOn: inv.DueOn, Currency: inv.Currency, Note: inv.Note, TermsText: inv.TermsText,
		Lines: sheet.Lines(o.Lines, nil), Taxes: sheet.Taxes(o.Taxes), Subtotal: inv.Subtotal, TaxTotal: inv.TaxTotal,
		Total: inv.Total, SentAs: sheet.NewSentAs(inv.SentAs),
	}
}

// renewedResponse says where the fresh link went: the address the old one
// was sent to, masked (d•••a@example.com), as the page says it.
type renewedResponse struct {
	SentTo string `json:"sent_to"`
}
