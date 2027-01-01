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

package customers

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
	custsvc "github.com/billcycle/billcycle/services/customers"
)

// getCustomers lists the customers, each with what they owe, the
// subscription the list shows for them and their autopay, with the invoice
// it is retrying for them. status is owing, overdue, autopay or archived for
// those tabs, or left out for the customers on the lists; q is found in the
// name, the contact or the email; portal is visited, invited or never, how
// far their contacts have come into the portal; autopay is on or off,
// whether their autopay charges; sort is name, balance or newest, left out
// for the tab's own (by balance on Owing and Overdue, by name on the
// others). With the page come each tab's count, what the customers on the
// lists owe, and what those the list holds owe.
func (h *Handler) getCustomers(c *gin.Context) {
	limit, offset := response.PageParams(c)
	ctx := c.Request.Context()
	o := custsvc.ListOptions{
		Status: c.Query("status"), Query: c.Query("q"), Portal: c.Query("portal"), Autopay: c.Query("autopay"),
		Sort: c.Query("sort"), Limit: limit, Offset: offset,
	}
	list, total, err := h.customers.List(ctx, o)
	if err != nil {
		response.Fail(c, err)
		return
	}
	counts, err := h.customers.Counts(ctx)
	if err != nil {
		response.Fail(c, err)
		return
	}
	balances, err := h.customers.Balances(ctx, list)
	if err != nil {
		response.Fail(c, err)
		return
	}
	all, err := h.customers.Owed(ctx, custsvc.ListOptions{})
	if err != nil {
		response.Fail(c, err)
		return
	}
	listed, err := h.customers.Owed(ctx, o)
	if err != nil {
		response.Fail(c, err)
		return
	}
	ids := make([]uint64, 0, len(list))
	for _, cust := range list {
		ids = append(ids, cust.ID)
	}
	shown, err := h.subscriptions.OfCustomers(ctx, ids)
	if err != nil {
		response.Fail(c, err)
		return
	}
	members, err := h.customers.Members(ctx, ids...)
	if err != nil {
		response.Fail(c, err)
		return
	}
	methods, err := h.payments.AutopayMethods(ctx, list...)
	if err != nil {
		response.Fail(c, err)
		return
	}
	retrying, err := h.customers.AutopayRetrying(ctx, methods)
	if err != nil {
		response.Fail(c, err)
		return
	}
	today := h.invoices.Today()
	items := make([]listedResponse, 0, len(list))
	for i := range list {
		cust := &list[i]
		item := newListedResponse(cust, balances[cust.ID], members[cust.ID])
		if s, ok := shown[cust.ID]; ok {
			item.Subscription = newListedSubscriptionResponse(s)
		}
		var m *models.PaymentMethod
		if found, ok := methods[cust.ID]; ok {
			m = &found
		}
		var r *custsvc.Retrying
		if found, ok := retrying[cust.ID]; ok {
			r = &found
		}
		item.Autopay = newListedAutopayResponse(cust, m, r, today)
		items = append(items, item)
	}
	response.OK(c, customersResponse{
		Page: response.Page[listedResponse]{Items: items, Total: total, Limit: limit, Offset: offset},
		Counts: countsResponse{
			All: counts.All, Owing: counts.Owing, Overdue: counts.Overdue, Autopay: counts.Autopay,
			Archived: counts.Archived,
		},
		Owed: owedTotalsResponse{All: owedOf(all), Listed: owedOf(listed)},
	})
}
