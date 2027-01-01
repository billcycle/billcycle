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

package links

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// getLinkReceipt is the receipt of the payment numbered :number, as its PDF,
// when it paid the invoice the link token opens, which is the one invoice it
// names; any other is not found. ?download=1 saves it rather than opening it.
func (h *Handler) getLinkReceipt(c *gin.Context) {
	ctx := c.Request.Context()
	p, err := h.invoices.Payer(ctx, c.Param("token"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	f, err := h.payments.InvoiceReceipt(ctx, p.Customer, p.Invoice.ID, c.Param("number"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.File(c, "application/pdf", f.Name, f.Data, c.Query("download") == "1")
}
