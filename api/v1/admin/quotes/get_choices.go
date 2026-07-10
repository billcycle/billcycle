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

package quotes

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/api/v1/sheet"
	"github.com/billcycle/billcycle/middlewares/response"
)

// getChoices is what the editor offers and the sheet prints, as the settings
// stand: a member of staff who writes quotes may not be one who reads the
// settings.
func (h *Handler) getChoices(c *gin.Context) {
	ch, err := h.quotes.Choices(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	b := ch.Business
	out := choicesResponse{
		Today: ch.Today, Days: ch.Days, NextNumber: ch.Next, Currency: ch.Currency, TaxBy: ch.TaxBy,
		ShowRates: ch.ShowRates, Deposit: ch.Deposit,
		Business: sheet.Business{
			Name: b.BusinessName, LegalName: b.LegalName, Address: b.Address, TaxNumber: b.TaxNumber,
			Email: b.BillingEmail, Phone: b.Phone, Website: b.Website, DateFormat: b.DateFormat,
			Logo: h.logos.LogoNow(c.Request.Context()),
		},
		Customers: make([]customerResponse, 0, len(ch.Customers)),
		Preparers: make([]personResponse, 0, len(ch.Preparers)),
	}
	for _, x := range ch.Customers {
		out.Customers = append(out.Customers, customerResponse{Slug: x.Slug, Name: x.Name})
	}
	for _, p := range ch.Preparers {
		out.Preparers = append(out.Preparers, personResponse{ID: p.ID, Name: p.Name})
	}
	response.OK(c, out)
}
