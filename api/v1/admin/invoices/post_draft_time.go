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

// postDraftTime puts the time chosen on a project of the draft's customer
// under its lines, as the editor's Time from a project does, and returns
// the draft as the editor opens it. Time invoiced since the window opened,
// and a draft sent since, are refused with 409.
func (h *Handler) postDraftTime(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	var req timeRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	ctx := c.Request.Context()
	if err := h.time.AddTime(ctx, p.Actor(), id, req.input()); err != nil {
		response.Fail(c, err)
		return
	}
	d, err := h.invoices.Get(ctx, id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newDraftResponse(response.Locale(c), d, h.invoices.Local))
}
