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

package projects

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// postMilestoneInvoice drafts a new invoice to a fixed price's customer for
// one of its milestones, as Invoice now and Invoice a milestone do, and says
// which, for the editor to open. A milestone invoiced since the page opened
// is refused with 409.
func (h *Handler) postMilestoneInvoice(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	milestone, ok := response.PathID(c, "milestone")
	if !ok {
		return
	}
	p, _ := middlewares.Staff(c)
	inv, err := h.projects.InvoiceMilestone(c.Request.Context(), p.Actor(), id, milestone)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, draftMade{ID: inv.ID})
}
