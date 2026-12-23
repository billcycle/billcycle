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

// postAutopay makes now every try autopay has due today or before, whatever
// the hour, and queues the day's emails before a charge
// (payments.Service.ChargeAutopay), and says what the pass came to: the
// day's charges, made when they are asked for rather than at their time.
func (h *Handler) postAutopay(c *gin.Context) {
	pass, err := h.payments.ChargeAutopay(c.Request.Context(), h.payments.Today(), true)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, autopayResponse{Tried: pass.Tried, Charged: pass.Charged, Declined: pass.Declined, Told: pass.Told})
}
