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

package pay

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/portal"
)

// getPay is what the signed-in customer can pay online, and how: with the
// customer's saved methods only for a person whose role lets them pay with
// one.
func (h *Handler) getPay(c *gin.Context) {
	p, _ := middlewares.Customer(c)
	toPay, err := h.payments.ToPay(c.Request.Context(), p.Customer, p.Can(portal.PaySaved))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newPayResponse(toPay))
}
