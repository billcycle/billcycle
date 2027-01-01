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

// getComingRun is a subscription's run Coming up lists, opened: the email
// the run on :day of the subscription :id will send, as the run would write
// it now, to the first address its invoice goes to. Its invoice is as it
// would be made that day, with today's figures, and numbered as it would be
// now. Every other address is sent the same but for its link, which is made
// when it goes and so leads nowhere here. A run Coming up does not list is a
// 404.
//
// The HTML is the email's own, as the mail templates write it, with every
// value escaped; the page shows it in a sandboxed frame, where nothing in it
// runs.
func (h *Handler) getComingRun(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	e, err := h.subscriptions.ComingRun(c.Request.Context(), id, c.Param("day"), comingUpWithin)
	var shown mail.Coming
	if err == nil {
		shown, err = h.mail.Preview(c.Request.Context(), e.Message, e.Attached)
	}
	if err != nil {
		response.Fail(c, err)
		return
	}
	out := newComingMessage(e, shown, h.invoices.Local(e.At))
	out.Run = &comingRunAbout{ID: id, Name: e.Invoice.Title, Number: *e.Invoice.Number}
	response.OK(c, out)
}
