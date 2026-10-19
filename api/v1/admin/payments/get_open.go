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

// getOpen is the open invoices of the customer whose slug is :customer, the
// soonest due first, for a payment from them to be shared between; the
// number the payment would take; the business's own fields it must hold; and
// the day their next invoice is made, which credit left over comes off.
func (h *Handler) getOpen(c *gin.Context) {
	ctx := c.Request.Context()
	o, err := h.payments.Open(ctx, c.Param("customer"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	next, err := h.subscriptions.NextInvoiceOn(ctx, o.Customer)
	if err != nil {
		response.Fail(c, err)
		return
	}
	out := openResponse{
		Customer: customerResponse{Slug: o.Customer.Slug, Name: o.Customer.Name}, Currency: o.Customer.Currency,
		Invoices: make([]openInvoice, 0, len(o.Invoices)), Next: o.Next, Today: h.payments.Today(),
		SendTo: o.ReceiptsTo, PaymentFields: make([]fieldAskedResponse, 0, len(o.Asked)),
		NextInvoice: next, Portal: o.Portal,
	}
	for _, f := range o.Asked {
		out.PaymentFields = append(out.PaymentFields, fieldAskedResponse{
			Var: f.VarName, Name: f.Name, Kind: f.Kind, Choices: f.Choices, Required: true,
		})
	}
	for _, inv := range o.Invoices {
		out.Invoices = append(out.Invoices, openInvoice{
			Number: *inv.Number, Title: inv.Title, DueOn: inv.DueOn, Currency: inv.Currency, Total: inv.Total,
			Balance: inv.Payable(), LateFees: o.Fees[inv.ID], FeesTotal: inv.AmountFees,
		})
	}
	response.OK(c, out)
}
