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

// postPaymentRefund records money given back from the payment numbered in
// the path, all of it or part, as the request says, and answers the payment
// as its page then shows it. More than can still go back, or a reason the
// window does not offer, is refused, naming the field; a payment none of
// whose money can go back is a conflict.
func (h *Handler) postPaymentRefund(c *gin.Context) {
	var req refundRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	f, err := h.payments.Refund(c.Request.Context(), p.Actor(), c.Param("number"), req.input())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, newPaymentResponse(response.Locale(c), f))
}
