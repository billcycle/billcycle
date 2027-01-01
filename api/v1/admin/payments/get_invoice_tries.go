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
)

// getInvoiceTries is where autopay is with the invoice numbered :invoice, as
// its Autopay card and a failed try's page show it: its state and the day it
// charges, each try it made, the next try's day, and how many tries there
// are in all; and what the next try charges, as search's Try now says.
func (h *Handler) getInvoiceTries(c *gin.Context) {
	a, err := h.payments.InvoiceAutopay(c.Request.Context(), c.Param("invoice"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	out := invoiceAutopayResponse{
		Invoice: a.Number, Customer: customerResponse{Slug: a.Customer.Slug, Name: a.Customer.Name},
		State: a.State, On: a.On, Next: a.Next, Of: a.Of, Tries: make([]autopayTryResponse, 0, len(a.Tries)),
		Contact: a.Customer.Contact, Asked: a.Asked, AfterLast: a.AfterLast, Paused: a.Paused, Amount: a.Amount,
		Fee: a.Fee,
	}
	if a.Method != nil {
		m := savedOf(*a.Method)
		out.Method = &m
	}
	for _, t := range a.Tries {
		out.Tries = append(out.Tries, newAutopayTryResponse(t))
	}
	response.OK(c, out)
}
