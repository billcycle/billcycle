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

package subscriptions

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
)

// getSubscription is one of the signed-in customer's subscriptions, as its
// page shows it: with the invoice its next run will make, line by line, and
// the latest invoices it sent them. Anybody else's is not found.
func (h *Handler) getSubscription(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	p, _ := middlewares.Customer(c)
	h.page(c, p.Customer, id)
}

// page answers with customer's subscription with id as its page shows it,
// which is how one is read, and how a cancellation or keeping it answers:
// with the page as it left it.
func (h *Handler) page(c *gin.Context, customer models.Customer, id uint64) {
	one, err := h.subscriptions.PortalOne(c.Request.Context(), customer, id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	today := h.subscriptions.Today()
	out := pageResponse{
		subscriptionResponse: newSubscriptionResponse(one.Portal), Invoices: make([]invoiceResponse, 0, len(one.Latest)),
		ThisYear: one.ThisYear, Today: today,
	}
	for _, inv := range one.Latest {
		out.Invoices = append(out.Invoices, newInvoiceResponse(inv, one.PaidWith, today))
	}
	response.OK(c, out)
}
