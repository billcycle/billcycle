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

// postOverdueReminders sends every overdue invoice a reminder now, the
// Overdue tab's Remind all now, passing over those left out of reminders and
// those reminded already today, and answers with how many went and how many
// were passed over, by why. It takes what sending takes, as one reminder
// does.
func (h *Handler) postOverdueReminders(c *gin.Context) {
	p, _ := middlewares.Staff(c)
	r, err := h.invoices.RemindOverdue(c.Request.Context(), p.Actor())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newRemindedResponse(r))
}
