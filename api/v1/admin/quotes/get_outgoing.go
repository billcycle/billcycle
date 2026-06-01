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

package quotes

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// getOutgoing is the email the quote numbered :number would be sent with
// now, as the send window opens it. ?title= is what the editor says the
// quote is for, which the email names in place of what is kept, as a quote
// sent is changed only as it is sent again.
func (h *Handler) getOutgoing(c *gin.Context) {
	var title *string
	if t, ok := c.GetQuery("title"); ok {
		title = &t
	}
	o, err := h.quotes.Outgoing(c.Request.Context(), c.Param("number"), title)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, outgoingResponse{
		To: o.To, Subject: o.Subject, Message: o.Message, AttachPDF: o.AttachPDF, ValidUntil: o.ValidUntil,
	})
}
