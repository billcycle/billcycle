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

// getInvoiceTry is the try numbered :attempt, from 1, that autopay made at
// the invoice numbered :invoice and the bank declined, as its page shows
// it: what it tried to charge, to what, and what the bank said; where
// autopay is with the invoice now, and its next try; and the emails and the
// payment provider's events about it.
func (h *Handler) getInvoiceTry(c *gin.Context) {
	attempt, ok := response.PathID(c, "attempt")
	if !ok {
		return
	}
	d, err := h.payments.DeclinedTry(c.Request.Context(), c.Param("invoice"), attempt)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newDeclinedTryResponse(d))
}
