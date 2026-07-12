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
)

// postReminder reminds the customer of the quote numbered :number now, with
// the reminder its last week brings, to each address it was last sent to. A
// quote that is not waiting on its customer, or has run out, is a 409. It is
// the quote's page that answers.
func (h *Handler) postReminder(c *gin.Context) {
	p, _ := middlewares.Staff(c)
	ctx := c.Request.Context()
	o, err := h.quotes.Remind(ctx, p.Actor(), c.Param("number"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	page, err := h.quotes.Page(ctx, o.Quote.Number)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newPageResponse(c.Request.Context(), page, h.quotes.Today(), h.quotes.SentOn(page.Quote), h.logos))
}
