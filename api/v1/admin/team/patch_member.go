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

package team

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
)

// patchMember changes somebody's role, or turns them off or on.
func (h *Handler) patchMember(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	var req memberRequest
	if !response.Bind(c, &req) {
		return
	}
	if req.Role == nil && req.Disabled == nil {
		response.Fail(c, apierr.Validation("Nothing to change: give a role, or whether they are turned off."))
		return
	}
	p, _ := middlewares.Staff(c)
	ctx := c.Request.Context()
	var a *models.Staff
	var err error
	if req.Role != nil {
		a, err = h.staff.SetRole(ctx, p, id, *req.Role)
	}
	if err == nil && req.Disabled != nil {
		if *req.Disabled {
			a, err = h.staff.TurnOff(ctx, p, id)
		} else {
			a, err = h.staff.TurnOn(ctx, p, id)
		}
	}
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newMemberResponse(a, time.Now()))
}
