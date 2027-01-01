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

	"github.com/billcycle/billcycle/middlewares/response"
	qsvc "github.com/billcycle/billcycle/services/quotes"
)

// getQuotes lists the quotes, the latest dated first, or on the Pending tab
// the soonest to run out first. status is draft, pending, approved, declined
// or expired, or left out for every quote; customer is a customer's slug; q
// is found in the number, what the quote is for or the customer's name, or
// is what it comes to once or every month; when is this-year (the default),
// last-90-days, last-year or any-time. With the page come the tabs' counts,
// which follow every filter but the status, the customers the Customer
// filter offers, and the figures, whatever the filters.
func (h *Handler) getQuotes(c *gin.Context) {
	limit, offset := response.PageParams(c)
	ctx := c.Request.Context()
	o := qsvc.ListOptions{
		Status: c.Query("status"), Customer: c.Query("customer"), Query: c.Query("q"), When: c.Query("when"),
		Limit: limit, Offset: offset,
	}
	list, total, err := h.quotes.List(ctx, o)
	if err != nil {
		response.Fail(c, err)
		return
	}
	counts, err := h.quotes.Counts(ctx, o)
	if err != nil {
		response.Fail(c, err)
		return
	}
	with, err := h.quotes.Customers(ctx)
	if err != nil {
		response.Fail(c, err)
		return
	}
	figures, err := h.quotes.Figures(ctx)
	if err != nil {
		response.Fail(c, err)
		return
	}
	today := h.quotes.Today()
	items := make([]listedResponse, 0, len(list))
	for _, x := range list {
		items = append(items, newListedResponse(x.Quote, x.Customer, today, h.quotes.SentOn(x.Quote)))
	}
	customers := make([]customerResponse, 0, len(with))
	for _, x := range with {
		customers = append(customers, customerResponse{Slug: x.Slug, Name: x.Name})
	}
	out := quotesResponse{
		Page: response.Page[listedResponse]{Items: items, Total: total, Limit: limit, Offset: offset},
		Counts: countsResponse{
			All: counts.All, Draft: counts.Draft, Pending: counts.Pending, Approved: counts.Approved,
			Declined: counts.Declined, Expired: counts.Expired, ThisYear: counts.ThisYear,
		},
		Customers: customers,
		Figures: figuresResponse{
			Waiting: newFigureResponse(figures.Waiting), Approved: newFigureResponse(figures.Approved),
			Decided: figures.Decided, Drafts: figures.Drafts,
		},
		Today: today,
	}
	if n := figures.Newest; n != nil {
		newest := newListedResponse(n.Quote, n.Customer, today, h.quotes.SentOn(n.Quote))
		out.Figures.Newest = &newest
	}
	response.OK(c, out)
}
