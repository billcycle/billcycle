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

// postPaymentMethodSetup saves the card the signed-in customer's bank was
// asked to approve, once the page is back from the bank's window, or the
// PayPal account they agreed to on PayPal's page, once PayPal sends them
// back with the saving's reference as :setup, and answers it as listed:
// asked again, it answers the same card or account.
func (h *Handler) postPaymentMethodSetup(c *gin.Context) {
	var req setupRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Customer(c)
	m, err := h.payments.SetupReturned(c.Request.Context(), p.Actor(), p.Customer, c.Param("setup"), req.Replaces,
		req.Autopay.choice(c.ClientIP()))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newMethodResponse(*m))
}
