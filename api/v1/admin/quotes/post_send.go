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

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/staff"
)

// postSend sends the quote numbered :number, each address emailed a link
// that opens it: a draft for the first time; one waiting on its customer
// again, changed as the editor has it or not; and one that ran out with a new
// last day. Approving a quote bills its customer, so what the link emailed to
// an address that is nobody's of theirs does depends on whether whoever sends
// it may. It is the quote's page that answers, with the link staff copy and
// Where it stands.
func (h *Handler) postSend(c *gin.Context) {
	var req emailRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	in := req.input()
	in.Bills = p.Can(staff.SendInvoices)
	ctx := c.Request.Context()
	o, err := h.quotes.Send(ctx, p.Actor(), c.Param("number"), in)
	if err != nil {
		response.Fail(c, err)
		return
	}
	page, err := h.quotes.Page(ctx, o.Quote.Number)
	if err != nil {
		response.Fail(c, err)
		return
	}
	h.page(c, page)
}
