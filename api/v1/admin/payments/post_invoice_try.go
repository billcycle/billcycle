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

// postInvoiceTry makes autopay's next try at the invoice numbered :invoice
// now, under the staff member's name, rather than on its day: Try now, for
// an invoice autopay is retrying. It counts as one of the tries, and the
// next is worked out from it. A decline is refused in the bank's words, and
// the invoice's Autopay card shows the try.
func (h *Handler) postInvoiceTry(c *gin.Context) {
	p, _ := middlewares.Staff(c)
	out, err := h.payments.TryNow(c.Request.Context(), p.Actor(), c.Param("invoice"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, newChargedResponse(response.Locale(c), out))
}
