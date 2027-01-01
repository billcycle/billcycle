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

package dev

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// postPayPalEvents has PayPal settle the capture of the order with :token it
// held back, as PayPal would later: complete it or deny it. A capture held
// back belongs to a try that is no payment yet, so the order names it, not a
// payment's number. The stand-in tells BillCycle as PayPal would, and the
// events waiting are tried before the answer, as at postPaymentEvents.
func (h *Handler) postPayPalEvents(c *gin.Context) {
	var req paypalEventRequest
	if !response.Bind(c, &req) {
		return
	}
	ctx := c.Request.Context()
	if err := h.paypal.Simulate(ctx, c.Param("token"), req.Kind); err != nil {
		response.Fail(c, err)
		return
	}
	if err := h.paypal.Flush(ctx); err != nil {
		response.Fail(c, err)
		return
	}
	if _, err := h.payments.ApplyEvents(ctx); err != nil {
		response.Fail(c, err)
		return
	}
	response.NoContent(c)
}
