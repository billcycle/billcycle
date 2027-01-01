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

	"github.com/billcycle/billcycle/middlewares/response"
	invsvc "github.com/billcycle/billcycle/services/invoices"
)

// getInvoices lists the invoices, the sent ones first and then the drafts,
// each the latest dated first, or on the Overdue tab the longest overdue
// first. status is draft, due, overdue or void, or left out for every
// invoice; customer is a customer's slug; made is subscription for only the
// invoices subscriptions made; q is found in the number, what the invoice is
// for or the customer's name, or is its total;
// when is this-year (the default), last-30-days, last-quarter, last-year or
// any-time. With the page come the tabs' counts, which follow
// every filter but the status, the customers the Customer filter offers, and
// what every open invoice comes to, whatever the filters.
func (h *Handler) getInvoices(c *gin.Context) {
	limit, offset := response.PageParams(c)
	ctx := c.Request.Context()
	o := invsvc.ListOptions{
		Status: c.Query("status"), Customer: c.Query("customer"), Query: c.Query("q"), When: c.Query("when"),
		Made: c.Query("made"), Limit: limit, Offset: offset,
	}
	list, total, err := h.invoices.List(ctx, o)
	if err != nil {
		response.Fail(c, err)
		return
	}
	counts, err := h.invoices.Counts(ctx, o)
	if err != nil {
		response.Fail(c, err)
		return
	}
	with, err := h.invoices.Customers(ctx)
	if err != nil {
		response.Fail(c, err)
		return
	}
	outstanding, err := h.invoices.Outstanding(ctx)
	if err != nil {
		response.Fail(c, err)
		return
	}
	today := h.invoices.Today()
	items := make([]listedResponse, 0, len(list))
	for i := range list {
		items = append(items, newListedResponse(response.Locale(c), &list[i], today, h.invoices.Local))
	}
	response.OK(c, invoicesResponse{
		Page: response.Page[listedResponse]{Items: items, Total: total, Limit: limit, Offset: offset},
		Counts: countsResponse{
			All: counts.All, Draft: counts.Draft, Due: counts.Due, Overdue: counts.Overdue, Paid: counts.Paid, Void: counts.Void,
			ThisYear: counts.ThisYear,
		},
		Customers:   customersOf(with),
		Today:       today,
		Outstanding: owedOf(outstanding),
	})
}
