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

// postDraftSend sends the draft: it is worked out again as the rules stand,
// takes the next number and is kept as it is sent, and each address is
// emailed a link that opens it. The answer is the invoice as its page shows
// it, which the editor goes on to. A draft with no lines, or to a customer
// who is archived, is refused; one sent already is a 409, and so is one
// whose email was written for a number it would no longer be given.
func (h *Handler) postDraftSend(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	var req draftEmailRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	s, err := h.invoices.Send(c.Request.Context(), p.Actor(), id, req.input())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newSentResponse(c.Request.Context(), s, h.invoices.Today(), h.logos))
}
