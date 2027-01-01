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

package creditnotes

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// postRefundedCreditNote issues a credit note as postCreditNote does, and
// refunds all of it at once through the payment of the customer's a refund
// goes back through, and answers with its page. One with nothing to refund
// through, or for more than can go back, is refused with 422, naming the
// field; one the payment provider refuses to give back is not issued.
func (h *Handler) postRefundedCreditNote(c *gin.Context) {
	var req creditNoteRequest
	if !response.Bind(c, &req) {
		return
	}
	in := req.input()
	in.Refund = true
	p, _ := middlewares.Staff(c)
	o, err := h.notes.Issue(c.Request.Context(), p.Actor(), in)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, newCreditNoteResponse(o))
}
