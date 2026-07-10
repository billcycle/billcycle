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

package quotelinks

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/api/v1/sheet"
	"github.com/billcycle/billcycle/middlewares/response"
)

// postApprove approves the quote the link :token opens, for whoever holds
// the link, signed with the name they typed, and starts what approving it
// starts. It answers with the quote as the page then shows it.
func (h *Handler) postApprove(c *gin.Context) {
	var req answerRequest
	if !response.Bind(c, &req) {
		return
	}
	o, err := h.quotes.ApproveByLink(c.Request.Context(), c.Param("token"), req.answer(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	today := h.quotes.Today()
	quote := sheet.NewTheirQuote(c.Request.Context(), o, today, h.quotes.SentOn(o.Quote), h.logos)
	response.OK(c, linkResponse{TheirQuote: quote, Today: today})
}
