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

// postCharge charges a customer's saved card or bank account for all that an
// invoice of theirs still owes, with the customer's agreement, which staff
// tick, and answers what the charge made (chargedResponse): the payment, as
// its page shows it, paid or a bank payment clearing; or, for a card the
// provider is still working on, none yet. A card the bank declined is a 402
// in its words, with the provider's code for the window to say it plainly;
// nothing was charged.
func (h *Handler) postCharge(c *gin.Context) {
	var req chargeRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	out, err := h.payments.Charge(c.Request.Context(), p.Actor(), req.Invoice, req.choice())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, newChargedResponse(response.Locale(c), out))
}
