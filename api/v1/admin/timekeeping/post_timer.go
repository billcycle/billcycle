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

package timekeeping

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
	timesvc "github.com/billcycle/billcycle/services/timekeeping"
)

// postTimer starts the asker's timer: one a person.
func (h *Handler) postTimer(c *gin.Context) {
	var req timerRequest
	if !response.Bind(c, &req) {
		return
	}
	t, err := h.time.Start(c.Request.Context(), who(c), timesvc.TimerInput{
		Project: req.Project, Task: req.Task, Milestone: req.Milestone, Note: req.Note, Billable: req.Billable,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, newTimerResponse(t))
}
