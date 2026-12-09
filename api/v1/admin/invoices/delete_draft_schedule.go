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

// deleteDraftSchedule lets the draft's scheduled send go: one still waiting
// is called off, and one that could not be made is let go. The answer is the
// draft, to change or send. A draft with no scheduled send is a 409.
func (h *Handler) deleteDraftSchedule(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	p, _ := middlewares.Staff(c)
	d, err := h.invoices.Unschedule(c.Request.Context(), p.Actor(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newDraftResponse(response.Locale(c), d, h.invoices.Local))
}
