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

// getPayments lists the payments, the latest received first. q is found in
// the number, the reference or the customer's name, or is the amount; method
// is one way they came; when is this-year (the default), last-30-days,
// last-quarter or any-time. With the page come this year's count and the
// last 30 days' figures, whatever the filters.
func (h *Handler) getPayments(c *gin.Context) {
	limit, offset := response.PageParams(c)
	ctx := c.Request.Context()
	list, total, err := h.payments.List(ctx, paysvc.ListOptions{
		Query: c.Query("q"), Method: c.Query("method"), When: c.Query("when"), Limit: limit, Offset: offset,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	figures, err := h.payments.Figures(ctx)
	if err != nil {
		response.Fail(c, err)
		return
	}
	items := make([]listedResponse, 0, len(list))
	for i := range list {
		items = append(items, newListedResponse(&list[i].Payment, &list[i].Customer))
	}
	collected := make([]sumResponse, 0, len(figures.Collected))
	for _, s := range figures.Collected {
		collected = append(collected, sumResponse{Currency: s.Currency, Amount: s.Amount})
	}
	response.OK(c, paymentsResponse{
		Page:     response.Page[listedResponse]{Items: items, Total: total, Limit: limit, Offset: offset},
		ThisYear: figures.ThisYear, Collected: collected, CollectedCount: figures.CollectedCount,
	})
}
