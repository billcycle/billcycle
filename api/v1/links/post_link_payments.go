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

// postLinkPayments pays the invoice the link token opens, online, by the
// card the provider's field gave, and answers what came of it. Whoever holds
// the link pays as the customer, by the name the link was sent to.
func (h *Handler) postLinkPayments(c *gin.Context) {
	var req payRequest
	if !response.Bind(c, &req) {
		return
	}
	ctx := c.Request.Context()
	p, err := h.invoices.Payer(ctx, c.Param("token"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	out, err := h.payments.PayOnline(ctx, p.By, p.Customer, req.choice(p, c.ClientIP()))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, newTriedResponse(out))
}
