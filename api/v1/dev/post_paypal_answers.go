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

// postPayPalAnswers is the payer answering the order with :token on the
// stand-in's approval page, as they would on PayPal's: it answers where the
// page sends the browser, which is only ever an address the server gave the
// order, the page that paid, with PayPal's own query added.
func (h *Handler) postPayPalAnswers(c *gin.Context) {
	var req paypalAnswerRequest
	if !response.Bind(c, &req) {
		return
	}
	to, err := h.paypal.Approve(c.Request.Context(), c.Param("token"), req.Answer, req.Payer)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, paypalBackResponse{To: to})
}
