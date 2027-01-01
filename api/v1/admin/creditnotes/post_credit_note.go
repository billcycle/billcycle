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

// postCreditNote issues a credit note, numbered as it is, and answers with
// its page: applied at once to the invoice it is for, or kept as the
// customer's account credit, and emailed when asked; never refunded, which
// postRefundedCreditNote does. What cannot be issued is refused with 422,
// naming the field.
func (h *Handler) postCreditNote(c *gin.Context) {
	var req creditNoteRequest
	if !response.Bind(c, &req) {
		return
	}
	in := req.input()
	in.Refund = false
	p, _ := middlewares.Staff(c)
	o, err := h.notes.Issue(c.Request.Context(), p.Actor(), in)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, newCreditNoteResponse(o))
}
