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

// getLink is the invoice the link token opens, recording that it was opened,
// with what paid it and what can be paid of it online.
func (h *Handler) getLink(c *gin.Context) {
	o, err := h.invoices.Open(c.Request.Context(), c.Param("token"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newLinkResponse(c.Request.Context(), o, h.invoices.Today(),
		h.payments.ToPayInvoice(o.Invoice, o.Customer), h.logos))
}
