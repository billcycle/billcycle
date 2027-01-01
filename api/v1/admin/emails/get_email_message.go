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

	"github.com/billcycle/billcycle/middlewares/response"
)

// getEmailMessage is what the email said, written again from what was kept
// of it, for See the message: its links lead nowhere, as what opened
// anything was never kept. An email from before what emails say was kept is
// a 404.
//
// The HTML is the email's own, as the mail templates write it, with every
// value escaped; the page shows it in a sandboxed frame, where nothing in it
// runs.
func (h *Handler) getEmailMessage(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	m, err := h.mail.Message(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, messageResponse{
		ID: m.ID, Template: m.Template, Status: m.Status, Subject: m.Subject, FromName: m.FromName,
		FromAddress: m.FromAddress, ToName: m.ToName, ToAddress: m.ToAddress, SentAt: m.SentAt, CreatedAt: m.CreatedAt,
		Invoice: newInvoiceResponse(m.About), CreditNote: newCreditNoteResponse(m.About), Quote: newQuoteAbout(m.About),
		Statement: newStatementResponse(m.About), Hidden: m.Hidden, HTML: m.HTML,
	})
}
