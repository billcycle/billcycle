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

package invoices

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// deleteLateFee removes the late fee numbered :fee, its place among the
// invoice's fees from 1, from the sent invoice with the number, once the page
// has asked whether to, and answers with the invoice as its page shows it
// then. The fee is kept, marked removed, and nobody is emailed. One removed
// already, or on a void invoice, is a 409; so is one whose invoice has been
// paid more than it comes to without it, which is refunded instead.
func (h *Handler) deleteLateFee(c *gin.Context) {
	fee, ok := response.PathID(c, "fee")
	if !ok {
		return
	}
	p, _ := middlewares.Staff(c)
	s, err := h.invoices.RemoveLateFee(c.Request.Context(), p.Actor(), c.Param("number"), fee)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newSentResponse(c.Request.Context(), s, h.invoices.Today(), h.logos))
}
