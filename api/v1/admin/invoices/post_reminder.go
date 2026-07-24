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

// postReminder sends the open invoice with the number a reminder now, the
// email that fits the day, to each address it goes to but those of the
// customer's people who turned their reminders off, and answers with the
// invoice as its page shows it, the reminder in its history. Reminding a
// customer is writing to them about an invoice, so it takes what sending
// takes.
func (h *Handler) postReminder(c *gin.Context) {
	p, _ := middlewares.Staff(c)
	s, err := h.invoices.Remind(c.Request.Context(), p.Actor(), c.Param("number"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newSentResponse(c.Request.Context(), s, h.invoices.Today(), h.logos))
}
