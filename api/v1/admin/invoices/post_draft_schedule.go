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

// postDraftSchedule sets the draft to be sent later, at a day and time where
// the business is, with the email the send window had; one scheduled already
// is scheduled again. The answer is the draft, with its scheduled send. A
// time that has passed, more than a year ahead or after the invoice is due,
// a draft with no lines, and one to a customer who is archived, are refused;
// one sent already is a 409.
func (h *Handler) postDraftSchedule(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	var req scheduleRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	d, err := h.invoices.Schedule(c.Request.Context(), p.Actor(), id, req.input())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newDraftResponse(response.Locale(c), d, h.invoices.Local))
}
