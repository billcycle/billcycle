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

package methods

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// postPaymentMethods saves the card or bank account the provider's field
// gave, for the signed-in customer, and answers it as listed; or starts
// saving their PayPal account, on PayPal's page, which it is refused with.
func (h *Handler) postPaymentMethods(c *gin.Context) {
	var req saveRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Customer(c)
	m, err := h.payments.SaveMethod(c.Request.Context(), p.Actor(), p.Customer, req.choice(c.ClientIP()))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, newMethodResponse(*m))
}
