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

package emails

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// postEmailResend sends the invoice a failed email carried again, to the
// address the window says, which may also go in place of the failed one
// among those the customer's invoices go to, and answers with the failed
// email's record, which names the email that sent it again. One that did
// not fail, that somebody dealt with already, that carried no invoice, or
// whose invoice is void, is a 409.
func (h *Handler) postEmailResend(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	var req resendRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	if _, err := h.invoices.Resend(c.Request.Context(), p.Actor(), id, req.To, req.Billing); err != nil {
		response.Fail(c, err)
		return
	}
	h.record(c, id)
}
