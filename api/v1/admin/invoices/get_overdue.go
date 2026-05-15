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

	"github.com/billcycle/billcycle/middlewares/response"
)

// getOverdue is what is overdue, however long ago it was dated: how many
// invoices, which the rail counts beside Invoices, and what they come to in
// each currency; with the days after the due date that reminders go out on
// their own, and the day after it the first late fee is added, which the
// Overdue tab's notice says beside it.
func (h *Handler) getOverdue(c *gin.Context) {
	o, err := h.invoices.Overdue(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newOverdueResponse(o, h.invoices.RemindsAfter(), h.invoices.FeesAfter()))
}
