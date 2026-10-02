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
)

// getAccount says where a customer stands, for their page: what they owe,
// what of it is late and what they were billed this year, the invoices open,
// the soonest due first, their balance over the last year, and the
// subscription the customers list shows for them, chosen as the list chooses
// it (subsvc.OfCustomers), so that their form says the same of it. Everybody
// who sees the customer sees it, as they see the invoices it is made of and
// the list's Subscription column.
func (h *Handler) getAccount(c *gin.Context) {
	ctx := c.Request.Context()
	found, err := h.customers.Get(ctx, c.Param("slug"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	a, err := h.invoices.Account(ctx, *found)
	if err != nil {
		response.Fail(c, err)
		return
	}
	shown, err := h.subscriptions.OfCustomers(ctx, []uint64{found.ID})
	if err != nil {
		response.Fail(c, err)
		return
	}
	out := newAccountResponse(a)
	if s, ok := shown[found.ID]; ok {
		out.Subscription = newListedSubscriptionResponse(s)
	}
	response.OK(c, out)
}
