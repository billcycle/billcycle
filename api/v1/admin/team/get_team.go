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

	"github.com/billcycle/billcycle/middlewares/response"
)

// getTeam lists everybody who can sign in to admin, and everybody turned off.
func (h *Handler) getTeam(c *gin.Context) {
	team, err := h.staff.Team(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	now := time.Now()
	out := make([]MemberResponse, 0, len(team))
	for i := range team {
		out = append(out, newMemberResponse(&team[i], now))
	}
	response.Items(c, out)
}
