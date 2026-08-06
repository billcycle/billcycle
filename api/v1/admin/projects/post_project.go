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

// postProject starts a project from the window, under way from today where
// the business is: from a quote, its lines are its first tasks. It answers
// with the project as its page shows it, which the window opens next.
func (h *Handler) postProject(c *gin.Context) {
	var req projectRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	ctx := c.Request.Context()
	added, err := h.projects.Add(ctx, p.Actor(), req.input())
	if err != nil {
		response.Fail(c, err)
		return
	}
	one, err := h.projects.Get(ctx, added.ID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, newOneResponse(one, h.projects.Today()))
}
