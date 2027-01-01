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

package payments

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// postCredit applies some of a customer's account credit to an invoice of
// theirs that is owed, from the invoice's page, and answers the invoice as
// it left it (appliedResponse): no more than they have, nor than the
// invoice can still be paid, each refused in words that say why.
func (h *Handler) postCredit(c *gin.Context) {
	var req creditRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	inv, err := h.payments.ApplyCredit(c.Request.Context(), p.Actor(), req.Invoice, req.Amount)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newAppliedResponse(inv, h.payments.Today()))
}
