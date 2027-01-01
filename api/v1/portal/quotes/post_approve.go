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

package quotes

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/api/v1/sheet"
	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// postApprove approves the signed-in customer's quote numbered :number, as
// the person signed in signed it with the name they typed, and starts what
// approving it starts. Staff viewing as the customer cannot: their route
// group refuses them. It answers with the quote as the page then shows it.
func (h *Handler) postApprove(c *gin.Context) {
	var req answerRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Customer(c)
	o, err := h.quotes.ApproveTheirs(c.Request.Context(), p.Customer.ID, c.Param("number"), p.Actor(), req.answer(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	today := h.quotes.Today()
	quote := sheet.NewTheirQuote(c.Request.Context(), o, today, h.quotes.SentOn(o.Quote), h.logos)
	response.OK(c, quoteResponse{TheirQuote: quote, Today: today})
}
