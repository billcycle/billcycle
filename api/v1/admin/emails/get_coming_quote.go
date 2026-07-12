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
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/mail"
)

// getComingQuote is a quote's reminder Coming up lists, opened: the email
// the morning's pass will send of the quote numbered :number in its last
// week, as it will be sent, to the first address the quote was sent to.
// Every other address is sent the same but for its link, which is made when
// it goes and so leads nowhere here. A reminder Coming up does not list is a
// 404.
func (h *Handler) getComingQuote(c *gin.Context) {
	q, m, err := h.quotes.ComingReminder(c.Request.Context(), c.Param("number"), comingUpWithin)
	var shown mail.Coming
	if err == nil {
		shown, err = h.mail.Preview(c.Request.Context(), m, nil)
	}
	if err != nil {
		response.Fail(c, err)
		return
	}
	e := invoices.ComingEmail{Message: m, At: q.At, Addresses: len(q.Quote.SendTo)}
	out := newComingMessage(e, shown, h.invoices.Local(q.At))
	out.Quote = &quoteAbout{Number: q.Quote.Number}
	response.OK(c, out)
}
