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

package invoices

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// postInvoiceSend emails the sent invoice with the number again, to the
// addresses the window says, each with a link of its own, and answers with
// the invoice as its page shows it. The invoice stays as it was sent; a void
// one is not sent again, which is a 409.
func (h *Handler) postInvoiceSend(c *gin.Context) {
	var req emailRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	s, err := h.invoices.SendAgain(c.Request.Context(), p.Actor(), c.Param("number"), req.input())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newSentResponse(c.Request.Context(), s, h.invoices.Today(), h.logos))
}
