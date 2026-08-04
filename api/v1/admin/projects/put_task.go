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

	"github.com/billcycle/billcycle/middlewares/response"
	projsvc "github.com/billcycle/billcycle/services/projects"
)

// putTask renames a task of a project, or ticks it off, or not; what is left
// out stays as it is.
func (h *Handler) putTask(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	taskID, ok := response.PathID(c, "task")
	if !ok {
		return
	}
	var req taskRequest
	if !response.Bind(c, &req) {
		return
	}
	task, err := h.projects.ChangeTask(c.Request.Context(), id, taskID, projsvc.TaskInput{Name: req.Name, Done: req.Done})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newTaskResponse(task))
}
