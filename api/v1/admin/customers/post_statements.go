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

package customers

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// postStatements emails each of the customers chosen their statement, its
// PDF attached, to every address their invoices go to and in the words of
// its template, from the day given to today. It passes over those sent one
// today already, and answers with how many went and how many were passed
// over.
func (h *Handler) postStatements(c *gin.Context) {
	var req statementsRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	r, err := h.invoices.SendStatements(c.Request.Context(), p.Actor(), req.Customers, req.From)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, statementsSentResponse{Sent: r.Sent, Today: r.Today})
}
