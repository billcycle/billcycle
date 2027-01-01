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

package payments

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
	paysvc "github.com/billcycle/billcycle/services/payments"
)

// getPayments lists the payments, the latest received first. show is pending
// for the bank payments still clearing, however long ago each started, as
// the Clearing tab lists them, or left out for every payment; q is found in
// the number, the reference or the customer's name, or is the amount; method
// is one way they came; provider is the payment provider they came through,
// or by-hand for those staff recorded; when is this-year (the default),
// last-30-days, last-quarter or any-time; customer is the address name of the
// customer whose payments they are, as their page lists them. With the page
// come this year's figures, how many of its payments autopay made and how
// many were recorded, its processing fees and what the providers kept of it
// among them, the last 30 days', what is clearing, how many refunds
// there have been, and how many of autopay's tries the bank declined,
// whatever the filters but whose payments they are, and the server's payment
// providers, which the Provider filter offers.
func (h *Handler) getPayments(c *gin.Context) {
	limit, offset := response.PageParams(c)
	ctx := c.Request.Context()
	customer := c.Query("customer")
	list, total, err := h.payments.List(ctx, paysvc.ListOptions{
		Show: c.Query("show"), Query: c.Query("q"), Method: c.Query("method"), Provider: c.Query("provider"),
		When: c.Query("when"), Customer: customer, Limit: limit, Offset: offset,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	figures, err := h.payments.Figures(ctx, customer)
	if err != nil {
		response.Fail(c, err)
		return
	}
	items := make([]listedResponse, 0, len(list))
	for i := range list {
		items = append(items, newListedResponse(response.Locale(c), &list[i].Payment, &list[i].Customer, list[i].Failure))
	}
	response.OK(c, paymentsResponse{
		Page:     response.Page[listedResponse]{Items: items, Total: total, Limit: limit, Offset: offset},
		ThisYear: figures.ThisYear, ThisYearAutopay: figures.ThisYearAutopay, ThisYearByHand: figures.ThisYearByHand,
		Paid: sums(figures.Paid), Fees: sums(figures.Fees),
		FeesBy: newMethodSums(figures.FeesBy), Kept: sums(figures.Kept), KeptBy: newProviderSums(figures.KeptBy),
		Providers: h.payments.ProviderNames(), Collected: sums(figures.Collected),
		CollectedCount: figures.CollectedCount, Clearing: sums(figures.Clearing), ClearingCount: figures.ClearingCount,
		Refunds: figures.Refunds, Failed: figures.Failed,
	})
}
