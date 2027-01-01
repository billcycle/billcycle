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

	"github.com/billcycle/billcycle/middlewares/response"
)

// getAutopay is the autopay of the customer whose slug is :customer, as their
// page and the subscription editor show it: whether it is on, what it
// charges and when, how it was agreed to, the subscriptions it pays, and its
// next charge.
func (h *Handler) getAutopay(c *gin.Context) {
	a, err := h.payments.AutopayFor(c.Request.Context(), c.Param("customer"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	h.autopay(c, a)
}
