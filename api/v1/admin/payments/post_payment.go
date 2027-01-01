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

// postPayment records a payment that came some other way than through a
// payment provider, shared between the customer's open invoices as the
// request says, and answers it as its page shows it, what the invoices do
// not take kept as the customer's account credit when the request says to.
// A payment that leaves something over without saying so, or that pays an
// invoice more than it is owed, is refused, naming the field.
func (h *Handler) postPayment(c *gin.Context) {
	var req paymentRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	f, err := h.payments.Record(c.Request.Context(), p.Actor(), req.input())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, newPaymentResponse(response.Locale(c), f))
}
