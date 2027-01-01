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

// getCredit is the account credit of the customer whose slug is :customer,
// and the payments it is held on: their page shows it, and an invoice of
// theirs offers to apply it.
func (h *Handler) getCredit(c *gin.Context) {
	credit, err := h.payments.Credit(c.Request.Context(), c.Param("customer"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newCreditResponse(credit))
}
