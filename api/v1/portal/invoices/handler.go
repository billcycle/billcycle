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
	"time"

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
// opens it, and the day it was sent, where the business is.
type invoiceResponse struct {
	sheet.Invoice
	SentOn string `json:"sent_on"`
}

func newInvoiceResponse(p *invsvc.PortalInvoice, today string, zone *time.Location) invoiceResponse {
	return invoiceResponse{Invoice: sheet.NewInvoice(&p.Opened, today, zone), SentOn: p.SentOn}
}
