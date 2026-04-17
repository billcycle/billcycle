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

// postCredit uses the signed-in customer's account credit on an invoice of
// theirs that is owed, from the Credit card on their Payments page, and
// answers what it came to (usedResponse): as much of the credit as pays
// what can be paid of the invoice now.
func (h *Handler) postCredit(c *gin.Context) {
	var req creditRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Customer(c)
	inv, used, err := h.payments.UseCredit(c.Request.Context(), p.Actor(), p.Customer, req.Invoice)
	if err != nil {
		response.Fail(c, err)
		return
	}
	// An invoice owed was sent, and so numbered.
	response.OK(c, usedResponse{Number: *inv.Number, Used: used, Balance: inv.Balance(), Currency: inv.Currency})
}
