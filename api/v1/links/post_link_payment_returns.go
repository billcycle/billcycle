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

// postLinkPaymentReturns asks again what came of the payment with
// :reference made by the link token: once whoever pays is back from
// approving it with their bank, or from PayPal's page, or while the provider
// was still working on it. It answers as paying does. Only a try at paying
// the link's own invoice is found, so the link finishes nothing the customer
// started anywhere else.
func (h *Handler) postLinkPaymentReturns(c *gin.Context) {
	ctx := c.Request.Context()
	p, err := h.invoices.Payer(ctx, c.Param("token"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	out, err := h.payments.ReturnedFor(ctx, p.By, p.Customer, p.Invoice.ID, c.Param("reference"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newTriedResponse(out))
}
