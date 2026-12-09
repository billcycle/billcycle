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

// postPaymentCredit keeps what of the payment numbered in the path is marked
// to give back as its customer's account credit after all, and answers the
// payment as its page then shows it. A payment with nothing marked to give
// back, or in a currency the customer is no longer billed in, is a conflict.
func (h *Handler) postPaymentCredit(c *gin.Context) {
	p, _ := middlewares.Staff(c)
	f, err := h.payments.KeepAsCredit(c.Request.Context(), p.Actor(), c.Param("number"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newPaymentResponse(response.Locale(c), f))
}
