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
)

// postTask adds a task to a project, after its others.
func (h *Handler) postTask(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	var req taskRequest
	if !response.Bind(c, &req) {
		return
	}
	// A task sent without a name is refused as one with an empty name.
	name := ""
	if req.Name != nil {
		name = *req.Name
	}
	task, err := h.projects.AddTask(c.Request.Context(), id, name)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, newTaskResponse(task))
}
