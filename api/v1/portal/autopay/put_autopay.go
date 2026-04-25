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

package autopay

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	paysvc "github.com/billcycle/billcycle/services/payments"
)

// putAutopay turns the signed-in customer's autopay on with a saved method,
// moves it to another, or changes the day it charges, as they agreed, and
// answers their autopay as it is then.
func (h *Handler) putAutopay(c *gin.Context) {
	var req agreeRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Customer(c)
	a, err := h.payments.TurnOnAutopay(c.Request.Context(), p.Actor(), p.Customer, req.MethodID,
		paysvc.AutopayChoice{ChargeOn: req.ChargeOn, Words: req.Words, From: c.ClientIP()})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newAutopayResponse(a))
}
