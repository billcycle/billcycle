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
	"github.com/billcycle/billcycle/services/mail"
)

// getComingReminder is a reminder Coming up lists, opened: the email the
// daily reminders will send the invoice numbered :number on :day, a date
// where the business is, as it will be sent with today's figures, to the
// first address the invoice goes to. Every other address is sent the same
// but for its link, which is made when it goes and so leads nowhere here. A
// reminder Coming up does not list is a 404.
//
// The HTML is the email's own, as the mail templates write it, with every
// value escaped; the page shows it in a sandboxed frame, where nothing in it
// runs.
func (h *Handler) getComingReminder(c *gin.Context) {
	e, err := h.invoices.ComingReminder(c.Request.Context(), c.Param("number"), c.Param("day"), comingUpWithin)
	var shown mail.Coming
	if err == nil {
		shown, err = h.mail.Preview(e.Message, e.Attached)
	}
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, comingMessageResponse{
		Template: e.Message.Template, Subject: shown.Subject, FromName: shown.FromName, FromAddress: shown.FromAddress,
		ToName: e.Message.To.Name, ToAddress: e.Message.To.Address, Addresses: e.Addresses,
		SendAt: e.At, Local: h.invoices.Local(e.At),
		Invoice: &invoiceResponse{Number: *e.Invoice.Number, Status: e.Invoice.Status}, HTML: shown.HTML,
	})
}
