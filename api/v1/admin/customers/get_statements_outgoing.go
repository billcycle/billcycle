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

package customers

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// getStatementsOutgoing is what the window that sends several customers
// their statements opens with: those who owe anything in the currency given,
// a code such as usd, or the business's own when it is left out, the most
// overdue first, and the days their statements would cover.
func (h *Handler) getStatementsOutgoing(c *gin.Context) {
	o, err := h.invoices.StatementsOffered(c.Request.Context(), c.Query("currency"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newStatementsOfferedResponse(o))
}
