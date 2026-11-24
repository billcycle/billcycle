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
	"github.com/billcycle/billcycle/models"
)

// getEmail is an email the signed-in customer's company was sent, as it
// landed, written again from what was kept of it, as staff's See the message
// writes it: its links lead nowhere, as what opened anything was never kept.
// Any other email, one that is not for the person signed in to read (reader)
// among them, is a 404, as one there is none of is.
//
// The HTML is the email's own, as the mail templates write it, with every
// value escaped; the page shows it in a sandboxed frame, where nothing in it
// runs.
func (h *Handler) getEmail(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	p, _ := middlewares.Customer(c)
	m, err := h.mail.MessageTo(c.Request.Context(), reader(&p.Customer,
		&models.Member{Person: p.Person, Membership: p.Member}), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, messageResponse{
		ID: m.ID, Template: m.Template, Subject: m.Subject, FromName: m.FromName, FromAddress: m.FromAddress,
		ToName: m.ToName, ToAddress: m.ToAddress, SentAt: m.SentAt, CreatedAt: m.CreatedAt, Hidden: m.Hidden,
		HTML: m.HTML, Invoice: newInvoiceResponse(m.About), Quote: newQuoteResponse(m.About),
		Statement: newStatementResponse(m.About),
	})
}
