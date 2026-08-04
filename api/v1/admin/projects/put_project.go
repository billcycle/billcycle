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

// putProject saves the window over a project, its milestones with it, and
// marks it done or under way again when done says so. It answers with the
// project as its page shows it.
func (h *Handler) putProject(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	var req projectRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	ctx := c.Request.Context()
	if _, err := h.projects.Change(ctx, p.Actor(), id, req.input()); err != nil {
		response.Fail(c, err)
		return
	}
	one, err := h.projects.Get(ctx, id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newOneResponse(one, h.projects.Today()))
}
