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

package dev

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// postMilestoneRuns drafts now the invoice of every fixed price's milestone
// dated today and on no invoice, whatever the hour
// (projects.Service.DraftMilestonesDue), and says how many it drafted: the
// day's run, made when it is asked for rather than at its time. It goes
// through today alone, whatever the run has done, so that a milestone dated
// today is drafted whenever a test or a person asks.
func (h *Handler) postMilestoneRuns(c *gin.Context) {
	today := h.projects.Today()
	made, err := h.projects.DraftMilestonesDue(c.Request.Context(), dayBefore(today), today)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, runsResponse{Made: made})
}
