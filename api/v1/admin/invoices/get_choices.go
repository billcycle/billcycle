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

package invoices

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/api/v1/sheet"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
)

// getChoices is what the editor offers and the sheet prints, as the settings
// stand: a member of staff who writes invoices may not be one who reads the
// settings.
func (h *Handler) getChoices(c *gin.Context) {
	ctx := c.Request.Context()
	next, err := h.counters.NextNumber(ctx, models.CounterInvoice)
	if err != nil {
		response.Fail(c, err)
		return
	}
	billable, err := h.invoices.Billable(ctx)
	if err != nil {
		response.Fail(c, err)
		return
	}
	ch := h.invoices.Choices()
	b := ch.Business
	response.OK(c, choicesResponse{
		Today: ch.Today, TimeZone: b.TimeZone, NextNumber: next, Currency: ch.Currency, Terms: ch.Terms, TermsDays: ch.TermsDays, TaxBy: ch.TaxBy,
		ShowRates: ch.ShowRates, TaxHeading: ch.TaxHeading, Note: ch.Note,
		Business: sheet.Business{
			Name: b.BusinessName, LegalName: b.LegalName, Address: b.Address, TaxNumber: b.TaxNumber,
			Email: b.BillingEmail, Phone: b.Phone, Website: b.Website, DateFormat: b.DateFormat,
			Logo: h.logos.LogoNow(ctx),
		},
		Paying:        sheet.NewPaying(ch.Paying),
		BankCurrency:  ch.BankCurrency,
		PayPalRefuses: ch.PayPalRefuses,
		Least:         ch.Least,
		Customers:     customersOf(billable),
		LateFee:       sheet.NewLateFeeRule(ch.LateFee),
	})
}

// customersOf are customers as a list of them names each.
func customersOf(cs []models.Customer) []customerResponse {
	out := make([]customerResponse, 0, len(cs))
	for _, x := range cs {
		out = append(out, customerResponse{Slug: x.Slug, Name: x.Name})
	}
	return out
}
