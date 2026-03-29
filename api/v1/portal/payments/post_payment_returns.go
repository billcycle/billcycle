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

// postPaymentReturns asks again what came of the signed-in customer's
// payment with :reference: once they are back from approving it with their
// bank, or while the provider was still working on it. It answers as paying
// does.
func (h *Handler) postPaymentReturns(c *gin.Context) {
	p, _ := middlewares.Customer(c)
	out, err := h.payments.Returned(c.Request.Context(), p.Actor(), p.Customer, c.Param("reference"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newTriedResponse(out))
}
