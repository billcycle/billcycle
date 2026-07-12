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

// postStart moves the start of what the approved quote numbered :number
// started to a later run of its subscription, as the new work starts later:
// what it bills every month, and what it bills once with it, are billed
// from that run. A run not among those it can move to is a 422 naming "on";
// a quote not approved, one that started no subscription, or one whose
// subscription billed what it started already, is a 409. It is the quote's
// page that answers.
func (h *Handler) postStart(c *gin.Context) {
	var req startRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	page, err := h.quotes.MoveStart(c.Request.Context(), p.Actor(), c.Param("number"), req.On)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newPageResponse(c.Request.Context(), page, h.quotes.Today(), h.quotes.SentOn(page.Quote), h.logos))
}
