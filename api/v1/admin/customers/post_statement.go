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
	invsvc "github.com/billcycle/billcycle/services/invoices"
)

// postStatement emails the customer their statement, as the window it is
// sent from says it: its PDF attached, to each address given. It answers
// with the statement as it was sent, whose PDF is kept.
func (h *Handler) postStatement(c *gin.Context) {
	var req statementRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	sent, to, err := h.invoices.SendStatement(c.Request.Context(), p.Actor(), c.Param("slug"), invsvc.StatementInput{
		To: req.To, Subject: req.Subject, Message: req.Message, From: req.From,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, sentStatementResponse{ID: sent.ID, To: to, From: sent.StartsOn, Until: sent.EndsOn})
}
