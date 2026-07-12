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

// putVoid voids the sent invoice with the number, for the reason given, once
// its number is typed to confirm it, and answers with the invoice as its page
// shows it. A void invoice keeps its number and is owed nothing; voiding it
// again is a 409, and voiding is never undone.
func (h *Handler) putVoid(c *gin.Context) {
	var req voidRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	s, err := h.invoices.Void(c.Request.Context(), p.Actor(), c.Param("number"), req.Reason, req.Confirm)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newSentResponse(c.Request.Context(), s, h.invoices.Today(), h.logos))
}
